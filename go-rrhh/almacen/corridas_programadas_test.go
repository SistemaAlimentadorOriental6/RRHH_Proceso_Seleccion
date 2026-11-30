package almacen

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"go-rrhh/modelos"
)

var colsCorrida = strings.Split(columnasCorrida, ", ")

var horaVentanaPrueba = time.Date(2026, 11, 27, 13, 0, 0, 0, time.UTC) // viernes 08:00 de Colombia

func filaCorrida(id []byte, clave, estado string, resumen any) []driver.Value {
	return []driver.Value{id, clave, "programada", horaVentanaPrueba, estado, horaVentanaPrueba, nil, horaVentanaPrueba, resumen, nil}
}

// stubCorridas responde las dos lecturas de ReclamarCorridaVentana y captura el INSERT.
func stubCorridas(t *testing.T, enCurso, previa []driver.Value) (*Almacen, *[][]driver.NamedValue) {
	t.Helper()
	var inserciones [][]driver.NamedValue
	a, _ := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			res := consultaStub{cols: colsCorrida}
			switch {
			case strings.Contains(q, "FOR UPDATE") && enCurso != nil:
				res.rows = [][]driver.Value{enCurso}
			case strings.Contains(q, "WHERE clave_ventana = ?") && previa != nil:
				res.rows = [][]driver.Value{previa}
			}
			return res, nil
		},
		func(q string, args []driver.NamedValue) (int64, int64, error) {
			if strings.Contains(q, "INSERT INTO corridas_programadas") {
				inserciones = append(inserciones, args)
			}
			return 0, 1, nil
		})
	return a, &inserciones
}

func TestReclamarCorridaVentanaLibreInsertaEnCurso(t *testing.T) {
	a, inserciones := stubCorridas(t, nil, nil)
	corrida, reclamada, activa, err := a.ReclamarCorridaVentana(context.Background(), "computrabajo:2026-11-27T08:00", horaVentanaPrueba, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reclamada || activa != nil {
		t.Fatalf("la ventana libre debe reclamarse: reclamada=%v activa=%v", reclamada, activa)
	}
	if corrida.ID == "" || corrida.Estado != modelos.EstadoCorridaEnCurso || corrida.Origen != modelos.OrigenCorridaProgramada ||
		!corrida.HoraProgramadaUTC.Equal(horaVentanaPrueba) {
		t.Fatalf("corrida inesperada: %+v", corrida)
	}
	if len(*inserciones) != 1 || (*inserciones)[0][4].Value != modelos.EstadoCorridaEnCurso {
		t.Fatalf("debe insertar una fila en_curso: %+v", *inserciones)
	}
}

func TestReclamarCorridaVentanaConOtraEnCursoNoReclama(t *testing.T) {
	idActiva, _ := nuevoID()
	a, inserciones := stubCorridas(t, filaCorrida(idActiva, "computrabajo:2026-11-27T08:00", modelos.EstadoCorridaEnCurso, nil), nil)
	_, reclamada, activa, err := a.ReclamarCorridaVentana(context.Background(), "computrabajo:2026-11-27T12:00", horaVentanaPrueba.Add(4*time.Hour), "programada")
	if err != nil {
		t.Fatal(err)
	}
	if reclamada || activa == nil || activa.ID != idTexto(idActiva) || activa.ClaveVentana != "computrabajo:2026-11-27T08:00" {
		t.Fatalf("con otra en curso debe devolver la activa sin reclamar: reclamada=%v activa=%+v", reclamada, activa)
	}
	if len(*inserciones) != 0 {
		t.Fatal("no debe insertar mientras otra corrida sigue en curso")
	}
}

func TestReclamarCorridaVentanaRepetidaNoReclama(t *testing.T) {
	idPrevia, _ := nuevoID()
	previa := filaCorrida(idPrevia, "computrabajo:2026-11-27T08:00", modelos.EstadoCorridaCompletada, `{"nuevos_candidatos":7}`)
	// Incluso si la fila previa es la que sigue en curso, no es un solapamiento: es la misma ventana.
	for _, enCurso := range [][]driver.Value{nil, filaCorrida(idPrevia, "computrabajo:2026-11-27T08:00", modelos.EstadoCorridaEnCurso, nil)} {
		a, inserciones := stubCorridas(t, enCurso, previa)
		corrida, reclamada, activa, err := a.ReclamarCorridaVentana(context.Background(), "computrabajo:2026-11-27T08:00", horaVentanaPrueba, "programada")
		if err != nil {
			t.Fatal(err)
		}
		if reclamada || activa != nil || corrida.ID != idTexto(idPrevia) || corrida.Resumen.NuevosCandidatos != 7 {
			t.Fatalf("la ventana repetida devuelve la fila existente sin reclamar: reclamada=%v activa=%v corrida=%+v", reclamada, activa, corrida)
		}
		if len(*inserciones) != 0 {
			t.Fatal("la misma ventana no se inserta dos veces")
		}
	}
}

func TestReclamarCorridaVentanaExigeClave(t *testing.T) {
	a, _ := stubCorridas(t, nil, nil)
	if _, _, _, err := a.ReclamarCorridaVentana(context.Background(), "  ", horaVentanaPrueba, "programada"); err == nil {
		t.Fatal("sin clave de ventana debe fallar")
	}
}

func TestRegistrarCorridaOmitidaSolapamientoEsIdempotente(t *testing.T) {
	var consulta string
	var args []driver.NamedValue
	a, _ := nuevoAlmacenStub(t, nil, func(q string, a []driver.NamedValue) (int64, int64, error) {
		consulta, args = q, a
		return 0, 0, nil // INSERT IGNORE sobre una clave existente: 0 filas, sin error
	})
	if err := a.RegistrarCorridaOmitidaSolapamiento(context.Background(), "computrabajo:2026-11-27T12:00", horaVentanaPrueba, "id-activa"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(consulta, "INSERT IGNORE INTO corridas_programadas") {
		t.Fatalf("debe ser INSERT IGNORE: %s", consulta)
	}
	if args[4].Value != modelos.EstadoCorridaOmitidaSolapamiento || !strings.Contains(args[8].Value.(string), "id-activa") {
		t.Fatalf("argumentos inesperados: %+v", args)
	}
}

func TestFinalizarCorrida(t *testing.T) {
	id, _ := nuevoID()
	afectadas := int64(1)
	var args []driver.NamedValue
	a, est := nuevoAlmacenStub(t, nil, func(_ string, a []driver.NamedValue) (int64, int64, error) {
		args = a
		return 0, afectadas, nil
	})
	ctx := context.Background()
	resumen := modelos.ResumenCorridaProgramada{VacantesSincronizadas: 3, VacantesAnalizadas: 2, NuevosCandidatos: 9, PendientesReintentados: 1, Errores: 1}

	for _, invalido := range []string{modelos.EstadoCorridaEnCurso, "", "terminada"} {
		if err := a.FinalizarCorrida(ctx, idTexto(id), invalido, resumen, ""); err == nil {
			t.Fatalf("el estado %q no cierra una corrida", invalido)
		}
	}
	if len(est.registro) != 0 {
		t.Fatal("un estado inválido no debe llegar a la base")
	}

	if err := a.FinalizarCorrida(ctx, idTexto(id), modelos.EstadoCorridaCompletadaConErrores, resumen, strings.Repeat("ñ", 600)); err != nil {
		t.Fatal(err)
	}
	if args[0].Value != modelos.EstadoCorridaCompletadaConErrores ||
		args[3].Value != `{"vacantes_sincronizadas":3,"vacantes_analizadas":2,"nuevos_candidatos":9,"pendientes_reintentados":1,"errores":1}` ||
		len([]rune(args[4].Value.(string))) != 500 || args[6].Value != modelos.EstadoCorridaEnCurso {
		t.Fatalf("argumentos inesperados: %+v", args)
	}

	afectadas = 0
	if err := a.FinalizarCorrida(ctx, idTexto(id), modelos.EstadoCorridaCompletada, resumen, ""); !errors.Is(err, ErrCorridaNoEnCurso) {
		t.Fatalf("cerrar una corrida que ya no está en curso debe avisar: %v", err)
	}
	if err := a.ActualizarProgresoCorrida(ctx, idTexto(id), resumen); !errors.Is(err, ErrCorridaNoEnCurso) {
		t.Fatalf("el progreso de una corrida cerrada debe avisar: %v", err)
	}
	if err := a.ActualizarProgresoCorrida(ctx, "no-es-uuid", resumen); err == nil {
		t.Fatal("un id inválido debe fallar")
	}
}

func TestRecuperarCorridasInterrumpidas(t *testing.T) {
	var args []driver.NamedValue
	a, _ := nuevoAlmacenStub(t, nil, func(_ string, a []driver.NamedValue) (int64, int64, error) {
		args = a
		return 0, 2, nil
	})
	n, err := a.RecuperarCorridasInterrumpidas(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if args[0].Value != modelos.EstadoCorridaError || args[4].Value != modelos.EstadoCorridaEnCurso {
		t.Fatalf("debe pasar las en_curso a error: %+v", args)
	}
}

func TestListarCorridasProgramadas(t *testing.T) {
	id1, _ := nuevoID()
	id2, _ := nuevoID()
	terminada := horaVentanaPrueba.Add(time.Hour)
	var limite any
	a, _ := nuevoAlmacenStub(t, func(_ string, args []driver.NamedValue) (consultaStub, error) {
		limite = args[0].Value
		return consultaStub{cols: colsCorrida, rows: [][]driver.Value{
			{id1, "computrabajo:2026-11-27T12:00", "programada", horaVentanaPrueba, modelos.EstadoCorridaError, horaVentanaPrueba, terminada, terminada, `{"errores":4}`, "portal caído"},
			filaCorrida(id2, "computrabajo:2026-11-27T08:00", modelos.EstadoCorridaEnCurso, "no es json"),
		}}, nil
	}, nil)
	corridas, err := a.ListarCorridasProgramadas(context.Background(), 5000)
	if err != nil {
		t.Fatal(err)
	}
	if limite != int64(200) {
		t.Fatalf("el límite se acota a 200: %v", limite)
	}
	if len(corridas) != 2 || corridas[0].Resumen.Errores != 4 || corridas[0].Error != "portal caído" ||
		corridas[0].TerminadaEn == nil || !corridas[0].TerminadaEn.Equal(terminada) {
		t.Fatalf("primera corrida inesperada: %+v", corridas)
	}
	if corridas[1].TerminadaEn != nil || corridas[1].Resumen != (modelos.ResumenCorridaProgramada{}) || corridas[1].ID != idTexto(id2) {
		t.Fatalf("segunda corrida inesperada: %+v", corridas[1])
	}
}

func TestUltimaSincronizacionComputrabajo(t *testing.T) {
	var valor driver.Value
	a, est := nuevoAlmacenStub(t, func(string, []driver.NamedValue) (consultaStub, error) {
		return consultaStub{cols: []string{"ultima"}, rows: [][]driver.Value{{valor}}}, nil
	}, nil)
	if ultima, err := a.UltimaSincronizacionComputrabajo(context.Background()); err != nil || ultima != nil {
		t.Fatalf("sin sincronizaciones debe ser nil: %v %v", ultima, err)
	}
	valor = horaVentanaPrueba
	ultima, err := a.UltimaSincronizacionComputrabajo(context.Background())
	if err != nil || ultima == nil || !ultima.Equal(horaVentanaPrueba) {
		t.Fatalf("ultima=%v err=%v", ultima, err)
	}
	if !strings.Contains(est.registro[0], "WHERE origen = 'computrabajo'") {
		t.Fatalf("solo cuentan las vacantes de Computrabajo: %s", est.registro[0])
	}
}

func TestCorridas1146SoloDeSuTabla(t *testing.T) {
	propia := &mysql.MySQLError{Number: 1146, Message: "Table 'rrhh.corridas_programadas' doesn't exist"}
	if !errors.Is(traducirCorridas(propia), ErrCorridasProgramadasPendiente) {
		t.Fatal("la falta de corridas_programadas debe pedir la migración 042")
	}
	ajena := &mysql.MySQLError{Number: 1146, Message: "Table 'rrhh.ofertas' doesn't exist"}
	if errors.Is(traducirCorridas(ajena), ErrCorridasProgramadasPendiente) {
		t.Fatal("la falta de otra tabla no es la migración 042")
	}
}

// La migración debe admitir exactamente los estados del modelo y conservar la clave única por ventana.
func TestMigracion042CoincideConElModelo(t *testing.T) {
	b, err := os.ReadFile("migraciones/042_corridas_programadas.sql")
	if err != nil {
		t.Fatal(err)
	}
	sqlTexto := string(b)
	for _, s := range []string{
		"CREATE TABLE IF NOT EXISTS corridas_programadas", "UNIQUE KEY uk_corridas_clave_ventana (clave_ventana)",
		"(estado, iniciada_en)", "(hora_programada_utc DESC)", "VALUES (42, '042_corridas_programadas'",
		modelos.EstadoCorridaEnCurso, modelos.EstadoCorridaCompletada, modelos.EstadoCorridaCompletadaConErrores,
		modelos.EstadoCorridaOmitidaSolapamiento, modelos.EstadoCorridaDetenidaAlertaPortal, modelos.EstadoCorridaCancelada,
		"'" + modelos.EstadoCorridaError + "'",
	} {
		if !strings.Contains(sqlTexto, s) {
			t.Fatalf("falta %q en la migración 042", s)
		}
	}
	for _, col := range colsCorrida {
		if !strings.Contains(sqlTexto, "\n  "+col+" ") {
			t.Fatalf("la migración 042 no define la columna %s", col)
		}
	}
}
