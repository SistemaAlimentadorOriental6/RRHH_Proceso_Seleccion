package servidor

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"

	"go-rrhh/almacen"
)

// validacionBase lo implementa almacen.Almacen: la validación de las personas confirmadas (almacen/validacion_personal.go).
type validacionBase interface {
	ValidacionSemana(ctx context.Context, fecha string) ([]almacen.PersonaValidacion, error)
	ValidacionConteos(ctx context.Context, desde, hasta string) (map[string]int, error)
	ValidacionDe(ctx context.Context, postulacionID string) (*almacen.PersonaValidacion, error)
	ValidacionSeccion(ctx context.Context, postulacionID, seccion string) (any, bool, error)
}

// maxDiasConteos acota el rango de los conteos: el selector de semanas muestra unos seis meses de agenda.
const maxDiasConteos = 366

const sinBaseValidacion = "La validación de personal necesita la base de datos, que no está configurada"

func responderErrorValidacion(w http.ResponseWriter, err error, que string) {
	log.Printf("[!] Validación de personal (%s): %v", que, err)
	ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer la validación de personal"})
}

// ManejarValidacionSemana lista las personas confirmadas de la semana (lunes a domingo) de {fecha}, con el estado de
// cada etapa. El lunes de la semana es el identificador del grupo de días.
// GET /api/validacion-personal/semanas/{fecha}
func (c *ControladorRRHH) ManejarValidacionSemana(w http.ResponseWriter, r *http.Request) {
	if c.validacion == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValidacion})
		return
	}
	fecha := r.PathValue("fecha")
	if _, err := time.Parse("2006-01-02", fecha); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "fecha debe ser AAAA-MM-DD"})
		return
	}
	lista, err := c.validacion.ValidacionSemana(r.Context(), fecha)
	if err != nil {
		responderErrorValidacion(w, err, "semana")
		return
	}
	if rol, ok := c.restringidaPorEtapas(r); ok {
		if lista, err = c.filtrarParaRol(r.Context(), rol, lista); err != nil {
			responderErrorValidacion(w, err, "semana")
			return
		}
	}
	if err := c.marcarMiParte(r, lista); err != nil {
		responderErrorValidacion(w, err, "pendientes por rol")
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}

// ManejarValidacionConteos cuenta las personas confirmadas por día entre ?desde= y ?hasta= (AAAA-MM-DD).
// GET /api/validacion-personal/conteos
func (c *ControladorRRHH) ManejarValidacionConteos(w http.ResponseWriter, r *http.Request) {
	if c.validacion == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValidacion})
		return
	}
	q := r.URL.Query()
	desde, err1 := time.Parse("2006-01-02", q.Get("desde"))
	hasta, err2 := time.Parse("2006-01-02", q.Get("hasta"))
	if err1 != nil || err2 != nil || hasta.Before(desde) || hasta.Sub(desde) > maxDiasConteos*24*time.Hour {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "desde y hasta deben ser AAAA-MM-DD (hasta no anterior a desde)"})
		return
	}
	var conteos map[string]int
	var err error
	if rol, ok := c.restringidaPorEtapas(r); ok {
		conteos, err = c.conteosAprobadas(r, rol, q.Get("desde"), q.Get("hasta"))
	} else {
		conteos, err = c.validacion.ValidacionConteos(r.Context(), q.Get("desde"), q.Get("hasta"))
	}
	if err != nil {
		responderErrorValidacion(w, err, "conteos")
		return
	}
	ResponderJSON(w, http.StatusOK, conteos)
}

// ManejarValidacionPersona devuelve a una persona confirmada con teléfono, licencias y el estado de cada etapa.
// GET /api/postulaciones/{id}/validacion
func (c *ControladorRRHH) ManejarValidacionPersona(w http.ResponseWriter, r *http.Request) {
	if c.validacion == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValidacion})
		return
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "postulación inválida"})
		return
	}
	persona, err := c.validacion.ValidacionDe(r.Context(), id)
	if err != nil {
		responderErrorValidacion(w, err, "persona")
		return
	}
	if persona == nil {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "Esa persona no está entre las citas confirmadas"})
		return
	}
	ResponderJSON(w, http.StatusOK, persona)
}

// ManejarValidacionSeccion devuelve lo de una pestaña del detalle de la persona (entrevista, consentimiento,
// conocimiento, tecnica o psicosensometrica), o null si todavía no tiene esa prueba.
// GET /api/postulaciones/{id}/validacion/{seccion}
func (c *ControladorRRHH) ManejarValidacionSeccion(w http.ResponseWriter, r *http.Request) {
	if c.validacion == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValidacion})
		return
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "postulación inválida"})
		return
	}
	dato, existe, err := c.validacion.ValidacionSeccion(r.Context(), id, r.PathValue("seccion"))
	if err != nil {
		responderErrorValidacion(w, err, r.PathValue("seccion"))
		return
	}
	if !existe {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "sección desconocida"})
		return
	}
	ResponderJSON(w, http.StatusOK, dato)
}
