package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/documentos"
)

// rutaConsentimiento la abre también la cuenta de un candidato: es quien firma el consentimiento.
const rutaConsentimiento = "/api/consentimiento-informado"

// consentimientoBase guarda y lee el consentimiento informado (almacen/consentimientos.go).
type consentimientoBase interface {
	GuardarConsentimiento(ctx context.Context, usuarioID string, e almacen.EnvioConsentimiento, urlPDF string) (almacen.ConsentimientoInformado, error)
	ConsentimientoDe(ctx context.Context, cedula string) (*almacen.ConsentimientoInformado, error)
	ConsentimientoPorID(ctx context.Context, id string) (*almacen.ConsentimientoInformado, error)
	ListarConsentimientos(ctx context.Context, f almacen.FiltroPersonas) ([]almacen.ConsentimientoInformado, error)
}

func (c *ControladorRRHH) servicioConsentimiento() *ServicioConsentimiento {
	c.muConsentimiento.Lock()
	defer c.muConsentimiento.Unlock()
	if c.servicioConsentimientos != nil {
		return c.servicioConsentimientos
	}
	var nubePDF almacenPDFConsentimiento
	if n, ok := c.nube.(almacenPDFConsentimiento); ok {
		nubePDF = n
	}
	gen := c.generadorPDFConsentimiento
	if gen == nil {
		ruta := ""
		if c.cfg != nil {
			ruta = c.cfg.RutaLibreOffice
		}
		gen = generadorPDFConsentimientoLibreOffice{rutaLibreOffice: ruta}
	}
	c.servicioConsentimientos = NuevoServicioConsentimiento(c.consentimientos, gen, nubePDF, &c.refrescos)
	return c.servicioConsentimientos
}

// ManejarResultadosConsentimiento lista los consentimientos firmados para el equipo de RRHH. Las cuentas de candidato
// no llegan aquí: el middleware solo les abre rutaConsentimiento.
// GET /api/consentimiento-informado/resultados
func (c *ControladorRRHH) ManejarResultadosConsentimiento(w http.ResponseWriter, r *http.Request) {
	if c.consentimientos == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El consentimiento se guarda en la base de datos, que no está configurada"})
		return
	}
	lista, err := c.consentimientos.ListarConsentimientos(r.Context(), almacen.FiltroPersonas{})
	if err != nil {
		log.Printf("[!] No se pudieron leer los consentimientos: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los consentimientos"})
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}

// ManejarPDFConsentimiento entrega el PDF FT-RH-04 desde S3 (o lo genera en memoria si aún no existe en el bucket).
// GET /api/consentimiento-informado/{id}/pdf
func (c *ControladorRRHH) ManejarPDFConsentimiento(w http.ResponseWriter, r *http.Request) {
	// Si toca generar con LibreOffice por primera vez, el plazo debe cubrir conversión y subida.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))

	con, lector, err := c.servicioConsentimiento().ObtenerPDF(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, ErrBaseNoDisponible):
		http.Error(w, "base de datos no configurada", http.StatusServiceUnavailable)
		return
	case errors.Is(err, ErrNoEncontrado):
		http.NotFound(w, r)
		return
	case errors.Is(err, ErrAlmacenS3NoConfigurado):
		http.Error(w, "el almacenamiento S3 no está configurado", http.StatusServiceUnavailable)
		return
	case errors.Is(err, documentos.ErrSinLibreOffice):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	case err != nil:
		log.Printf("[!] No se pudo obtener el PDF del consentimiento: %v", err)
		http.Error(w, "No fue posible obtener el PDF del consentimiento", http.StatusInternalServerError)
		return
	}
	defer lector.Close()

	disposicion := "attachment"
	if r.URL.Query().Get("ver") == "1" {
		disposicion = "inline"
	}
	nombre := fmt.Sprintf("FT-RH-04 Consentimiento informado - %s.pdf", con.Nombre)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposicion, map[string]string{"filename": nombre}))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.Copy(w, lector)
}

// EstadoConsentimiento dice si la persona de la sesión ya firmó y, si es así, lo que firmó.
type EstadoConsentimiento struct {
	Firmado        bool                             `json:"firmado"`
	Consentimiento *almacen.ConsentimientoInformado `json:"consentimiento,omitempty"`
}

// ManejarConsentimiento dice si la persona de la sesión ya firmó (GET) o guarda el formato, genera su PDF
// y lo almacena exclusivamente en S3 (POST). El nombre y la cédula de la cuenta mandan sobre lo enviado.
// GET/POST /api/consentimiento-informado
func (c *ControladorRRHH) ManejarConsentimiento(w http.ResponseWriter, r *http.Request) {
	if c.consentimientos == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El consentimiento se guarda en la base de datos, que no está configurada"})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if r.Method == http.MethodGet {
		estado := EstadoConsentimiento{}
		if u.Cedula != "" {
			guardado, err := c.consentimientos.ConsentimientoDe(r.Context(), u.Cedula)
			if err != nil {
				log.Printf("[!] No se pudo leer el consentimiento: %v", err)
				ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible consultar el consentimiento"})
				return
			}
			estado = EstadoConsentimiento{Firmado: guardado != nil, Consentimiento: guardado}
		}
		ResponderJSON(w, http.StatusOK, estado)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // la firma viaja en base64
	var envio almacen.EnvioConsentimiento
	if err := json.NewDecoder(r.Body).Decode(&envio); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "El consentimiento no se pudo leer"})
		return
	}
	if u.Nombre != "" {
		envio.Nombre = u.Nombre
	}
	if u.Cedula != "" {
		envio.Cedula = u.Cedula
	}

	guardado, err := c.servicioConsentimiento().RegistrarYGuardarPDF(r.Context(), u.ID, envio)
	var invalida almacen.ErrPruebaInvalida
	switch {
	case errors.As(err, &invalida):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": invalida.Motivo})
	case errors.Is(err, ErrAlmacenS3NoConfigurado):
		log.Printf("[!] Consentimiento rechazado: S3 no está configurado")
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El almacenamiento S3 no está configurado para guardar el PDF del consentimiento"})
	case err != nil:
		log.Printf("[!] No se pudo guardar el consentimiento: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el consentimiento; intente de nuevo"})
	default:
		ResponderJSON(w, http.StatusOK, EstadoConsentimiento{Firmado: true, Consentimiento: &guardado})
	}
}
