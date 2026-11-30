package servidor

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/almacen"
)

// psicosensometricaBase lee los datos de la persona y guarda el resultado en SIMA (almacen/psicosensometrica.go).
type psicosensometricaBase interface {
	DatosParaPsicosensometrica(ctx context.Context, postulacionID string) (almacen.DatosPsicosensometrica, error)
	GuardarPsicosensometrica(ctx context.Context, usuarioID, postulacionID, fechaPrueba, estado, mensaje, urlSima string, captura []byte) (almacen.PruebaPsicosensometrica, error)
	Psicosensometricas(ctx context.Context, f almacen.FiltroPersonas) ([]almacen.PruebaPsicosensometrica, error)
	CapturaPsicosensometrica(ctx context.Context, postulacionID string) ([]byte, error)
	DatosParaInformePsicosensometrica(ctx context.Context, postulacionID string) (string, time.Time, error)
	GuardarInformePsicosensometrica(ctx context.Context, postulacionID string, pdf []byte) error
	InformePsicosensometrica(ctx context.Context, postulacionID string) ([]byte, error)
	DatosParaPDFPsicosensometrica(ctx context.Context, postulacionID string) (cedula, fechaCita string, err error)
	GuardarPDFPsicosensometrica(ctx context.Context, usuarioID, postulacionID, fechaPrueba, clave string) (almacen.PruebaPsicosensometrica, error)
	ClavePDFPsicosensometrica(ctx context.Context, postulacionID string) (string, error)
}

// ManejarTraerInformePsicosensometrica descarga de SIMA el PDF del informe de la persona y lo guarda.
// 404 si SIMA aún no la lista (no ha presentado la prueba). POST /api/postulaciones/{id}/psicosensometrica/informe
func (c *ControladorRRHH) ManejarTraerInformePsicosensometrica(w http.ResponseWriter, r *http.Request) {
	if c.psicosensometrica == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La prueba psicosensométrica se guarda en la base de datos, que no está configurada"})
		return
	}
	if _, ok := c.usuarioDe(r); !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	postulacion := r.PathValue("id")
	cedula, registrada, err := c.psicosensometrica.DatosParaInformePsicosensometrica(r.Context(), postulacion)
	switch {
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "La persona aún no está registrada en SIMA"})
		return
	case err != nil:
		log.Printf("[!] No se pudieron leer los datos del informe de SIMA: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los datos de la persona"})
		return
	}

	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(3 * time.Minute))
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 150*time.Second)
	defer cancel()
	pdf, err := c.agenteSima.DescargarInforme(ctx, cedula, registrada)
	switch {
	case errors.Is(err, agentes.ErrInformeNoDisponible):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case err != nil:
		log.Printf("[!] Informe SIMA %s: %v", postulacion, err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if err := c.psicosensometrica.GuardarInformePsicosensometrica(ctx, postulacion, pdf); err != nil {
		log.Printf("[!] No se pudo guardar el informe de SIMA (%s): %v", postulacion, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "Se descargó el informe pero no fue posible guardarlo"})
		return
	}
	ResponderJSON(w, http.StatusOK, map[string]bool{"ok": true}) // pedirJson siempre lee JSON: un 204 sin cuerpo lo rompe
}

// ManejarInformePsicosensometrica sirve el PDF del informe guardado. GET /api/postulaciones/{id}/psicosensometrica/informe
func (c *ControladorRRHH) ManejarInformePsicosensometrica(w http.ResponseWriter, r *http.Request) {
	if c.psicosensometrica == nil {
		http.NotFound(w, r)
		return
	}
	pdf, err := c.psicosensometrica.InformePsicosensometrica(r.Context(), r.PathValue("id"))
	if err != nil {
		log.Printf("[!] No se pudo leer el informe de SIMA: %v", err)
		http.Error(w, "error leyendo el informe", http.StatusInternalServerError)
		return
	}
	if len(pdf) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="informe-psicosensometrica.pdf"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pdf)
}

// ManejarPsicosensometricasDelDia lista los resultados de SIMA de las personas confirmadas para un día.
// GET /api/pruebas-psicosensometricas?fecha=AAAA-MM-DD
func (c *ControladorRRHH) ManejarPsicosensometricasDelDia(w http.ResponseWriter, r *http.Request) {
	if c.psicosensometrica == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La prueba psicosensométrica se guarda en la base de datos, que no está configurada"})
		return
	}
	fecha := r.URL.Query().Get("fecha")
	if _, err := time.Parse("2006-01-02", fecha); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "fecha debe ser AAAA-MM-DD"})
		return
	}
	lista, err := c.psicosensometrica.Psicosensometricas(r.Context(), almacen.FiltroPersonas{Desde: fecha, Hasta: fecha})
	if err != nil {
		log.Printf("[!] No se pudieron leer las pruebas psicosensométricas: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer las pruebas de la base de datos"})
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}

// ManejarRealizarPsicosensometrica registra a la persona en SIMA con los datos de su formulario de selección y guarda
// el resultado con la captura del formulario lleno. 409 si SIMA ya la tiene.
// POST /api/postulaciones/{id}/psicosensometrica
func (c *ControladorRRHH) ManejarRealizarPsicosensometrica(w http.ResponseWriter, r *http.Request) {
	if c.psicosensometrica == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La prueba psicosensométrica se guarda en la base de datos, que no está configurada"})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	postulacion := r.PathValue("id")
	datos, err := c.psicosensometrica.DatosParaPsicosensometrica(r.Context(), postulacion)
	switch {
	case errors.Is(err, almacen.ErrPsicoYaCompletada):
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case errors.Is(err, almacen.ErrPostulacionNoEncontrada), errors.Is(err, almacen.ErrSinFormularioSeleccion):
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	case err != nil:
		log.Printf("[!] No se pudieron leer los datos para SIMA: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los datos de la persona"})
		return
	}
	sima, err := agentes.DatosSimaDeFormulario(datos.Cedula, datos.Respuestas)
	if err != nil {
		ResponderJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}

	// El recorrido en SIMA tarda más que el plazo normal de respuesta. Tampoco se corta si la pantalla se cierra:
	// SIMA pudo guardar y el resultado tiene que quedar registrado.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(3 * time.Minute))
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 150*time.Second)
	defer cancel()
	res, err := c.agenteSima.Registrar(ctx, sima)
	estado, mensaje := almacen.PsicoCompletado, res.Mensaje
	if err != nil {
		log.Printf("[!] SIMA %s: %v", postulacion, err)
		estado, mensaje = almacen.PsicoError, err.Error()
	} else if !res.Guardado {
		estado = almacen.PsicoError
	}
	guardada, err := c.psicosensometrica.GuardarPsicosensometrica(ctx, u.ID, postulacion, datos.FechaCita, estado, mensaje, res.URL, res.Captura)
	if err != nil {
		log.Printf("[!] No se pudo guardar el resultado de SIMA (%s, estado %s): %v", postulacion, estado, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "SIMA respondió pero no fue posible guardar el resultado"})
		return
	}
	ResponderJSON(w, http.StatusOK, guardada)
}

// ManejarCapturaPsicosensometrica sirve el JPEG del formulario de SIMA lleno, tomado antes de guardar.
// GET /api/postulaciones/{id}/psicosensometrica/captura
func (c *ControladorRRHH) ManejarCapturaPsicosensometrica(w http.ResponseWriter, r *http.Request) {
	if c.psicosensometrica == nil {
		http.NotFound(w, r)
		return
	}
	captura, err := c.psicosensometrica.CapturaPsicosensometrica(r.Context(), r.PathValue("id"))
	if err != nil {
		log.Printf("[!] No se pudo leer la captura de SIMA: %v", err)
		http.Error(w, "error leyendo la captura", http.StatusInternalServerError)
		return
	}
	if len(captura) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(captura)
}

// ManejarCargarPDFPsicosensometrica completa la prueba con el PDF del resultado (multipart, campo "archivo"), que queda
// en S3. Solo RRHH; 409 si SIMA ya la registró. El contenido del PDF no se valida: lo revisa quien lo carga.
// POST /api/postulaciones/{id}/psicosensometrica/pdf
func (c *ControladorRRHH) ManejarCargarPDFPsicosensometrica(w http.ResponseWriter, r *http.Request) {
	if c.psicosensometrica == nil || c.nube == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Cargar el PDF necesita la base de datos y el bucket de S3 configurados"})
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if u.Rol != almacen.RolRRHH {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de RRHH puede cargar el PDF"})
		return
	}
	postulacion := r.PathValue("id")
	fallaBase := func(err error) {
		switch {
		case errors.Is(err, almacen.ErrPsicoRegistradaSima):
			ResponderJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		case errors.Is(err, almacen.ErrPostulacionNoEncontrada):
			ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "La persona no tiene una cita confirmada"})
		default:
			log.Printf("[!] No se pudo guardar el PDF psicosensométrico (%s): %v", postulacion, err)
			ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el PDF (¿se aplicó la migración 039?)"})
		}
	}
	cedula, fechaCita, err := c.psicosensometrica.DatosParaPDFPsicosensometrica(r.Context(), postulacion)
	if err != nil {
		fallaBase(err)
		return
	}
	if cedula = soloDigitos(cedula); cedula == "" {
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "La persona no tiene la cédula registrada"})
		return
	}

	temporal, err := os.CreateTemp("", "psico-*.pdf")
	if err != nil {
		log.Printf("[!] No se pudo crear el temporal del PDF: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el archivo"})
		return
	}
	_ = temporal.Close()
	defer os.Remove(temporal.Name())
	_, tam, ok := recibirPDF(w, r, temporal.Name())
	if !ok {
		return
	}
	comprimirPDF(r.Context(), temporal.Name(), tam)

	// shortcut: la clave es por cédula, así que dos postulaciones de la misma persona comparten PDF; añadir el id de
	// la postulación si cada vacante necesita el suyo.
	clave := cedula + "/psicosensometrica/informe.pdf"
	err = subirConCupo(r.Context(), c.nube, clave, temporal.Name())
	if errors.Is(err, errServidorOcupado) {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Hay muchas cargas a la vez. Inténtalo de nuevo en un momento."})
		return
	}
	if err != nil {
		log.Printf("[!] No se pudo subir a S3 el PDF psicosensométrico (%s): %v", postulacion, err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No fue posible subir el PDF. Inténtalo de nuevo."})
		return
	}
	guardada, err := c.psicosensometrica.GuardarPDFPsicosensometrica(r.Context(), u.ID, postulacion, fechaCita, clave)
	if err != nil {
		fallaBase(err)
		return
	}
	ResponderJSON(w, http.StatusOK, guardada)
}

// ManejarPDFPsicosensometrica sirve el PDF cargado. GET /api/postulaciones/{id}/psicosensometrica/pdf
func (c *ControladorRRHH) ManejarPDFPsicosensometrica(w http.ResponseWriter, r *http.Request) {
	if c.psicosensometrica == nil || c.nube == nil {
		http.NotFound(w, r)
		return
	}
	clave, err := c.psicosensometrica.ClavePDFPsicosensometrica(r.Context(), r.PathValue("id"))
	if err != nil {
		log.Printf("[!] No se pudo leer el PDF psicosensométrico: %v", err)
		http.Error(w, "error leyendo el PDF", http.StatusInternalServerError)
		return
	}
	if clave == "" {
		http.NotFound(w, r)
		return
	}
	f, err := c.nube.Abrir(r.Context(), clave)
	if err != nil {
		log.Printf("[!] No se pudo abrir %s en S3: %v", clave, err)
		http.Error(w, "error leyendo el PDF", http.StatusBadGateway)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="prueba-psicosensometrica.pdf"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute)) // 40 MB en red lenta
	_, _ = io.Copy(w, f)
}
