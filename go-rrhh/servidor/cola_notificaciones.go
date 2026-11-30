package servidor

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"go-rrhh/almacen"
	"go-rrhh/notificaciones"
)

// colaNotificacionesBase la implementa almacen.Almacen (almacen/cola_notificaciones.go, migración 038).
type colaNotificacionesBase interface {
	EncolarNotificacion(ctx context.Context, postulacionID, tipo string, desde time.Time) error
	CancelarNotificacionesPendientes(ctx context.Context, postulacionID string) error
	EncolarNotificacionesFaltantes(ctx context.Context, desde time.Time) (int, error)
	ReclamarNotificaciones(ctx context.Context, limite int) ([]almacen.TrabajoNotificacion, error)
	ConfirmarNotificacion(ctx context.Context, t almacen.TrabajoNotificacion, fecha, hora string, modoPrueba bool) error
	ReprogramarNotificacion(ctx context.Context, t almacen.TrabajoNotificacion, intentos int, proximo time.Time, motivo string) error
	FallarNotificacion(ctx context.Context, t almacen.TrabajoNotificacion, intentos int, motivo string) error
	EstadosNotificaciones(ctx context.Context, postulacionID string) (map[string]almacen.EstadoNotificacion, error)
	ReintentarNotificacion(ctx context.Context, postulacionID, tipo string) (bool, error)
}

const (
	// esperaSinDiaAgenda es lo que espera una firma cuando la agenda de contratos no tiene un día habilitado.
	esperaSinDiaAgenda = time.Hour
	// maxEsperaSinDiaAgenda: pasado este tiempo desde que se encoló sin día habilitado, queda 'fallido' (RRHH decide).
	maxEsperaSinDiaAgenda = 7 * 24 * time.Hour
	// ventanaBarridoNotificaciones: el barrido solo encola validaciones SST guardadas en las últimas 24 h.
	// shortcut: no rescata a quien se perdió el encolado hace más de un día (evita mensajes masivos al histórico al desplegar).
	ventanaBarridoNotificaciones = 24 * time.Hour
)

var (
	// errSinDiaAgenda es transitorio: la firma se reprograma sin gastar intento.
	errSinDiaAgenda      = errors.New("no hay un día habilitado en la agenda de firma de contrato")
	errCanceladoCola     = fmt.Errorf("%w: la validación SST ya no está aceptada", errExamenesPermanente)
	avisoColaNotifSinTbl sync.Once
)

// categoriaCola es lo único que se guarda de un fallo; el detalle va solo al log.
func categoriaCola(err error) string {
	switch {
	case errors.Is(err, errSinDiaAgenda):
		return "sin_dia_agenda"
	case errors.Is(err, errCanceladoCola):
		return "cancelado"
	}
	return categoriaExamenes(err)
}

func (c *ControladorRRHH) registrarErrorColaNotif(err error) {
	switch {
	case err == nil:
	case errors.Is(err, almacen.ErrColaNotificacionesPendiente):
		avisoColaNotifSinTbl.Do(func() { log.Printf("[!] Cola de notificaciones SST: %v", err) })
	default:
		log.Printf("[!] Cola de notificaciones SST: %v", err)
	}
}

// sincronizarColaNotificaciones encola los documentos (aceptado 'si') o cancela lo pendiente ('no').
// Mejor esfuerzo: nunca falla el guardado de la validación.
func (c *ControladorRRHH) sincronizarColaNotificaciones(ctx context.Context, postulacionID, aceptado string) {
	if c.colaNotif == nil {
		return
	}
	var err error
	if aceptado == "si" {
		err = c.colaNotif.EncolarNotificacion(ctx, postulacionID, almacen.NotifDocumentos, time.Now())
	} else {
		err = c.colaNotif.CancelarNotificacionesPendientes(ctx, postulacionID)
	}
	c.registrarErrorColaNotif(err)
	if err != nil || aceptado != "si" {
		return
	}
	// Si los documentos ya salieron, la firma (quizá cancelada antes) se reencola; el upsert revive solo la cancelada.
	if est, e := c.colaNotif.EstadosNotificaciones(ctx, postulacionID); e == nil && est[almacen.NotifDocumentos].Estado == "enviado" {
		c.registrarErrorColaNotif(c.colaNotif.EncolarNotificacion(ctx, postulacionID, almacen.NotifFirma, time.Now().Add(almacen.SeparacionFirma)))
	}
}

// hayDiaAgenda devuelve errSinDiaAgenda si la agenda de contratos no tiene día habilitado desde mañana; cualquier otro
// error se ignora (lo vuelve a ver el envío). Se consulta antes de gastar el turno de ritmo.
func (c *ControladorRRHH) hayDiaAgenda(ctx context.Context, ahora time.Time) error {
	if c.agenda == nil {
		return nil
	}
	_, err := c.agenda.SiguienteDiaContrato(ctx, ahora.In(zonaColombia()).AddDate(0, 0, 1).Format("2006-01-02"))
	if errors.Is(err, almacen.ErrSinDiaContrato) {
		return errSinDiaAgenda
	}
	return nil
}

// sstSigueAceptado relee la validación SST; errCanceladoCola si ya no es 'si'.
func (c *ControladorRRHH) sstSigueAceptado(ctx context.Context, postulacionID string) error {
	if c.validacionSST == nil {
		return errors.New("no hay base de datos para leer la validación SST")
	}
	v, err := c.validacionSST.ValidacionSSTDe(ctx, postulacionID)
	if err != nil {
		return err
	}
	if v.Aceptado != "si" {
		return errCanceladoCola
	}
	return nil
}

// enviarDocumentosCola envía la plantilla de carga de documentos (igual que ManejarSolicitarDocumentos).
func (c *ControladorRRHH) enviarDocumentosCola(ctx context.Context, postulacionID string, _ time.Time) (fecha, hora string, prueba bool, err error) {
	if err = c.sstSigueAceptado(ctx, postulacionID); err != nil {
		return
	}
	destino, prueba, err := c.destinoExamenesCola(ctx, postulacionID)
	if err != nil {
		return "", "", false, err
	}
	return "", "", prueba, c.whatsapp.Enviar(ctx, notificaciones.Mensaje{
		Destino:          destino,
		Plantilla:        plantillaCargarDocumentos,
		Idioma:           "es",
		ImagenEncabezado: imagenDocumentos,
		SufijoBotonURL:   "?usuario=" + postulacionID,
	})
}

// enviarFirmaCola envía la citación a firma de contrato (igual que ManejarNotificarFirmaContrato) con el día de la
// agenda calculado en este momento, y la anota en el calendario.
func (c *ControladorRRHH) enviarFirmaCola(ctx context.Context, postulacionID string, ahora time.Time) (fecha, hora string, prueba bool, err error) {
	if err = c.sstSigueAceptado(ctx, postulacionID); err != nil {
		return
	}
	if c.colaNotif == nil || c.trabajos == nil || c.agenda == nil {
		return "", "", false, errors.New("no hay base de datos para leer la agenda o a la persona")
	}
	est, err := c.colaNotif.EstadosNotificaciones(ctx, postulacionID)
	if err != nil {
		return "", "", false, err
	}
	if est[almacen.NotifDocumentos].Estado != "enviado" {
		return "", "", false, errCanceladoCola
	}
	_, cand, err := c.trabajos.CandidatoPorPostulacion(ctx, postulacionID)
	if err != nil {
		return "", "", false, err
	}
	if cand == nil {
		return "", "", false, fmt.Errorf("%w: no se encontró a la persona", errExamenesPermanente)
	}
	zona := zonaColombia()
	dia, err := c.agenda.SiguienteDiaContrato(ctx, ahora.In(zona).AddDate(0, 0, 1).Format("2006-01-02"))
	if errors.Is(err, almacen.ErrSinDiaContrato) {
		return "", "", false, errSinDiaAgenda
	}
	if err != nil {
		return "", "", false, err
	}
	fechaDia, errFecha := time.ParseInLocation("2006-01-02", dia.Fecha, zona)
	horaDia, errHora := time.Parse("15:04", dia.Hora)
	if errFecha != nil || errHora != nil {
		return "", "", false, errors.New("día de firma de contrato con formato inesperado")
	}
	destino, prueba, err := c.destinoExamenesCola(ctx, postulacionID)
	if err != nil {
		return "", "", false, err
	}
	fecha, hora = textoFechaConDia(fechaDia), horaDia.Format("03:04PM")
	err = c.whatsapp.Enviar(ctx, notificaciones.Mensaje{
		Destino:   destino,
		Plantilla: plantillaFirmarContrato,
		Idioma:    "es",
		Variables: map[string]string{
			"nombre_candidato":     cand.Nombre,
			"fecha_firmar_contrao": fecha,
			"hora_firmar_contrato": hora,
		},
	})
	if err != nil {
		return "", "", false, err
	}
	// El mensaje ya salió: si no se anota en el calendario no se marca como fallido (evita reenviarlo).
	if c.citadosContrato != nil {
		if e := c.citadosContrato.RegistrarCitacionContrato(ctx, postulacionID, dia.Fecha, dia.Hora); e != nil {
			log.Printf("[!] Cola de notificaciones SST: no se pudo registrar la citación en el calendario: %v", e)
		}
	}
	return fecha, hora, prueba, nil
}

// trabajadorCola es el worker de la cadena SST. Reutiliza del de exámenes la ventana horaria, el ritmo mínimo entre
// mensajes y la espera; solo cambia la cola y el envío, que se elige por tipo.
type trabajadorCola struct {
	*trabajadorExamenes // zona, ahora, esperar, ritmo, concurrencia, lote, cadaBarrido, espaciar, dentroDeVentana, hastaVentana
	cola                colaNotificacionesBase
	hayAgenda           func(ctx context.Context, ahora time.Time) error // firma: chequeo previo de la agenda; nil = sin chequeo
	enviar              map[string]func(ctx context.Context, postulacionID string, ahora time.Time) (fecha, hora string, prueba bool, err error)

	ultimoBarrido  time.Time
	avisado        bool
	avisadoBarrido bool
}

func nuevoTrabajadorCola(c *ControladorRRHH) *trabajadorCola {
	return &trabajadorCola{
		trabajadorExamenes: c.trabajadorRitmo(), // misma instancia que la cola de exámenes: ritmo ≥1 s compartido
		cola:               c.colaNotif,
		hayAgenda:          c.hayDiaAgenda,
		enviar:             map[string]func(context.Context, string, time.Time) (string, string, bool, error){almacen.NotifDocumentos: c.enviarDocumentosCola, almacen.NotifFirma: c.enviarFirmaCola},
	}
}

// paso hace una ronda (barrido, reclamo y envío) y devuelve cuánto esperar antes de la siguiente.
func (w *trabajadorCola) paso(ctx context.Context) time.Duration {
	ahora := w.ahora()
	if ahora.Sub(w.ultimoBarrido) >= w.cadaBarrido {
		w.ultimoBarrido = ahora
		n, err := w.cola.EncolarNotificacionesFaltantes(ctx, ahora.Add(-ventanaBarridoNotificaciones))
		if errors.Is(err, almacen.ErrColaNotificacionesPendiente) {
			if !w.avisado {
				w.avisado = true
				log.Printf("[!] Cola de notificaciones SST apagada hasta aplicar la migración 038: %v", err)
			}
			return 5 * time.Minute
		} else if err != nil {
			// P. ej. falta validaciones_sst o citaciones_contrato: se omite el barrido y el envío sigue; se avisa una sola vez.
			if !w.avisadoBarrido {
				w.avisadoBarrido = true
				log.Printf("[!] Cola de notificaciones SST: no se pudo barrer (se omite, ¿migraciones 030/034?): %v", err)
			}
		} else if n > 0 {
			log.Printf("[auto] Cola de notificaciones SST: %d notificaciones encoladas por el barrido", n)
		}
	}
	if !w.dentroDeVentana(ahora) {
		return min(w.hastaVentana(ahora), time.Hour)
	}
	trabajos, err := w.cola.ReclamarNotificaciones(ctx, w.lote)
	if err != nil {
		if errors.Is(err, almacen.ErrColaNotificacionesPendiente) {
			return 5 * time.Minute
		}
		log.Printf("[!] Cola de notificaciones SST: no se pudo reclamar: %v", err)
		return time.Minute
	}
	cola := make(chan almacen.TrabajoNotificacion)
	var wg sync.WaitGroup
	for i := 0; i < max(1, w.concurrencia); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range cola {
				w.procesar(ctx, t)
			}
		}()
	}
	for _, t := range trabajos {
		cola <- t
	}
	close(cola)
	wg.Wait()
	if len(trabajos) >= w.lote {
		return 0
	}
	return 30 * time.Second
}

func (w *trabajadorCola) procesar(ctx context.Context, t almacen.TrabajoNotificacion) {
	fin := context.WithoutCancel(ctx) // el resultado de un envío ya intentado siempre se anota
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] cola de notificaciones SST: %v", r)
			w.fallo(fin, t, errors.New("error interno"))
		}
	}()
	if t.Tipo == almacen.NotifFirma && w.hayAgenda != nil {
		if err := w.hayAgenda(ctx, w.ahora()); err != nil {
			w.fallo(fin, t, err) // sin día: se reprograma sin gastar el turno de ritmo
			return
		}
	}
	if !w.espaciar(ctx) {
		_ = w.cola.ReprogramarNotificacion(fin, t, t.Intentos, w.ahora(), "") // apagado: sin gastar un intento
		return
	}
	enviar := w.enviar[t.Tipo]
	if enviar == nil {
		w.fallo(fin, t, errors.New("tipo desconocido"))
		return
	}
	envio, cancelar := context.WithTimeout(ctx, time.Minute)
	defer cancelar()
	fecha, hora, prueba, err := enviar(envio, t.PostulacionID, w.ahora())
	if err != nil {
		if ctx.Err() != nil {
			_ = w.cola.ReprogramarNotificacion(fin, t, t.Intentos, w.ahora(), "")
			return
		}
		w.fallo(fin, t, err)
		return
	}
	for i := 0; i < 3; i++ {
		if err = w.cola.ConfirmarNotificacion(fin, t, fecha, hora, prueba); err == nil {
			break
		}
	}
	if err != nil {
		// shortcut: si el mensaje salió pero no se pudo anotar, la fila queda 'enviando' y a los 30 min se reenviaría una vez.
		log.Printf("[!] Cola de notificaciones SST: el mensaje salió pero no se pudo marcar como enviado: %v", err)
		return
	}
	if t.Tipo == almacen.NotifDocumentos {
		// La firma nace solo con documentos enviado, un minuto después para que lleguen en orden; si esto falla, el barrido la encola.
		if e := w.cola.EncolarNotificacion(fin, t.PostulacionID, almacen.NotifFirma, w.ahora().Add(almacen.SeparacionFirma)); e != nil {
			log.Printf("[!] Cola de notificaciones SST: no se pudo encolar la firma (la encola el barrido): %v", e)
		}
	}
}

func (w *trabajadorCola) fallo(ctx context.Context, t almacen.TrabajoNotificacion, err error) {
	motivo := categoriaCola(err)
	var e error
	if errors.Is(err, errSinDiaAgenda) { // espera transitoria: no gasta intento; con tope
		if !t.CreadoEn.IsZero() && w.ahora().Sub(t.CreadoEn) >= maxEsperaSinDiaAgenda {
			e = w.cola.FallarNotificacion(ctx, t, t.Intentos, motivo)
			log.Printf("[!] Cola de notificaciones SST: %s sin día habilitado en la agenda tras %s, queda fallida", t.Tipo, maxEsperaSinDiaAgenda)
		} else {
			e = w.cola.ReprogramarNotificacion(ctx, t, t.Intentos, w.ahora().Add(esperaSinDiaAgenda), motivo)
			log.Printf("[auto] Cola de notificaciones SST: %s sin día en la agenda, se reintenta en %s", t.Tipo, esperaSinDiaAgenda)
		}
	} else {
		intentos := t.Intentos + 1
		if esPermanenteExamenes(err) || intentos >= maxIntentosExamenes {
			e = w.cola.FallarNotificacion(ctx, t, intentos, motivo)
		} else {
			e = w.cola.ReprogramarNotificacion(ctx, t, intentos, w.ahora().Add(esperaExamenes[min(intentos, len(esperaExamenes))-1]), motivo)
		}
		log.Printf("[!] Cola de notificaciones SST: falló el envío de %s (intento %d, %s): %v", t.Tipo, intentos, motivo, err)
	}
	if e != nil {
		log.Printf("[!] Cola de notificaciones SST: no se pudo anotar el fallo: %v", e)
	}
}

func (w *trabajadorCola) ejecutar(ctx context.Context) { bucleCola(ctx, w.esperar, w.paso) }

// IniciarColaNotificaciones arranca la cadena automática documentos → firma de contrato; se detiene con el servidor.
func (c *ControladorRRHH) IniciarColaNotificaciones() {
	if c.colaNotif == nil {
		return
	}
	if c.cfg.WhatsAppURL == "" {
		log.Printf("[auto] Cola de notificaciones SST apagada: WhatsApp no está configurado")
		return
	}
	modo := "número de pruebas"
	if c.cfg.NotificacionExamenesAPersona {
		modo = "celular REAL de la persona"
	}
	log.Printf("[auto] Cola de notificaciones SST activa (7:00-20:00 Colombia), destino: %s", modo)
	w := nuevoTrabajadorCola(c)
	c.refrescos.Add(1) // Detener espera a que termine el envío en curso
	go func() {
		defer c.refrescos.Done()
		w.ejecutar(c.base)
	}()
}

type estadoNotificacionJSON struct {
	Estado     string  `json:"estado"`
	Intentos   int     `json:"intentos"`
	EnviadoEn  *string `json:"enviado_en"`
	Fecha      string  `json:"fecha"`
	Hora       string  `json:"hora"`
	Error      string  `json:"error"`
	ModoPrueba bool    `json:"modo_prueba"`
}

func responderEstadosNotificaciones(w http.ResponseWriter, est map[string]almacen.EstadoNotificacion) {
	res := map[string]estadoNotificacionJSON{}
	for _, tipo := range almacen.TiposNotificacion {
		e, ok := est[tipo]
		if !ok {
			e = almacen.EstadoNotificacion{Estado: "sin_cola"}
		}
		j := estadoNotificacionJSON{Estado: e.Estado, Intentos: e.Intentos, Fecha: e.Fecha, Hora: e.Hora, Error: e.Error, ModoPrueba: e.ModoPrueba}
		if e.EnviadoEn != nil {
			t := e.EnviadoEn.UTC().Format(time.RFC3339)
			j.EnviadoEn = &t
		}
		res[tipo] = j
	}
	ResponderJSON(w, http.StatusOK, res)
}

func (c *ControladorRRHH) idNotificaciones(w http.ResponseWriter, r *http.Request) (string, bool) {
	if c.colaNotif == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La cola de notificaciones se guarda en la base de datos, que no está configurada"})
		return "", false
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "identificador inválido"})
		return "", false
	}
	return id, true
}

// ManejarEstadoNotificacionesCola dice en qué va cada notificación automática de la cadena SST de la persona.
// GET /api/postulaciones/{id}/notificaciones-cola
// → {"solicitar_documentos":{"estado":"sin_cola|pendiente|enviando|enviado|fallido","intentos":N,"enviado_en":"RFC3339"|null,
//
//	"fecha":"","hora":"","error":"","modo_prueba":bool},"firma_contrato":{...igual}}
//
// Sin la migración 038 ambos responden estado "sin_cola".
func (c *ControladorRRHH) ManejarEstadoNotificacionesCola(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idNotificaciones(w, r)
	if !ok {
		return
	}
	est, err := c.colaNotif.EstadosNotificaciones(r.Context(), id)
	switch {
	case errors.Is(err, almacen.ErrColaNotificacionesPendiente):
		est = nil
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case err != nil:
		log.Printf("[!] No se pudo leer el estado de las notificaciones SST: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer el estado de las notificaciones"})
		return
	}
	responderEstadosNotificaciones(w, est)
}

// ManejarReintentarNotificacionCola pasa un envío 'fallido' a 'pendiente' (solo RRHH) y responde el mismo JSON del GET.
// POST /api/postulaciones/{id}/notificaciones-cola/{tipo}/reintentar
// 400 tipo inválido; 409 si no está fallido o si la condición previa ya no se cumple (SST 'si'; para firma, documentos enviado).
func (c *ControladorRRHH) ManejarReintentarNotificacionCola(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idNotificaciones(w, r)
	if !ok {
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if u.Rol != almacen.RolRRHH {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de RRHH puede reintentar el envío"})
		return
	}
	tipo := r.PathValue("tipo")
	if tipo != almacen.NotifDocumentos && tipo != almacen.NotifFirma {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "tipo de notificación inválido"})
		return
	}
	falla := func(err error) bool {
		switch {
		case err == nil:
			return false
		case errors.Is(err, almacen.ErrColaNotificacionesPendiente):
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
			ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		default:
			log.Printf("[!] No se pudo reintentar la notificación SST: %v", err)
			ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible reintentar el envío"})
		}
		return true
	}
	if err := c.sstSigueAceptado(r.Context(), id); errors.Is(err, errCanceladoCola) {
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "La validación SST ya no está aceptada"})
		return
	} else if falla(err) {
		return
	}
	if tipo == almacen.NotifFirma {
		est, err := c.colaNotif.EstadosNotificaciones(r.Context(), id)
		if falla(err) {
			return
		}
		if est[almacen.NotifDocumentos].Estado != "enviado" {
			ResponderJSON(w, http.StatusConflict, map[string]string{"error": "Primero debe enviarse la solicitud de documentos"})
			return
		}
	}
	cambio, err := c.colaNotif.ReintentarNotificacion(r.Context(), id, tipo)
	if falla(err) {
		return
	}
	if !cambio {
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "Solo se puede reintentar un envío fallido"})
		return
	}
	est, err := c.colaNotif.EstadosNotificaciones(r.Context(), id)
	if err != nil {
		est = map[string]almacen.EstadoNotificacion{tipo: {Estado: "pendiente"}}
	}
	responderEstadosNotificaciones(w, est)
}

// trabajadorRitmo es el worker de exámenes único del controlador: la cola de exámenes lo ejecuta y la de notificaciones
// comparte su muRitmo/ultimoEnvio, de modo que entre ambas nunca salen mensajes con menos de 1 s de diferencia.
func (c *ControladorRRHH) trabajadorRitmo() *trabajadorExamenes {
	c.ritmoOnce.Do(func() { c.ritmoCompartido = nuevoTrabajadorExamenes(c) })
	return c.ritmoCompartido
}
