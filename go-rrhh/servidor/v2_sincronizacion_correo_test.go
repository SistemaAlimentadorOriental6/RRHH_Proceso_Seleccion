package servidor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/almacen"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

type sincronizadorCatalogoFalsoV2 struct {
	mu           sync.Mutex
	sincronizado []modelos.VacanteCatalogo
	conteos      map[string]struct {
		inscritos int
		estado    string
	}
}

func nuevoSincronizadorCatalogoFalsoV2() *sincronizadorCatalogoFalsoV2 {
	return &sincronizadorCatalogoFalsoV2{
		conteos: map[string]struct {
			inscritos int
			estado    string
		}{},
	}
}

func (s *sincronizadorCatalogoFalsoV2) SincronizarCatalogoOfertas(_ context.Context, ofertas []modelos.VacanteCatalogo, _ bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sincronizado = append([]modelos.VacanteCatalogo(nil), ofertas...)
	return nil
}

func (s *sincronizadorCatalogoFalsoV2) ActualizarConteoOferta(_ context.Context, idOferta string, total *int, estadoConteo, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	if total != nil {
		n = *total
	}
	s.conteos[idOferta] = struct {
		inscritos int
		estado    string
	}{inscritos: n, estado: estadoConteo}
	return nil
}

type fuenteOfertasConConteoFalsa struct {
	ofertasFalsas
	ofertas []modelos.OfertaLaboral
	conteos map[string]int
	errCont map[string]error
}

func (f *fuenteOfertasConConteoFalsa) ObtenerOfertasActivas(_ context.Context) ([]modelos.OfertaLaboral, error) {
	return f.ofertas, nil
}

func (f *fuenteOfertasConConteoFalsa) ContarCandidatosOferta(_ context.Context, url string) (int, error) {
	if err, ok := f.errCont[url]; ok {
		return f.conteos[url], err
	}
	return f.conteos[url], nil
}

func TestSincronizarComputrabajoV2YEstado(t *testing.T) {
	// 1. Sin credenciales -> 503 Service Unavailable.
	cfgSin := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	ctrlSin := NuevoControladorRRHH(cfgSin, NuevoRepositorioDisco(cfgSin.DirectorioDescargas), "test")
	defer ctrlSin.Detener()

	srvSin := &ServidorWeb{controlador: ctrlSin}
	reqSin := httptest.NewRequest(http.MethodPost, "/api/v2/computrabajo/sincronizar", nil)
	recSin := httptest.NewRecorder()
	srvSin.rutas().ServeHTTP(recSin, reqSin)
	if recSin.Code != http.StatusServiceUnavailable {
		t.Fatalf("sin credenciales código = %d; quería 503", recSin.Code)
	}

	// 2. Con credenciales y fuente simulada -> 202 Accepted y persiste ofertas + conteos en MySQL.
	cfg := &configuracion.Configuracion{
		DirectorioDescargas: t.TempDir(),
		UsuarioComputrabajo: "reclutador@empresa.com",
		ClaveComputrabajo:   "secreta",
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()
	ctrl.ConPoliticaAcceso(politicaPermisivaPrueba{}) // prueba la mecánica de la sincronización

	sincDB := nuevoSincronizadorCatalogoFalsoV2()
	ctrl.ConfigurarAdaptadoresV2(sincDB)
	ctrl.fabricaOfertas = func(int) FuenteOfertas {
		return &fuenteOfertasConConteoFalsa{
			ofertas: []modelos.OfertaLaboral{
				{ID: "of-1", Titulo: "Operador de bus", URLCandidatos: "https://ct/of-1"},
				{ID: "of-2", Titulo: "Conductor articulado", URLCandidatos: "https://ct/of-2"},
			},
			conteos: map[string]int{
				"https://ct/of-1": 25,
				"https://ct/of-2": 10,
			},
			errCont: map[string]error{
				"https://ct/of-2": agentes.ErrListadoIncompleto,
			},
		}
	}

	srv := &ServidorWeb{controlador: ctrl}
	h := srv.rutas()

	req := httptest.NewRequest(http.MethodPost, "/api/v2/computrabajo/sincronizar", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		t.Fatalf("POST sincronizar código = %d; quería 202 o 200 (%s)", rec.Code, rec.Body.String())
	}

	// Esperar a que termine la sincronización en segundo plano.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		reqEst := httptest.NewRequest(http.MethodGet, "/api/v2/computrabajo/sincronizacion/estado", nil)
		recEst := httptest.NewRecorder()
		h.ServeHTTP(recEst, reqEst)
		var est modelos.EstadoSincronizacion
		_ = json.Unmarshal(recEst.Body.Bytes(), &est)
		if !est.EnCurso && est.UltimaEn != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	sincDB.mu.Lock()
	defer sincDB.mu.Unlock()
	if len(sincDB.sincronizado) != 2 {
		t.Fatalf("ofertas sincronizadas en DB = %d; quería 2", len(sincDB.sincronizado))
	}
	if c1 := sincDB.conteos["of-1"]; c1.inscritos != 25 || c1.estado != "ok" {
		t.Errorf("conteo of-1 = %+v; quería {25, ok}", c1)
	}
	if c2 := sincDB.conteos["of-2"]; c2.inscritos != 0 || c2.estado != "incompleto" {
		t.Errorf("conteo of-2 con ErrListadoIncompleto = %+v; quería {0, incompleto} sin pisar total previo", c2)
	}
}

type persistenciaCorreoFalsa struct {
	catalogoVacantesFalsoV2
	orquestador.Persistencia
	previos      map[string]*modelos.Candidato
	pendientes   []modelos.Candidato
	llamoPending bool
}

func (p *persistenciaCorreoFalsa) GuardarCandidato(_ context.Context, _ modelos.OfertaLaboral, _ *modelos.Candidato) error {
	return nil
}

func (p *persistenciaCorreoFalsa) CandidatosPrevios(_ context.Context, _ modelos.OfertaLaboral) (map[string]*modelos.Candidato, error) {
	return p.previos, nil
}

func (p *persistenciaCorreoFalsa) PostulacionesParaReintento(_ context.Context, _ string, _ time.Time) ([]modelos.Candidato, error) {
	p.llamoPending = true
	return p.pendientes, nil
}

func (p *persistenciaCorreoFalsa) ValidacionesVigentesDePersona(_ context.Context, _, _ string) ([]modelos.ValidacionVigente, error) {
	return nil, nil
}

func (p *persistenciaCorreoFalsa) ConfirmarAusenciasYMarcarVigentes(_ context.Context, _ modelos.OfertaLaboral, _ []string) ([]string, error) {
	return nil, nil
}

func (p *persistenciaCorreoFalsa) RegistrarReintentoTecnico(_ context.Context, _, _, _ string, _ time.Time) error {
	return nil
}

func TestCorreoCompruebaPreviosIgnoraIncompletoYRespetaBackoff(t *testing.T) {
	desc := t.TempDir()
	dirCorreo := filepath.Join(desc, "correo")
	if err := os.MkdirAll(dirCorreo, 0o755); err != nil {
		t.Fatal(err)
	}
	hojas := []modelos.HojaVidaCorreo{
		{
			UID:              101,
			MessageID:        "<msg-101@correo.com>",
			Remitente:        "ana@correo.com",
			Nombre:           "Ana López",
			TextoCV:          "Conductora con licencia C2 vigente",
			InteresConductor: "si",
		},
	}
	datosHojas, _ := json.Marshal(hojas)
	if err := os.WriteFile(filepath.Join(dirCorreo, "hojas_de_vida.json"), datosHojas, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := &configuracion.Configuracion{
		DirectorioDescargas: desc,
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()

	// 1. Si la hoja del buzón ya figura en CandidatosPrevios, existenHojasCorreoSinAnalizar devuelve false.
	fichaCorreo := agentes.URLFichaCorreo(hojas[0])
	pers := &persistenciaCorreoFalsa{
		catalogoVacantesFalsoV2: catalogoVacantesFalsoV2{
			vacantes: []modelos.VacanteCatalogo{
				{ID: agentes.IDOfertaCorreo, IDClave: agentes.IDOfertaCorreo, Titulo: agentes.TituloOfertaCorreo, Origen: "correo", ActivaPortal: true},
			},
		},
		previos: map[string]*modelos.Candidato{
			fichaCorreo: {
				Nombre:     "Ana López",
				Cedula:     "102030",
				URLDetalle: fichaCorreo,
			},
		},
	}
	ctrl.ConPersistencia(pers)
	if ctrl.existenHojasCorreoSinAnalizar(context.Background()) {
		t.Error("existenHojasCorreoSinAnalizar() = true; quería false cuando el CV ya fue procesado en la base")
	}

	// Si hay una hoja que aún no figura en CandidatosPrevios, existenHojasCorreoSinAnalizar devuelve true.
	pers.previos = map[string]*modelos.Candidato{}
	if !ctrl.existenHojasCorreoSinAnalizar(context.Background()) {
		t.Error("existenHojasCorreoSinAnalizar() = false; quería true cuando la hoja no está en CandidatosPrevios")
	}

	// 2. Candidatos con TipoErrorDatosRevision o que alcanzaron MaxReintentosTecnicos o con ProximoReintentoEn futuro NO son pendientes técnicos.
	futuro := time.Now().Add(30 * time.Minute)
	casos := []modelos.Candidato{
		{Nombre: "Cédula inválida", ErrorProceso: "cédula mal escrita", TipoErrorProceso: modelos.TipoErrorDatosRevision},
		{Nombre: "Agotado", ErrorProceso: "timeout", TipoErrorProceso: modelos.TipoErrorTransitorio, ReintentosTecnicos: almacen.MaxReintentosTecnicos},
		{Nombre: "En backoff", ErrorProceso: "timeout", TipoErrorProceso: modelos.TipoErrorTransitorio, ReintentosTecnicos: 1, ProximoReintentoEn: &futuro},
	}
	if hayPendientesTecnicosEn(casos, time.Now()) {
		t.Error("hayPendientesTecnicosEn devolvió true para candidatos en datos_revision, agotados o en backoff")
	}

	// 3. reintentarPendientes consulta PostulacionesParaReintento cuando LectorPendientesReintentoDB está disponible.
	pers.pendientes = nil
	ctrl.reintentarPendientes(context.Background())
	if !pers.llamoPending {
		t.Error("reintentarPendientes debía delegar en PostulacionesParaReintento")
	}
}

func (p *persistenciaCorreoFalsa) ReservarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) (*modelos.Omision, error) {
	return nil, nil
}

func (p *persistenciaCorreoFalsa) LiberarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) error { return nil }
