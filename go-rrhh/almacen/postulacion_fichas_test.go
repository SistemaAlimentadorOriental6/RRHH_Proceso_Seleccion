package almacen

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// ---- Driver SQL stub para pruebas unitarias sin MySQL externo ----

type consultaStub struct {
	cols []string
	rows [][]driver.Value
}

type ejecutorStubSQL struct {
	mu       sync.Mutex
	registro []string
	onQuery  func(query string, args []driver.NamedValue) (consultaStub, error)
	onExec   func(query string, args []driver.NamedValue) (int64, int64, error)
}

var (
	onceDriverStub sync.Once
	muStubs        sync.Mutex
	seqStub        atomic.Int64
	stubs          = map[string]*ejecutorStubSQL{}
)

type driverStub struct{}

func (driverStub) Open(dsn string) (driver.Conn, error) {
	muStubs.Lock()
	e := stubs[dsn]
	muStubs.Unlock()
	if e == nil {
		return nil, fmt.Errorf("stub DSN no registrado: %s", dsn)
	}
	return &connStub{e: e}, nil
}

type connStub struct{ e *ejecutorStubSQL }

func (c *connStub) Prepare(string) (driver.Stmt, error) { return nil, nil }
func (c *connStub) Close() error                        { return nil }
func (c *connStub) Begin() (driver.Tx, error)           { return &txStub{}, nil }
func (c *connStub) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &txStub{}, nil
}

func (c *connStub) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.e.mu.Lock()
	c.e.registro = append(c.e.registro, strings.TrimSpace(query))
	fn := c.e.onExec
	c.e.mu.Unlock()
	if fn == nil {
		return driver.RowsAffected(1), nil
	}
	lastID, affected, err := fn(query, args)
	if err != nil {
		return nil, err
	}
	return resStub{lastID: lastID, affected: affected}, nil
}

func (c *connStub) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.e.mu.Lock()
	c.e.registro = append(c.e.registro, strings.TrimSpace(query))
	fn := c.e.onQuery
	c.e.mu.Unlock()
	if fn == nil {
		return &filasStub{}, nil
	}
	res, err := fn(query, args)
	if err != nil {
		return nil, err
	}
	return &filasStub{cols: res.cols, rows: res.rows}, nil
}

type txStub struct{}

func (txStub) Commit() error   { return nil }
func (txStub) Rollback() error { return nil }

type resStub struct{ lastID, affected int64 }

func (r resStub) LastInsertId() (int64, error) { return r.lastID, nil }
func (r resStub) RowsAffected() (int64, error) { return r.affected, nil }

type filasStub struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (f *filasStub) Columns() []string { return f.cols }
func (f *filasStub) Close() error      { return nil }
func (f *filasStub) Next(dest []driver.Value) error {
	if f.idx >= len(f.rows) {
		return io.EOF
	}
	copy(dest, f.rows[f.idx])
	f.idx++
	return nil
}

func nuevoAlmacenStub(t *testing.T, onQuery func(string, []driver.NamedValue) (consultaStub, error), onExec func(string, []driver.NamedValue) (int64, int64, error)) (*Almacen, *ejecutorStubSQL) {
	t.Helper()
	onceDriverStub.Do(func() {
		sql.Register("stub_mysql", driverStub{})
	})
	dsn := fmt.Sprintf("stub-%d", seqStub.Add(1))
	est := &ejecutorStubSQL{onQuery: onQuery, onExec: onExec}
	muStubs.Lock()
	stubs[dsn] = est
	muStubs.Unlock()
	t.Cleanup(func() {
		muStubs.Lock()
		delete(stubs, dsn)
		muStubs.Unlock()
	})
	db, err := sql.Open("stub_mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	k, err := nuevasClaves(claveA, claveB)
	if err != nil {
		t.Fatal(err)
	}
	reglaID, _ := nuevoID()
	a := &Almacen{
		db:          db,
		claves:      k,
		descargas:   t.TempDir(),
		slug:        slugDePruebaStub,
		slugPersona: slugDePruebaStub,
		reglaID:     reglaID,
		fuentes:     map[string]bool{"adres": true, "runt": true, "simit": true, "reintegro": true, "procuraduria": true, "ofac": true, "sarlaft": true},
		ofertas:     map[string][]byte{},
	}
	return a, est
}

func slugDePruebaStub(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), "-"))
}

// ---- Pruebas de postulacion_fichas y sincronización no destructiva de archivos ----

func TestRegistrarYResolverFichaAntiPingPong(t *testing.T) {
	ofertaID, _ := nuevoID()
	postID, _ := nuevoID()
	personaID, _ := nuevoID()
	url1 := "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=OF1&ims=PER1&cf=1"
	url2 := "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=OF1&ims=PER1&cf=7"
	urlCorreo := "correo:hashcorreo1234"

	a, est := nuevoAlmacenStub(t,
		func(q string, args []driver.NamedValue) (consultaStub, error) {
			switch {
			case strings.Contains(q, "FROM ofertas WHERE id_computrabajo"):
				return consultaStub{cols: []string{"id"}, rows: [][]driver.Value{{ofertaID}}}, nil
			case strings.Contains(q, "FROM personas WHERE cedula_hmac"):
				return consultaStub{cols: []string{"id"}, rows: [][]driver.Value{{personaID}}}, nil
			case strings.Contains(q, "FROM postulacion_fichas pf"):
				if len(args) >= 3 && args[1].Value == utilidades.HashClaveFicha(url2) {
					return consultaStub{cols: []string{"postulacion_id", "persona_id"}, rows: [][]driver.Value{{postID, personaID}}}, nil
				}
				return consultaStub{cols: []string{"postulacion_id", "persona_id"}}, nil
			case strings.Contains(q, "SELECT id, reintentos_tecnicos FROM postulaciones"):
				return consultaStub{cols: []string{"id", "reintentos_tecnicos"}, rows: [][]driver.Value{{postID, int64(0)}}}, nil
			case strings.Contains(q, "SELECT id, tipo, etapa FROM archivos"):
				return consultaStub{cols: []string{"id", "tipo", "etapa"}}, nil
			case strings.Contains(q, "SELECT id FROM reglas_idoneidad"):
				return consultaStub{cols: []string{"id"}, rows: [][]driver.Value{{personaID}}}, nil
			case strings.Contains(q, "SELECT po.id, po.persona_id, po.dictamen"):
				k, _ := nuevasClaves(claveA, claveB)
				cCed, _ := k.Cifrar("1037000111")
				return consultaStub{
					cols: []string{"id", "persona_id", "dictamen", "etapa_actual", "error_proceso", "tipo_error_proceso", "reintentos_tecnicos", "proximo_reintento_en", "cedula_cifrada", "id_computrabajo", "titulo", "origen", "nacimiento", "indice", "edad", "nombre", "slug_persona", "genero", "url_detalle", "url_cv", "url_foto", "ev_id", "es_apto", "ev_gen", "c_gen", "c_eps", "c_runt", "c_simit", "d_eps", "d_runt", "d_simit", "desc", "verif", "rver", "clasif", "sem", "omision"},
					rows: [][]driver.Value{{postID, personaID, "apto", "completado", nil, nil, int64(0), nil, cCed, "OF1", "Conductor", "computrabajo", nil, int64(1), int64(30), "Carlos Perez", "carlos-perez", "Hombre", url1, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "reclutado_p1", nil, nil}},
				}, nil
			case strings.Contains(q, "SELECT postulacion_id, clave_ficha, url_detalle FROM postulacion_fichas"):
				return consultaStub{
					cols: []string{"postulacion_id", "clave_ficha", "url_detalle"},
					rows: [][]driver.Value{
						{postID, utilidades.ClaveFicha(url1), url1},
						{postID, utilidades.ClaveFicha(urlCorreo), urlCorreo},
					},
				}, nil
			default:
				return consultaStub{}, nil
			}
		},
		nil,
	)

	// 1. Verificar que CandidatosPrevios indexa tanto url1 como urlCorreo sin ping-pong.
	previos, err := a.CandidatosPrevios(context.Background(), modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"})
	if err != nil {
		t.Fatalf("CandidatosPrevios error: %v", err)
	}
	if previos[url1] == nil || previos[urlCorreo] == nil || previos[utilidades.ClaveFicha(url1)] == nil {
		t.Fatalf("CandidatosPrevios debe indexar todas las fichas asociadas a la postulación: %+v", previos)
	}

	// 2. Verificar que guardar una nueva ficha conserva url_detalle principal (COALESCE(NULLIF...)) y registra en postulacion_fichas.
	c := &modelos.Candidato{
		Indice: 1, Nombre: "Carlos Perez", Cedula: "1037000111", URLDetalle: urlCorreo, Genero: "Hombre",
		EvaluacionIdoneidad: &modelos.EvaluacionIdoneidad{EsApto: true, Clasificacion: modelos.ClasificacionReclutadoP1, ReglaVersion: 1},
	}
	if err := a.GuardarCandidato(context.Background(), modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"}, c); err != nil {
		t.Fatalf("GuardarCandidato error: %v", err)
	}

	var insertoFicha, preservoURL bool
	for _, q := range est.registro {
		if strings.Contains(q, "INSERT INTO postulacion_fichas") {
			insertoFicha = true
		}
		if strings.Contains(q, "COALESCE(NULLIF(url_detalle, ''), VALUES(url_detalle))") {
			preservoURL = true
		}
		if strings.Contains(q, "DELETE FROM archivos") {
			t.Fatal("guardar nunca debe ejecutar DELETE FROM archivos")
		}
	}
	if !insertoFicha || !preservoURL {
		t.Fatalf("faltó upsert en postulacion_fichas (%v) o preservación de url_detalle (%v)", insertoFicha, preservoURL)
	}
}

func TestSincronizarArchivosPreservaCapturasPrevias(t *testing.T) {
	postID, _ := nuevoID()
	idCapturaAdres, _ := nuevoID()
	idCapturaRunt, _ := nuevoID()
	var actualizaciones, inserciones int

	a, est := nuevoAlmacenStub(t,
		func(q string, _ []driver.NamedValue) (consultaStub, error) {
			if strings.Contains(q, "SELECT id, tipo, etapa FROM archivos") {
				return consultaStub{
					cols: []string{"id", "tipo", "etapa"},
					rows: [][]driver.Value{
						{idCapturaAdres, "captura", "adres"},
						{idCapturaRunt, "captura", "runt"},
					},
				}, nil
			}
			return consultaStub{}, nil
		},
		func(q string, _ []driver.NamedValue) (int64, int64, error) {
			if strings.Contains(q, "UPDATE archivos") {
				actualizaciones++
			}
			if strings.Contains(q, "INSERT INTO archivos") {
				inserciones++
			}
			return 0, 1, nil
		},
	)

	err := a.enTx(context.Background(), func(tx *sql.Tx) error {
		// Llega solo captura nueva de adres y un cv_pdf nuevo; runt previo debe conservarse intacto.
		nuevos := []archivo{
			{id: []byte("1234567890123456"), tipo: "captura", fuente: sql.NullString{String: "adres", Valid: true}, etapa: sql.NullString{String: "adres", Valid: true}, ruta: "o/adres_v2.jpg", sha256: strings.Repeat("a", 64), bytes: 100},
			{id: []byte("1234567890123457"), tipo: "cv_pdf", ruta: "o/cv.pdf", sha256: strings.Repeat("b", 64), bytes: 200},
		}
		_, err := sincronizarArchivosTx(context.Background(), tx, postID, nuevos, time.Now().UTC())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if actualizaciones != 1 || inserciones != 1 {
		t.Fatalf("esperaba 1 update (adres) y 1 insert (cv_pdf); got update=%d insert=%d", actualizaciones, inserciones)
	}
	for _, q := range est.registro {
		if strings.Contains(q, "DELETE FROM archivos") {
			t.Fatal("sincronizarArchivosTx no debe borrar capturas previas")
		}
	}
}

func TestConstruirSlugUnico(t *testing.T) {
	slug := construirSlugUnico("0199a1b2-7000-8000-0000-000000000001", "carlos-perez")
	if slug != "0199a1b2-carlos-perez" {
		t.Fatalf("slug único inesperado: %q", slug)
	}
	if got := construirSlugUnico("", "carlos-perez"); got != "carlos-perez" {
		t.Fatalf("fallback sin postulacionID inesperado: %q", got)
	}
}
