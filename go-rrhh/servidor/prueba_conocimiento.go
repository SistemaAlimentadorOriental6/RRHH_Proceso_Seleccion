package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"go-rrhh/almacen"
)

// rutaPruebaConocimiento es la única ruta de la API que abre la cuenta de un candidato.
const rutaPruebaConocimiento = "/api/prueba-conocimiento"

// pruebasBase guarda y lee la prueba de conocimiento de la cuenta de un candidato (almacen/pruebas.go).
type pruebasBase interface {
	GuardarPrueba(ctx context.Context, usuarioID string, e almacen.EnvioPrueba) (time.Time, error)
	EstadoPruebaDe(ctx context.Context, usuarioID string) (almacen.EstadoPrueba, error)
	ResultadosPruebas(ctx context.Context, f almacen.FiltroPersonas) ([]almacen.ResultadoPrueba, error)
}

// ManejarResultadosPruebas lista las pruebas enviadas con el perfil de cada persona. Las cuentas de candidato no
// llegan aquí: el middleware solo les abre rutaPruebaConocimiento.
// GET /api/prueba-conocimiento/resultados
func (c *ControladorRRHH) ManejarResultadosPruebas(w http.ResponseWriter, r *http.Request) {
	if c.pruebas == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La prueba de conocimiento necesita la base de datos"})
		return
	}
	lista, err := c.pruebas.ResultadosPruebas(r.Context(), almacen.FiltroPersonas{})
	if err != nil {
		log.Printf("[!] No se pudieron leer los resultados de la prueba de conocimiento: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los resultados"})
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}

// ManejarPruebaConocimiento dice si el candidato ya envió su prueba (GET) o la guarda (POST). Enviarla otra vez no la
// duplica: responde con la fecha del primer envío.
// GET/POST /api/prueba-conocimiento
func (c *ControladorRRHH) ManejarPruebaConocimiento(w http.ResponseWriter, r *http.Request) {
	if c.pruebas == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La prueba de conocimiento necesita la base de datos"})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if u.Rol != almacen.RolCandidato {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de un candidato puede enviar esta prueba"})
		return
	}
	if r.Method == http.MethodGet {
		estado, err := c.pruebas.EstadoPruebaDe(r.Context(), u.ID)
		if err != nil {
			log.Printf("[!] No se pudo leer el estado de la prueba de conocimiento: %v", err)
			ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible consultar la prueba"})
			return
		}
		ResponderJSON(w, http.StatusOK, estado)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var envio almacen.EnvioPrueba
	if err := json.NewDecoder(r.Body).Decode(&envio); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "El envío de la prueba no se pudo leer"})
		return
	}
	enviada, err := c.pruebas.GuardarPrueba(r.Context(), u.ID, envio)
	var invalida almacen.ErrPruebaInvalida
	switch {
	case errors.As(err, &invalida):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": invalida.Motivo})
		return
	case errors.Is(err, almacen.ErrSinPruebaAsignada):
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	case err != nil:
		log.Printf("[!] No se pudo guardar la prueba de conocimiento: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar la prueba; intente de nuevo"})
		return
	}
	ResponderJSON(w, http.StatusOK, almacen.EstadoPrueba{Enviada: true, EnviadaEn: &enviada})
}
