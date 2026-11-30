package orquestador

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

func TestPoliticaReusoAnalisisTabla(t *testing.T) {
	ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
	futuro := ahora.Add(20 * time.Minute)
	pasado := ahora.Add(-5 * time.Minute)
	evApta := &modelos.EvaluacionIdoneidad{EsApto: true, Clasificacion: modelos.ClasificacionReclutadoP1}
	evSemillero := &modelos.EvaluacionIdoneidad{Clasificacion: modelos.ClasificacionSemillero}
	evDescartado := &modelos.EvaluacionIdoneidad{Clasificacion: modelos.ClasificacionDescartado}
	evDescarteTemprano := &modelos.EvaluacionIdoneidad{DescarteTemprano: true, Clasificacion: modelos.ClasificacionDescartado}
	evPendiente := &modelos.EvaluacionIdoneidad{VerificacionPendiente: true}

	casos := []struct {
		nombre string
		opts   OpcionesAnalisis
		c      *modelos.Candidato
		accion AccionReuso
	}{
		{
			nombre: "apto sin capturas nunca reanaliza",
			c:      &modelos.Candidato{Cedula: "1037000111", EvaluacionIdoneidad: evApta},
			accion: AccionReutilizarCompleto,
		},
		{
			nombre: "semillero sin capturas nunca reanaliza",
			c:      &modelos.Candidato{Cedula: "1037000111", EvaluacionIdoneidad: evSemillero},
			accion: AccionReutilizarCompleto,
		},
		{
			nombre: "descartado firme sin capturas ni cédula no reanaliza",
			c:      &modelos.Candidato{Cedula: "No especificada", EvaluacionIdoneidad: evDescartado},
			accion: AccionReutilizarCompleto,
		},
		{
			nombre: "forzar no revalida un dictamen",
			opts:   OpcionesAnalisis{Forzar: true},
			c:      &modelos.Candidato{Cedula: "1037000111", EvaluacionIdoneidad: evApta},
			accion: AccionReutilizarCompleto,
		},
		{
			nombre: "completo no revalida un descarte con cédula",
			opts:   OpcionesAnalisis{Completo: true},
			c:      &modelos.Candidato{Cedula: "1037000111", EvaluacionIdoneidad: evDescarteTemprano},
			accion: AccionReutilizarCompleto,
		},
		{
			nombre: "en pausa esperando datos se reutiliza",
			c:      &modelos.Candidato{EstadoProceso: modelos.EstadoEsperandoDatos, EvaluacionIdoneidad: evPendiente},
			accion: AccionReutilizarCompleto,
		},
		{
			nombre: "identidad en revisión no entra en bucle",
			c:      &modelos.Candidato{EstadoProceso: modelos.EstadoIdentidadEnRevision, TipoErrorProceso: modelos.TipoErrorDatosRevision, ErrorProceso: "APELLIDO_NO_COINCIDE", EvaluacionIdoneidad: evPendiente},
			accion: AccionReutilizarCompleto,
		},
		{
			nombre: "error determinista RUNT legado sin tipo explícito no entra en bucle",
			c: &modelos.Candidato{
				Cedula:              "1037000111",
				ErrorProceso:        "falló la consulta de RUNT",
				EvaluacionIdoneidad: evPendiente,
				ResultadoRunt:       &modelos.ResultadoRunt{Estado: "APELLIDO_NO_COINCIDE"},
			},
			accion: AccionReutilizarCompleto,
		},
		{
			nombre: "transitorio dentro de ventana backoff se omite",
			c: &modelos.Candidato{
				Cedula:              "1037000111",
				ErrorProceso:        "falló RUNT",
				TipoErrorProceso:    modelos.TipoErrorTransitorio,
				ReintentosTecnicos:  1,
				ProximoReintentoEn:  &futuro,
				EvaluacionIdoneidad: evPendiente,
			},
			accion: AccionOmitirPorBackoff,
		},
		{
			nombre: "transitorio en tope máximo de reintentos se omite",
			c: &modelos.Candidato{
				Cedula:              "1037000111",
				ErrorProceso:        "falló RUNT",
				TipoErrorProceso:    modelos.TipoErrorTransitorio,
				ReintentosTecnicos:  MaxReintentosTecnicos,
				ProximoReintentoEn:  nil,
				EvaluacionIdoneidad: evPendiente,
			},
			accion: AccionOmitirPorBackoff,
		},
		{
			nombre: "transitorio con backoff vencido reintenta solo etapas fallidas",
			c: &modelos.Candidato{
				Cedula:              "1037000111",
				ErrorProceso:        "falló RUNT",
				TipoErrorProceso:    modelos.TipoErrorTransitorio,
				ReintentosTecnicos:  1,
				ProximoReintentoEn:  &pasado,
				EvaluacionIdoneidad: evPendiente,
			},
			accion: AccionReintentarEtapasFallidas,
		},
	}

	pol := PoliticaReusoAnalisis{MaxReintentos: MaxReintentosTecnicos}
	for _, caso := range casos {
		got := pol.Evaluar(caso.c, caso.opts, ahora)
		if got.Accion != caso.accion {
			t.Errorf("%s: acción = %q (motivo=%q), quería %q", caso.nombre, got.Accion, got.Motivo, caso.accion)
		}
	}
}

type baseMemoriaReuso struct {
	reglas   modelos.ReglasIdoneidad
	previos  map[string]*modelos.Candidato
	ahoraFn  func() time.Time
	guardado *modelos.Candidato
}

func (b *baseMemoriaReuso) ParametrosVigentes(context.Context) (modelos.ReglasIdoneidad, error) {
	return b.reglas, nil
}

func (b *baseMemoriaReuso) ParametrosVersion(context.Context, int) (modelos.ReglasIdoneidad, error) {
	return b.reglas, nil
}

func (b *baseMemoriaReuso) GuardarCandidato(_ context.Context, _ modelos.OfertaLaboral, c *modelos.Candidato) error {
	copia := *c
	if c.ErrorProceso != "" && c.TipoErrorProceso != modelos.TipoErrorDatosRevision && c.EstadoProceso != modelos.EstadoIdentidadEnRevision {
		copia.ReintentosTecnicos++
		prox := b.ahoraFn().Add(10 * time.Minute)
		copia.ProximoReintentoEn = &prox
	}
	copia.PostulacionID = "post-1"
	*c = copia
	b.guardado = &copia
	b.previos[copia.URLDetalle] = &copia
	return nil
}

func (b *baseMemoriaReuso) CandidatosPrevios(context.Context, modelos.OfertaLaboral) (map[string]*modelos.Candidato, error) {
	return b.previos, nil
}

func (b *baseMemoriaReuso) MarcarVigentes(context.Context, modelos.OfertaLaboral, []string, []string) error {
	return nil
}

type fuenteSencillaReuso struct {
	extraerLlamadas atomic.Int32
	url             string
	nombre          string
	cedula          string
}

func (f *fuenteSencillaReuso) ObtenerCandidatosStream(_ context.Context, _ string, _ int, alDescubrir func(*modelos.Candidato)) error {
	alDescubrir(&modelos.Candidato{Indice: 1, Nombre: f.nombre, URLDetalle: f.url})
	return nil
}

func (f *fuenteSencillaReuso) ExtraerDetalleCandidato(_ context.Context, c *modelos.Candidato, _ string) error {
	f.extraerLlamadas.Add(1)
	c.Cedula = f.cedula
	c.Genero = "Hombre"
	c.Edad = 30
	return nil
}

func TestErroresDeterministasRuntNoEntranEnBucle(t *testing.T) {
	for _, estadoRunt := range []string{"NO_CONSULTADO_SIN_CEDULA", "SIN_APELLIDO", "APELLIDO_NO_COINCIDE"} {
		t.Run(estadoRunt, func(t *testing.T) {
			ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
			base := &baseMemoriaReuso{
				reglas:  reglasV1,
				previos: map[string]*modelos.Candidato{},
				ahoraFn: func() time.Time { return ahora },
			}
			fuente := &fuenteSencillaReuso{
				url:    "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=OF1&ims=P1",
				nombre: "Carlos Perez",
				cedula: "1037000111",
			}
			var llamadasRunt, llamadasSimit atomic.Int32
			vals := Validadores{
				Adres: func(_ context.Context, c *modelos.Candidato) error {
					c.ResultadoAdres = &modelos.ResultadoAdres{Estado: "OK", EPS: "SURA", EstadoAfiliacion: "ACTIVO"}
					return nil
				},
				Runt: func(_ context.Context, c *modelos.Candidato) error {
					llamadasRunt.Add(1)
					c.ResultadoRunt = &modelos.ResultadoRunt{Estado: estadoRunt, Error: "dato inválido"}
					return nil
				},
				Simit: func(_ context.Context, c *modelos.Candidato) error {
					llamadasSimit.Add(1)
					c.ResultadoSimit = &modelos.ResultadoSimit{Estado: "PAZ_Y_SALVO", PazYSalvo: true}
					return nil
				},
			}
			cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
			a1 := NuevoAnalizadorConValidadores(cfg, fuente, OpcionesAnalisis{}, reporteroNulo{}, vals).
				ConPersistencia(base).
				ConReloj(func() time.Time { return ahora })
			if _, err := a1.Analizar(context.Background(), modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"}); err != nil {
				t.Fatal(err)
			}
			if llamadasRunt.Load() != 1 {
				t.Fatalf("error determinista %s no debía reintentarse en correrEtapa: llamadas=%d", estadoRunt, llamadasRunt.Load())
			}
			if base.guardado == nil || base.guardado.TipoErrorProceso != modelos.TipoErrorDatosRevision || base.guardado.EstadoProceso != modelos.EstadoIdentidadEnRevision {
				t.Fatalf("estado guardado inesperado: %+v", base.guardado)
			}

			// Segunda corrida: no debe volver a consultar ninguna fuente ni perfil.
			a2 := NuevoAnalizadorConValidadores(cfg, fuente, OpcionesAnalisis{}, reporteroNulo{}, vals).
				ConPersistencia(base).
				ConReloj(func() time.Time { return ahora.Add(24 * time.Hour) })
			res2, err := a2.Analizar(context.Background(), modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"})
			if err != nil {
				t.Fatal(err)
			}
			if res2.Cache != 1 || res2.Pendientes != 1 {
				t.Fatalf("resumen inesperado en segunda corrida: %+v", res2)
			}
			if llamadasRunt.Load() != 1 || llamadasSimit.Load() != 1 || fuente.extraerLlamadas.Load() != 1 {
				t.Fatalf("entró en bucle tras %s: runt=%d simit=%d perfil=%d", estadoRunt, llamadasRunt.Load(), llamadasSimit.Load(), fuente.extraerLlamadas.Load())
			}
		})
	}
}

func TestReintentoSoloEtapasFallidasConBackoff(t *testing.T) {
	ahora := time.Date(2026, 11, 17, 15, 0, 0, 0, time.UTC)
	base := &baseMemoriaReuso{
		reglas:  reglasV1,
		previos: map[string]*modelos.Candidato{},
		ahoraFn: func() time.Time { return ahora },
	}
	fuente := &fuenteSencillaReuso{
		url:    "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=OF1&ims=P2",
		nombre: "Juan Gomez",
		cedula: "1037000222",
	}
	var llamadasReintegro, llamadasAdres, llamadasRunt, llamadasSimit atomic.Int32
	runtDebeFallar := true
	vals := Validadores{
		Reintegro: func(_ context.Context, c *modelos.Candidato) error {
			llamadasReintegro.Add(1)
			c.ResultadoReintegro = &modelos.ResultadoReintegro{Estado: modelos.ReintegroSinRegistro}
			return nil
		},
		Adres: func(_ context.Context, c *modelos.Candidato) error {
			llamadasAdres.Add(1)
			c.ResultadoAdres = &modelos.ResultadoAdres{Estado: "OK", EPS: "SURA", EstadoAfiliacion: "ACTIVO"}
			return nil
		},
		Runt: func(_ context.Context, c *modelos.Candidato) error {
			llamadasRunt.Add(1)
			if runtDebeFallar {
				c.ResultadoRunt = &modelos.ResultadoRunt{Estado: "ERROR_RED", Error: "timeout"}
				return nil
			}
			c.ResultadoRunt = &modelos.ResultadoRunt{
				Estado: "INSCRITO_ACTIVO", Inscrito: true, FechaInscripcion: "2015-01-01",
				Licencias: []modelos.LicenciaRunt{{Estado: "ACTIVA", Categorias: []string{"C2"}}},
			}
			return nil
		},
		Simit: func(_ context.Context, c *modelos.Candidato) error {
			llamadasSimit.Add(1)
			c.ResultadoSimit = &modelos.ResultadoSimit{Estado: "PAZ_Y_SALVO", PazYSalvo: true}
			return nil
		},
	}

	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	oferta := modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"}

	// Corrida 1: falla RUNT (transitorio).
	a1 := NuevoAnalizadorConValidadores(cfg, fuente, OpcionesAnalisis{}, reporteroNulo{}, vals).
		ConPersistencia(base).
		ConReloj(func() time.Time { return ahora })
	if _, err := a1.Analizar(context.Background(), oferta); err != nil {
		t.Fatal(err)
	}
	if base.guardado.TipoErrorProceso != modelos.TipoErrorTransitorio || base.guardado.ReintentosTecnicos != 1 {
		t.Fatalf("debía quedar transitorio con reintentos=1: %+v", base.guardado)
	}
	runtTrasFallo := llamadasRunt.Load()

	// Corrida 2 (antes del backoff): no reconsulta nada.
	ahora = ahora.Add(4 * time.Minute)
	a2 := NuevoAnalizadorConValidadores(cfg, fuente, OpcionesAnalisis{}, reporteroNulo{}, vals).
		ConPersistencia(base).
		ConReloj(func() time.Time { return ahora })
	res2, err := a2.Analizar(context.Background(), oferta)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Cache != 1 || llamadasRunt.Load() != runtTrasFallo || llamadasAdres.Load() != 1 {
		t.Fatalf("dentro del backoff no debía reconsultar: res=%+v runt=%d adres=%d", res2, llamadasRunt.Load(), llamadasAdres.Load())
	}

	// Corrida 3 (tras vencer backoff): SOLO reintenta RUNT (perfil, reintegro, ADRES y SIMIT permanecen en 1).
	ahora = ahora.Add(15 * time.Minute)
	runtDebeFallar = false
	a3 := NuevoAnalizadorConValidadores(cfg, fuente, OpcionesAnalisis{}, reporteroNulo{}, vals).
		ConPersistencia(base).
		ConReloj(func() time.Time { return ahora })
	res3, err := a3.Analizar(context.Background(), oferta)
	if err != nil {
		t.Fatal(err)
	}
	if res3.Aptos != 1 || base.guardado == nil || !base.guardado.EsApto || base.guardado.ErrorProceso != "" || base.guardado.TipoErrorProceso != "" {
		t.Fatalf("tras recuperar etapa debía quedar apto y limpio: res=%+v guardado=%+v", res3, base.guardado)
	}
	if fuente.extraerLlamadas.Load() != 1 || llamadasReintegro.Load() != 1 || llamadasAdres.Load() != 1 || llamadasSimit.Load() != 1 {
		t.Errorf("se reconsultaron etapas que ya estaban válidas: perfil=%d reint=%d adres=%d simit=%d",
			fuente.extraerLlamadas.Load(), llamadasReintegro.Load(), llamadasAdres.Load(), llamadasSimit.Load())
	}
	if llamadasRunt.Load() != runtTrasFallo+1 {
		t.Errorf("solo debía llamarse una vez más a RUNT: antes=%d ahora=%d", runtTrasFallo, llamadasRunt.Load())
	}
}

func (b *baseMemoriaReuso) ReservarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) (*modelos.Omision, error) {
	return nil, nil
}

func (b *baseMemoriaReuso) LiberarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) error { return nil }
