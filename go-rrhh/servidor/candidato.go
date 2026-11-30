package servidor

import (
	"context"
	"log"
	"net/http"

	"go-rrhh/almacen"
)

// rutaDatosSeleccion entrega a la cuenta de candidato los datos que ya tenemos de ella para prellenar el formulario de selección.
const rutaDatosSeleccion = "/api/candidato/datos-seleccion"

// rutasDeCandidato son las únicas rutas de la API que abre la cuenta de un candidato (ver conSesion).
var rutasDeCandidato = map[string]bool{
	rutaPruebaConocimiento:  true,
	rutaDatosSeleccion:      true,
	rutaFormularioSeleccion: true,
	rutaConsentimiento:      true,
}

// datosCandidatoBase lee el correo y el celular de la postulación de una cuenta de candidato (almacen/candidato_cuenta.go).
type datosCandidatoBase interface {
	ContactoDeCuenta(ctx context.Context, usuarioID string) (almacen.Contacto, error)
	EPSDeCuenta(ctx context.Context, usuarioID string) (string, error)
}

// DatosSeleccionCandidato es lo que ya sabemos de la persona para prellenar el formulario de selección.
type DatosSeleccionCandidato struct {
	Cedula   string `json:"cedula"`
	Nombre   string `json:"nombre"`
	Correo   string `json:"correo"`
	Telefono string `json:"telefono"`
	EPS      string `json:"eps"`
}

// ManejarDatosSeleccion responde con la cédula, el nombre, el correo y el celular de la cuenta de candidato.
// Los que no existan salen vacíos, nunca inventados. GET /api/candidato/datos-seleccion
func (c *ControladorRRHH) ManejarDatosSeleccion(w http.ResponseWriter, r *http.Request) {
	if c.datosCandidato == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Los datos de la cuenta se leen de la base de datos, que no está configurada"})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if u.Rol != almacen.RolCandidato {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de un candidato tiene estos datos"})
		return
	}
	contacto, err := c.datosCandidato.ContactoDeCuenta(r.Context(), u.ID)
	if err != nil {
		log.Printf("[!] No se pudo leer el contacto de la cuenta de candidato: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los datos de la cuenta"})
		return
	}
	eps, err := c.datosCandidato.EPSDeCuenta(r.Context(), u.ID)
	if err != nil {
		log.Printf("[!] No se pudo leer la EPS de la cuenta de candidato: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los datos de la cuenta"})
		return
	}
	ResponderJSON(w, http.StatusOK, DatosSeleccionCandidato{
		Cedula:   u.Cedula,
		Nombre:   u.Nombre,
		Correo:   contacto.Correo,
		Telefono: contacto.Telefono,
		EPS:      eps,
	})
}
