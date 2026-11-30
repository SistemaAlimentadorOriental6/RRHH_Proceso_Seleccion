package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"go-rrhh/almacen"
)

// fisioterapeutaBase guarda el dictamen del fisioterapeuta (almacen/fisioterapeuta.go).
type fisioterapeutaBase interface {
	ValoracionFisioterapeutaDe(ctx context.Context, postulacionID string) (almacen.ValoracionFisioterapeuta, error)
	GuardarValoracionFisioterapeuta(ctx context.Context, usuarioID, postulacionID, dictamen, observacion string) (almacen.ValoracionFisioterapeuta, error)
}

const sinBaseFisioterapeuta = "El dictamen del fisioterapeuta se guarda en la base de datos, que no está configurada"

// ManejarValoracionFisioterapeuta devuelve el dictamen de la persona (pendiente si aún no hay).
// GET /api/postulaciones/{id}/fisioterapeuta
func (c *ControladorRRHH) ManejarValoracionFisioterapeuta(w http.ResponseWriter, r *http.Request) {
	if c.fisioterapeuta == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseFisioterapeuta})
		return
	}
	v, err := c.fisioterapeuta.ValoracionFisioterapeutaDe(r.Context(), r.PathValue("id"))
	if errors.Is(err, almacen.ErrPostulacionNoEncontrada) {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		log.Printf("[!] No se pudo leer el dictamen del fisioterapeuta: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer el dictamen"})
		return
	}
	ResponderJSON(w, http.StatusOK, v)
}

// ManejarGuardarValoracionFisioterapeuta guarda el dictamen y la observación.
// PUT /api/postulaciones/{id}/fisioterapeuta  {"dictamen": "apto|no_apto|pendiente", "observacion": "..."}
func (c *ControladorRRHH) ManejarGuardarValoracionFisioterapeuta(w http.ResponseWriter, r *http.Request) {
	if c.fisioterapeuta == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseFisioterapeuta})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	var cuerpo struct {
		Dictamen    string `json:"dictamen"`
		Observacion string `json:"observacion"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&cuerpo); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "cuerpo inválido"})
		return
	}
	v, err := c.fisioterapeuta.GuardarValoracionFisioterapeuta(r.Context(), u.ID, r.PathValue("id"), cuerpo.Dictamen, cuerpo.Observacion)
	switch {
	case errors.Is(err, almacen.ErrDictamenInvalido):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case err != nil:
		log.Printf("[!] No se pudo guardar el dictamen del fisioterapeuta: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el dictamen"})
	default:
		ResponderJSON(w, http.StatusOK, v)
	}
}
