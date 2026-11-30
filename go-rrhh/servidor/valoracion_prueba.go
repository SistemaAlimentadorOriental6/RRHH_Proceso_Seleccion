package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"go-rrhh/almacen"
)

// valoracionPruebaBase guarda dictamen y observación de las pruebas (almacen/valoracion_prueba.go).
type valoracionPruebaBase interface {
	ValoracionPruebaDe(ctx context.Context, postulacionID, prueba string) (almacen.ValoracionPrueba, error)
	GuardarValoracionPrueba(ctx context.Context, usuarioID, postulacionID, prueba, dictamen, observacion string) (almacen.ValoracionPrueba, error)
}

const sinBaseValoracionPrueba = "El dictamen de las pruebas se guarda en la base de datos, que no está configurada"

// ManejarValoracionPrueba devuelve lo guardado (vacío si aún no hay).
// GET /api/postulaciones/{id}/valoracion/{prueba}   prueba = conocimiento | tecnica
func (c *ControladorRRHH) ManejarValoracionPrueba(w http.ResponseWriter, r *http.Request) {
	if c.valoracionPrueba == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValoracionPrueba})
		return
	}
	v, err := c.valoracionPrueba.ValoracionPruebaDe(r.Context(), r.PathValue("id"), r.PathValue("prueba"))
	responderValoracionPrueba(w, v, err, "leer")
}

// ManejarGuardarValoracionPrueba guarda dictamen (apto|no_apto) y observación.
// PUT /api/postulaciones/{id}/valoracion/{prueba}  {"dictamen": "...", "observacion": "..."}
func (c *ControladorRRHH) ManejarGuardarValoracionPrueba(w http.ResponseWriter, r *http.Request) {
	if c.valoracionPrueba == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValoracionPrueba})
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
	v, err := c.valoracionPrueba.GuardarValoracionPrueba(r.Context(), u.ID, r.PathValue("id"), r.PathValue("prueba"), cuerpo.Dictamen, cuerpo.Observacion)
	responderValoracionPrueba(w, v, err, "guardar")
}

func responderValoracionPrueba(w http.ResponseWriter, v almacen.ValoracionPrueba, err error, accion string) {
	switch {
	case errors.Is(err, almacen.ErrTipoPruebaInvalido), errors.Is(err, almacen.ErrDictamenPruebaInvalido):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case err != nil:
		log.Printf("[!] No se pudo %s el dictamen de la prueba: %v", accion, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible " + accion + " el dictamen"})
	default:
		ResponderJSON(w, http.StatusOK, v)
	}
}
