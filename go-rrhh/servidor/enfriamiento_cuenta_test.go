package servidor

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

// controladorDosCuentas arma un controlador con dos cuentas de Computrabajo y un grupo con vacantes de ambas,
// listadas mezcladas (cuenta 2, cuenta 1, cuenta 2). Devuelve también las cuentas que abrió el navegador.
func controladorDosCuentas(t *testing.T) (*ControladorRRHH, http.Handler, *almacenTrabajosFalsoV2, func() []int) {
	t.Helper()
	t.Setenv("COMPUTRABAJO_USUARIO_2", "rrhh2@empresa.com")
	t.Setenv("COMPUTRABAJO_CONTRASENA_2", "secreta2")
	cfg := &configuracion.Configuracion{
		DirectorioDescargas: t.TempDir(),
		UsuarioComputrabajo: "rrhh1@empresa.com",
		ClaveComputrabajo:   "secreta",
		EPSAutorizadas:      []string{"SURA"},
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	t.Cleanup(ctrl.Detener)
	ctrl.ConPoliticaAcceso(politicaPermisivaPrueba{})
	var mu sync.Mutex
	var abiertas []int
	ctrl.fabricaOfertas = func(cuenta int) FuenteOfertas {
		mu.Lock()
		abiertas = append(abiertas, cuenta)
		mu.Unlock()
		return &fuenteOfertasPausableV2{}
	}
	ctrl.fabricaAnalizador = func(f orquestador.FuenteCandidatos, o orquestador.OpcionesAnalisis, rep orquestador.Reportero) *orquestador.Analizador {
		o.Antecedentes, o.Sarlaft, o.Ofac = false, false, false
		return orquestador.NuevoAnalizadorConValidadores(cfg, f, o, rep, validadoresRapidosV2())
	}
	db := nuevoAlmacenTrabajosFalsoV2([]modelos.VacanteCatalogo{
		{ID: "vac-1", IDClave: "vac-1", Titulo: "Operador 1", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/1", CuentaIndice: 1},
		{ID: "vac-2", IDClave: "vac-2", Titulo: "Conductor 2", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/2", CuentaIndice: 0},
		{ID: "vac-3", IDClave: "vac-3", Titulo: "Operador 3", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/3", CuentaIndice: 1},
	})
	ctrl.ConfigurarAdaptadoresV2(db)
	if len(ctrl.cortacircuitosCT) != 2 {
		t.Fatalf("se esperaban 2 cortacircuitos, hay %d", len(ctrl.cortacircuitosCT))
	}
	return ctrl, (&ServidorWeb{controlador: ctrl}).rutas(), db, func() []int {
		mu.Lock()
		defer mu.Unlock()
		return append([]int(nil), abiertas...)
	}
}

func esperarCompletados(t *testing.T, db *almacenTrabajosFalsoV2, n int) {
	t.Helper()
	limite := time.Now().Add(5 * time.Second)
	for time.Now().Before(limite) {
		if lista, _ := db.ListarTrabajosAnalisis(context.Background(), jobCompletado, 10); len(lista) >= n {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	lista, _ := db.ListarTrabajosAnalisis(context.Background(), "", 10)
	t.Fatalf("se esperaban %d jobs completados: %+v", n, lista)
}

// La cola del grupo va por cuenta y, al cambiar de cuenta, espera la pausa con el job ya vivo: mientras tanto
// el mismo grupo devuelve la cola existente, otra vacante ve conflicto y Chrome no se toma.
func TestGrupoOrdenadoPorCuentaYPausaAlCambiarDeCuenta(t *testing.T) {
	ctrl, h, db, abiertas := controladorDosCuentas(t)
	pausaIniciada := make(chan time.Duration, 1)
	soltar := make(chan struct{})
	ctrl.servicioAnalisis.pausaCambioCuenta = 3 * time.Minute
	ctrl.servicioAnalisis.esperar = func(ctx context.Context, d time.Duration) bool {
		pausaIniciada <- d
		select {
		case <-soltar:
			return true
		case <-ctx.Done():
			return false
		}
	}

	rec := pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{"limite":1}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST grupo = %d (%s)", rec.Code, rec.Body.String())
	}
	var resp RespuestaInicioAnalisisGrupoV2
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Job.OfertaID != "vac-2" || strings.Join(resp.PendientesOfertas, ",") != "vac-1,vac-3" {
		t.Fatalf("la cola debía empezar por la cuenta 1: %+v", resp)
	}

	select {
	case d := <-pausaIniciada:
		if d != 3*time.Minute {
			t.Fatalf("pausa = %s; quería 3 min", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("la cola no esperó la pausa al pasar a la cuenta 2")
	}
	if !navegadorLibre(ctrl) {
		t.Fatal("durante la pausa el navegador debía quedar libre")
	}
	rep := pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{}`)
	if rep.Code != http.StatusOK || !strings.Contains(rep.Body.String(), `"oferta_id":"vac-1"`) {
		t.Fatalf("durante la pausa el grupo debía devolver la cola existente: %d %s", rep.Code, rep.Body.String())
	}
	if otra := pedirJSON(h, http.MethodPost, "/api/v2/vacantes/vac-3/analisis", `{}`); otra.Code != http.StatusConflict {
		t.Fatalf("otra vacante durante la pausa = %d; quería 409 (%s)", otra.Code, otra.Body.String())
	}

	close(soltar)
	esperarCompletados(t, db, 3)
	if got := abiertas(); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("cuentas abiertas = %v; quería [0 1] (un solo cambio de cuenta)", got)
	}
	var enEspera bool
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, evs := range db.eventos {
		for _, ev := range evs {
			enEspera = enEspera || (ev.Tipo == "job.en_espera" && strings.Contains(string(ev.Datos), "cuenta 2"))
		}
	}
	if !enEspera {
		t.Error("el job debía emitir job.en_espera con el cambio de cuenta")
	}
}

// navegadorLibre comprueba que nadie tiene el semáforo del navegador.
func navegadorLibre(c *ControladorRRHH) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if c.AdquirirNavegador(ctx) != nil {
		return false
	}
	c.LiberarNavegador()
	return true
}

// Tras un captcha en la cuenta 2, el análisis manual no la reabre durante el enfriamiento: la vacante sola
// responde 423 sin abrir Chrome y el grupo analiza solo la cuenta 1 avisando la omisión.
func TestCuentaEnEnfriamientoNoSeReabreManualmente(t *testing.T) {
	ctrl, h, db, abiertas := controladorDosCuentas(t)
	ctrl.cfg.RitmoCT.Enfriamiento = 30 * time.Minute
	_ = ctrl.cortacircuitosCT[1].EvaluarPagina(agentes.EstadoPagina{URL: "https://empresa.co.computrabajo.com/captcha"})

	rec := pedirJSON(h, http.MethodPost, "/api/v2/vacantes/vac-1/analisis", `{}`)
	if rec.Code != http.StatusLocked || !strings.Contains(rec.Body.String(), "CUENTA_EN_ENFRIAMIENTO") ||
		!strings.Contains(rec.Body.String(), "cuenta 2 (rrhh2@empresa.com)") || !strings.Contains(rec.Body.String(), "complete la verificación") {
		t.Fatalf("vacante de la cuenta enfriada = %d (%s); quería 423 con cuenta y usuario", rec.Code, rec.Body.String())
	}

	rec = pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{"limite":1}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST grupo = %d (%s)", rec.Code, rec.Body.String())
	}
	var resp RespuestaInicioAnalisisGrupoV2
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Job.OfertaID != "vac-2" || len(resp.PendientesOfertas) != 0 || len(resp.Avisos) != 1 || !strings.Contains(resp.Avisos[0], "cuenta 2") {
		t.Fatalf("el grupo debía analizar solo la cuenta 1 y avisar la omisión: %+v", resp)
	}
	esperarCompletados(t, db, 1)
	if !ctrl.cortacircuitosCT[1].Abierto() {
		t.Error("la cuenta 2 debía seguir detenida")
	}
	if got := abiertas(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("cuentas abiertas = %v; solo debía abrirse la cuenta 1", got)
	}
}

// El mensaje de la alerta nombra la cuenta, su usuario, qué hacer y desde qué hora reintentar (Bogotá).
func TestMensajeAlertaCuenta(t *testing.T) {
	ctrl, _, _, _ := controladorDosCuentas(t)
	ctrl.cfg.RitmoCT.Enfriamiento = 30 * time.Minute
	_ = ctrl.cortacircuitosCT[1].EvaluarPagina(agentes.EstadoPagina{URL: "https://empresa.co.computrabajo.com/captcha"})
	hora := horaColombia(ctrl.cortacircuitosCT[1].EnfriamientoHasta(30 * time.Minute))
	msg := ctrl.MensajeAlertaCuenta(1, ctrl.AlertaPortal(1))
	for _, parte := range []string{"cuenta 2 (rrhh2@empresa.com)", "entre a Computrabajo con esa cuenta en su navegador y complete la verificación", "desde las " + hora} {
		if !strings.Contains(msg, parte) {
			t.Errorf("mensaje %q sin %q", msg, parte)
		}
	}
	if m := ctrl.MensajeAlertaCuenta(0, agentes.ErrCuentaEnUso); !strings.Contains(m, "cuenta 1 (rrhh1@empresa.com)") || strings.Contains(m, "desde las") {
		t.Errorf("cuenta en uso: %q", m)
	}
}

// La pausa al cambiar de cuenta no depende de la cola del grupo: la sincronización la espera entre sus dos
// cuentas con el navegador tomado, y un análisis suelto de la otra cuenta justo después la espera como job vivo.
func TestPausaCambioCuentaEntrePeticiones(t *testing.T) {
	ctrl, h, db, _ := controladorDosCuentas(t)
	ctrl.cfg.RitmoCT.PausaCambioCuenta = 3 * time.Minute
	var mu sync.Mutex
	var conNavegador, sinNavegador []time.Duration
	registrar := func(lista *[]time.Duration) func(context.Context, time.Duration) bool {
		return func(_ context.Context, d time.Duration) bool {
			mu.Lock()
			*lista = append(*lista, d)
			mu.Unlock()
			return true
		}
	}
	ctrl.esperarCT = registrar(&conNavegador)
	ctrl.servicioAnalisis.esperar = registrar(&sinNavegador)
	casiTres := func(d time.Duration) bool { return d > 2*time.Minute+50*time.Second && d <= 3*time.Minute }

	if _, err := ctrl.consultarVacantesComputrabajo(context.Background(), false); err != nil {
		t.Fatalf("sincronización: %v", err)
	}
	mu.Lock()
	if len(conNavegador) != 1 || !casiTres(conNavegador[0]) {
		t.Fatalf("la sincronización debía pausar una vez antes de la cuenta 2: %v", conNavegador)
	}
	mu.Unlock()

	// Justo después (la última cuenta usada fue la 2) se analiza una vacante de la cuenta 1.
	if rec := pedirJSON(h, http.MethodPost, "/api/v2/vacantes/vac-2/analisis", `{}`); rec.Code != http.StatusCreated {
		t.Fatalf("POST vacante = %d (%s)", rec.Code, rec.Body.String())
	}
	esperarCompletados(t, db, 1)
	mu.Lock()
	if len(sinNavegador) != 1 || !casiTres(sinNavegador[0]) {
		t.Fatalf("el análisis de la cuenta 1 debía esperar la pausa como job vivo: %v", sinNavegador)
	}
	mu.Unlock()
	var enEspera bool
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, evs := range db.eventos {
		for _, ev := range evs {
			enEspera = enEspera || (ev.Tipo == "job.en_espera" && strings.Contains(string(ev.Datos), "cuenta 1"))
		}
	}
	if !enEspera {
		t.Error("el job debía emitir job.en_espera con el cambio a la cuenta 1")
	}
}

func TestHoraColombiaAgregaLaFechaSiNoEsHoy(t *testing.T) {
	if got := horaColombia(time.Now()); len(got) != 5 {
		t.Errorf("hoy debía ser HH:MM, salió %q", got)
	}
	if got := horaColombia(time.Now().Add(48 * time.Hour)); len(got) != 11 {
		t.Errorf("otro día debía ser DD/MM HH:MM, salió %q", got)
	}
}

// Con el análisis automático del correo en curso, «Analizar ahora» del grupo arranca las vacantes de
// Computrabajo en vez de responder 409; cualquier otro análisis externo sigue siendo conflicto.
func TestGrupoArrancaMientrasElCorreoSeAnalizaSolo(t *testing.T) {
	ctrl, h, db, _ := controladorDosCuentas(t)
	ctrl.servicioAnalisis.pausaCambioCuenta = 0
	externo := func(ofertaID string) {
		job := nuevoJobAnalisis(ofertaID, "externo")
		job.estado = jobEnCurso
		ctrl.muJob.Lock()
		ctrl.jobActual = job
		ctrl.muJob.Unlock()
	}

	externo("vac-otra")
	if rec := pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{"limite":1}`); rec.Code != http.StatusConflict {
		t.Fatalf("con otro análisis externo en curso = %d; quería 409 (%s)", rec.Code, rec.Body.String())
	}

	externo(agentes.IDOfertaCorreo)
	rec := pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{"limite":1}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("con el correo analizándose solo = %d; quería 201 (%s)", rec.Code, rec.Body.String())
	}
	esperarCompletados(t, db, 3)
	if otra := pedirJSON(h, http.MethodPost, "/api/v2/vacantes/"+agentes.IDOfertaCorreo+"/analisis", `{}`); otra.Code != http.StatusConflict {
		t.Fatalf("el correo mientras ya se analiza = %d; quería 409", otra.Code)
	}
}

// Las ofertas importadas de carpeta o sin URL navegable de Computrabajo no se envían a Chrome.
func TestGrupoOmiteVacantesSinURLValida(t *testing.T) {
	ctrl, h, db, _ := controladorDosCuentas(t)
	ctrl.servicioAnalisis.pausaCambioCuenta = 0
	db.mu.Lock()
	db.vacantes = []modelos.VacanteCatalogo{
		{ID: "vac-ok", IDClave: "vac-ok", Titulo: "Conductor válido", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/ok", CuentaIndice: 0},
		{ID: "vac-sin-url", IDClave: "vac-sin-url", Titulo: "Operador sin URL", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "", CuentaIndice: 0},
		{ID: "carpeta:abc", IDClave: "carpeta:abc", Titulo: "Conductor histórico", Origen: "carpeta", ActivaPortal: true, URLCandidatos: "", CuentaIndice: 0},
	}
	db.mu.Unlock()

	rec := pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{"limite":1}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST grupo = %d (%s)", rec.Code, rec.Body.String())
	}
	var resp RespuestaInicioAnalisisGrupoV2
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Job.OfertaID != "vac-ok" || len(resp.PendientesOfertas) != 0 {
		t.Fatalf("solo debía encolar la vacante con URL válida: %+v", resp)
	}
	if len(resp.Avisos) != 1 || !strings.Contains(resp.Avisos[0], "Operador sin URL") {
		t.Fatalf("se esperaba aviso por la vacante sin URL: %+v", resp.Avisos)
	}
	esperarCompletados(t, db, 1)
}
