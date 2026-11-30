package servidor

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"

	"go-rrhh/almacen"
	"go-rrhh/notificaciones"
)

const plantillaExamenesMedicos = "plantilla_personal_examenes_medicos"

// destinoPruebaExamenes es el número al que se envía mientras la notificación esté en pruebas.
// shortcut: número fijo, reemplazar por el celular de la persona (destinoCitacion) al salir de pruebas.
const destinoPruebaExamenes = "573002473899"

// imagenExamenes es el ID de media de la imagen del encabezado, subida a Meta.
// shortcut: los IDs de media caducan a los 30 días; volver a subirla y cambiarlo, o pasar a una URL propia permanente.
const imagenExamenes = "1911387126715302"

// siguienteDiaHabil es el primer día después de hoy que no es sábado ni domingo.
// shortcut: no conoce festivos; agregar la lista de festivos de Colombia si hace falta.
func siguienteDiaHabil(hoy time.Time) time.Time {
	d := hoy.AddDate(0, 0, 1)
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// ManejarNotificarExamenes envía la plantilla de exámenes médicos con el nombre de la persona y el siguiente día hábil.
// POST /api/postulaciones/{id}/notificar-examenes
func (c *ControladorRRHH) ManejarNotificarExamenes(w http.ResponseWriter, r *http.Request) {
	if c.trabajos == nil || c.cfg.WhatsAppURL == "" {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp o la base de datos no están configurados"})
		return
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "identificador inválido"})
		return
	}
	_, cand, err := c.trabajos.CandidatoPorPostulacion(r.Context(), id)
	if err != nil || cand == nil {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "No se encontró a la persona"})
		return
	}
	m, fecha := mensajeExamenes(destinoPruebaExamenes, cand.Nombre, hoyLocal())
	if err := c.whatsapp.Enviar(r.Context(), m); err != nil {
		if errors.Is(err, notificaciones.ErrNoConfigurado) {
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("[!] No se pudo enviar la notificación de exámenes médicos: %v", err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No se pudo enviar el mensaje por WhatsApp"})
		return
	}
	ResponderJSON(w, http.StatusOK, map[string]string{"fecha": fecha, "destino": destinoPruebaExamenes})
}

// mensajeExamenes arma la plantilla de exámenes médicos (manual y cola) con el siguiente día hábil después de hoy.
func mensajeExamenes(destino, nombre string, hoy time.Time) (notificaciones.Mensaje, string) {
	fecha := almacen.TextoFecha(siguienteDiaHabil(hoy).Format("2006-01-02"))
	return notificaciones.Mensaje{
		Destino:          destino,
		Plantilla:        plantillaExamenesMedicos,
		Idioma:           "es",
		ImagenEncabezado: imagenExamenes,
		Variables:        map[string]string{"nombre_candidato": nombre, "fecha_examenes": fecha},
	}, fecha
}

const (
	plantillaCargarDocumentos = "plantilla_personal_cargar_documentos_seleccion"
	// imagenDocumentos es el ID de media de la imagen del encabezado (caduca a los 30 días, como imagenExamenes).
	imagenDocumentos = "1831156491420482"
)

// ManejarSolicitarDocumentos envía la plantilla de carga de documentos; su botón abre la página con el id de la postulación.
// POST /api/postulaciones/{id}/solicitar-documentos
func (c *ControladorRRHH) ManejarSolicitarDocumentos(w http.ResponseWriter, r *http.Request) {
	if c.cfg.WhatsAppURL == "" {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp no está configurado"})
		return
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "identificador inválido"})
		return
	}
	m := notificaciones.Mensaje{
		Destino:          destinoPruebaExamenes,
		Plantilla:        plantillaCargarDocumentos,
		Idioma:           "es",
		ImagenEncabezado: imagenDocumentos,
		SufijoBotonURL:   "?usuario=" + id,
	}
	if err := c.whatsapp.Enviar(r.Context(), m); err != nil {
		if errors.Is(err, notificaciones.ErrNoConfigurado) {
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("[!] No se pudo enviar la solicitud de documentos: %v", err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No se pudo enviar el mensaje por WhatsApp"})
		return
	}
	ResponderJSON(w, http.StatusOK, map[string]string{"destino": destinoPruebaExamenes})
}

const plantillaFirmarContrato = "plantilla_firmar_contrato"

var (
	diasSemanaEs = [...]string{"Domingo", "Lunes", "Martes", "Miércoles", "Jueves", "Viernes", "Sábado"}
	mesesEs      = [...]string{"Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio", "Julio", "Agosto", "Septiembre", "Octubre", "Noviembre", "Diciembre"}
)

func textoFechaConDia(t time.Time) string {
	return fmt.Sprintf("%s %d de %s del %d", diasSemanaEs[t.Weekday()], t.Day(), mesesEs[t.Month()-1], t.Year())
}

// ManejarNotificarFirmaContrato envía la plantilla de citación a firma de contrato con el próximo día habilitado
// en la agenda de firma de contrato (siempre desde mañana, nunca hoy) y su hora de asistencia.
// POST /api/postulaciones/{id}/notificar-firma-contrato
func (c *ControladorRRHH) ManejarNotificarFirmaContrato(w http.ResponseWriter, r *http.Request) {
	if c.trabajos == nil || c.cfg.WhatsAppURL == "" {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp o la base de datos no están configurados"})
		return
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "identificador inválido"})
		return
	}
	_, cand, err := c.trabajos.CandidatoPorPostulacion(r.Context(), id)
	if err != nil || cand == nil {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "No se encontró a la persona"})
		return
	}
	if c.agenda == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La agenda se guarda en la base de datos, que no está configurada"})
		return
	}
	dia, err := c.agenda.SiguienteDiaContrato(r.Context(), hoyLocal().AddDate(0, 0, 1).Format("2006-01-02"))
	if errors.Is(err, almacen.ErrSinDiaContrato) {
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "No hay un día habilitado en la agenda de firma de contrato"})
		return
	}
	if responderErrorAgenda(w, err) {
		return
	}
	fechaDia, errFecha := time.ParseInLocation("2006-01-02", dia.Fecha, hoyLocal().Location())
	horaDia, errHora := time.Parse("15:04", dia.Hora)
	if errFecha != nil || errHora != nil {
		log.Printf("[!] Día de firma de contrato con formato inesperado: %q %q", dia.Fecha, dia.Hora)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer el día de firma de contrato"})
		return
	}
	fecha, hora := textoFechaConDia(fechaDia), horaDia.Format("03:04PM")
	m := notificaciones.Mensaje{
		Destino:   destinoPruebaExamenes,
		Plantilla: plantillaFirmarContrato,
		Idioma:    "es",
		Variables: map[string]string{
			"nombre_candidato":     cand.Nombre,
			"fecha_firmar_contrao": fecha,
			"hora_firmar_contrato": hora,
		},
	}
	if err := c.whatsapp.Enviar(r.Context(), m); err != nil {
		if errors.Is(err, notificaciones.ErrNoConfigurado) {
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("[!] No se pudo enviar la citación de firma de contrato: %v", err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No se pudo enviar el mensaje por WhatsApp"})
		return
	}
	// El mensaje ya salió: si no se puede anotar para el calendario, no se le dice a quien envió que falló.
	if c.citadosContrato != nil {
		if err := c.citadosContrato.RegistrarCitacionContrato(r.Context(), id, dia.Fecha, dia.Hora); err != nil {
			log.Printf("[!] No se pudo registrar la citación de firma de contrato en el calendario: %v", err)
		}
	}
	ResponderJSON(w, http.StatusOK, map[string]string{"fecha": fecha, "hora": hora, "destino": destinoPruebaExamenes})
}
