package servidor

import (
	"net/http"
	"time"

	"go-rrhh/almacen"
)

// ManejarAsistenciaDia devuelve a quienes confirmaron su cita en ?fecha= (AAAA-MM-DD), con los datos que
// necesita la prueba de conducción. GET /api/citaciones/asistencia/dia
func (c *ControladorRRHH) ManejarAsistenciaDia(w http.ResponseWriter, r *http.Request) {
	if c.asistencia == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Las citaciones se guardan en la base de datos, que no está configurada"})
		return
	}
	fecha := r.URL.Query().Get("fecha")
	if _, err := time.Parse("2006-01-02", fecha); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "fecha debe ser AAAA-MM-DD"})
		return
	}
	lista, err := c.asistencia.Asistentes(r.Context(), almacen.FiltroPersonas{Desde: fecha, Hasta: fecha}, true)
	if err != nil {
		c.registrarErrorCitaciones(err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer la asistencia de la base de datos"})
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}
