package servidor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

type almacenTrabajosFalsoV2 struct {
	catalogoVacantesFalsoV2
	mu       sync.Mutex
	trabajos map[string]modelos.TrabajoAnalisis
	orden    []string
	eventos  map[string][]modelos.EventoTrabajo
	seqJob   int
	seqEv    int64
}

func nuevoAlmacenTrabajosFalsoV2(vacantes []modelos.VacanteCatalogo) *almacenTrabajosFalsoV2 {
	return &almacenTrabajosFalsoV2{
		catalogoVacantesFalsoV2: catalogoVacantesFalsoV2{vacantes: vacantes},
		trabajos:                map[string]modelos.TrabajoAnalisis{},
		eventos:                 map[string][]modelos.EventoTrabajo{},
	}
}

func (a *almacenTrabajosFalsoV2) RecuperarTrabajosAnalisisInterrumpidos(_ context.Context) (int, error) {
	return 0, nil
}

func (a *almacenTrabajosFalsoV2) CrearORecuperarTrabajoAnalisis(
	_ context.Context,
	oferta modelos.OfertaLaboral,
	opcionesJSON, claveIdempotencia, solicitadoPor string,
) (modelos.TrabajoAnalisis, bool, *modelos.TrabajoAnalisis, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, id := range a.orden {
		ex := a.trabajos[id]
		if ex.Estado == "en_curso" || ex.Estado == "pendiente" {
			if (claveIdempotencia != "" && ex.ClaveIdempotencia == claveIdempotencia) || strings.EqualFold(ex.OfertaID, oferta.ID) {
				return ex, false, nil, nil
			}
			copia := ex
			return modelos.TrabajoAnalisis{}, false, &copia, nil
		}
	}
	a.seqJob++
	ahora := time.Now().UTC()
	id := fmt.Sprintf("job-%d", a.seqJob)
	t := modelos.TrabajoAnalisis{
		ID:                id,
		Tipo:              "analisis_vacante",
		OfertaID:          oferta.ID,
		Titulo:            oferta.Titulo,
		Estado:            "en_curso",
		ClaveIdempotencia: claveIdempotencia,
		OpcionesJSON:      opcionesJSON,
		SolicitadoPor:     solicitadoPor,
		CreadoEn:          ahora,
		IniciadoEn:        &ahora,
		ActualizadoEn:     ahora,
		URLStream:         "/api/v2/jobs/" + id + "/eventos",
	}
	a.trabajos[t.ID] = t
	a.orden = append(a.orden, t.ID)
	return t, true, nil, nil
}

func (a *almacenTrabajosFalsoV2) ActualizarProgresoTrabajoAnalisis(_ context.Context, trabajoID, progresoJSON string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if tr, ok := a.trabajos[trabajoID]; ok {
		tr.ProgresoResumenJSON = progresoJSON
		tr.ActualizadoEn = time.Now().UTC()
		a.trabajos[trabajoID] = tr
	}
	return nil
}

func (a *almacenTrabajosFalsoV2) ActualizarEstadoTrabajoAnalisis(_ context.Context, trabajoID, estado, resumenJSON, errMsg string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if tr, ok := a.trabajos[trabajoID]; ok {
		tr.Estado = estado
		if resumenJSON != "" {
			tr.ResumenJSON = resumenJSON
		}
		tr.Error = errMsg
		ahora := time.Now().UTC()
		tr.ActualizadoEn = ahora
		tr.TerminadoEn = &ahora
		a.trabajos[trabajoID] = tr
	}
	return nil
}

func (a *almacenTrabajosFalsoV2) ObtenerTrabajoAnalisis(_ context.Context, trabajoID string) (*modelos.TrabajoAnalisis, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	tr, ok := a.trabajos[trabajoID]
	if !ok {
		return nil, nil
	}
	copia := tr
	return &copia, nil
}

func (a *almacenTrabajosFalsoV2) ListarTrabajosAnalisis(_ context.Context, estado string, limite int) ([]modelos.TrabajoAnalisis, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var res []modelos.TrabajoAnalisis
	for i := len(a.orden) - 1; i >= 0; i-- {
		tr := a.trabajos[a.orden[i]]
		if estado != "" && tr.Estado != estado {
			continue
		}
		res = append(res, tr)
		if limite > 0 && len(res) >= limite {
			break
		}
	}
	return res, nil
}

func (a *almacenTrabajosFalsoV2) SolicitarCancelacionTrabajo(_ context.Context, trabajoID string) (bool, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	tr, ok := a.trabajos[trabajoID]
	if !ok {
		return false, false, nil
	}
	if tr.Estado != "en_curso" && tr.Estado != "pendiente" {
		return true, true, nil
	}
	tr.Cancelar = true
	tr.Estado = "cancelado"
	ahora := time.Now().UTC()
	tr.TerminadoEn = &ahora
	a.trabajos[trabajoID] = tr
	return true, false, nil
}

func (a *almacenTrabajosFalsoV2) RegistrarEventoTrabajo(_ context.Context, trabajoID, tipo, datosJSON string) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seqEv++
	ev := modelos.EventoTrabajo{
		ID:        a.seqEv,
		TrabajoID: trabajoID,
		Tipo:      tipo,
		Datos:     json.RawMessage(datosJSON),
		CreadoEn:  time.Now().UTC(),
	}
	a.eventos[trabajoID] = append(a.eventos[trabajoID], ev)
	if tr, ok := a.trabajos[trabajoID]; ok {
		tr.TotalEventos++
		a.trabajos[trabajoID] = tr
	}
	return a.seqEv, nil
}

func (a *almacenTrabajosFalsoV2) EventosTrabajoDesde(_ context.Context, trabajoID string, desdeID int64, limite int) ([]modelos.EventoTrabajo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var res []modelos.EventoTrabajo
	for _, ev := range a.eventos[trabajoID] {
		if ev.ID > desdeID {
			res = append(res, ev)
			if limite > 0 && len(res) >= limite {
				break
			}
		}
	}
	return res, nil
}

type fuenteOfertasPausableV2 struct {
	ofertasFalsas
	ofertas []modelos.OfertaLaboral
	liberar chan struct{}
}

func (f *fuenteOfertasPausableV2) ObtenerOfertasActivas(_ context.Context) ([]modelos.OfertaLaboral, error) {
	return f.ofertas, nil
}

func (f *fuenteOfertasPausableV2) ObtenerCandidatosStream(ctx context.Context, _ string, _ int, alDescubrir func(*modelos.Candidato)) error {
	if f.liberar != nil {
		select {
		case <-f.liberar:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	alDescubrir(&modelos.Candidato{Indice: 1, Nombre: "Carlos Gómez", URLDetalle: "https://ct/cand/1"})
	return nil
}

func (f *fuenteOfertasPausableV2) ExtraerDetalleCandidato(_ context.Context, c *modelos.Candidato, _ string) error {
	c.Cedula = "9001001"
	c.Capturas = map[string]string{"perfil": "perfil.jpg"}
	return nil
}

func validadoresRapidosV2() orquestador.Validadores {
	return orquestador.Validadores{
		Runt: func(_ context.Context, c *modelos.Candidato) error {
			c.ResultadoRunt = &modelos.ResultadoRunt{
				Estado: "INSCRITO_ACTIVO", Inscrito: true, FechaInscripcion: "2015-01-01",
				Licencias: []modelos.LicenciaRunt{{Estado: "ACTIVA", Categorias: []string{"C2"}}},
			}
			return nil
		},
		Simit: func(_ context.Context, c *modelos.Candidato) error {
			c.ResultadoSimit = &modelos.ResultadoSimit{Estado: "OK", PazYSalvo: true, TotalDeuda: "$ 0"}
			return nil
		},
		Adres: func(_ context.Context, c *modelos.Candidato) error {
			c.ResultadoAdres = &modelos.ResultadoAdres{Estado: "OK", EPS: "SURA", EstadoAfiliacion: "ACTIVO"}
			return nil
		},
	}
}

func TestAnalisisV2IdempotenciaConflicto409YReplaySSE(t *testing.T) {
	cfg := &configuracion.Configuracion{
		DirectorioDescargas: t.TempDir(),
		UsuarioComputrabajo: "reclutador@empresa.com",
		ClaveComputrabajo:   "secreta",
		EPSAutorizadas:      []string{"SURA"},
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()
	ctrl.ConPoliticaAcceso(politicaPermisivaPrueba{}) // prueba el análisis, no las ventanas

	liberar := make(chan struct{})
	ctrl.fabricaOfertas = func(int) FuenteOfertas {
		return &fuenteOfertasPausableV2{
			ofertas: []modelos.OfertaLaboral{
				{ID: "vac-op-1", Titulo: "Operador bus 1", URLCandidatos: "https://ct/1"},
				{ID: "vac-op-2", Titulo: "Operador bus 2", URLCandidatos: "https://ct/2"},
			},
			liberar: liberar,
		}
	}
	ctrl.fabricaAnalizador = func(fuente orquestador.FuenteCandidatos, opts orquestador.OpcionesAnalisis, rep orquestador.Reportero) *orquestador.Analizador {
		opts.Antecedentes = false
		opts.Sarlaft = false
		opts.Ofac = false
		return orquestador.NuevoAnalizadorConValidadores(cfg, fuente, opts, rep, validadoresRapidosV2())
	}

	dbFalsa := nuevoAlmacenTrabajosFalsoV2([]modelos.VacanteCatalogo{
		{ID: "vac-op-1", IDClave: "vac-op-1", Slug: "operador-bus-1", Titulo: "Operador bus 1", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/1"},
		{ID: "vac-op-2", IDClave: "vac-op-2", Slug: "operador-bus-2", Titulo: "Operador bus 2", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/2"},
	})
	ctrl.ConfigurarAdaptadoresV2(dbFalsa)

	srv := &ServidorWeb{controlador: ctrl}
	h := srv.rutas()

	// 1. Iniciar análisis -> 201 Created.
	cuerpoReq := bytes.NewBufferString(`{"clave_idempotencia":"idem-123","limite":5}`)
	req1 := httptest.NewRequest(http.MethodPost, "/api/v2/vacantes/vac-op-1/analisis", cuerpoReq)
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("primer POST análisis código = %d; quería 201 (%s)", rec1.Code, rec1.Body.String())
	}
	var resp1 RespuestaInicioAnalisisV2
	if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if !resp1.Creado || resp1.Job.ID == "" {
		t.Fatalf("respuesta inesperada en creación: %+v", resp1)
	}

	// 2. Repetir misma vacante o clave_idempotencia mientras sigue activo -> 200 OK idempotente.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v2/vacantes/vac-op-1/analisis", bytes.NewBufferString(`{"clave_idempotencia":"idem-123"}`))
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("segundo POST idempotente código = %d; quería 200 (%s)", rec2.Code, rec2.Body.String())
	}
	var resp2 RespuestaInicioAnalisisV2
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if resp2.Creado || resp2.Job.ID != resp1.Job.ID {
		t.Fatalf("idempotencia rota: %+v vs %+v", resp2, resp1)
	}

	// 3. Otra vacante mientras vac-op-1 sigue en curso -> 409 Conflict con job_activo.
	reqConf := httptest.NewRequest(http.MethodPost, "/api/v2/vacantes/vac-op-2/analisis", bytes.NewBufferString(`{}`))
	recConf := httptest.NewRecorder()
	h.ServeHTTP(recConf, reqConf)
	if recConf.Code != http.StatusConflict {
		t.Fatalf("POST otra vacante en curso código = %d; quería 409 (%s)", recConf.Code, recConf.Body.String())
	}

	// 4. Liberar fuente para que el job termine y verificar stream SSE con Last-Event-ID.
	close(liberar)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		reqJob := httptest.NewRequest(http.MethodGet, "/api/v2/jobs/"+resp1.Job.ID, nil)
		recJob := httptest.NewRecorder()
		h.ServeHTTP(recJob, reqJob)
		var j JobAnalisisV2
		_ = json.Unmarshal(recJob.Body.Bytes(), &j)
		if j.Estado == "completado" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// 5. Con Last-Event-ID: 1 -> devuelve replay SSE desde eventos_trabajo sin crear otro job.
	reqReplay := httptest.NewRequest(http.MethodGet, "/api/v2/jobs/"+resp1.Job.ID+"/eventos", nil)
	reqReplay.Header.Set("Last-Event-ID", "1")
	recReplay := httptest.NewRecorder()
	h.ServeHTTP(recReplay, reqReplay)
	if recReplay.Code != http.StatusOK {
		t.Fatalf("replay SSE con Last-Event-ID=1 código = %d; quería 200", recReplay.Code)
	}
	if !strings.Contains(recReplay.Body.String(), "event: job.completado") {
		t.Errorf("replay SSE no incluyó job.completado: %s", recReplay.Body.String())
	}

	// 6. Con Last-Event-ID igual al último evento de un job ya terminado -> 204 No Content.
	req204 := httptest.NewRequest(http.MethodGet, "/api/v2/jobs/"+resp1.Job.ID+"/eventos", nil)
	req204.Header.Set("Last-Event-ID", "999")
	rec204 := httptest.NewRecorder()
	h.ServeHTTP(rec204, req204)
	if rec204.Code != http.StatusNoContent {
		t.Errorf("GET eventos de job terminado al día código = %d; quería 204", rec204.Code)
	}

	// 7. DELETE de job ya terminado -> 409 Conflict.
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v2/jobs/"+resp1.Job.ID, nil)
	recDel := httptest.NewRecorder()
	h.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusConflict {
		t.Errorf("DELETE de job terminado código = %d; quería 409", recDel.Code)
	}
}

func TestAnalisisGrupoV2ColaOrdenadaEnBackend(t *testing.T) {
	cfg := &configuracion.Configuracion{
		DirectorioDescargas: t.TempDir(),
		UsuarioComputrabajo: "reclutador@empresa.com",
		ClaveComputrabajo:   "secreta",
		EPSAutorizadas:      []string{"SURA"},
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()
	ctrl.ConPoliticaAcceso(politicaPermisivaPrueba{}) // prueba el análisis, no las ventanas

	ctrl.fabricaOfertas = func(int) FuenteOfertas {
		return &fuenteOfertasPausableV2{
			ofertas: []modelos.OfertaLaboral{
				{ID: "vac-op-1", Titulo: "Operador bus 1", URLCandidatos: "https://ct/1"},
				{ID: "vac-op-2", Titulo: "Conductor bus 2", URLCandidatos: "https://ct/2"},
			},
		}
	}
	ctrl.fabricaAnalizador = func(fuente orquestador.FuenteCandidatos, opts orquestador.OpcionesAnalisis, rep orquestador.Reportero) *orquestador.Analizador {
		opts.Antecedentes = false
		opts.Sarlaft = false
		opts.Ofac = false
		return orquestador.NuevoAnalizadorConValidadores(cfg, fuente, opts, rep, validadoresRapidosV2())
	}

	dbFalsa := nuevoAlmacenTrabajosFalsoV2([]modelos.VacanteCatalogo{
		{ID: "vac-op-1", IDClave: "vac-op-1", Slug: "operador-bus-1", Titulo: "Operador bus 1", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/1"},
		{ID: "vac-op-2", IDClave: "vac-op-2", Slug: "conductor-bus-2", Titulo: "Conductor bus 2", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/2"},
	})
	ctrl.ConfigurarAdaptadoresV2(dbFalsa)

	srv := &ServidorWeb{controlador: ctrl}
	h := srv.rutas()

	req := httptest.NewRequest(http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", bytes.NewBufferString(`{"limite":2}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST análisis grupo código = %d; quería 201 (%s)", rec.Code, rec.Body.String())
	}
	var resp RespuestaInicioAnalisisGrupoV2
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if resp.Job.OfertaID != "vac-op-1" || len(resp.PendientesOfertas) != 1 || resp.PendientesOfertas[0] != "vac-op-2" {
		t.Fatalf("respuesta de cola de grupo inesperada: %+v", resp)
	}

	// Esperar a que la cola ejecute también el segundo miembro ("correo").
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		lista, _ := dbFalsa.ListarTrabajosAnalisis(context.Background(), "completado", 10)
		if len(lista) >= 2 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	lista, _ := dbFalsa.ListarTrabajosAnalisis(context.Background(), "", 10)
	t.Fatalf("se esperaban 2 jobs completados de la cola del grupo; hay: %+v", lista)
}

func TestCambiosV2Buffer256YResyncRequeridoYCorsPUT(t *testing.T) {
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	defer ctrl.Detener()
	ctrl.ConPoliticaAcceso(politicaPermisivaPrueba{}) // prueba el análisis, no las ventanas

	// 1. Verificar que el buffer del difusor es 256 y marca desbordado al superar 256 eventos.
	sub, cerrar := ctrl.cambios.suscribirConResync()
	defer cerrar()
	if cap(sub.ch) != bufferSuscriptorCambios {
		t.Fatalf("capacidad del canal de cambios = %d; quería %d", cap(sub.ch), bufferSuscriptorCambios)
	}
	for i := 0; i < bufferSuscriptorCambios+10; i++ {
		ctrl.cambios.Emitir("candidatos:"+strconv.Itoa(i), map[string]int{"i": i})
	}
	if !sub.desbordado.Load() {
		t.Fatal("se esperaba bandera desbordado=true tras llenar los 256 mensajes del buffer")
	}

	// Probar que el stream /api/v2/cambios funciona y CORS incluye PUT.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(conCORS((&ServidorWeb{controlador: ctrl}).rutas()))
	defer srv.Close()

	// Preflight CORS debe incluir PUT.
	reqOpt, _ := http.NewRequest(http.MethodOptions, srv.URL+"/api/v2/vacantes", nil)
	reqOpt.Header.Set("Origin", "http://localhost:5173")
	resOpt, err := http.DefaultClient.Do(reqOpt)
	if err != nil {
		t.Fatalf("error en OPTIONS: %v", err)
	}
	resOpt.Body.Close()
	if !strings.Contains(resOpt.Header.Get("Access-Control-Allow-Methods"), "PUT") {
		t.Errorf("Access-Control-Allow-Methods = %q; debe incluir PUT", resOpt.Header.Get("Access-Control-Allow-Methods"))
	}

	reqSSE, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v2/cambios", nil)
	resSSE, err := http.DefaultClient.Do(reqSSE)
	if err != nil {
		t.Fatalf("error conectando a /api/v2/cambios: %v", err)
	}
	defer resSSE.Body.Close()

	lector := bufio.NewReader(resSSE.Body)
	_, _ = lector.ReadString('\n')
	_, _ = lector.ReadString('\n')

	ctrl.cambios.Publicar("vacantes")
	lineaEv, err := lector.ReadString('\n')
	if err != nil || !strings.Contains(lineaEv, "event: cambio") {
		t.Fatalf("se esperaba event: cambio; llegó %q (%v)", lineaEv, err)
	}
}
