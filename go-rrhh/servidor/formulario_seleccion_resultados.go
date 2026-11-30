package servidor

import (
	"log"
	"net/http"

	"go-rrhh/almacen"
)

// ManejarResultadosFormularioSeleccion lista los formularios enviados para el equipo de RRHH. Las cuentas de candidato
// no llegan aquí: la API solo les abre sus propias rutas.
// GET /api/formulario-seleccion/resultados
func (c *ControladorRRHH) ManejarResultadosFormularioSeleccion(w http.ResponseWriter, r *http.Request) {
	if c.formularios == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El formulario se guarda en la base de datos, que no está configurada"})
		return
	}
	lista, err := c.formularios.ListarFormulariosSeleccion(r.Context(), almacen.FiltroPersonas{})
	if err != nil {
		log.Printf("[!] No se pudieron leer los formularios de selección: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los formularios"})
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}
