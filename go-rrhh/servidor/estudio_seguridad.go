package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"go-rrhh/almacen"
)

// estudioSeguridadBase guarda el resultado del SIES24 por persona (almacen/estudio_seguridad.go).
type estudioSeguridadBase interface {
	EstudioSeguridadDe(ctx context.Context, postulacionID string) (almacen.EstudioSeguridad, error)
	GuardarEstudioSeguridad(ctx context.Context, usuarioID, postulacionID, admisible, conclusiones string) (almacen.EstudioSeguridad, error)
}

const sinBaseEstudioSeguridad = "El estudio de seguridad se guarda en la base de datos, que no está configurada"

// ManejarEstudioSeguridad devuelve lo guardado (vacío si aún no hay).
// GET /api/postulaciones/{id}/estudio-seguridad
func (c *ControladorRRHH) ManejarEstudioSeguridad(w http.ResponseWriter, r *http.Request) {
	if c.estudioSeguridad == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseEstudioSeguridad})
		return
	}
	e, err := c.estudioSeguridad.EstudioSeguridadDe(r.Context(), r.PathValue("id"))
	responderEstudioSeguridad(w, e, err, "leer")
}

// ManejarGuardarEstudioSeguridad registra (una sola vez, solo SIES24) si el evento es admisible (si|no) y las conclusiones.
// Si es admisible, además encola el WhatsApp de exámenes y el correo Predilabor.
// PUT /api/postulaciones/{id}/estudio-seguridad  {"admisible": "si", "conclusiones": "..."}
func (c *ControladorRRHH) ManejarGuardarEstudioSeguridad(w http.ResponseWriter, r *http.Request) {
	if c.estudioSeguridad == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseEstudioSeguridad})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if u.Rol != almacen.RolSIES24 { // defensa en profundidad: el middleware ya limita las cuentas de área
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de SIES24 puede registrar el estudio de seguridad"})
		return
	}
	var cuerpo struct {
		Admisible    string `json:"admisible"`
		Conclusiones string `json:"conclusiones"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&cuerpo); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "cuerpo inválido"})
		return
	}
	e, err := c.estudioSeguridad.GuardarEstudioSeguridad(r.Context(), u.ID, r.PathValue("id"), cuerpo.Admisible, cuerpo.Conclusiones)
	if err == nil {
		c.sincronizarColaExamenes(r.Context(), r.PathValue("id"), e.Admisible)
		if e.Admisible == "si" {
			c.encolarCorreoPredilabor(context.WithoutCancel(r.Context()), r.PathValue("id"))
		}
	}
	responderEstudioSeguridad(w, e, err, "guardar")
}

func responderEstudioSeguridad(w http.ResponseWriter, e almacen.EstudioSeguridad, err error, accion string) {
	switch {
	case errors.Is(err, almacen.ErrAdmisibleInvalido):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, almacen.ErrYaRegistrado):
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case err != nil:
		log.Printf("[!] No se pudo %s el estudio de seguridad: %v", accion, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible " + accion + " el estudio de seguridad (¿se aplicó la migración 027?)"})
	default:
		ResponderJSON(w, http.StatusOK, e)
	}
}
