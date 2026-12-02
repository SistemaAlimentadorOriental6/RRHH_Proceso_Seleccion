package servidor

import (
	"net/http"
	"strings"
)

// ManejarMarcarVisto: PUT /api/personas/{id}/visto marca a la persona como vista por quien consulta;
// DELETE le quita la marca. Las marcas son por usuario.
func (c *ControladorRRHH) ManejarMarcarVisto(w http.ResponseWriter, r *http.Request) {
	if c.vistosDB == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "base de datos no disponible"})
		return
	}
	u, ok := c.usuarioDe(r)
	usuario := strings.TrimSpace(u.Correo)
	if !ok || usuario == "" {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada"})
		return
	}
	if err := c.vistosDB.MarcarPersonaVista(r.Context(), usuario, r.PathValue("id"), r.Method == http.MethodPut); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ResponderJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// usuarioDe devuelve quien consulta ("" sin sesión o sin función de sesión, p. ej. en pruebas).
func (v *ControladoresV2) usuarioDe(r *http.Request) string {
	if v.usuarioActual == nil {
		return ""
	}
	return v.usuarioActual(r)
}
