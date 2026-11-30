package orquestador

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

type eventoGrabado struct {
	tipo  string
	datos []byte
}

type reporteroGrabador struct {
	mu      sync.Mutex
	eventos []eventoGrabado
	traza   *[]string
}

func (r *reporteroGrabador) Emitir(tipo string, datos any) {
	b, _ := json.Marshal(datos)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.eventos = append(r.eventos, eventoGrabado{tipo: tipo, datos: b})
	if r.traza != nil && (tipo == "candidato.completo" || tipo == "candidato.error_guardado" || tipo == "candidato.guardado") {
		*r.traza = append(*r.traza, "evento:"+tipo)
	}
}

func (r *reporteroGrabador) porTipo(tipo string) []eventoGrabado {
	r.mu.Lock()
	defer r.mu.Unlock()
	var salida []eventoGrabado
	for _, e := range r.eventos {
		if e.tipo == tipo {
			salida = append(salida, e)
		}
	}
	return salida
}

type persistenciaOrdenada struct {
	mu             sync.Mutex
	traza          *[]string
	errGuardar     error
	postulacionID  string
	regReintento   bool
	ultimoTipoErr  string
	ausenciasLlamo bool
	ausenciasURLs  []string
}

func (p *persistenciaOrdenada) GuardarCandidato(_ context.Context, _ modelos.OfertaLaboral, c *modelos.Candidato) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.traza != nil {
		*p.traza = append(*p.traza, "bd:guardar_candidato")
	}
	if p.errGuardar != nil {
		return p.errGuardar
	}
	c.PostulacionID = p.postulacionID
	return nil
}

func (p *persistenciaOrdenada) CandidatosPrevios(context.Context, modelos.OfertaLaboral) (map[string]*modelos.Candidato, error) {
	return map[string]*modelos.Candidato{}, nil
}

func (p *persistenciaOrdenada) MarcarVigentes(context.Context, modelos.OfertaLaboral, []string, []string) error {
	return nil
}

func (p *persistenciaOrdenada) GuardarEvaluacionIA(_ context.Context, _ string, _ *modelos.EvaluacionIA) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.traza != nil {
		*p.traza = append(*p.traza, "bd:guardar_ia")
	}
	return nil
}

func (p *persistenciaOrdenada) RegistrarReintentoTecnico(_ context.Context, _ string, tipoError, _ string, _ time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.regReintento = true
	p.ultimoTipoErr = tipoError
	return nil
}

func (p *persistenciaOrdenada) ConfirmarAusenciasYMarcarVigentes(_ context.Context, _ modelos.OfertaLaboral, urlsVistas []string) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ausenciasLlamo = true
	p.ausenciasURLs = append([]string(nil), urlsVistas...)
	return nil, nil
}

func TestCerrarCandidatoPersisteAntesDeEmitirCompleto(t *testing.T) {
	var traza []string
	p := &persistenciaOrdenada{
		traza:         &traza,
		postulacionID: "0199a1b2c3d400000000000000000001",
	}
	rep := &reporteroGrabador{traza: &traza}
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	a := NuevoAnalizadorConValidadores(cfg, nil, OpcionesAnalisis{}, rep, Validadores{}).
		ConPersistencia(p).
		ConEvaluadorIA(&iaFalsa{ev: &modelos.EvaluacionIA{ScoreTotal: 88, Dictamen: "Recomendado"}})
	a.oferta = modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"}

	c := &modelos.Candidato{
		Indice:       1,
		Nombre:       "Carlos Perez",
		Cedula:       "1037000111",
		URLDetalle:   "https://x/MatchDetail?oi=OF1&ims=P1",
		EvaluacionIA: &modelos.EvaluacionIA{ScoreTotal: 88, Dictamen: "Recomendado"},
		EvaluacionIdoneidad: &modelos.EvaluacionIdoneidad{
			EsApto:        true,
			Clasificacion: modelos.ClasificacionReclutadoP1,
		},
	}

	a.cerrarCandidato(c, t.TempDir(), &acumuladorResultados{})

	quieroTraza := []string{"bd:guardar_candidato", "bd:guardar_ia", "evento:candidato.guardado", "evento:candidato.completo"}
	if !reflect.DeepEqual(traza, quieroTraza) {
		t.Fatalf("orden incorrecto: got %v, quería %v", traza, quieroTraza)
	}

	completos := rep.porTipo("candidato.completo")
	if len(completos) != 1 {
		t.Fatalf("esperaba 1 candidato.completo, got %d", len(completos))
	}
	var payload struct {
		PostulacionID    string `json:"postulacion_id"`
		IdentidadEstable string `json:"identidad_estable"`
	}
	if err := json.Unmarshal(completos[0].datos, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.PostulacionID != p.postulacionID || payload.IdentidadEstable != "post:"+p.postulacionID {
		t.Errorf("payload candidato.completo sin identidad/id esperado: %+v", payload)
	}
}

func TestCerrarCandidatoErrorBDNoEmiteCompletoYEmiteErrorGuardado(t *testing.T) {
	var traza []string
	p := &persistenciaOrdenada{
		traza:      &traza,
		errGuardar: errors.New("mysql timeout"),
	}
	rep := &reporteroGrabador{traza: &traza}
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	a := NuevoAnalizadorConValidadores(cfg, nil, OpcionesAnalisis{}, rep, Validadores{}).
		ConPersistencia(p)
	a.oferta = modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"}

	c := &modelos.Candidato{
		Indice:           1,
		Nombre:           "Carlos Perez",
		PostulacionID:    "0199a1b2c3d400000000000000000002",
		URLDetalle:       "https://x/MatchDetail?oi=OF1&ims=P2",
		ErrorProceso:     "falló SIMIT",
		TipoErrorProceso: modelos.TipoErrorTransitorio,
		EvaluacionIdoneidad: &modelos.EvaluacionIdoneidad{
			VerificacionPendiente: true,
		},
	}

	a.cerrarCandidato(c, t.TempDir(), &acumuladorResultados{})

	if len(rep.porTipo("candidato.completo")) != 0 {
		t.Fatal("NO debía emitir candidato.completo si falló la BD")
	}
	erroresGuardado := rep.porTipo("candidato.error_guardado")
	if len(erroresGuardado) != 1 {
		t.Fatalf("debía emitir 1 candidato.error_guardado, got %d", len(erroresGuardado))
	}
	if !p.regReintento || p.ultimoTipoErr != modelos.TipoErrorTransitorio {
		t.Errorf("debía registrar reintento de respaldo ante error de guardado: reg=%v tipo=%q", p.regReintento, p.ultimoTipoErr)
	}
}

func TestReutilizarSumaSemillerosYPendientesEnResumen(t *testing.T) {
	rep := &reporteroGrabador{}
	a := NuevoAnalizadorConValidadores(&configuracion.Configuracion{DirectorioDescargas: t.TempDir()}, nil, OpcionesAnalisis{}, rep, Validadores{})
	acum := &acumuladorResultados{}

	candidatos := []*modelos.Candidato{
		{
			Nombre: "Apto", Cedula: "1000001", URLDetalle: "https://x/1", EsApto: true, PostulacionID: "p1",
			EvaluacionIdoneidad: &modelos.EvaluacionIdoneidad{EsApto: true, Clasificacion: modelos.ClasificacionReclutadoP1},
		},
		{
			Nombre: "Semillero", Cedula: "1000002", URLDetalle: "https://x/2", PostulacionID: "p2",
			EvaluacionIdoneidad: &modelos.EvaluacionIdoneidad{Clasificacion: modelos.ClasificacionSemillero},
		},
		{
			Nombre: "Pendiente", Cedula: "1000003", URLDetalle: "https://x/3", PostulacionID: "p3",
			EstadoProceso: modelos.EstadoIdentidadEnRevision, ErrorProceso: "APELLIDO_NO_COINCIDE",
			EvaluacionIdoneidad: &modelos.EvaluacionIdoneidad{VerificacionPendiente: true},
		},
		{
			Nombre: "Descartado", Cedula: "1000004", URLDetalle: "https://x/4", PostulacionID: "p4",
			EvaluacionIdoneidad: &modelos.EvaluacionIdoneidad{Clasificacion: modelos.ClasificacionDescartado},
		},
	}

	for i, c := range candidatos {
		a.reutilizar(context.Background(), c, i+1, acum)
	}

	res := a.Resumen()
	if res.Procesados != 4 || res.Cache != 4 || res.Aptos != 1 || res.NoAptos != 3 || res.Semilleros != 1 || res.Pendientes != 1 || res.Errores != 1 {
		t.Fatalf("resumen en vivo incorrecto al reutilizar: %+v", res)
	}

	resumenes := rep.porTipo("resumen")
	if len(resumenes) != 4 {
		t.Fatalf("esperaba 4 eventos resumen, got %d", len(resumenes))
	}
	var ultimo ResumenAnalisis
	if err := json.Unmarshal(resumenes[len(resumenes)-1].datos, &ultimo); err != nil {
		t.Fatal(err)
	}
	if ultimo.Semilleros != 1 || ultimo.Pendientes != 1 || ultimo.Aptos != 1 {
		t.Errorf("último resumen SSE incorrecto: %+v", ultimo)
	}
}

type fuenteIncompletaControlada struct {
	err error
}

func (f fuenteIncompletaControlada) ObtenerCandidatosStream(_ context.Context, _ string, _ int, alDescubrir func(*modelos.Candidato)) error {
	alDescubrir(&modelos.Candidato{Indice: 1, Nombre: "Carlos", URLDetalle: "https://x/MatchDetail?oi=OF1&ims=1"})
	return f.err
}

func (f fuenteIncompletaControlada) ExtraerDetalleCandidato(_ context.Context, c *modelos.Candidato, _ string) error {
	c.Cedula = "1037000111"
	c.Genero = "Hombre"
	return nil
}

func TestConfirmarVigenciaVacanteUsaGestorAusenciasSoloConLecturaCompleta(t *testing.T) {
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	vals := validadoresQueCumplen(nil)

	// Con listado incompleto NO debe invocar ConfirmarAusenciasYMarcarVigentes.
	pIncomp := &persistenciaOrdenada{postulacionID: "p1"}
	aIncomp := NuevoAnalizadorConValidadores(cfg, fuenteIncompletaControlada{err: agentes.ErrListadoIncompleto}, OpcionesAnalisis{}, reporteroNulo{}, vals).
		ConPersistencia(pIncomp).
		ConGestorAusencias(pIncomp)
	resIncomp, err := aIncomp.Analizar(context.Background(), modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"})
	if err != nil {
		t.Fatal(err)
	}
	if resIncomp.ListadoCompleto || pIncomp.ausenciasLlamo {
		t.Fatalf("con ErrListadoIncompleto no debía confirmar ausencias: completo=%v llamo=%v", resIncomp.ListadoCompleto, pIncomp.ausenciasLlamo)
	}

	// Con listado completo SÍ debe invocar ConfirmarAusenciasYMarcarVigentes.
	pComp := &persistenciaOrdenada{postulacionID: "p1"}
	aComp := NuevoAnalizadorConValidadores(cfg, fuenteIncompletaControlada{err: nil}, OpcionesAnalisis{}, reporteroNulo{}, vals).
		ConPersistencia(pComp).
		ConGestorAusencias(pComp)
	resComp, err := aComp.Analizar(context.Background(), modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"})
	if err != nil {
		t.Fatal(err)
	}
	if !resComp.ListadoCompleto || !pComp.ausenciasLlamo || len(pComp.ausenciasURLs) != 1 {
		t.Fatalf("con lectura completa debía invocar ConfirmarAusenciasYMarcarVigentes: completo=%v llamo=%v urls=%v",
			resComp.ListadoCompleto, pComp.ausenciasLlamo, pComp.ausenciasURLs)
	}
}

func (p *persistenciaOrdenada) ReservarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) (*modelos.Omision, error) {
	return nil, nil
}

func (p *persistenciaOrdenada) LiberarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) error { return nil }
