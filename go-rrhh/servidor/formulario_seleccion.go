package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"go-rrhh/almacen"
)

// rutaFormularioSeleccion guarda el formulario de selección (almacen/formulario_seleccion.go).
const rutaFormularioSeleccion = "/api/formulario-seleccion"

// formularioSeleccionBase guarda y valida el formulario de selección.
type formularioSeleccionBase interface {
	GuardarFormularioSeleccion(ctx context.Context, usuarioID string, respuestas map[string]string) (string, error)
	FormularioSeleccionDe(ctx context.Context, cedula string) (*almacen.FormularioSeleccionGuardado, error)
	ListarFormulariosSeleccion(ctx context.Context, f almacen.FiltroPersonas) ([]almacen.FormularioSeleccionGuardado, error)
}

// formularioEnviado responde si la cuenta ya envió su formulario y, si sí, lo que envió.
type formularioEnviado struct {
	Enviado bool `json:"enviado"`
	*almacen.FormularioSeleccionGuardado
}

// ManejarFormularioSeleccion guarda el formulario (POST) o devuelve el que ya envió el candidato (GET).
// Una cuenta de candidato solo puede diligenciarlo con su propia cédula.
// GET/POST /api/formulario-seleccion
func (c *ControladorRRHH) ManejarFormularioSeleccion(w http.ResponseWriter, r *http.Request) {
	if c.formularios == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El formulario se guarda en la base de datos, que no está configurada"})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if r.Method == http.MethodGet {
		if u.Rol != almacen.RolCandidato || u.Cedula == "" {
			ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de un candidato consulta su formulario"})
			return
		}
		guardado, err := c.formularios.FormularioSeleccionDe(r.Context(), u.Cedula)
		if err != nil {
			log.Printf("[!] No se pudo leer el formulario de selección: %v", err)
			ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer el formulario"})
			return
		}
		ResponderJSON(w, http.StatusOK, formularioEnviado{Enviado: guardado != nil, FormularioSeleccionGuardado: guardado})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var envio struct {
		Respuestas map[string]string `json:"respuestas"`
	}
	if err := json.NewDecoder(r.Body).Decode(&envio); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "El formulario no se pudo leer"})
		return
	}
	if u.Rol == almacen.RolCandidato && strings.TrimSpace(envio.Respuestas["numero_identificacion"]) != u.Cedula {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo puedes diligenciar el formulario con tu propia cédula"})
		return
	}
	id, err := c.formularios.GuardarFormularioSeleccion(r.Context(), u.ID, envio.Respuestas)
	var invalida almacen.ErrPruebaInvalida
	switch {
	case errors.As(err, &invalida):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": invalida.Motivo})
	case errors.Is(err, almacen.ErrFormularioYaRegistrado):
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "El formulario de esta persona ya fue diligenciado"})
	case err != nil:
		log.Printf("[!] No se pudo guardar el formulario de selección: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el formulario; intente de nuevo"})
	default:
		ResponderJSON(w, http.StatusCreated, map[string]string{"id": id})
	}
}
