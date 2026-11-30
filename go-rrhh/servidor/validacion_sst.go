package servidor

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"go-rrhh/almacen"
)

// validacionSSTBase guarda el resultado de la validación SST por persona (almacen/validacion_sst.go).
type validacionSSTBase interface {
	ValidacionSSTDe(ctx context.Context, postulacionID string) (almacen.ValidacionSST, error)
	GuardarValidacionSST(ctx context.Context, usuarioID, postulacionID, aceptado, observaciones, claveAlmacen string) (almacen.ValidacionSST, error)
}

const (
	sinBaseValidacionSST = "La validación SST se guarda en la base de datos, que no está configurada"
	maxBytesPDFSST       = 30 << 20
	msgPDFSSTGrande      = "El PDF supera los 30 MB"
)

// ManejarValidacionSST devuelve lo guardado (vacío si aún no hay).
// GET /api/postulaciones/{id}/validacion-sst
func (c *ControladorRRHH) ManejarValidacionSST(w http.ResponseWriter, r *http.Request) {
	if c.validacionSST == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValidacionSST})
		return
	}
	v, err := c.validacionSST.ValidacionSSTDe(r.Context(), r.PathValue("id"))
	responderValidacionSST(w, v, err, "leer")
}

// ManejarGuardarValidacionSST registra (una sola vez, solo SST) si es aceptado (si|no), las observaciones y el PDF de
// soporte, que es obligatorio y queda en S3. Todo llega junto: no puede quedar una validación sin su PDF.
// PUT /api/postulaciones/{id}/validacion-sst  multipart: aceptado, observaciones, archivo
func (c *ControladorRRHH) ManejarGuardarValidacionSST(w http.ResponseWriter, r *http.Request) {
	fallo := func(codigo int, mensaje string) {
		ResponderJSON(w, codigo, map[string]string{"error": mensaje})
	}
	if c.validacionSST == nil {
		fallo(http.StatusServiceUnavailable, sinBaseValidacionSST)
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		fallo(http.StatusUnauthorized, "sesión no iniciada o vencida")
		return
	}
	if u.Rol != almacen.RolSST { // defensa en profundidad; la habilitación (proceso aprobado + SIES24 si) la exige el middleware
		fallo(http.StatusForbidden, "Solo la cuenta de SST puede registrar la validación SST")
		return
	}
	if c.nube == nil {
		fallo(http.StatusServiceUnavailable, "El PDF de la validación SST necesita el bucket de S3 configurado")
		return
	}
	id := r.PathValue("id")
	// Si ya está registrada no se recibe ni se sube nada.
	previa, err := c.validacionSST.ValidacionSSTDe(r.Context(), id)
	if err == nil && previa.Aceptado != "" {
		err = almacen.ErrYaRegistrado
	}
	if err != nil {
		responderValidacionSST(w, previa, err, "guardar")
		return
	}

	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(plazoLecturaDocumento)) // un error aquí solo significa que queda el plazo general
	_ = rc.SetWriteDeadline(time.Now().Add(plazoEscrituraDocumento))
	r.Body = http.MaxBytesReader(w, r.Body, maxBytesPDFSST+(1<<20)) // el margen es el sobre multipart y las observaciones
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var excedido *http.MaxBytesError
		if errors.As(err, &excedido) {
			fallo(http.StatusRequestEntityTooLarge, msgPDFSSTGrande)
		} else {
			fallo(http.StatusBadRequest, "cuerpo inválido")
		}
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	aceptado := r.PostFormValue("aceptado")
	if aceptado != "si" && aceptado != "no" {
		fallo(http.StatusBadRequest, almacen.ErrAceptadoInvalido.Error())
		return
	}
	observaciones := strings.ReplaceAll(r.PostFormValue("observaciones"), "\r\n", "\n")
	archivo, cabecera, err := r.FormFile("archivo")
	if err != nil {
		fallo(http.StatusBadRequest, "Adjunta el PDF de soporte: es obligatorio")
		return
	}
	defer archivo.Close()
	if cabecera.Size > maxBytesPDFSST {
		fallo(http.StatusRequestEntityTooLarge, msgPDFSSTGrande)
		return
	}
	cedula := c.cedulaDe(r.Context(), id)
	if cedula == "" {
		// 422 y no 409: el frontend entiende 409 como "ya registrado".
		fallo(http.StatusUnprocessableEntity, "La persona no tiene la cédula registrada")
		return
	}

	temporal, err := os.CreateTemp("", "sst-*.pdf")
	if err != nil {
		log.Printf("[!] No se pudo crear el temporal del PDF de SST: %v", err)
		fallo(http.StatusInternalServerError, "No fue posible guardar el archivo")
		return
	}
	_ = temporal.Close()
	defer os.Remove(temporal.Name())
	tam, err := guardarPDF(temporal.Name(), archivo)
	if errors.Is(err, errNoEsPDF) {
		fallo(http.StatusUnsupportedMediaType, "El archivo debe ser un PDF")
		return
	}
	if err != nil {
		log.Printf("[!] No se pudo guardar el PDF de SST: %v", err)
		fallo(http.StatusInternalServerError, "No fue posible guardar el archivo")
		return
	}
	comprimirPDF(r.Context(), temporal.Name(), tam)

	// Nombre único: un segundo intento simultáneo nunca pisa el PDF del que quedó registrado.
	unico, err := uuid.NewV7()
	if err != nil {
		fallo(http.StatusInternalServerError, "No fue posible guardar el archivo")
		return
	}
	clave := cedula + "/validacion-sst/validacion-sst-" + unico.String() + ".pdf"
	err = subirConCupo(r.Context(), c.nube, clave, temporal.Name())
	if errors.Is(err, errServidorOcupado) {
		fallo(http.StatusServiceUnavailable, "Hay muchas cargas a la vez. Inténtalo de nuevo en un momento.")
		return
	}
	if err != nil {
		log.Printf("[!] No se pudo subir a S3 el PDF de SST (%s): %v", id, err)
		fallo(http.StatusBadGateway, "No fue posible subir el PDF. Inténtalo de nuevo.")
		return
	}
	// Ya está en S3: se registra aunque el navegador se haya desconectado.
	ctx := context.WithoutCancel(r.Context())
	v, err := c.validacionSST.GuardarValidacionSST(ctx, u.ID, id, aceptado, observaciones, clave)
	if err == nil {
		c.sincronizarColaNotificaciones(ctx, id, v.Aceptado)
	} else if errors.Is(err, almacen.ErrYaRegistrado) || errors.Is(err, almacen.ErrPostulacionNoEncontrada) {
		// Solo con la certeza de que no quedó registrado: ante otro fallo el INSERT pudo haber entrado.
		if errBorrar := c.nube.Borrar(ctx, clave); errBorrar != nil {
			log.Printf("[!] Quedó en S3 sin borrar %s: %v", clave, errBorrar)
		}
	}
	responderValidacionSST(w, v, err, "guardar")
}

// ManejarPDFValidacionSST sirve el PDF de soporte. GET /api/postulaciones/{id}/validacion-sst/pdf
func (c *ControladorRRHH) ManejarPDFValidacionSST(w http.ResponseWriter, r *http.Request) {
	if c.validacionSST == nil || c.nube == nil {
		http.NotFound(w, r)
		return
	}
	v, err := c.validacionSST.ValidacionSSTDe(r.Context(), r.PathValue("id"))
	if err != nil {
		responderValidacionSST(w, v, err, "leer")
		return
	}
	if v.ClaveAlmacen == "" {
		http.NotFound(w, r)
		return
	}
	f, err := c.nube.Abrir(r.Context(), v.ClaveAlmacen)
	if err != nil {
		log.Printf("[!] No se pudo abrir %s en S3: %v", v.ClaveAlmacen, err)
		http.Error(w, "error leyendo el PDF", http.StatusBadGateway)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="validacion-sst.pdf"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute)) // 30 MB en red lenta
	_, _ = io.Copy(w, f)
}

func responderValidacionSST(w http.ResponseWriter, v almacen.ValidacionSST, err error, accion string) {
	switch {
	case errors.Is(err, almacen.ErrAceptadoInvalido):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, almacen.ErrYaRegistrado):
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case err != nil:
		log.Printf("[!] No se pudo %s la validación SST: %v", accion, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible " + accion + " la validación SST (¿se aplicaron las migraciones 030 y 040?)"})
	default:
		ResponderJSON(w, http.StatusOK, v)
	}
}
