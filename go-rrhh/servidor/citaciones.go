package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"go-rrhh/almacen"
	"go-rrhh/notificaciones"
)

// citacionesBase lo implementa almacen.Almacen: crea, entrega y responde las citaciones a entrevista (migración 012).
type citacionesBase interface {
	CitacionesPorCrear(ctx context.Context, desde string) ([]string, error)
	CrearCitacion(ctx context.Context, postulacionID, destino, desde string) (almacen.Citacion, error)
	CitacionDe(ctx context.Context, postulacionID string) (almacen.Citacion, error)
	CitacionesPorEnviar(ctx context.Context) ([]almacen.Citacion, error)
	PrepararEnvioCitacion(ctx context.Context, id, destino, desde string) (almacen.Citacion, error)
	BloqueoCitacion(ctx context.Context, postulacionID, destino, desde string) error
	MarcarEnvioCitacion(ctx context.Context, id string, fallo error) error
	ResponderCitacion(ctx context.Context, r almacen.RespuestaCitacion, hoy time.Time) (almacen.ResultadoCitacion, error)
	RegistrarMensaje(ctx context.Context, postulacionID, sentido, tipo, texto string) error
	ConversacionDe(ctx context.Context, postulacionID string) ([]almacen.MensajeConversacion, error)
}

// Textos que se envían cuando la persona no sigue el flujo (con texto libre: solo dentro de las 24 h desde que escribió).
const (
	textoNoValido = "Para continuar, elige una de las opciones del mensaje de la invitación: *Sí, asistiré*, *No asistiré* o *Reagendar cita*. 🚌"
	textoOpcion   = "Responde únicamente con el número de la fecha que prefieras. 🚌"
	textoCerrada  = "No pudimos continuar con tu respuesta, así que cerramos esta conversación. Si necesitas algo, escríbenos de nuevo."
	// Sin fechas para reagendar o confirmar: no hay plantilla aprobada, así que va como texto (la persona acaba de escribir).
	textoSinDisponibilidad = "En este momento no tenemos fechas disponibles para tu cita. Nuestro equipo te contactará cuando haya nuevas fechas. 🚌"
	textoNoElegible        = "Tu proceso de selección ya no tiene una cita activa, así que no podemos confirmarla ni reagendarla. Si tienes dudas, escríbenos."
)

// contactoBase da el celular guardado de una postulación (descifrado).
type contactoBase interface {
	ContactoDe(ctx context.Context, postulacionID string) (almacen.Contacto, error)
}

// avisoCitacionesPendiente evita repetir cada 15 segundos que falta aplicar la migración 012.
var avisoCitacionesPendiente sync.Once

// Plantillas de WhatsApp de la citación (aprobadas en Meta).
const (
	plantillaInvitacion     = "plantilla_personal_preseleccion"
	plantillaConfirmada     = "plantilla_personal_preseleccionado_asistencia_si"
	plantillaRechazada      = "plantilla_personal_preseleccionado_asistencia_no"
	plantillaReagendamiento = "plantilla_personal_preseleccionado_asistencia_reagendamiento"
)

// plazoRespuestaWhatsApp es lo que puede tardar procesar una respuesta (base de datos y un envío a Meta).
const plazoRespuestaWhatsApp = 20 * time.Second

func (c *ControladorRRHH) hayCitaciones() bool {
	return c.citaciones != nil && c.cfg.WhatsAppURL != ""
}

// procesarCitaciones lo llama el trabajador de segundo plano: crea las citaciones que faltan (solo si está
// activa la automática) y envía las invitaciones pendientes, incluidas las que fallaron antes.
func (c *ControladorRRHH) procesarCitaciones() {
	if c.cfg.CitacionAutomatica {
		c.crearCitacionesPendientes(desdeCitacion())
	}
	c.entregarInvitaciones()
}

// ahoraColombia es el momento actual en hora de Colombia: las fechas de la agenda son de allá, no del servidor.
func ahoraColombia() time.Time { return time.Now().In(zonaColombia()) }

// desdeCitacion es el primer día que se puede ofrecer: mañana, en Colombia.
func desdeCitacion() string { return ahoraColombia().AddDate(0, 0, 1).Format("2006-01-02") }

func (c *ControladorRRHH) crearCitacionesPendientes(desde string) {
	ids, err := c.citaciones.CitacionesPorCrear(c.base, desde)
	if err != nil {
		c.registrarErrorCitaciones(err)
		return
	}
	for _, id := range ids {
		if c.base.Err() != nil {
			return
		}
		// Un bloqueo no se registra: se repetiría cada ciclo y el motivo se ve en GET .../citacion.
		if _, err := c.crearCitacion(c.base, id, desde); err != nil && !errors.Is(err, almacen.ErrCitacionExiste) && !esBloqueo(err) {
			c.registrarErrorCitaciones(err)
		}
	}
}

// errSoloPrueba es el bloqueo de RRHH_SOLICITUD_SOLO_PRUEBA.
var errSoloPrueba = errors.New("el modo de solo prueba está activo y la persona no es de prueba")

// permiteCitar aplica RRHH_SOLICITUD_SOLO_PRUEBA igual a la citación manual, la automática y los reintentos.
func (c *ControladorRRHH) permiteCitar(ctx context.Context, postulacionID string) error {
	// Con número de prueba todo va a ese número (destinoCitacion), así que no hay a quién proteger.
	if !c.cfg.SolicitudSoloPrueba || c.cfg.CitacionDestinoPrueba != "" {
		return nil
	}
	if c.trabajos == nil {
		return errors.New("no hay base de datos para comprobar si es una persona de prueba")
	}
	_, cand, err := c.trabajos.CandidatoPorPostulacion(ctx, postulacionID)
	if err != nil {
		return err
	}
	if !esPrueba(cand.Nombre, cand.Cedula) {
		return errSoloPrueba
	}
	return nil
}

func esBloqueo(err error) bool {
	return errors.Is(err, errSoloPrueba) || almacen.EsBloqueoCitacion(err)
}

// motivoBloqueo explica por qué no sale la invitación; vacío si nada la bloquea o no se pudo comprobar.
func (c *ControladorRRHH) motivoBloqueo(ctx context.Context, postulacionID string) string {
	if c.cfg.WhatsAppURL == "" {
		return "el envío por WhatsApp no está configurado"
	}
	err := c.permiteCitar(ctx, postulacionID)
	if err == nil {
		var destino string
		if destino, err = c.destinoCitacion(ctx, postulacionID); err == nil {
			err = c.citaciones.BloqueoCitacion(ctx, postulacionID, destino, desdeCitacion())
		}
	}
	if esBloqueo(err) {
		return err.Error()
	}
	if err != nil && !errors.Is(err, almacen.ErrPostulacionNoEncontrada) {
		log.Printf("[!] No se pudo revisar el bloqueo de una citación: %v", err)
	}
	return ""
}

func (c *ControladorRRHH) registrarErrorCitaciones(err error) {
	if errors.Is(err, almacen.ErrCitacionPendiente) {
		avisoCitacionesPendiente.Do(func() { log.Printf("[!] Citaciones: %v", err) })
		return
	}
	log.Printf("[!] Error con las citaciones: %v", err)
}

// destinoCitacion es el número al que se escribe: el de prueba si está configurado o el celular de la persona
// (con indicativo). Vacío si no hay a quién escribirle.
func (c *ControladorRRHH) destinoCitacion(ctx context.Context, postulacionID string) (string, error) {
	if c.cfg.CitacionDestinoPrueba != "" {
		// Con indicativo, como lo trae Meta en la respuesta: si no, el HMAC guardado no ubica la citación.
		return notificaciones.TelefonoInternacional(c.cfg.CitacionDestinoPrueba), nil
	}
	if c.contactos == nil {
		return "", errors.New("no hay base de datos para leer el celular")
	}
	contacto, err := c.contactos.ContactoDe(ctx, postulacionID)
	if err != nil || contacto.Telefono == "" {
		return "", err
	}
	return notificaciones.TelefonoInternacional(contacto.Telefono), nil
}

func (c *ControladorRRHH) crearCitacion(ctx context.Context, postulacionID, desde string) (almacen.Citacion, error) {
	if err := c.permiteCitar(ctx, postulacionID); err != nil {
		return almacen.Citacion{}, err
	}
	destino, err := c.destinoCitacion(ctx, postulacionID)
	if err != nil {
		return almacen.Citacion{}, err
	}
	return c.citaciones.CrearCitacion(ctx, postulacionID, destino, desde)
}

func (c *ControladorRRHH) entregarInvitaciones() {
	lista, err := c.citaciones.CitacionesPorEnviar(c.base)
	if err != nil {
		c.registrarErrorCitaciones(err)
		return
	}
	for _, cit := range lista {
		if c.base.Err() != nil {
			return
		}
		_, _ = c.entregarInvitacion(c.base, cit) // los fallos se registran dentro
	}
}

// entregarInvitacion revalida y reserva el envío, manda la plantilla con sus tres botones y deja registrado el
// resultado. Devuelve la citación como se envió (la fecha pudo cambiar). Si no llega a reservar, no envía ni marca.
func (c *ControladorRRHH) entregarInvitacion(ctx context.Context, cit almacen.Citacion) (almacen.Citacion, error) {
	listo, destino, err := c.reservarEnvio(ctx, cit)
	if err != nil {
		if !esBloqueo(err) && !errors.Is(err, almacen.ErrCitacionNoPendiente) {
			c.registrarErrorCitaciones(err)
		}
		return cit, err
	}
	cit = listo
	m := mensajeInvitacion(cit, destino, c.cfg.CitacionSalario)
	// Ya reservado, cortar el envío a medias (petición cerrada o apagado) lo marcaría fallido aunque Meta lo
	// hubiera aceptado, y el reintento duplicaría la invitación: el envío tiene su propio plazo de 30 s.
	if err = c.whatsapp.Enviar(context.WithoutCancel(ctx), m); err == nil {
		c.registrarSaliente(ctx, cit.PostulacionID, m)
	} else {
		err = fmt.Errorf("%w: %w", errEnvioWhatsApp, err)
	}
	ctxMarca, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if errMarca := c.citaciones.MarcarEnvioCitacion(ctxMarca, cit.ID, err); errMarca != nil {
		log.Printf("[!] No se pudo registrar el resultado de la invitación: %v", errMarca)
	}
	if err != nil {
		log.Printf("[!] No se pudo enviar una invitación por WhatsApp (intento %d): %v", cit.Intentos, err)
	}
	return cit, err
}

// errEnvioWhatsApp marca que entregarInvitacion falló al enviar (ya reservado); otro error es de antes de enviar.
var errEnvioWhatsApp = errors.New("no se pudo enviar por WhatsApp")

// reservarEnvio revalida todo lo que puede haber cambiado desde que se creó la citación y toma el envío.
func (c *ControladorRRHH) reservarEnvio(ctx context.Context, cit almacen.Citacion) (almacen.Citacion, string, error) {
	if err := c.permiteCitar(ctx, cit.PostulacionID); err != nil {
		return cit, "", err
	}
	destino, err := c.destinoCitacion(ctx, cit.PostulacionID)
	if err != nil {
		return cit, "", err
	}
	listo, err := c.citaciones.PrepararEnvioCitacion(ctx, cit.ID, destino, desdeCitacion())
	return listo, destino, err
}

// mensajeInvitacion arma la plantilla de invitación. Cada botón lleva el id de la citación en su payload.
func mensajeInvitacion(cit almacen.Citacion, destino, salario string) notificaciones.Mensaje {
	return notificaciones.Mensaje{
		Destino:   destino,
		Plantilla: plantillaInvitacion,
		Idioma:    "en",
		Variables: map[string]string{
			"fecha_asistencia": almacen.TextoFecha(cit.Fecha),
			"hora_asistencia":  almacen.TextoHora(cit.Hora),
			"salario_operador": salario,
		},
		Botones: []string{
			"CIT:" + cit.ID + ":si", "CIT:" + cit.ID + ":no", "CIT:" + cit.ID + ":reagendar",
		},
	}
}

// responderCitacionWA aplica la respuesta de la persona y le envía lo que corresponda. Lo repetido o lo que no
// tiene citación no envía nada.
func (c *ControladorRRHH) responderCitacionWA(ctx context.Context, r almacen.RespuestaCitacion) error {
	res, err := c.citaciones.ResponderCitacion(ctx, r, ahoraColombia())
	if err != nil {
		return err
	}
	pid := res.Citacion.PostulacionID
	if pid != "" {
		c.registrarEntrante(ctx, pid, r)
	}
	if res.Resultado == almacen.CitConfirmada {
		c.crearCuentaCandidato(ctx, pid)
	}
	m, ok := mensajeRespuesta(res, r.Telefono)
	if !ok {
		if res.Resultado != almacen.ResRepetida && res.Resultado != almacen.ResSinCitacion {
			log.Printf("[citacion] respuesta %q: estado %q, sin plantilla que enviar", r.Accion, res.Citacion.Estado)
		}
		return nil
	}
	if err := c.whatsapp.Enviar(ctx, m); err != nil {
		return err
	}
	c.registrarSaliente(ctx, pid, m)
	return nil
}

// registrarSaliente guarda en la conversación lo que se envió. Un fallo al guardar no cambia el envío.
func (c *ControladorRRHH) registrarSaliente(ctx context.Context, postulacionID string, m notificaciones.Mensaje) {
	if m.Plantilla == "" {
		c.guardarConversacion(ctx, postulacionID, "saliente", "texto", m.Cuerpo)
		return
	}
	idioma := m.Idioma
	if idioma == "" {
		idioma = "es"
	}
	datos, _ := json.Marshal(datosPlantilla{Plantilla: m.Plantilla, Idioma: idioma, Variables: m.Variables})
	c.guardarConversacion(ctx, postulacionID, "saliente", "plantilla", string(datos))
}

// datosPlantilla es lo que se guarda de una plantilla enviada: los valores reales. El texto se arma después con la
// definición que tiene Meta de esa plantilla.
type datosPlantilla struct {
	Plantilla string            `json:"plantilla"`
	Idioma    string            `json:"idioma"`
	Variables map[string]string `json:"variables"`
}

// textoDePlantilla arma el texto de una plantilla enviada con su definición de Meta y los valores guardados.
// Un registro que no es de este formato (anterior) se devuelve tal cual.
func (c *ControladorRRHH) textoDePlantilla(ctx context.Context, guardado string) string {
	var d datosPlantilla
	if err := json.Unmarshal([]byte(guardado), &d); err != nil || d.Plantilla == "" {
		return guardado
	}
	def, err := c.plantillas.Definicion(ctx, d.Plantilla, d.Idioma)
	if err != nil {
		log.Printf("[!] No se pudo leer la plantilla %q en Meta: %v", d.Plantilla, err)
		return d.Plantilla + " (no se pudo leer la plantilla en Meta)\n" + valoresEnOrden(d.Variables)
	}
	return def.Render(d.Variables)
}

// valoresEnOrden lista los valores reales de una plantilla, ordenados por nombre de variable.
func valoresEnOrden(valores map[string]string) string {
	nombres := make([]string, 0, len(valores))
	for k := range valores {
		nombres = append(nombres, k)
	}
	sort.Strings(nombres)
	partes := make([]string, 0, len(nombres))
	for _, k := range nombres {
		partes = append(partes, valores[k])
	}
	return strings.Join(partes, " · ")
}

// registrarEntrante guarda lo que escribió o pulsó la persona.
func (c *ControladorRRHH) registrarEntrante(ctx context.Context, postulacionID string, r almacen.RespuestaCitacion) {
	tipo := "texto"
	if r.CitacionID != "" {
		tipo = "boton"
	}
	c.guardarConversacion(ctx, postulacionID, "entrante", tipo, r.Texto)
}

func (c *ControladorRRHH) guardarConversacion(ctx context.Context, postulacionID, sentido, tipo, texto string) {
	ctxGuardado, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := c.citaciones.RegistrarMensaje(ctxGuardado, postulacionID, sentido, tipo, texto); err != nil {
		log.Printf("[!] No se pudo guardar un mensaje de la conversación: %v", err)
	}
}

// mensajeRespuesta escoge la plantilla (o el texto) que corresponde a cada resultado de ResponderCitacion.
func mensajeRespuesta(res almacen.ResultadoCitacion, destino string) (notificaciones.Mensaje, bool) {
	cit := res.Citacion
	switch res.Resultado {
	case almacen.CitConfirmada:
		return notificaciones.Mensaje{Destino: destino, Plantilla: plantillaConfirmada, Idioma: "es", Variables: map[string]string{
			"fecha_asistencia": almacen.TextoFecha(cit.Fecha), "hora_asistencia": almacen.TextoHora(cit.Hora),
		}}, true
	case almacen.CitRechazada:
		return notificaciones.Mensaje{Destino: destino, Plantilla: plantillaRechazada, Idioma: "en"}, true
	case almacen.CitEsperandoOpcion:
		if len(cit.Opciones) == 0 {
			return notificaciones.Mensaje{}, false
		}
		// Con una sola fecha la segunda variable va vacía: la plantilla sale con esa única opción.
		var dos string
		if len(cit.Opciones) > 1 {
			dos = almacen.TextoOpcion(2, cit.Opciones[1])
		}
		return notificaciones.Mensaje{Destino: destino, Plantilla: plantillaReagendamiento, Idioma: "es", Variables: map[string]string{
			"fechas_disponibles_1": almacen.TextoOpcion(1, cit.Opciones[0]),
			"fechas_disponibles_2": dos,
		}}, true
	case almacen.ResTextoNoValido:
		return notificaciones.Mensaje{Destino: destino, Cuerpo: textoNoValido}, true
	case almacen.ResOpcionInvalida:
		return notificaciones.Mensaje{Destino: destino, Cuerpo: textoOpcion}, true
	case almacen.ResCerrada:
		return notificaciones.Mensaje{Destino: destino, Cuerpo: textoCerrada}, true
	case almacen.CitSinDisponibilidad:
		return notificaciones.Mensaje{Destino: destino, Cuerpo: textoSinDisponibilidad}, true
	case almacen.ResNoElegible:
		return notificaciones.Mensaje{Destino: destino, Cuerpo: textoNoElegible}, true
	}
	return notificaciones.Mensaje{}, false
}

// ManejarConversacion devuelve los mensajes de la citación de una postulación, en orden.
// GET /api/postulaciones/{id}/conversacion
func (c *ControladorRRHH) ManejarConversacion(w http.ResponseWriter, r *http.Request) {
	if c.citaciones == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Las citaciones se guardan en la base de datos, que no está configurada"})
		return
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "identificador inválido"})
		return
	}
	mensajes, err := c.citaciones.ConversacionDe(r.Context(), id)
	if err != nil {
		if errors.Is(err, almacen.ErrCitacionPendiente) {
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("[!] No se pudo leer la conversación: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer la conversación"})
		return
	}
	for i := range mensajes {
		if mensajes[i].Tipo == "plantilla" {
			mensajes[i].Texto = c.textoDePlantilla(r.Context(), mensajes[i].Texto)
		}
	}
	ResponderJSON(w, http.StatusOK, mensajes)
}

// RespuestaCitar es lo que devuelve la citación, sea la que se acaba de crear o la que ya existe.
type RespuestaCitar struct {
	ID         string `json:"id"`
	Estado     string `json:"estado"`
	FechaTexto string `json:"fechaTexto"`
	HoraTexto  string `json:"horaTexto"`
	// MotivoBloqueo: por qué una citación pendiente_envio todavía no sale.
	MotivoBloqueo string `json:"motivoBloqueo,omitempty"`
}

func respuestaDeCitacion(cit almacen.Citacion) RespuestaCitar {
	return RespuestaCitar{ID: cit.ID, Estado: cit.Estado, FechaTexto: almacen.TextoFecha(cit.Fecha), HoraTexto: almacen.TextoHora(cit.Hora)}
}

// ManejarCitarPostulacion cita a una postulación a mano, sin esperar al ciclo automático.
// POST /api/postulaciones/{id}/citar
func (c *ControladorRRHH) ManejarCitarPostulacion(w http.ResponseWriter, r *http.Request) {
	if !c.hayCitaciones() {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Las citaciones no están configuradas (WHATSAPP_API_URL y la base de datos)"})
		return
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "identificador inválido"})
		return
	}
	cit, err := c.crearCitacion(r.Context(), id, desdeCitacion())
	switch {
	case esBloqueo(err):
		responderBloqueo(w, err)
		return
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, almacen.ErrCitacionExiste):
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "La persona ya tiene una citación"})
		return
	case errors.Is(err, almacen.ErrCitacionPendiente):
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	case err != nil:
		log.Printf("[!] No se pudo crear la citación: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible crear la citación"})
		return
	}
	enviada, err := c.entregarInvitacion(r.Context(), cit)
	switch {
	case errors.Is(err, almacen.ErrCitacionNoPendiente):
		// Otro proceso la tomó o ya cambió: se informa el estado guardado, no el de recién creada.
		if actual, errLeer := c.citaciones.CitacionDe(r.Context(), id); errLeer == nil {
			cit = actual
		}
		ResponderJSON(w, http.StatusOK, respuestaDeCitacion(cit))
	case esBloqueo(err):
		responderBloqueo(w, err) // cambió algo entre crear y enviar: queda en espera
	case errors.Is(err, almacen.ErrCitacionPendiente):
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": almacen.ErrCitacionPendiente.Error()})
	case errors.Is(err, errEnvioWhatsApp):
		// Queda en la cola: el trabajador de segundo plano la reintenta.
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No se pudo enviar la invitación por WhatsApp; se reintentará"})
	case err != nil:
		// No se reservó (la transacción se deshizo): sigue pendiente sin gastar intentos y el trabajador la toma.
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "La citación quedó creada pero no se pudo preparar el envío; se reintentará"})
	default:
		enviada.Estado = almacen.CitInvitada
		ResponderJSON(w, http.StatusOK, respuestaDeCitacion(enviada))
	}
}

func responderBloqueo(w http.ResponseWriter, err error) {
	ResponderJSON(w, http.StatusConflict, map[string]string{"error": "No se puede citar todavía: " + err.Error(), "motivoBloqueo": err.Error()})
}

// ManejarEstadoCitacion devuelve la citación de una postulación, o 404 si no tiene. En ambos casos agrega
// motivoBloqueo cuando hay algo que impide enviar la invitación.
// GET /api/postulaciones/{id}/citacion
func (c *ControladorRRHH) ManejarEstadoCitacion(w http.ResponseWriter, r *http.Request) {
	if c.citaciones == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Las citaciones se guardan en la base de datos, que no está configurada"})
		return
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "identificador inválido"})
		return
	}
	cit, err := c.citaciones.CitacionDe(r.Context(), id)
	switch {
	case errors.Is(err, almacen.ErrSinCitacion):
		cuerpo := map[string]string{"error": "La persona no tiene citación"}
		if motivo := c.motivoBloqueo(r.Context(), id); motivo != "" {
			cuerpo["motivoBloqueo"] = motivo
		}
		if r.URL.Query().Get("vista") == "estado" {
			delete(cuerpo, "error")
			cuerpo["estado"] = "sin_citacion"
			ResponderJSON(w, http.StatusOK, cuerpo)
			return
		}
		ResponderJSON(w, http.StatusNotFound, cuerpo)
	case errors.Is(err, almacen.ErrCitacionPendiente):
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	case err != nil:
		log.Printf("[!] No se pudo leer la citación: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer la citación"})
	default:
		respuesta := respuestaDeCitacion(cit)
		if cit.Estado == almacen.CitPendienteEnvio {
			respuesta.MotivoBloqueo = c.motivoBloqueo(r.Context(), id)
		}
		ResponderJSON(w, http.StatusOK, respuesta)
	}
}

// crearCuentaCandidato da acceso a la prueba de conocimiento a quien acaba de confirmar su asistencia. Un fallo
// no detiene la respuesta de WhatsApp: se anota y se puede repetir confirmando de nuevo.
func (c *ControladorRRHH) crearCuentaCandidato(ctx context.Context, postulacionID string) {
	creador, ok := c.citaciones.(interface {
		CrearUsuarioCandidato(ctx context.Context, postulacionID string) error
	})
	if !ok || postulacionID == "" {
		return
	}
	if err := creador.CrearUsuarioCandidato(ctx, postulacionID); err != nil {
		log.Printf("[!] No se pudo crear la cuenta del candidato (postulación %s): %v", postulacionID, err)
		return
	}
	log.Printf("[citacion] cuenta de candidato creada o renovada (postulación %s)", postulacionID)
}
