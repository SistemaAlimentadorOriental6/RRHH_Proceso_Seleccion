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

// pruebaConduccionBase guarda y lee el formato de la prueba técnica de conducción (almacen/pruebas_conduccion.go).
type pruebaConduccionBase interface {
	GuardarPruebaConduccion(ctx context.Context, usuarioID string, e almacen.EnvioPruebaConduccion) (almacen.PruebaConduccion, error)
	PruebasConduccion(ctx context.Context, f almacen.FiltroPersonas) ([]almacen.PruebaConduccion, error)
}

// ManejarPruebasConduccion lista los formatos ya diligenciados de un día (GET) o registra uno nuevo (POST).
// Si la persona ya tiene su formato, el POST responde 409 para que la pantalla muestre el que existe.
// GET/POST /api/pruebas-conduccion
func (c *ControladorRRHH) ManejarPruebasConduccion(w http.ResponseWriter, r *http.Request) {
	if c.pruebasConduccion == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Los formatos de conducción se guardan en la base de datos, que no está configurada"})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if r.Method == http.MethodGet {
		fecha := r.URL.Query().Get("fecha")
		if _, err := time.Parse("2006-01-02", fecha); err != nil {
			ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "fecha debe ser AAAA-MM-DD"})
			return
		}
		lista, err := c.pruebasConduccion.PruebasConduccion(r.Context(), almacen.FiltroPersonas{Desde: fecha, Hasta: fecha})
		if err != nil {
			log.Printf("[!] No se pudieron leer los formatos de conducción: %v", err)
			ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los formatos de la base de datos"})
			return
		}
		ResponderJSON(w, http.StatusOK, lista)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	var envio almacen.EnvioPruebaConduccion
	if err := json.NewDecoder(r.Body).Decode(&envio); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "El formato no se pudo leer"})
		return
	}
	guardada, err := c.pruebasConduccion.GuardarPruebaConduccion(r.Context(), u.ID, envio)
	var invalida almacen.ErrPruebaInvalida
	switch {
	case errors.As(err, &invalida):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": invalida.Motivo})
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, almacen.ErrPruebaYaRegistrada):
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "El formato de esta persona ya fue diligenciado"})
	case err != nil:
		log.Printf("[!] No se pudo guardar el formato de conducción: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el formato; intente de nuevo"})
	default:
		ResponderJSON(w, http.StatusCreated, guardada)
	}
}
