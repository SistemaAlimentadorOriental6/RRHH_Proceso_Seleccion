package orquestador

import (
	"context"
	"encoding/json"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

type proveedorValidacionesFalso struct {
	vigentes []modelos.ValidacionVigente
	excluir  string
	llamadas atomic.Int32
}

func (p *proveedorValidacionesFalso) ValidacionesVigentesDePersona(_ context.Context, _ string, excluirOfertaID string) ([]modelos.ValidacionVigente, error) {
	p.llamadas.Add(1)
	p.excluir = excluirOfertaID
	return p.vigentes, nil
}

type persistenciaCrossVacante struct {
	reglas         modelos.ReglasIdoneidad
	guardado       *modelos.Candidato
	origenAlGuardar map[string]string
}

func (p *persistenciaCrossVacante) ParametrosVigentes(context.Context) (modelos.ReglasIdoneidad, error) {
	return p.reglas, nil
}

func (p *persistenciaCrossVacante) ParametrosVersion(context.Context, int) (modelos.ReglasIdoneidad, error) {
	return p.reglas, nil
}

func (p *persistenciaCrossVacante) GuardarCandidato(_ context.Context, _ modelos.OfertaLaboral, c *modelos.Candidato) error {
	copia := *c
	p.guardado = &copia
	if c.OrigenReusoValidaciones != nil {
		p.origenAlGuardar = make(map[string]string, len(c.OrigenReusoValidaciones))
		for k, v := range c.OrigenReusoValidaciones {
			p.origenAlGuardar[k] = v
		}
	}
	c.PostulacionID = "post-cross-1"
	return nil
}

func (p *persistenciaCrossVacante) CandidatosPrevios(context.Context, modelos.OfertaLaboral) (map[string]*modelos.Candidato, error) {
	return map[string]*modelos.Candidato{}, nil
}

func (p *persistenciaCrossVacante) MarcarVigentes(context.Context, modelos.OfertaLaboral, []string, []string) error {
	return nil
}

func jsonValidacion(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReusoCrossVacanteEvaluaReglasOfertaDestinoSinReconsultar(t *testing.T) {
	ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
	hace12h := ahora.Add(-12 * time.Hour)

	// En la vacante A tenía Coosalud (no autorizada allí) y licencia C1.
	vigentes := []modelos.ValidacionVigente{
		{
			ValidacionID: "val-reint", OfertaOrigenID: "OFERTA_A", FuenteCodigo: "reintegro",
			Resultado: "ok", ConsultadoEn: hace12h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoReintegro{Estado: modelos.ReintegroSinRegistro, Detalles: "Sin registro"}),
		},
		{
			ValidacionID: "val-adres", OfertaOrigenID: "OFERTA_A", FuenteCodigo: "adres",
			Resultado: "rechazado", ConsultadoEn: hace12h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoAdres{Estado: "EPS_NO_AUTORIZADA", EPS: "COOSALUD EPS S.A.", EstadoAfiliacion: "ACTIVO"}),
		},
		{
			ValidacionID: "val-runt", OfertaOrigenID: "OFERTA_A", FuenteCodigo: "runt",
			Resultado: "ok", ConsultadoEn: hace12h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoRunt{
				Estado: "INSCRITO_ACTIVO", Inscrito: true, FechaInscripcion: "2018-01-01",
				Licencias: []modelos.LicenciaRunt{{Estado: "ACTIVA", Categorias: []string{"C1"}}},
			}),
		},
		{
			ValidacionID: "val-simit", OfertaOrigenID: "OFERTA_A", FuenteCodigo: "simit",
			Resultado: "ok", ConsultadoEn: hace12h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoSimit{Estado: "PAZ_Y_SALVO", PazYSalvo: true}),
		},
		{
			ValidacionID: "val-procu", OfertaOrigenID: "OFERTA_A", FuenteCodigo: "procuraduria",
			Resultado: "ok", ConsultadoEn: hace12h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoProcuraduria{Estado: "SIN_ANTECEDENTES"}),
		},
		{
			ValidacionID: "val-ofac", OfertaOrigenID: "OFERTA_A", FuenteCodigo: "ofac",
			Resultado: "ok", ConsultadoEn: hace12h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoOfac{Estado: "SIN_COINCIDENCIAS"}),
		},
		{
			ValidacionID: "val-sarlaft", OfertaOrigenID: "OFERTA_A", FuenteCodigo: "sarlaft",
			Resultado: "ok", ConsultadoEn: hace12h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoSarlaft{TipoCoincidencia: "SIN_COINCIDENCIAS", Detalles: "Limpio"}),
		},
	}

	prohibido := func(nombre string) FuncionValidar {
		return func(context.Context, *modelos.Candidato) error {
			t.Fatalf("no debía llamar al portal externo %s cuando hay validación vigente", nombre)
			return nil
		}
	}
	valsProhibidos := Validadores{
		Reintegro:    prohibido("reintegro"),
		Adres:        prohibido("adres"),
		Runt:         prohibido("runt"),
		Simit:        prohibido("simit"),
		Procuraduria: prohibido("procuraduria"),
		Ofac:         prohibido("ofac"),
		Sarlaft:      prohibido("sarlaft"),
	}

	// Vacante B y vacante de correo aceptan Coosalud y C1: debe quedar Reclutado P1 sin llamar ningún validador.
	reglasDestino := modelos.ReglasIdoneidad{
		Version:             5,
		EdadMinima:          18,
		EdadMaxima:          60,
		EpsAceptadas:        []string{"Coosalud"},
		GenerosAceptados:    []string{"masculino"},
		LicenciasAceptadas:  []string{"C1", "C2"},
		RuntAntiguedadMeses: 12,
	}

	for _, oferta := range []modelos.OfertaLaboral{
		{ID: "OFERTA_B", Titulo: "Operador B"},
		{ID: "CORREOHOJASDEVIDA", Titulo: "Hojas de vida por correo"},
	} {
		t.Run(oferta.ID, func(t *testing.T) {
			prov := &proveedorValidacionesFalso{vigentes: vigentes}
			base := &persistenciaCrossVacante{reglas: reglasDestino}
			fuente := &fuenteSencillaReuso{
				url:    "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=" + oferta.ID + "&ims=P1",
				nombre: "Carlos Ruiz",
				cedula: "1037000111",
			}
			cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
			opts := OpcionesAnalisis{Antecedentes: true, Sarlaft: true, Ofac: true}
			a := NuevoAnalizadorConValidadores(cfg, fuente, opts, reporteroNulo{}, valsProhibidos).
				ConPersistencia(base).
				ConProveedorValidaciones(prov).
				ConReloj(func() time.Time { return ahora })

			res, err := a.Analizar(context.Background(), oferta)
			if err != nil {
				t.Fatal(err)
			}
			if res.Aptos != 1 || base.guardado == nil || !base.guardado.EsApto {
				t.Fatalf("debía quedar apto evaluando reglas de %s: res=%+v guardado=%+v", oferta.ID, res, base.guardado)
			}
			if prov.excluir != oferta.ID {
				t.Errorf("excluirOfertaID = %q, esperaba %q", prov.excluir, oferta.ID)
			}
			quieroOrigen := map[string]string{
				"reintegro":    "val-reint",
				"adres":        "val-adres",
				"runt":         "val-runt",
				"simit":        "val-simit",
				"procuraduria": "val-procu",
				"ofac":         "val-ofac",
				"sarlaft":      "val-sarlaft",
			}
			if !reflect.DeepEqual(base.origenAlGuardar, quieroOrigen) {
				t.Fatalf("OrigenReusoValidaciones antes de guardar = %+v, quería %+v", base.origenAlGuardar, quieroOrigen)
			}
			if base.guardado.OrigenValidaciones != "reuso_cross_vacante" {
				t.Errorf("OrigenValidaciones = %q", base.guardado.OrigenValidaciones)
			}
		})
	}

	// Con reglas más estrictas (solo C3 y Sura), las mismas validaciones reutilizadas clasifican Semillero.
	reglasEstrictas := reglasDestino
	reglasEstrictas.EpsAceptadas = []string{"Sura"}
	reglasEstrictas.LicenciasAceptadas = []string{"C3"}
	prov := &proveedorValidacionesFalso{vigentes: vigentes}
	baseEstricta := &persistenciaCrossVacante{reglas: reglasEstrictas}
	fuente := &fuenteSencillaReuso{url: "correo:abc123", nombre: "Carlos Ruiz", cedula: "1037000111"}
	a := NuevoAnalizadorConValidadores(&configuracion.Configuracion{DirectorioDescargas: t.TempDir()}, fuente, OpcionesAnalisis{}, reporteroNulo{}, valsProhibidos).
		ConPersistencia(baseEstricta).
		ConProveedorValidaciones(prov).
		ConReloj(func() time.Time { return ahora })
	res, err := a.Analizar(context.Background(), modelos.OfertaLaboral{ID: "OFERTA_C", Titulo: "Operador C"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Semilleros != 1 || baseEstricta.guardado.EvaluacionIdoneidad.Clasificacion != modelos.ClasificacionSemillero {
		t.Fatalf("debía clasificar como semillero según reglas destino: res=%+v ev=%+v", res, baseEstricta.guardado.EvaluacionIdoneidad)
	}
}

func TestReusoCrossVacanteReconsultaFuentesCaducadas(t *testing.T) {
	ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
	hace48h := ahora.Add(-48 * time.Hour)
	hace73h := ahora.Add(-73 * time.Hour) // SIMIT vence a las 72h

	vigentes := []modelos.ValidacionVigente{
		{
			ValidacionID: "val-adres", FuenteCodigo: "adres", Resultado: "ok", ConsultadoEn: hace48h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoAdres{Estado: "OK", EPS: "SURA", EstadoAfiliacion: "ACTIVO"}),
		},
		{
			ValidacionID: "val-runt", FuenteCodigo: "runt", Resultado: "ok", ConsultadoEn: hace48h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoRunt{
				Estado: "INSCRITO_ACTIVO", Inscrito: true, FechaInscripcion: "2015-01-01",
				Licencias: []modelos.LicenciaRunt{{Estado: "ACTIVA", Categorias: []string{"C2"}}},
			}),
		},
		{
			ValidacionID: "val-simit-viejo", FuenteCodigo: "simit", Resultado: "ok", ConsultadoEn: hace73h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoSimit{Estado: "PAZ_Y_SALVO", PazYSalvo: true}),
		},
		{
			ValidacionID: "val-procu-err", FuenteCodigo: "procuraduria", Resultado: "error", ConsultadoEn: hace48h,
			DatosJSON: jsonValidacion(t, modelos.ResultadoProcuraduria{Estado: "ERROR_RED"}),
		},
	}

	var llamadasAdres, llamadasRunt, llamadasSimit, llamadasProcu atomic.Int32
	vals := Validadores{
		Adres: func(_ context.Context, _ *modelos.Candidato) error {
			llamadasAdres.Add(1)
			return nil
		},
		Runt: func(_ context.Context, _ *modelos.Candidato) error {
			llamadasRunt.Add(1)
			return nil
		},
		Simit: func(_ context.Context, c *modelos.Candidato) error {
			llamadasSimit.Add(1)
			c.ResultadoSimit = &modelos.ResultadoSimit{Estado: "PAZ_Y_SALVO", PazYSalvo: true}
			return nil
		},
		Procuraduria: func(_ context.Context, c *modelos.Candidato) error {
			llamadasProcu.Add(1)
			c.ResultadoProcuraduria = &modelos.ResultadoProcuraduria{Estado: "SIN_ANTECEDENTES"}
			return nil
		},
	}

	base := &persistenciaCrossVacante{reglas: reglasV1}
	prov := &proveedorValidacionesFalso{vigentes: vigentes}
	fuente := &fuenteSencillaReuso{url: "https://x/OF_B/1", nombre: "Carlos Ruiz", cedula: "1037000111"}
	a := NuevoAnalizadorConValidadores(&configuracion.Configuracion{DirectorioDescargas: t.TempDir()}, fuente, OpcionesAnalisis{Antecedentes: true}, reporteroNulo{}, vals).
		ConPersistencia(base).
		ConProveedorValidaciones(prov).
		ConPoliticaFrescura(NuevaPoliticaFrescuraValidacion()).
		ConReloj(func() time.Time { return ahora })

	res, err := a.Analizar(context.Background(), modelos.OfertaLaboral{ID: "OF_B", Titulo: "Conductor B"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Aptos != 1 {
		t.Fatalf("debía quedar apto: %+v", res)
	}
	if llamadasAdres.Load() != 0 || llamadasRunt.Load() != 0 {
		t.Errorf("ADRES y RUNT vigentes no debían reconsultarse: adres=%d runt=%d", llamadasAdres.Load(), llamadasRunt.Load())
	}
	if llamadasSimit.Load() != 1 || llamadasProcu.Load() != 1 {
		t.Errorf("SIMIT caducado y Procuraduría en error sí debían reconsultarse: simit=%d procu=%d", llamadasSimit.Load(), llamadasProcu.Load())
	}
	quieroOrigen := map[string]string{"adres": "val-adres", "runt": "val-runt"}
	if !reflect.DeepEqual(base.origenAlGuardar, quieroOrigen) {
		t.Errorf("solo las fuentes frescas debían quedar en OrigenReusoValidaciones: %+v", base.origenAlGuardar)
	}
}

func TestForzarTampocoRepiteUnaValidacionVigente(t *testing.T) {
	ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
	vigentes := []modelos.ValidacionVigente{
		{
			ValidacionID: "val-adres", FuenteCodigo: "adres", Resultado: "ok", ConsultadoEn: ahora.Add(-1 * time.Hour),
			DatosJSON: jsonValidacion(t, modelos.ResultadoAdres{Estado: "OK", EPS: "SURA"}),
		},
	}
	var llamadasAdres atomic.Int32
	vals := Validadores{
		Adres: func(_ context.Context, c *modelos.Candidato) error {
			llamadasAdres.Add(1)
			c.ResultadoAdres = &modelos.ResultadoAdres{Estado: "OK", EPS: "SURA"}
			return nil
		},
		Runt: func(_ context.Context, c *modelos.Candidato) error {
			c.ResultadoRunt = &modelos.ResultadoRunt{
				Estado: "INSCRITO_ACTIVO", Inscrito: true, FechaInscripcion: "2015-01-01",
				Licencias: []modelos.LicenciaRunt{{Estado: "ACTIVA", Categorias: []string{"C2"}}},
			}
			return nil
		},
		Simit: func(_ context.Context, c *modelos.Candidato) error {
			c.ResultadoSimit = &modelos.ResultadoSimit{Estado: "PAZ_Y_SALVO", PazYSalvo: true}
			return nil
		},
	}
	base := &persistenciaCrossVacante{reglas: reglasV1}
	prov := &proveedorValidacionesFalso{vigentes: vigentes}
	fuente := &fuenteSencillaReuso{url: "https://x/OF_B/1", nombre: "Carlos Ruiz", cedula: "1037000111"}
	a := NuevoAnalizadorConValidadores(&configuracion.Configuracion{DirectorioDescargas: t.TempDir()}, fuente, OpcionesAnalisis{Forzar: true}, reporteroNulo{}, vals).
		ConPersistencia(base).
		ConProveedorValidaciones(prov).
		ConReloj(func() time.Time { return ahora })

	if _, err := a.Analizar(context.Background(), modelos.OfertaLaboral{ID: "OF_B", Titulo: "Conductor B"}); err != nil {
		t.Fatal(err)
	}
	if llamadasAdres.Load() != 0 || prov.llamadas.Load() != 1 || base.origenAlGuardar["adres"] != "val-adres" {
		t.Errorf("con Forzar=true debe reutilizar sin consultar: adres=%d prov=%d origen=%+v",
			llamadasAdres.Load(), prov.llamadas.Load(), base.origenAlGuardar)
	}
}

func (p *persistenciaCrossVacante) ReservarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) (*modelos.Omision, error) {
	return nil, nil
}

func (p *persistenciaCrossVacante) LiberarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) error { return nil }
