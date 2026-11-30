package servidor

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"go-rrhh/almacen"
)

// asistenciaBase lo implementa almacen.Almacen: quiénes confirmaron su cita en cada día.
type asistenciaBase interface {
	AsistentesEntre(ctx context.Context, desde, hasta string) ([]almacen.Asistente, error)
	Asistentes(ctx context.Context, f almacen.FiltroPersonas, detalle bool) ([]almacen.PersonaAsistencia, error)
}

// citadosContratoBase lo implementa almacen.Almacen: a quiénes se les citó a firma de contrato (migración 034).
type citadosContratoBase interface {
	RegistrarCitacionContrato(ctx context.Context, postulacionID, fecha, hora string) error
	CitadosContratoEntre(ctx context.Context, desde, hasta string) ([]almacen.Asistente, error)
}

// maxDiasAsistencia acota el rango pedido: el calendario muestra una semana o un mes a la vez.
const maxDiasAsistencia = 62

// ManejarAsistencia devuelve a quienes confirmaron su cita entre ?desde= y ?hasta= (AAAA-MM-DD, incluidos).
// GET /api/citaciones/asistencia
func (c *ControladorRRHH) ManejarAsistencia(w http.ResponseWriter, r *http.Request) {
	if c.asistencia == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Las citaciones se guardan en la base de datos, que no está configurada"})
		return
	}
	consulta := r.URL.Query()
	desde, err1 := time.Parse("2006-01-02", consulta.Get("desde"))
	hasta, err2 := time.Parse("2006-01-02", consulta.Get("hasta"))
	if err1 != nil || err2 != nil || hasta.Before(desde) || hasta.Sub(desde) > maxDiasAsistencia*24*time.Hour {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "desde y hasta deben ser fechas AAAA-MM-DD, en orden y de a lo sumo 62 días"})
		return
	}
	lista, err := c.asistencia.AsistentesEntre(r.Context(), consulta.Get("desde"), consulta.Get("hasta"))
	if err != nil {
		c.registrarErrorCitaciones(err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer la asistencia de la base de datos"})
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}

// ManejarCitadosContrato devuelve a quienes se les citó a firma de contrato entre ?desde= y ?hasta= (AAAA-MM-DD, incluidos).
// GET /api/citaciones/firma-contrato
func (c *ControladorRRHH) ManejarCitadosContrato(w http.ResponseWriter, r *http.Request) {
	if c.citadosContrato == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Las citaciones se guardan en la base de datos, que no está configurada"})
		return
	}
	consulta := r.URL.Query()
	desde, err1 := time.Parse("2006-01-02", consulta.Get("desde"))
	hasta, err2 := time.Parse("2006-01-02", consulta.Get("hasta"))
	if err1 != nil || err2 != nil || hasta.Before(desde) || hasta.Sub(desde) > maxDiasAsistencia*24*time.Hour {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "desde y hasta deben ser fechas AAAA-MM-DD, en orden y de a lo sumo 62 días"})
		return
	}
	lista, err := c.citadosContrato.CitadosContratoEntre(r.Context(), consulta.Get("desde"), consulta.Get("hasta"))
	if errors.Is(err, almacen.ErrCitacionContratoPendiente) {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		log.Printf("[!] Error leyendo las citaciones a firma de contrato: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer las citaciones a firma de contrato"})
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}
