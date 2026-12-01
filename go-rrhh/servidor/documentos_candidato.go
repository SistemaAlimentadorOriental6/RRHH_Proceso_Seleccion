package servidor

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"go-rrhh/almacen"
	"go-rrhh/almacenamiento"
)

// documentosBase guarda el registro de los PDF que carga cada persona (almacen/documentos_candidato.go).
type documentosBase interface {
	PostulacionExiste(ctx context.Context, postulacionID string) (bool, error)
	DocumentosCandidato(ctx context.Context, postulacionID string) ([]almacen.DocumentoCandidato, error)
	GuardarDocumentoCandidato(ctx context.Context, d almacen.DocumentoCandidato, unico bool) ([]almacen.DocumentoCandidato, error)
	BorrarDocumentoCandidato(ctx context.Context, postulacionID, documentoID string) (almacen.DocumentoCandidato, bool, error)
}

// almacenArchivos es el bucket donde quedan los PDF (almacenamiento.S3); los tests lo reemplazan.
type almacenArchivos interface {
	SubirPDF(ctx context.Context, clave, rutaLocal string) error
	Borrar(ctx context.Context, clave string) error
	Abrir(ctx context.Context, clave string) (io.ReadCloser, error)
}

// Una subida puede tardar minutos con datos móviles; el servidor corta las peticiones a los 30 s (lectura) y 60 s
// (escritura), así que esta ruta pide más plazo. 40 MB a 1 Mbps son unos 5,5 minutos.
const (
	plazoLecturaDocumento   = 10 * time.Minute
	plazoEscrituraDocumento = 14 * time.Minute // recibir el archivo + subirlo a S3 (hasta 3 min) + responder
	esperaCupoS3            = 30 * time.Second
)

// cupoS3 limita cuántos PDF se suben a S3 a la vez en este servidor: con muchas personas cargando, el resto espera
// su turno en vez de saturar la red y el disco. Recibir el archivo del navegador no gasta cupo.
var cupoS3 = make(chan struct{}, 8)

// carpetaDocumentos es la carpeta, dentro de la de cada cédula, donde quedan los documentos de la persona.
const carpetaDocumentos = "documentos-personales"

var (
	noSeguroClave = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
)

// claveDocumento es la clave en el bucket: <cédula>/documentos-personales/<nombre>. Las secciones de un solo archivo
// usan siempre el mismo nombre (subir otro lo reemplaza); las de varios añaden un identificador y el nombre original.
func claveDocumento(cedula, tipo string, multiple bool, docID, original string) string {
	nombre := tipo + ".pdf"
	if multiple {
		base := strings.TrimSuffix(noSeguroClave.ReplaceAllString(nombreArchivo(original), "_"), ".pdf")
		if r := []rune(base); len(r) > 60 {
			base = string(r[:60])
		}
		nombre = tipo + "_" + docID[:8] + "_" + base + ".pdf"
	}
	return cedula + "/" + carpetaDocumentos + "/" + nombre
}

const (
	maxBytesDocumento       = 40 << 20 // 40 MB por archivo
	maxDocumentosPorTipo    = 10
	rutaDocumentosCandidato = "/api/documentos-candidato/"
)

// tiposDocumento son las secciones de la página de carga. true: la persona puede subir varios archivos.
var tiposDocumento = map[string]bool{
	"cedula": false, "certificados_laborales": true, "certificados_estudio": true, "eps": false, "afp": false,
	"semanas_cotizadas": false, "licencia": false, "hoja_vida": false, "referencia_personal": false, "referencia_familiar": false,
}

func (c *ControladorRRHH) dirDocumentos(postulacionID string) string {
	return filepath.Join(c.cfg.DirectorioDescargas, "documentos", postulacionID)
}

// ManejarDocumentosCandidato lista lo cargado y el nombre de la persona.
// GET /api/documentos-candidato/{id}
// shortcut: la página es pública y el id de la postulación (UUID v7) es la única credencial; pasar a un token de
// un solo uso (como /validar-datos) si el enlace se va a compartir fuera de WhatsApp.
func (c *ControladorRRHH) ManejarDocumentosCandidato(w http.ResponseWriter, r *http.Request) {
	id, ok := c.postulacionDocumentos(w, r)
	if !ok {
		return
	}
	lista, err := c.documentos.DocumentosCandidato(r.Context(), id)
	if err != nil {
		log.Printf("[!] No se pudieron leer los documentos de %s: %v", id, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los documentos (¿se aplicó la migración 028?)"})
		return
	}
	nombre := ""
	if c.trabajos != nil {
		if _, cand, err := c.trabajos.CandidatoPorPostulacion(r.Context(), id); err == nil && cand != nil {
			nombre = cand.Nombre
		}
	}
	ResponderJSON(w, http.StatusOK, map[string]any{"nombre": nombre, "documentos": lista, "max_bytes": maxBytesDocumento, "max_por_tipo": maxDocumentosPorTipo})
}

// postulacionDocumentos valida el id de la ruta y que la postulación exista.
func (c *ControladorRRHH) postulacionDocumentos(w http.ResponseWriter, r *http.Request) (string, bool) {
	if c.documentos == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La carga de documentos necesita la base de datos, que no está configurada"})
		return "", false
	}
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "Este enlace no es válido"})
		return "", false
	}
	existe, err := c.documentos.PostulacionExiste(r.Context(), id)
	if err != nil {
		log.Printf("[!] No se pudo validar la postulación %s: %v", id, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible validar el enlace"})
		return "", false
	}
	if !existe {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "Este enlace no es válido"})
		return "", false
	}
	return id, true
}

// ManejarSubirDocumento recibe un PDF (multipart, campo "archivo") de un tipo de documento.
// POST /api/documentos-candidato/{id}?tipo=cedula
func (c *ControladorRRHH) ManejarSubirDocumento(w http.ResponseWriter, r *http.Request) {
	id, ok := c.postulacionDocumentos(w, r)
	if !ok {
		return
	}
	tipo := r.URL.Query().Get("tipo")
	multiple, valido := tiposDocumento[tipo]
	if !valido {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "tipo de documento inválido"})
		return
	}
	if multiple {
		lista, err := c.documentos.DocumentosCandidato(r.Context(), id)
		if err != nil {
			ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los documentos"})
			return
		}
		n := 0
		for _, d := range lista {
			if d.Tipo == tipo {
				n++
			}
		}
		if n >= maxDocumentosPorTipo {
			ResponderJSON(w, http.StatusConflict, map[string]string{"error": "Ya cargaste el máximo de archivos para este documento"})
			return
		}
	}

	docID, err := uuid.NewV7()
	if err != nil {
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el archivo"})
		return
	}
	// Con el bucket configurado se necesita la cédula (su carpeta) y el PDF pasa por un archivo temporal.
	cedula := ""
	if c.nube != nil {
		if cedula = c.cedulaDe(r.Context(), id); cedula == "" {
			ResponderJSON(w, http.StatusConflict, map[string]string{"error": "Tu cédula aún no está registrada; comunícate con RRHH"})
			return
		}
	}
	dir := c.dirDocumentos(id)
	if c.nube != nil {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("[!] No se pudo crear %s: %v", dir, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el archivo"})
		return
	}
	destino := filepath.Join(dir, docID.String()+".pdf")
	nombre, bytes, ok := recibirPDF(w, r, destino)
	if !ok {
		return
	}

	bytes = comprimirPDF(r.Context(), destino, bytes)

	doc := almacen.DocumentoCandidato{
		ID: docID.String(), PostulacionID: id, Tipo: tipo, Bytes: bytes,
		Nombre: nombre,
	}
	if c.nube != nil {
		// shortcut: el archivo se sube a S3 después de recibirlo entero; subir en paralelo mientras llega ahorraría segundos.
		doc.ClaveAlmacen = claveDocumento(cedula, tipo, multiple, doc.ID, doc.Nombre)
		err := subirConCupo(r.Context(), c.nube, doc.ClaveAlmacen, destino)
		if err != nil {
			_ = os.Remove(destino)
		}
		if errors.Is(err, errServidorOcupado) {
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Hay muchas personas cargando documentos. Inténtalo de nuevo en un momento."})
			return
		}
		if err != nil {
			log.Printf("[!] No se pudo subir el documento a S3 (postulación %s): %v", id, err)
			ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No pudimos guardar tu archivo. Inténtalo de nuevo en un momento."})
			return
		}
	}
	anteriores, err := c.documentos.GuardarDocumentoCandidato(r.Context(), doc, !multiple)
	if err != nil {
		_ = os.Remove(destino)
		if doc.ClaveAlmacen != "" {
			c.borrarArchivo(r.Context(), id, almacen.DocumentoCandidato{ID: doc.ID, ClaveAlmacen: doc.ClaveAlmacen})
		}
		log.Printf("[!] No se pudo registrar el documento: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el archivo (¿se aplicó la migración 028?)"})
		return
	}
	for _, viejo := range anteriores {
		if viejo.ClaveAlmacen == doc.ClaveAlmacen && doc.ClaveAlmacen != "" {
			continue // misma clave: la subida ya lo reemplazó
		}
		c.borrarArchivo(r.Context(), id, viejo)
	}
	// Con S3, destino es un temporal y lo borra la copia al terminar; en disco es el archivo definitivo.
	c.copiarSubidaAHistoria(r.Context(), id, tipo, destino, c.nube != nil)
	ResponderJSON(w, http.StatusOK, doc)
}

// recibirPDF guarda en destino el PDF que llega en el campo multipart "archivo" y devuelve su nombre y tamaño. Si
// falla ya respondió al cliente (sin dejar el archivo) y devuelve ok=false.
func recibirPDF(w http.ResponseWriter, r *http.Request, destino string) (nombre string, bytes int64, ok bool) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(plazoLecturaDocumento)) // un error aquí solo significa que el plazo queda el general
	_ = rc.SetWriteDeadline(time.Now().Add(plazoEscrituraDocumento))
	r.Body = http.MaxBytesReader(w, r.Body, maxBytesDocumento+(1<<20)) // el margen es el sobre multipart
	lector, err := r.MultipartReader()
	if err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "cuerpo inválido"})
		return
	}
	var parte *multipart.Part
	for {
		p, err := lector.NextPart()
		if err != nil {
			ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "No llegó ningún archivo"})
			return
		}
		if p.FormName() == "archivo" {
			parte = p
			break
		}
	}

	bytes, err = guardarPDF(destino, parte)
	if err != nil {
		_ = os.Remove(destino)
		var excedido *http.MaxBytesError
		switch {
		case errors.As(err, &excedido) || errors.Is(err, errDocumentoGrande):
			ResponderJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "El archivo supera los 40 MB"})
		case errors.Is(err, errNoEsPDF):
			ResponderJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "El archivo debe ser un PDF"})
		default:
			log.Printf("[!] No se pudo guardar el documento: %v", err)
			ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible guardar el archivo"})
		}
		return
	}

	return nombreArchivo(parte.FileName()), bytes, true
}

// ManejarArchivoDocumento entrega el PDF de un documento cargado, para verlo o descargarlo desde RRHH (requiere sesión).
// GET /api/postulaciones/{id}/documentos-candidato/{documento}/archivo[?descargar=1]
func (c *ControladorRRHH) ManejarArchivoDocumento(w http.ResponseWriter, r *http.Request) {
	if c.documentos == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Los documentos necesitan la base de datos, que no está configurada"})
		return
	}
	id, docID := r.PathValue("id"), r.PathValue("documento")
	lista, err := c.documentos.DocumentosCandidato(r.Context(), id)
	if err != nil {
		log.Printf("[!] No se pudieron leer los documentos de %s: %v", id, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los documentos"})
		return
	}
	var doc *almacen.DocumentoCandidato
	for i := range lista {
		if lista[i].ID == docID {
			doc = &lista[i]
		}
	}
	if doc == nil {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "Documento no encontrado"})
		return
	}
	var f io.ReadCloser
	switch {
	case doc.ClaveAlmacen != "" && c.nube != nil:
		f, err = c.nube.Abrir(r.Context(), doc.ClaveAlmacen)
	case doc.ClaveAlmacen == "":
		// doc.ID es un UUID (viene del registro), así que no escapa del directorio.
		f, err = os.Open(filepath.Join(c.dirDocumentos(id), doc.ID+".pdf"))
	default:
		err = errors.New("el bucket de S3 no está configurado")
	}
	if err != nil {
		log.Printf("[!] No se pudo abrir el documento %s: %v", doc.ID, err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No fue posible leer el archivo"})
		return
	}
	defer f.Close()
	disposicion := "inline"
	if r.URL.Query().Get("descargar") == "1" {
		disposicion = "attachment"
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposicion, map[string]string{"filename": doc.Nombre}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	if doc.Bytes > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(doc.Bytes, 10))
	}
	// 40 MB por una red lenta tardan más que el WriteTimeout general.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	_, _ = io.Copy(w, f)
}

// ManejarBorrarDocumento quita un archivo que la persona cargó.
// DELETE /api/documentos-candidato/{id}/{documento}
func (c *ControladorRRHH) ManejarBorrarDocumento(w http.ResponseWriter, r *http.Request) {
	id, ok := c.postulacionDocumentos(w, r)
	if !ok {
		return
	}
	docID := r.PathValue("documento")
	quitado, borrado, err := c.documentos.BorrarDocumentoCandidato(r.Context(), id, docID)
	if err != nil {
		log.Printf("[!] No se pudo borrar el documento: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible quitar el archivo"})
		return
	}
	if !borrado {
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "El archivo no existe"})
		return
	}
	c.borrarArchivo(r.Context(), id, quitado)
	ResponderJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

var (
	errNoEsPDF         = errors.New("el archivo no es un PDF")
	errDocumentoGrande = errors.New("el archivo supera el máximo")
)

// guardarPDF copia la parte al archivo destino sin cargarla en memoria; exige la firma %PDF- y el tope de tamaño.
func guardarPDF(destino string, parte io.Reader) (int64, error) {
	lector := bufio.NewReader(parte)
	if firma, err := lector.Peek(5); err != nil || string(firma) != "%PDF-" {
		return 0, errNoEsPDF
	}
	f, err := os.Create(destino)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, io.LimitReader(lector, maxBytesDocumento+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxBytesDocumento {
		err = errDocumentoGrande
	}
	return n, err
}

// nombreArchivo deja solo el nombre del archivo, recortado a lo que cabe en la base.
func nombreArchivo(nombre string) string {
	nombre = strings.TrimSpace(filepath.Base(strings.ReplaceAll(nombre, "\\", "/")))
	if r := []rune(nombre); len(r) > 200 {
		nombre = string(r[:200])
	}
	if nombre == "" || nombre == "." {
		return "documento.pdf"
	}
	return nombre
}

// cedulaDe devuelve solo los dígitos de la cédula de la postulación ("" si no hay).
func (c *ControladorRRHH) cedulaDe(ctx context.Context, postulacionID string) string {
	if c.trabajos == nil {
		return ""
	}
	_, cand, err := c.trabajos.CandidatoPorPostulacion(ctx, postulacionID)
	if err != nil || cand == nil {
		return ""
	}
	return soloDigitos(cand.Cedula)
}

// borrarArchivo quita el archivo de un registro ya eliminado, del bucket o del disco. Un fallo solo se anota:
// el registro ya no existe y el archivo huérfano no afecta a la persona.
func (c *ControladorRRHH) borrarArchivo(ctx context.Context, postulacionID string, d almacen.DocumentoCandidato) {
	if d.ClaveAlmacen == "" {
		// d.ID es un UUID (viene del registro), así que no escapa del directorio.
		_ = os.Remove(filepath.Join(c.dirDocumentos(postulacionID), d.ID+".pdf"))
		return
	}
	if c.nube == nil {
		log.Printf("[!] Quedó en S3 sin borrar (el bucket no está configurado): %s", d.ClaveAlmacen)
		return
	}
	if err := c.nube.Borrar(context.WithoutCancel(ctx), d.ClaveAlmacen); err != nil {
		log.Printf("[!] No se pudo borrar %s de S3: %v", d.ClaveAlmacen, err)
	}
}

// conectarBucketDocumentos usa el bucket de S3 si están las cuatro variables AWS_*; si no, los PDF quedan en disco.
// Comprobar el bucket al arrancar solo avisa: HeadBucket exige el permiso s3:ListBucket, que unas credenciales que
// solo pueden escribir no tienen. Caer en silencio al disco escondería el problema, así que con las variables completas
// siempre se usa S3 y un fallo real aparece al subir (502 y el motivo en el log).
func (c *ControladorRRHH) conectarBucketDocumentos() {
	cfg := almacenamiento.Config{
		AccessKeyID: c.cfg.AWSAccessKeyID, SecretAccessKey: c.cfg.AWSSecretAccessKey, Region: c.cfg.AWSRegion, Bucket: c.cfg.AWSBucket,
	}
	if !cfg.Completa() {
		log.Printf("[documentos] sin AWS_* completas: los PDF se guardan en disco")
		return
	}
	s3, err := almacenamiento.NuevoS3(context.Background(), cfg)
	if err != nil {
		log.Printf("[!] No se pudo crear el cliente de S3 (los PDF se guardan en disco): %v", err)
		return
	}
	c.nube = s3
	if err := s3.Verificar(context.Background()); err != nil {
		log.Printf("[!] No se pudo comprobar el bucket %q (puede faltar el permiso s3:ListBucket; se intentará subir igual): %v", cfg.Bucket, err)
	}
	log.Printf("[documentos] los PDF se guardan en el bucket %q (%s)", cfg.Bucket, cfg.Region)
}

var errServidorOcupado = errors.New("demasiadas subidas a la vez")

// subirConCupo sube el archivo cuando haya un turno libre; si no lo hay en esperaCupoS3, devuelve errServidorOcupado.
func subirConCupo(ctx context.Context, nube almacenArchivos, clave, ruta string) error {
	select {
	case cupoS3 <- struct{}{}:
		defer func() { <-cupoS3 }()
	case <-time.After(esperaCupoS3):
		return errServidorOcupado
	case <-ctx.Done():
		return ctx.Err()
	}
	return nube.SubirPDF(ctx, clave, ruta)
}
