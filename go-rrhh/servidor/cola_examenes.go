package servidor

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"go-rrhh/almacen"
	"go-rrhh/notificaciones"
)

// colaExamenesBase la implementa almacen.Almacen (almacen/cola_examenes.go, migración 037).
type colaExamenesBase interface {
	EncolarExamenes(ctx context.Context, postulacionID string) error
	CancelarExamenesPendiente(ctx context.Context, postulacionID string) error
	EncolarExamenesFaltantes(ctx context.Context, desde time.Time) (int, error)
	ReclamarExamenes(ctx context.Context, limite int) ([]almacen.TrabajoExamenes, error)
	ConfirmarExamenes(ctx context.Context, t almacen.TrabajoExamenes, fecha string, modoPrueba bool) error
	ReprogramarExamenes(ctx context.Context, t almacen.TrabajoExamenes, intentos int, proximo time.Time, motivo string) error
	FallarExamenes(ctx context.Context, t almacen.TrabajoExamenes, intentos int, motivo string) error
	EstadoExamenes(ctx context.Context, postulacionID string) (almacen.EstadoColaExamenes, error)
	ReintentarExamenes(ctx context.Context, postulacionID string) (bool, error)
}

const (
	// ventanaBarridoExamenes son los días hacia atrás de estudios 'si' que el barrido encola si no tienen fila.
	// shortcut: un estudio guardado hace más de 60 días no se encola solo; subir si hace falta.
	ventanaBarridoExamenes = 60
	maxIntentosExamenes    = almacen.MaxIntentosExamenes
	horaDesdeExamenes      = 7  // hora de Colombia, inclusive
	horaHastaExamenes      = 20 // hora de Colombia, exclusive
)

// esperaExamenes es la espera tras el intento 1, 2, 3 y 4 fallidos.
var esperaExamenes = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

var (
	errExamenesPermanente = errors.New("error permanente")
	errSinCelular         = fmt.Errorf("%w: la persona no tiene un celular válido registrado", errExamenesPermanente)
	errCancelado          = fmt.Errorf("%w: el estudio ya no es admisible", errExamenesPermanente)
	avisoColaExamenes     sync.Once
)

// categoriaExamenes es lo único que se guarda y se devuelve de un fallo (ultimo_error); el detalle va solo al log.
func categoriaExamenes(err error) string {
	var r *notificaciones.ErrRespuestaWhatsApp
	var ne net.Error
	switch {
	case errors.Is(err, errSinCelular):
		return "sin_celular"
	case errors.Is(err, errCancelado):
		return "cancelado"
	case errors.Is(err, notificaciones.ErrTelefonoInvalido):
		return "telefono_invalido"
	case errors.As(err, &r) && r.Codigo >= 500:
		return "meta_5xx"
	case errors.As(err, &r):
		return "meta_4xx"
	case errors.As(err, &ne), errors.Is(err, context.DeadlineExceeded):
		return "red"
	}
	return "interno"
}

// esPermanenteExamenes: reintentar no lo arregla (número inválido, plantilla o parámetros rechazados).
// 401/403 (token vencido), 408, 429 y 5xx se reintentan.
func esPermanenteExamenes(err error) bool {
	if errors.Is(err, errExamenesPermanente) || errors.Is(err, notificaciones.ErrTelefonoInvalido) {
		return true
	}
	var r *notificaciones.ErrRespuestaWhatsApp
	if errors.As(err, &r) {
		c := r.Codigo
		return c >= 400 && c < 500 && c != 401 && c != 403 && c != 408 && c != 429
	}
	return false
}

// sincronizarColaExamenes encola (admisible 'si') o cancela lo pendiente ('no'). Mejor esfuerzo: nunca falla el guardado.
func (c *ControladorRRHH) sincronizarColaExamenes(ctx context.Context, postulacionID, admisible string) {
	if c.colaExamenes == nil {
		return
	}
	var err error
	if admisible == "si" {
		err = c.colaExamenes.EncolarExamenes(ctx, postulacionID)
	} else {
		err = c.colaExamenes.CancelarExamenesPendiente(ctx, postulacionID)
	}
	c.registrarErrorColaExamenes(err)
}

func (c *ControladorRRHH) registrarErrorColaExamenes(err error) {
	switch {
	case err == nil:
	case errors.Is(err, almacen.ErrColaExamenesPendiente):
		avisoColaExamenes.Do(func() { log.Printf("[!] Cola de exámenes médicos: %v", err) })
	default:
		log.Printf("[!] Cola de exámenes médicos: %v", err)
	}
}

// destinoExamenesCola es el número de la notificación automática: el de pruebas salvo NOTIFICACION_EXAMENES_ENVIAR_A_PERSONA=1,
// que usa el celular real de la persona; sin celular válido es un error permanente (nunca cae al de pruebas en silencio).
func (c *ControladorRRHH) destinoExamenesCola(ctx context.Context, postulacionID string) (destino string, prueba bool, err error) {
	if !c.cfg.NotificacionExamenesAPersona {
		return destinoPruebaExamenes, true, nil
	}
	if c.contactos == nil {
		return "", false, errors.New("no hay base de datos para leer el celular")
	}
	contacto, err := c.contactos.ContactoDe(ctx, postulacionID)
	if err != nil {
		return "", false, err
	}
	tel := notificaciones.TelefonoInternacional(contacto.Telefono)
	if len(tel) < 10 {
		return "", false, errSinCelular
	}
	return tel, false, nil
}

// enviarExamenesCola envía la notificación de una persona con la fecha calculada en este momento.
func (c *ControladorRRHH) enviarExamenesCola(ctx context.Context, postulacionID string, ahora time.Time) (fecha string, prueba bool, err error) {
	if c.trabajos == nil {
		return "", false, errors.New("no hay base de datos para leer a la persona")
	}
	// El estudio pudo cambiar a 'no' (o la fila ser reclamada) mientras esperaba el turno: se relee antes de enviar.
	if c.estudioSeguridad == nil {
		return "", false, errors.New("no hay base de datos para leer el estudio")
	}
	est, err := c.estudioSeguridad.EstudioSeguridadDe(ctx, postulacionID)
	if err != nil {
		return "", false, err
	}
	if est.Admisible != "si" {
		return "", false, errCancelado
	}
	_, cand, err := c.trabajos.CandidatoPorPostulacion(ctx, postulacionID)
	if err != nil {
		return "", false, err
	}
	if cand == nil {
		return "", false, fmt.Errorf("%w: no se encontró a la persona", errExamenesPermanente)
	}
	destino, prueba, err := c.destinoExamenesCola(ctx, postulacionID)
	if err != nil {
		return "", false, err
	}
	m, fecha := mensajeExamenes(destino, cand.Nombre, ahora.In(zonaColombia()))
	return fecha, prueba, c.whatsapp.Enviar(ctx, m)
}

// trabajadorExamenes es el worker de la cola; reloj, espera y envío son inyectables para probarlo sin red ni BD.
type trabajadorExamenes struct {
	cola         colaExamenesBase
	zona         *time.Location
	ahora        func() time.Time
	esperar      func(ctx context.Context, d time.Duration) bool // false si se canceló el contexto
	enviar       func(ctx context.Context, postulacionID string, ahora time.Time) (fecha string, prueba bool, err error)
	ritmo        time.Duration // mínimo entre dos mensajes (global)
	concurrencia int
	lote         int
	cadaBarrido  time.Duration

	muRitmo       sync.Mutex
	ultimoEnvio   time.Time
	ultimoBarrido time.Time
	avisado       bool
}

func nuevoTrabajadorExamenes(c *ControladorRRHH) *trabajadorExamenes {
	return &trabajadorExamenes{
		cola: c.colaExamenes, zona: zonaColombia(), ahora: c.ahoraSIES24, esperar: esperarReal,
		enviar: c.enviarExamenesCola, ritmo: time.Second, concurrencia: 2, lote: 5, cadaBarrido: 10 * time.Minute,
	}
}

func (w *trabajadorExamenes) dentroDeVentana(ahora time.Time) bool {
	h := ahora.In(w.zona).Hour()
	return h >= horaDesdeExamenes && h < horaHastaExamenes
}

// hastaVentana es cuánto falta para las 7:00 de Colombia (hoy o mañana).
func (w *trabajadorExamenes) hastaVentana(ahora time.Time) time.Duration {
	l := ahora.In(w.zona)
	d := time.Date(l.Year(), l.Month(), l.Day(), horaDesdeExamenes, 0, 0, 0, w.zona)
	if !d.After(l) {
		d = d.AddDate(0, 0, 1)
	}
	return d.Sub(l)
}

// paso hace una ronda (barrido, reclamo y envío) y devuelve cuánto esperar antes de la siguiente.
func (w *trabajadorExamenes) paso(ctx context.Context) time.Duration {
	ahora := w.ahora()
	if ahora.Sub(w.ultimoBarrido) >= w.cadaBarrido {
		w.ultimoBarrido = ahora
		n, err := w.cola.EncolarExamenesFaltantes(ctx, ahora.AddDate(0, 0, -ventanaBarridoExamenes))
		if errors.Is(err, almacen.ErrColaExamenesPendiente) {
			if !w.avisado {
				w.avisado = true
				log.Printf("[!] Cola de exámenes médicos apagada hasta aplicar la migración 037: %v", err)
			}
			return 5 * time.Minute
		} else if err != nil {
			log.Printf("[!] Cola de exámenes médicos: no se pudo barrer: %v", err)
		} else if n > 0 {
			log.Printf("[auto] Cola de exámenes médicos: %d personas encoladas por el barrido", n)
		}
	}
	if !w.dentroDeVentana(ahora) {
		return min(w.hastaVentana(ahora), time.Hour)
	}
	trabajos, err := w.cola.ReclamarExamenes(ctx, w.lote)
	if err != nil {
		if errors.Is(err, almacen.ErrColaExamenesPendiente) {
			return 5 * time.Minute
		}
		log.Printf("[!] Cola de exámenes médicos: no se pudo reclamar: %v", err)
		return time.Minute
	}
	cola := make(chan almacen.TrabajoExamenes)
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

// espaciar garantiza el ritmo mínimo entre mensajes aunque haya varios envíos a la vez.
func (w *trabajadorExamenes) espaciar(ctx context.Context) bool {
	w.muRitmo.Lock()
	defer w.muRitmo.Unlock()
	if falta := w.ritmo - w.ahora().Sub(w.ultimoEnvio); falta > 0 && !w.esperar(ctx, falta) {
		return false
	}
	w.ultimoEnvio = w.ahora()
	return true
}

func (w *trabajadorExamenes) procesar(ctx context.Context, t almacen.TrabajoExamenes) {
	fin := context.WithoutCancel(ctx) // el resultado de un envío ya intentado siempre se anota
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] cola de exámenes médicos: %v", r)
			w.fallo(fin, t, fmt.Errorf("error interno"))
		}
	}()
	if !w.espaciar(ctx) {
		_ = w.cola.ReprogramarExamenes(fin, t, t.Intentos, w.ahora(), "") // apagado: sin gastar un intento
		return
	}
	envio, cancelar := context.WithTimeout(ctx, time.Minute)
	defer cancelar()
	fecha, prueba, err := w.enviar(envio, t.PostulacionID, w.ahora())
	if err != nil {
		if ctx.Err() != nil {
			_ = w.cola.ReprogramarExamenes(fin, t, t.Intentos, w.ahora(), "")
			return
		}
		w.fallo(fin, t, err)
		return
	}
	for i := 0; i < 3; i++ {
		if err = w.cola.ConfirmarExamenes(fin, t, fecha, prueba); err == nil {
			return
		}
	}
	// shortcut: si el mensaje salió pero no se pudo anotar, la fila queda 'enviando' y a los 30 min se reenviaría una vez.
	log.Printf("[!] Cola de exámenes médicos: el mensaje salió pero no se pudo marcar como enviado: %v", err)
}

func (w *trabajadorExamenes) fallo(ctx context.Context, t almacen.TrabajoExamenes, err error) {
	intentos := t.Intentos + 1
	motivo := categoriaExamenes(err)
	var e error
	switch {
	case esPermanenteExamenes(err), intentos >= maxIntentosExamenes:
		e = w.cola.FallarExamenes(ctx, t, intentos, motivo)
	default:
		e = w.cola.ReprogramarExamenes(ctx, t, intentos, w.ahora().Add(esperaExamenes[min(intentos, len(esperaExamenes))-1]), motivo)
	}
	log.Printf("[!] Cola de exámenes médicos: falló el envío (intento %d, %s): %v", intentos, motivo, err)
	if e != nil {
		log.Printf("[!] Cola de exámenes médicos: no se pudo anotar el fallo: %v", e)
	}
}

func (w *trabajadorExamenes) ejecutar(ctx context.Context) { bucleCola(ctx, w.esperar, w.paso) }

// bucleCola repite 'paso' esperando lo que este pida; un pánico en una ronda se registra y se reintenta al minuto.
func bucleCola(ctx context.Context, esperar func(context.Context, time.Duration) bool, paso func(context.Context) time.Duration) {
	for ctx.Err() == nil {
		d := func() (d time.Duration) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[PANIC] cola de notificaciones: %v", r)
					d = time.Minute
				}
			}()
			return paso(ctx)
		}()
		if !esperar(ctx, d) {
			return
		}
	}
}

// IniciarColaExamenes arranca el envío automático de la notificación de exámenes médicos; se detiene con el servidor.
func (c *ControladorRRHH) IniciarColaExamenes() {
	if c.colaExamenes == nil {
		return
	}
	if c.cfg.WhatsAppURL == "" {
		log.Printf("[auto] Cola de exámenes médicos apagada: WhatsApp no está configurado")
		return
	}
	modo := "número de pruebas"
	if c.cfg.NotificacionExamenesAPersona {
		modo = "celular REAL de la persona"
	}
	log.Printf("[auto] Cola de exámenes médicos activa (7:00-20:00 Colombia), destino: %s", modo)
	w := c.trabajadorRitmo()
	c.refrescos.Add(1) // Detener espera a que termine el envío en curso
	go func() {
		defer c.refrescos.Done()
		w.ejecutar(c.base)
	}()
}

type estadoExamenesJSON struct {
	Estado     string  `json:"estado"`
	Intentos   int     `json:"intentos"`
	EnviadoEn  *string `json:"enviado_en"`
	Fecha      string  `json:"fecha"`
	Error      string  `json:"error"`
	ModoPrueba bool    `json:"modo_prueba"`
}

func responderEstadoExamenes(w http.ResponseWriter, e almacen.EstadoColaExamenes) {
	j := estadoExamenesJSON{Estado: e.Estado, Intentos: e.Intentos, Fecha: e.Fecha, Error: e.Error, ModoPrueba: e.ModoPrueba}
	if e.EnviadoEn != nil {
		t := e.EnviadoEn.UTC().Format(time.RFC3339)
		j.EnviadoEn = &t
	}
	ResponderJSON(w, http.StatusOK, j)
}

func (c *ControladorRRHH) idExamenes(w http.ResponseWriter, r *http.Request) (string, bool) {
	if c.colaExamenes == nil {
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

// ManejarEstadoNotificacionExamenes dice en qué va la notificación automática de exámenes médicos de la persona.
// GET /api/postulaciones/{id}/notificacion-examenes-estado
// → {"estado":"sin_cola|pendiente|enviando|enviado|fallido","intentos":N,"enviado_en":"RFC3339"|null,"fecha":"","error":"","modo_prueba":bool}
// Sin la migración 037 responde estado "sin_cola".
func (c *ControladorRRHH) ManejarEstadoNotificacionExamenes(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idExamenes(w, r)
	if !ok {
		return
	}
	e, err := c.colaExamenes.EstadoExamenes(r.Context(), id)
	switch {
	case errors.Is(err, almacen.ErrColaExamenesPendiente):
		e = almacen.EstadoColaExamenes{Estado: "sin_cola"}
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case err != nil:
		log.Printf("[!] No se pudo leer el estado de la notificación de exámenes: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer el estado de la notificación"})
		return
	}
	responderEstadoExamenes(w, e)
}

// ManejarReintentarNotificacionExamenes pasa un envío 'fallido' a 'pendiente' (solo RRHH); responde el estado nuevo.
// POST /api/postulaciones/{id}/notificacion-examenes-reintentar → igual que el estado; 409 si no estaba fallido.
func (c *ControladorRRHH) ManejarReintentarNotificacionExamenes(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idExamenes(w, r)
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
	if c.estudioSeguridad != nil {
		if est, err := c.estudioSeguridad.EstudioSeguridadDe(r.Context(), id); err == nil && est.Admisible != "si" {
			ResponderJSON(w, http.StatusConflict, map[string]string{"error": "El estudio de seguridad ya no es admisible"})
			return
		}
	}
	cambio, err := c.colaExamenes.ReintentarExamenes(r.Context(), id)
	switch {
	case errors.Is(err, almacen.ErrColaExamenesPendiente):
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case err != nil:
		log.Printf("[!] No se pudo reintentar la notificación de exámenes: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible reintentar el envío"})
		return
	case !cambio:
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "Solo se puede reintentar un envío fallido"})
		return
	}
	e, err := c.colaExamenes.EstadoExamenes(r.Context(), id)
	if err != nil {
		e = almacen.EstadoColaExamenes{Estado: "pendiente"}
	}
	responderEstadoExamenes(w, e)
}
