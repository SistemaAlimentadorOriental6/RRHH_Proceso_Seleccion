package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

type fuenteConErrorAuth struct {
	fuenteOfertasPausableV2
	errAuth error
	ofertas []modelos.OfertaLaboral
}

func (f *fuenteConErrorAuth) AsegurarAutenticacion(context.Context) error {
	return f.errAuth
}

func (f *fuenteConErrorAuth) ObtenerOfertasActivas(context.Context) ([]modelos.OfertaLaboral, error) {
	if f.errAuth != nil {
		return nil, f.errAuth
	}
	return f.ofertas, nil
}

// Cuando la cuenta 1 falla por verificación (reCAPTCHA) en el grupo, la cola debe omitir el resto de vacantes
// de la cuenta 1 y continuar normalmente con las vacantes de la cuenta 2.
func TestGrupoContinuaConCuentaSanaAnteDesafioEnCuenta1(t *testing.T) {
	ctrl, h, db, _ := controladorDosCuentas(t)
	ctrl.servicioAnalisis.pausaCambioCuenta = 0
	ctrl.cfg.RitmoCT.PausaCambioCuenta = 0
	db.mu.Lock()
	db.vacantes = []modelos.VacanteCatalogo{
		{ID: "vac-c1-a", IDClave: "vac-c1-a", Titulo: "Conductor C1 A", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/c1a", CuentaIndice: 0},
		{ID: "vac-c1-b", IDClave: "vac-c1-b", Titulo: "Conductor C1 B", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/c1b", CuentaIndice: 0},
		{ID: "vac-c2-a", IDClave: "vac-c2-a", Titulo: "Operador C2 A", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/c2a", CuentaIndice: 1},
	}
	db.mu.Unlock()

	ctrl.fabricaOfertas = func(cuenta int) FuenteOfertas {
		if cuenta == 0 {
			return &fuenteConErrorAuth{errAuth: fmt.Errorf("%w: %w", agentes.ErrCortacircuitosAbierto, agentes.ErrDesafioVerificacion)}
		}
		return &fuenteOfertasPausableV2{}
	}

	rec := pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{"limite":1}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST grupo = %d (%s)", rec.Code, rec.Body.String())
	}

	// Debe completarse vac-c2-a aunque vac-c1-a haya fallado por desafío, y vac-c1-b debe omitirse sin ejecutarse.
	esperarCompletados(t, db, 1)
	esperarSinJobs(t, ctrl)

	jobs, err := db.ListarTrabajosAnalisis(context.Background(), "", 10)
	if err != nil {
		t.Fatal(err)
	}
	estados := map[string]string{}
	for _, j := range jobs {
		estados[j.OfertaID] = j.Estado
	}
	if estados["vac-c1-a"] != jobError {
		t.Errorf("vac-c1-a debía terminar en error, fue %q", estados["vac-c1-a"])
	}
	if _, existe := estados["vac-c1-b"]; existe {
		t.Errorf("vac-c1-b (misma cuenta bloqueada) no debía abrir un job adicional: %+v", estados)
	}
	if estados["vac-c2-a"] != jobCompletado {
		t.Errorf("vac-c2-a (cuenta 2 sana) debía completarse: %+v", estados)
	}
}

// Ante HTTP 429/403 (ErrPortalRestringido), la cola del grupo sí se detiene completa sin tocar la cuenta 2.
func TestGrupoSeDetieneAnteRestriccionGlobalHTTP429(t *testing.T) {
	ctrl, h, db, _ := controladorDosCuentas(t)
	ctrl.servicioAnalisis.pausaCambioCuenta = 0
	ctrl.cfg.RitmoCT.PausaCambioCuenta = 0

	ctrl.fabricaOfertas = func(cuenta int) FuenteOfertas {
		if cuenta == 0 {
			return &fuenteConErrorAuth{errAuth: fmt.Errorf("%w: %w: HTTP 429", agentes.ErrCortacircuitosAbierto, agentes.ErrPortalRestringido)}
		}
		return &fuenteOfertasPausableV2{}
	}

	rec := pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{"limite":1}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST grupo = %d (%s)", rec.Code, rec.Body.String())
	}
	esperarSinJobs(t, ctrl)

	jobs, _ := db.ListarTrabajosAnalisis(context.Background(), "", 10)
	if len(jobs) != 1 || jobs[0].Estado != jobError {
		t.Fatalf("ante 429 debía detenerse en el primer job sin lanzar cuenta 2: %+v", jobs)
	}
}

type sincronizadorConFlags struct {
	mu     sync.Mutex
	marcas []bool
	ids    []string
}

func (s *sincronizadorConFlags) SincronizarCatalogoOfertas(_ context.Context, ofertas []modelos.VacanteCatalogo, marcarAusentes bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.marcas = append(s.marcas, marcarAusentes)
	for _, o := range ofertas {
		s.ids = append(s.ids, o.ID)
	}
	return nil
}

func (s *sincronizadorConFlags) ActualizarConteoOferta(context.Context, string, *int, string, string) error {
	return nil
}

// Si una cuenta falla durante la sincronización, las vacantes de la otra cuenta se guardan, pero nunca
// se llama SincronizarCatalogoOfertas con marcarAusentesInactivas=true (evita desactivar la cuenta fallida).
func TestSincronizacionParcialNoMarcaAusentesDeCuentaFallida(t *testing.T) {
	t.Setenv("COMPUTRABAJO_USUARIO_2", "rrhh2@empresa.com")
	t.Setenv("COMPUTRABAJO_CONTRASENA_2", "secreta2")
	cfg := &configuracion.Configuracion{
		DirectorioDescargas: t.TempDir(),
		UsuarioComputrabajo: "rrhh1@empresa.com",
		ClaveComputrabajo:   "secreta",
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()
	ctrl.ConPoliticaAcceso(politicaPermisivaPrueba{})
	ctrl.esperarCT = func(context.Context, time.Duration) bool { return true }

	sinc := &sincronizadorConFlags{}
	ctrl.ConfigurarAdaptadoresV2(sinc)
	ctrl.fabricaOfertas = func(cuenta int) FuenteOfertas {
		if cuenta == 0 {
			return &fuenteConErrorAuth{errAuth: agentes.ErrDesafioVerificacion}
		}
		return &fuenteConErrorAuth{
			ofertas: []modelos.OfertaLaboral{
				{ID: "OF-C2", Titulo: "Operador Cuenta 2", URLCandidatos: "https://ct/of-c2"},
			},
		}
	}

	h := (&ServidorWeb{controlador: ctrl}).rutas()
	rec := pedirJSON(h, http.MethodPost, "/api/v2/computrabajo/sincronizar", `{"contar":false}`)
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		t.Fatalf("POST sincronizar = %d (%s)", rec.Code, rec.Body.String())
	}

	limite := time.Now().Add(3 * time.Second)
	for time.Now().Before(limite) {
		var est modelos.EstadoSincronizacion
		_ = json.Unmarshal(pedirJSON(h, http.MethodGet, "/api/v2/computrabajo/sincronizacion/estado", "").Body.Bytes(), &est)
		if !est.EnCurso && est.UltimaEn != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	sinc.mu.Lock()
	defer sinc.mu.Unlock()
	if len(sinc.marcas) == 0 {
		t.Fatal("debía persistir las ofertas de la cuenta 2")
	}
	for i, marcar := range sinc.marcas {
		if marcar {
			t.Fatalf("llamada %d marcó ausentes inactivas tras sincronización parcial: %v", i, sinc.marcas)
		}
	}
}

// En el barrido programado, un desafío reCAPTCHA en la cuenta 1 no debe impedir analizar la cuenta 2.
func TestBarridoContinuaCuenta2AnteDesafioEnCuenta1(t *testing.T) {
	portal := &portalBarridoFalso{cuentas: map[int][]ofertaConConteo{
		0: {oferta("B", "Operador B", entero(5)), oferta("C", "Operador C", nil)},
		1: {oferta("D", "Conductor D", entero(2))},
	}}
	analizador := &analizadorProgramadoFalso{errores: map[string]string{
		"B": "El análisis terminó con errores: " + agentes.ErrDesafioVerificacion.Error(),
	}}
	e := &EjecutorBarridoComputrabajo{
		portal: portal, analizador: analizador, catalogo: &catalogoBarridoFalso{},
		ahora: time.Now, esperar: func(context.Context, time.Duration) bool { return true },
	}

	res, err := e.Ejecutar(context.Background(), VentanaProgramada{}, func(modelos.ResumenCorridaProgramada) {})
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(res.AlertaPortal, agentes.ErrDesafioVerificacion) {
		t.Fatalf("esperaba ErrDesafioVerificacion, llegó %v", res.AlertaPortal)
	}
	if len(analizador.ids) != 2 || analizador.ids[0] != "B" || analizador.ids[1] != "D" {
		t.Fatalf("debía detener C (cuenta 1) y continuar con D (cuenta 2); analizadas = %v", analizador.ids)
	}
}

// GET /api/v2/computrabajo/diagnostico entrega entorno, cuentas, catálogo y advertencias accionables.
func TestEndpointDiagnosticoComputrabajo(t *testing.T) {
	ctrl, h, db, _ := controladorDosCuentas(t)
	db.mu.Lock()
	db.vacantes = []modelos.VacanteCatalogo{
		{ID: "vac-ok", IDClave: "vac-ok", Titulo: "Conductor OK", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://empresa.co.computrabajo.com/Match?oi=1"},
		{ID: "vac-vacia", IDClave: "vac-vacia", Titulo: "Operador Sin URL", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: ""},
	}
	db.mu.Unlock()
	// Necesitamos que el catálogo esté enlazado como CatalogoVacantesDB.
	ctrl.ConfigurarAdaptadoresV2(db)

	rec := pedirJSON(h, http.MethodGet, "/api/v2/computrabajo/diagnostico", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET diagnostico = %d (%s)", rec.Code, rec.Body.String())
	}
	var diag DiagnosticoComputrabajoAPI
	if err := json.Unmarshal(rec.Body.Bytes(), &diag); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if len(diag.Cuentas) != 2 {
		t.Fatalf("cuentas = %d; esperaba 2", len(diag.Cuentas))
	}
	if diag.Catalogo == nil || diag.Catalogo.TotalActivasPortal != 2 || diag.Catalogo.ConURLValida != 1 || diag.Catalogo.SinURLValida != 1 {
		t.Fatalf("resumen de catálogo inesperado: %+v", diag.Catalogo)
	}
	if diag.ListoParaProduccion {
		t.Fatal("con vacantes activas sin URL válida no debería marcarse listo_para_produccion=true")
	}
}

var _ orquestador.FuenteCandidatos = (*fuenteConErrorAuth)(nil)
