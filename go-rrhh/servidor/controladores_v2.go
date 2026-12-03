package servidor

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-rrhh/modelos"
)

// ControladoresV2 expone los endpoints HTTP y SSE de /api/v2/* delegando en servicios SOLID.
type ControladoresV2 struct {
	vacantes       *ServicioVacantes
	sincronizacion *ServicioSincronizacion
	candidatos     *ServicioCandidatos
	analisis       *ServicioAnalisis
	usuarioActual  func(r *http.Request) string
	ctxServidor    context.Context
}

// NuevoControladoresV2 instancia los controladores HTTP/SSE v2.
func NuevoControladoresV2(
	vacantes *ServicioVacantes,
	sincronizacion *ServicioSincronizacion,
	candidatos *ServicioCandidatos,
	analisis *ServicioAnalisis,
	usuarioActual func(r *http.Request) string,
	ctxServidor context.Context,
) *ControladoresV2 {
	if ctxServidor == nil {
		ctxServidor = context.Background()
	}
	return &ControladoresV2{
		vacantes:       vacantes,
		sincronizacion: sincronizacion,
		candidatos:     candidatos,
		analisis:       analisis,
		usuarioActual:  usuarioActual,
		ctxServidor:    ctxServidor,
	}
}

func responderErrorV2(w http.ResponseWriter, codigoHTTP int, codigoNegocio, mensaje string, detalles any) {
	ResponderJSON(w, codigoHTTP, CuerpoErrorV2{
		Error: DetalleErrorV2{
			Codigo:   codigoNegocio,
			Mensaje:  mensaje,
			Detalles: detalles,
		},
	})
}

func traducirErrorV2(w http.ResponseWriter, err error) {
	var errConf ErrorConflictoJob
	var fuera *ErrFueraDeVentanaComputrabajo
	var enfriada *ErrCuentaEnEnfriamiento
	switch {
	case errors.As(err, &fuera):
		// 423 Locked: Computrabajo solo corre en las ventanas programadas y no admite disparo manual.
		responderErrorV2(w, http.StatusLocked, "FUERA_DE_VENTANA_COMPUTRABAJO", fuera.Error(), fuera)
	case errors.As(err, &enfriada):
		// 423 Locked: la cuenta sigue detenida tras una verificación hasta la hora indicada.
		responderErrorV2(w, http.StatusLocked, "CUENTA_EN_ENFRIAMIENTO", enfriada.Error(), enfriada)
	case errors.As(err, &errConf):
		responderErrorV2(w, http.StatusConflict, "CONFLICTO_JOB_ACTIVO", errConf.Error(), map[string]any{
			"job_activo": errConf.JobActivo,
		})
	case errors.Is(err, ErrConflictoJobActivo):
		responderErrorV2(w, http.StatusConflict, "CONFLICTO_JOB_ACTIVO", err.Error(), nil)
	case errors.Is(err, ErrConflictoJobTerminado):
		responderErrorV2(w, http.StatusConflict, "CONFLICTO_JOB_TERMINADO", err.Error(), nil)
	case errors.Is(err, ErrNoEncontrado):
		responderErrorV2(w, http.StatusNotFound, "NO_ENCONTRADO", err.Error(), nil)
	case errors.Is(err, ErrParametro), errors.Is(err, ErrFiltroInvalid):
		responderErrorV2(w, http.StatusBadRequest, "PARAMETRO_INVALIDO", err.Error(), nil)
	case errors.Is(err, ErrReglaNegocio):
		responderErrorV2(w, http.StatusUnprocessableEntity, "REGLA_NEGOCIO", err.Error(), nil)
	case errors.Is(err, ErrComputrabajoDesactivado):
		responderErrorV2(w, http.StatusServiceUnavailable, "COMPUTRABAJO_DESACTIVADO", err.Error(), nil)
	case errors.Is(err, ErrCredencialesNoConfiguradas):
		responderErrorV2(w, http.StatusServiceUnavailable, "CREDENCIALES_NO_CONFIGURADAS", err.Error(), nil)
	case errors.Is(err, ErrBaseNoDisponible), errors.Is(err, sql.ErrConnDone), errors.Is(err, driver.ErrBadConn):
		log.Printf("[!] Base de datos no disponible en API v2: %v", err)
		responderErrorV2(w, http.StatusServiceUnavailable, "BASE_DATOS_NO_DISPONIBLE", "La base de datos no está disponible", nil)
	case errors.Is(err, context.DeadlineExceeded):
		responderErrorV2(w, http.StatusGatewayTimeout, "TIEMPO_EXCEDIDO", "La operación tardó demasiado en responder", nil)
	default:
		if codigo, msg := traducirErrorComputrabajo(err); codigo != 0 && strings.Contains(strings.ToLower(err.Error()), "computrabajo") {
			responderErrorV2(w, codigo, "ERROR_PORTAL", msg, nil)
			return
		}
		log.Printf("[!] Error interno en API v2: %v", err)
		responderErrorV2(w, http.StatusInternalServerError, "ERROR_INTERNO", "Error interno al procesar la solicitud", nil)
	}
}

func parsearBooleanoQuery(valor string, defecto bool) (bool, error) {
	v := strings.ToLower(strings.TrimSpace(valor))
	switch v {
	case "":
		return defecto, nil
	case "1", "true", "si", "sí":
		return true, nil
	case "0", "false", "no":
		return false, nil
	default:
		return false, fmt.Errorf("%w: valor booleano inválido %q", ErrParametro, valor)
	}
}

func parsearConsultaCandidatos(r *http.Request, deduplicarDefecto bool, usuario string) (modelos.ConsultaCandidatos, error) {
	q := r.URL.Query()
	dedup, err := parsearBooleanoQuery(q.Get("deduplicar_persona"), deduplicarDefecto)
	if err != nil {
		return modelos.ConsultaCandidatos{}, err
	}
	incluirCV, err := parsearBooleanoQuery(q.Get("incluir_cv"), false)
	if err != nil {
		return modelos.ConsultaCandidatos{}, err
	}

	limite := 0
	if raw := strings.TrimSpace(q.Get("limite")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return modelos.ConsultaCandidatos{}, fmt.Errorf("%w: limite debe ser un entero > 0", ErrParametro)
		}
		limite = n
	}

	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return modelos.ConsultaCandidatos{}, fmt.Errorf("%w: offset debe ser un entero >= 0", ErrParametro)
		}
		offset = n
	}

	return modelos.ConsultaCandidatos{
		Filtro:            q.Get("filtro"),
		DeduplicarPersona: dedup,
		Busqueda:          q.Get("busqueda"),
		Orden:             q.Get("orden"),
		Limite:            limite,
		Offset:            offset,
		IncluirCV:         incluirCV,
		Visto:             q.Get("visto"),
		Comunicado:        q.Get("comunicado"),
		UsuarioID:         usuario,
	}, nil
}

// ManejarCatalogoVacantes sirve GET /api/v2/vacantes con lectura directa MySQL y soporte ETag/304.
func (v *ControladoresV2) ManejarCatalogoVacantes(w http.ResponseWriter, r *http.Request) {
	if v.vacantes == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "BASE_DATOS_NO_DISPONIBLE", "Servicio de catálogo no disponible", nil)
		return
	}
	incluirExcluidas, err := parsearBooleanoQuery(r.URL.Query().Get("incluir_excluidas"), false)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	resp, err := v.vacantes.ObtenerCatalogo(r.Context(), incluirExcluidas, r.URL.Query().Get("origen"))
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	ResponderJSONConETag(w, r, resp)
}

// ManejarResumenGrupo sirve GET /api/v2/grupos/{slug}/resumen y /kpis.
func (v *ControladoresV2) ManejarResumenGrupo(w http.ResponseWriter, r *http.Request) {
	if v.vacantes == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "BASE_DATOS_NO_DISPONIBLE", "Servicio de catálogo no disponible", nil)
		return
	}
	resp, err := v.vacantes.ObtenerResumenGrupo(r.Context(), r.PathValue("slug"))
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	ResponderJSONConETag(w, r, resp)
}

// ManejarCandidatosGrupo sirve GET /api/v2/grupos/{slug}/candidatos paginado y deduplicado.
func (v *ControladoresV2) ManejarCandidatosGrupo(w http.ResponseWriter, r *http.Request) {
	if v.candidatos == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "BASE_DATOS_NO_DISPONIBLE", "Servicio de candidatos no disponible", nil)
		return
	}
	consulta, err := parsearConsultaCandidatos(r, true, v.usuarioDe(r))
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	resp, err := v.candidatos.ListarPorGrupo(r.Context(), r.PathValue("slug"), consulta)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(resp.Paginacion.Total))
	ResponderJSONConETag(w, r, resp)
}

// ManejarCandidatosVacante sirve GET /api/v2/vacantes/{id}/candidatos paginado.
func (v *ControladoresV2) ManejarCandidatosVacante(w http.ResponseWriter, r *http.Request) {
	if v.candidatos == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "BASE_DATOS_NO_DISPONIBLE", "Servicio de candidatos no disponible", nil)
		return
	}
	consulta, err := parsearConsultaCandidatos(r, false, v.usuarioDe(r))
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	resp, err := v.candidatos.ListarPorVacante(r.Context(), r.PathValue("id"), consulta)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(resp.Paginacion.Total))
	ResponderJSONConETag(w, r, resp)
}

// ManejarCandidatosTransversales sirve GET /api/v2/candidatos para vistas transversales paginadas.
func (v *ControladoresV2) ManejarCandidatosTransversales(w http.ResponseWriter, r *http.Request) {
	if v.candidatos == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "BASE_DATOS_NO_DISPONIBLE", "Servicio de candidatos no disponible", nil)
		return
	}
	consulta, err := parsearConsultaCandidatos(r, false, v.usuarioDe(r))
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	resp, err := v.candidatos.ListarTransversales(r.Context(), consulta)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(resp.Paginacion.Total))
	ResponderJSONConETag(w, r, resp)
}

// ManejarPostulacionPorID sirve GET /api/v2/postulaciones/{id} para recarga directa de detalle.
func (v *ControladoresV2) ManejarPostulacionPorID(w http.ResponseWriter, r *http.Request) {
	if v.candidatos == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "BASE_DATOS_NO_DISPONIBLE", "Servicio de candidatos no disponible", nil)
		return
	}
	incluirCV, err := parsearBooleanoQuery(r.URL.Query().Get("incluir_cv"), false)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	cand, err := v.candidatos.ObtenerPorIdentificador(r.Context(), r.PathValue("id"), incluirCV)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	ResponderJSONConETag(w, r, cand)
}

// ManejarSincronizarComputrabajo sirve POST /api/v2/computrabajo/sincronizar.
func (v *ControladoresV2) ManejarSincronizarComputrabajo(w http.ResponseWriter, r *http.Request) {
	if v.sincronizacion == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "ERROR_INTERNO", "Servicio de sincronización no disponible", nil)
		return
	}
	contar := true
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		var cuerpo struct {
			Contar *bool `json:"contar"`
		}
		err := json.NewDecoder(r.Body).Decode(&cuerpo)
		if err != nil && !errors.Is(err, io.EOF) {
			responderErrorV2(w, http.StatusBadRequest, "PARAMETRO_INVALIDO", "JSON de solicitud inválido", nil)
			return
		}
		if cuerpo.Contar != nil {
			contar = *cuerpo.Contar
		}
	}

	estado, iniciada, err := v.sincronizacion.Iniciar(contar)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	codigo := http.StatusOK
	if iniciada {
		codigo = http.StatusAccepted
	}
	ResponderJSON(w, codigo, estado)
}

// ManejarEstadoSincronizacion sirve GET /api/v2/computrabajo/sincronizacion/estado.
func (v *ControladoresV2) ManejarEstadoSincronizacion(w http.ResponseWriter, r *http.Request) {
	if v.sincronizacion == nil {
		ResponderJSON(w, http.StatusOK, modelos.EstadoSincronizacion{})
		return
	}
	ResponderJSON(w, http.StatusOK, v.sincronizacion.Estado())
}

func leerSolicitudAnalisisV2(w http.ResponseWriter, r *http.Request) (SolicitudIniciarAnalisisV2, error) {
	var req SolicitudIniciarAnalisisV2
	if r.Body == nil {
		return req, nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	err := json.NewDecoder(r.Body).Decode(&req)
	if errors.Is(err, io.EOF) {
		return req, nil
	}
	if err != nil {
		return req, fmt.Errorf("%w: JSON de solicitud inválido", ErrParametro)
	}
	return req, nil
}

// ManejarIniciarAnalisisVacante sirve POST /api/v2/vacantes/{id}/analisis de forma idempotente.
func (v *ControladoresV2) ManejarIniciarAnalisisVacante(w http.ResponseWriter, r *http.Request) {
	if v.analisis == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "ERROR_INTERNO", "Servicio de análisis no disponible", nil)
		return
	}
	req, err := leerSolicitudAnalisisV2(w, r)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	var usuario string
	if v.usuarioActual != nil {
		usuario = v.usuarioActual(r)
	}
	resp, err := v.analisis.IniciarAnalisisVacante(r.Context(), r.PathValue("id"), req, usuario)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	codigo := http.StatusOK
	if resp.Creado {
		codigo = http.StatusCreated
	}
	ResponderJSON(w, codigo, resp)
}

// ManejarIniciarAnalisisGrupo sirve POST /api/v2/grupos/{slug}/analisis con cola ordenada en backend.
func (v *ControladoresV2) ManejarIniciarAnalisisGrupo(w http.ResponseWriter, r *http.Request) {
	if v.analisis == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "ERROR_INTERNO", "Servicio de análisis no disponible", nil)
		return
	}
	req, err := leerSolicitudAnalisisV2(w, r)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	var usuario string
	if v.usuarioActual != nil {
		usuario = v.usuarioActual(r)
	}
	resp, err := v.analisis.IniciarAnalisisGrupo(r.Context(), r.PathValue("slug"), req, usuario)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	codigo := http.StatusOK
	if resp.Creado {
		codigo = http.StatusCreated
	}
	ResponderJSON(w, codigo, resp)
}

// ManejarListarJobs sirve GET /api/v2/jobs.
func (v *ControladoresV2) ManejarListarJobs(w http.ResponseWriter, r *http.Request) {
	if v.analisis == nil {
		ResponderJSON(w, http.StatusOK, []JobAnalisisV2{})
		return
	}
	q := r.URL.Query()
	limite := 20
	if raw := strings.TrimSpace(q.Get("limite")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			traducirErrorV2(w, fmt.Errorf("%w: limite debe ser > 0", ErrParametro))
			return
		}
		limite = n
	}
	lista, err := v.analisis.ListarJobs(r.Context(), strings.TrimSpace(q.Get("estado")), limite)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}

// ManejarObtenerJob sirve GET /api/v2/jobs/{id}.
func (v *ControladoresV2) ManejarObtenerJob(w http.ResponseWriter, r *http.Request) {
	if v.analisis == nil {
		responderErrorV2(w, http.StatusNotFound, "NO_ENCONTRADO", "análisis no encontrado", nil)
		return
	}
	job, err := v.analisis.ObtenerJob(r.Context(), r.PathValue("id"))
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	ResponderJSON(w, http.StatusOK, job)
}

// ManejarCancelarJob sirve DELETE /api/v2/jobs/{id}.
func (v *ControladoresV2) ManejarCancelarJob(w http.ResponseWriter, r *http.Request) {
	if v.analisis == nil {
		responderErrorV2(w, http.StatusNotFound, "NO_ENCONTRADO", "análisis no encontrado", nil)
		return
	}
	id := r.PathValue("id")
	if err := v.analisis.CancelarJob(r.Context(), id); err != nil {
		traducirErrorV2(w, err)
		return
	}
	ResponderJSON(w, http.StatusAccepted, map[string]string{
		"id":     id,
		"estado": "cancelando",
	})
}

func ultimoEventoID64(r *http.Request) int64 {
	valor := r.Header.Get("Last-Event-ID")
	if valor == "" {
		valor = r.URL.Query().Get("desde")
	}
	n, err := strconv.ParseInt(strings.TrimSpace(valor), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// ManejarEventosJob sirve GET /api/v2/jobs/{id}/eventos en modo solo lectura SSE.
func (v *ControladoresV2) ManejarEventosJob(w http.ResponseWriter, r *http.Request) {
	if v.analisis == nil {
		responderErrorV2(w, http.StatusNotFound, "NO_ENCONTRADO", "análisis no encontrado", nil)
		return
	}
	id := r.PathValue("id")
	ultimo := ultimoEventoID64(r)

	pendientes, terminado, vivo, err := v.analisis.EstadoYEventosDesde(r.Context(), id, ultimo)
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	if terminado && len(pendientes) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	cab := w.Header()
	cab.Set("Content-Type", "text/event-stream; charset=utf-8")
	cab.Set("Cache-Control", "no-cache, no-transform")
	cab.Set("Connection", "keep-alive")
	cab.Set("X-Accel-Buffering", "no")
	cab.Set("X-Job-ID", id)
	cab.Set("Access-Control-Expose-Headers", "X-Job-ID, X-Total-Count, Content-Disposition")
	w.WriteHeader(http.StatusOK)

	if _, err := fmt.Fprint(w, "retry: 3000\n\n"); err != nil || rc.Flush() != nil {
		return
	}

	var avisos <-chan struct{}
	if vivo != nil {
		ch, desuscribir := vivo.suscribir()
		defer desuscribir()
		avisos = ch
	}
	ping := time.NewTicker(intervaloPing)
	defer ping.Stop()
	sondeoBD := time.NewTicker(500 * time.Millisecond)
	defer sondeoBD.Stop()

	marcado := false
	primeraVuelta := true
	for {
		if !primeraVuelta {
			pendientes, terminado, _, err = v.analisis.EstadoYEventosDesde(r.Context(), id, ultimo)
			if err != nil {
				return
			}
		}
		primeraVuelta = false

		for _, ev := range pendientes {
			if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.id, ev.tipo, ev.datos); err != nil {
				return
			}
			ultimo = ev.id
		}
		if !marcado && len(pendientes) > 0 && !terminado {
			marcado = true
			if _, err := fmt.Fprint(w, "event: repeticion.fin\ndata: {}\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		} else if len(pendientes) > 0 && rc.Flush() != nil {
			return
		}
		if terminado && len(pendientes) == 0 {
			return
		}
		if len(pendientes) > 0 {
			continue
		}

		select {
		case <-avisos:
		case <-sondeoBD.C:
			if avisos != nil {
				continue
			}
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case <-r.Context().Done():
			return
		case <-v.ctxServidor.Done():
			return
		}
	}
}
