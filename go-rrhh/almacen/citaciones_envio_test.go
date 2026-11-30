package almacen

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
)

// baseGuionada es un driver SQL en memoria: responde las lecturas de las citaciones y anota las escrituras. No
// prueba el SQL contra MariaDB ni los bloqueos; prueba qué se decide escribir en cada situación.
type baseGuionada struct {
	clasificacion string
	conIA         bool
	dias          []string // días habilitados, en orden
	pendiente     bool     // la citación está pendiente_envio y nadie la tiene reservada
	fecha         string   // fecha guardada en la citación
	intentos      int64
	respondida    []driver.Value // fila que lee ResponderCitacion; nil = no hay citación
	consultas     []string
	escrituras    []string
	argumentos    [][]driver.Value
}

func (b *baseGuionada) Connect(context.Context) (driver.Conn, error) { return b, nil }
func (b *baseGuionada) Driver() driver.Driver                        { return nil }
func (b *baseGuionada) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("sin uso") }
func (b *baseGuionada) Close() error                                 { return nil }
func (b *baseGuionada) Begin() (driver.Tx, error)                    { return b, nil }
func (b *baseGuionada) Commit() error                                { return nil }
func (b *baseGuionada) Rollback() error                              { return nil }

func (b *baseGuionada) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	var valores []driver.Value
	for _, a := range args {
		valores = append(valores, a.Value)
	}
	b.escrituras, b.argumentos = append(b.escrituras, q), append(b.argumentos, valores)
	return driver.RowsAffected(1), nil
}

func (b *baseGuionada) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	b.consultas = append(b.consultas, q)
	var filas [][]driver.Value
	switch {
	case strings.Contains(q, "FROM postulaciones po"):
		filas = append(filas, []driver.Value{b.clasificacion, b.conIA})
	case strings.Contains(q, "intentos_no_validos"):
		if b.respondida != nil {
			filas = append(filas, b.respondida)
		}
	case strings.Contains(q, "FROM citaciones"):
		if b.pendiente {
			filas = append(filas, []driver.Value{make([]byte, 16), b.fecha, "08:00", b.intentos})
		}
	case strings.Contains(q, "fecha = ?"): // ¿sigue habilitada la fecha guardada?
		for _, d := range b.dias {
			if d == args[0].Value && d >= args[1].Value.(string) {
				filas = append(filas, []driver.Value{"09:00"})
			}
		}
	case strings.Contains(q, "FROM agenda_citaciones"):
		for _, d := range b.dias {
			if d >= args[0].Value.(string) && d != args[1].Value && int64(len(filas)) < args[2].Value.(int64) {
				filas = append(filas, []driver.Value{d, "09:00"})
			}
		}
	default:
		return nil, errors.New("consulta no guionada: " + q)
	}
	return &filasGuionadas{filas: filas}, nil
}

type filasGuionadas struct{ filas [][]driver.Value }

func (f *filasGuionadas) Columns() []string {
	if len(f.filas) == 0 {
		return []string{"x"}
	}
	return make([]string, len(f.filas[0]))
}
func (f *filasGuionadas) Close() error { return nil }
func (f *filasGuionadas) Next(destino []driver.Value) error {
	if len(f.filas) == 0 {
		return io.EOF
	}
	copy(destino, f.filas[0])
	f.filas = f.filas[1:]
	return nil
}

const (
	idPrueba      = "0190f0a2-7c3e-7d4a-9b1e-2f6a8c9d0e11"
	destinoPrueba = "573002473899"
	desdePrueba   = "2026-11-02"
)

func almacenGuionado(t *testing.T, b *baseGuionada) *Almacen {
	t.Helper()
	k, err := nuevasClaves(strings.Repeat("a1", 32), strings.Repeat("b2", 32))
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(b)
	t.Cleanup(func() { _ = db.Close() })
	return &Almacen{db: db, claves: k}
}

func baseCitable() *baseGuionada {
	return &baseGuionada{clasificacion: "reclutado_p1", conIA: true, dias: []string{"2026-11-03", "2026-11-04", "2026-11-05"},
		pendiente: true, fecha: "2026-11-04"}
}

func TestCitacionBloqueadaNoEscribeNada(t *testing.T) {
	ctx := context.Background()
	casos := []struct {
		nombre  string
		cambiar func(*baseGuionada)
		destino string
		quiero  error
	}{
		{"solo dos fechas", func(b *baseGuionada) { b.dias = b.dias[:2] }, destinoPrueba, ErrSinAgenda},
		{"una de las tres ya pasó", func(b *baseGuionada) { b.dias = []string{"2026-10-30", "2026-11-03", "2026-11-04"} }, destinoPrueba, ErrSinAgenda},
		{"no preseleccionada", func(b *baseGuionada) { b.clasificacion = "semillero" }, destinoPrueba, ErrNoPreseleccionada},
		{"sin calificación de IA", func(b *baseGuionada) { b.conIA = false }, destinoPrueba, ErrSinEvaluacionIA},
		{"sin celular", func(*baseGuionada) {}, "", ErrSinCelular},
		{"celular incompleto", func(*baseGuionada) {}, "30024", ErrSinCelular},
	}
	operaciones := map[string]func(*Almacen, string) error{
		"crear": func(a *Almacen, destino string) error {
			_, err := a.CrearCitacion(ctx, idPrueba, destino, desdePrueba)
			return err
		},
		"enviar": func(a *Almacen, destino string) error {
			_, err := a.PrepararEnvioCitacion(ctx, idPrueba, destino, desdePrueba)
			return err
		},
		"consultar": func(a *Almacen, destino string) error { return a.BloqueoCitacion(ctx, idPrueba, destino, desdePrueba) },
	}
	for _, c := range casos {
		for operacion, ejecutar := range operaciones {
			b := baseCitable()
			c.cambiar(b)
			err := ejecutar(almacenGuionado(t, b), c.destino)
			if !errors.Is(err, c.quiero) || !EsBloqueoCitacion(err) {
				t.Errorf("%s/%s: err = %v, quiero %v", c.nombre, operacion, err, c.quiero)
			}
			if len(b.escrituras) != 0 {
				t.Errorf("%s/%s: la espera no debe escribir ni gastar intentos: %v", c.nombre, operacion, b.escrituras)
			}
		}
	}
}

func TestCrearCitacionConTresFechas(t *testing.T) {
	cit, err := almacenGuionado(t, baseCitable()).CrearCitacion(context.Background(), idPrueba, destinoPrueba, desdePrueba)
	if err != nil || cit.Fecha != "2026-11-03" || cit.Estado != CitPendienteEnvio {
		t.Fatalf("cit = %+v, err = %v", cit, err)
	}
}

func TestPrepararEnvioRevalidaFechaHoraYTelefono(t *testing.T) {
	for _, c := range []struct{ nombre, guardada, quiero string }{
		{"la fecha sigue habilitada: se conserva", "2026-11-04", "2026-11-04"},
		{"la fecha ya pasó: toma la primera disponible", "2026-10-30", "2026-11-03"},
		{"la fecha se deshabilitó: toma la primera disponible", "2026-11-10", "2026-11-03"},
	} {
		b := baseCitable()
		b.fecha, b.intentos = c.guardada, 1
		a := almacenGuionado(t, b)
		cit, err := a.PrepararEnvioCitacion(context.Background(), idPrueba, destinoPrueba, desdePrueba)
		if err != nil {
			t.Fatalf("%s: %v", c.nombre, err)
		}
		if cit.Fecha != c.quiero || cit.Hora != "09:00" || cit.Intentos != 2 {
			t.Errorf("%s: %+v", c.nombre, cit)
		}
		if len(b.escrituras) == 0 || !strings.Contains(b.escrituras[0], "UPDATE citaciones") {
			t.Fatalf("%s: debía reservar el envío: %v", c.nombre, b.escrituras)
		}
		args := b.argumentos[0] // fecha, hora, destino_hmac, intentos, actualizado_en, id
		if args[0] != c.quiero || args[1] != "09:00" || args[2] != a.hmacDestino(destinoPrueba) || args[3] != int64(2) {
			t.Errorf("%s: la reserva guardó %v", c.nombre, args)
		}
		// La reserva bloquea la fila y excluye la que otro proceso acaba de tomar.
		if q := b.consultas[0]; !strings.Contains(q, "FOR UPDATE") || !strings.Contains(q, "intentos_envio = 0 OR actualizado_en < ?") {
			t.Errorf("%s: la lectura de la reserva no es exclusiva: %s", c.nombre, q)
		}
	}
}

func TestPrepararEnvioDeUnaCitacionYaTomada(t *testing.T) {
	b := baseCitable()
	b.pendiente = false
	_, err := almacenGuionado(t, b).PrepararEnvioCitacion(context.Background(), idPrueba, destinoPrueba, desdePrueba)
	if !errors.Is(err, ErrCitacionNoPendiente) || len(b.escrituras) != 0 {
		t.Errorf("err = %v, escrituras = %v", err, b.escrituras)
	}
}

// Si el proceso muere tras reservar el último intento, la fila no se reintenta sin límite.
func TestPrepararEnvioSinIntentosQuedaEnError(t *testing.T) {
	b := baseCitable()
	b.intentos = maxIntentosEnvioCitacion
	_, err := almacenGuionado(t, b).PrepararEnvioCitacion(context.Background(), idPrueba, destinoPrueba, desdePrueba)
	if !errors.Is(err, ErrCitacionNoPendiente) {
		t.Fatalf("err = %v", err)
	}
	if len(b.escrituras) == 0 || b.argumentos[0][0] != CitErrorEnvio {
		t.Errorf("debía quedar en error_envio: %v %v", b.escrituras, b.argumentos)
	}
}
