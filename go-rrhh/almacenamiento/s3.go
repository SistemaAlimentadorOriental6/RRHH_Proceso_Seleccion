// Package almacenamiento guarda archivos en un bucket de S3.
package almacenamiento

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// ErrObjetoNoEncontrado indica que la clave solicitada no existe en el bucket.
var ErrObjetoNoEncontrado = errors.New("objeto no encontrado en S3")

// plazoSubida es lo máximo que puede tardar subir un archivo (incluidos los reintentos del SDK).
const plazoSubida = 3 * time.Minute

// S3 sube y borra archivos de un bucket. S3 no tiene carpetas: "cedula/documentos-personales/x.pdf" es una sola
// clave, y las "carpetas" existen mientras haya archivos con ese prefijo (no hay que crearlas ni buscarlas).
// shortcut: usa manager.Uploader, que el SDK marca como obsoleto (reemplazo: feature/s3/transfermanager); sigue funcionando.
type S3 struct {
	cliente *s3.Client
	subidor *manager.Uploader
	bucket  string
	region  string
}

// Config son los datos de acceso al bucket.
type Config struct {
	AccessKeyID, SecretAccessKey, Region, Bucket string
}

// Completa dice si están los cuatro datos.
func (c Config) Completa() bool {
	return c.AccessKeyID != "" && c.SecretAccessKey != "" && c.Region != "" && c.Bucket != ""
}

// NuevoS3 arma el cliente. El SDK reintenta solo (hasta 5 intentos con espera creciente) los fallos de red y los 5xx.
func NuevoS3(ctx context.Context, c Config) (*S3, error) {
	if !c.Completa() {
		return nil, errors.New("faltan AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, AWS_REGION o AWS_BUCKET")
	}
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(c.Region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(c.AccessKeyID, c.SecretAccessKey, "")),
		config.WithRetryMaxAttempts(5),
	)
	if err != nil {
		return nil, err
	}
	cliente := s3.NewFromConfig(cfg)
	return &S3{
		cliente: cliente,
		// Un archivo de 40 MB sube en partes de 10 MB, varias a la vez.
		subidor: manager.NewUploader(cliente, func(u *manager.Uploader) { u.PartSize = 10 << 20; u.Concurrency = 4 }),
		bucket:  c.Bucket,
		region:  c.Region,
	}, nil
}

// URLObjeto devuelve la URL HTTPS del objeto dentro del bucket de Amazon S3.
func (s *S3) URLObjeto(clave string) string {
	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.bucket, s.region, strings.TrimPrefix(clave, "/"))
}

// Verificar comprueba que el bucket existe y las credenciales sirven. Se llama al arrancar, para enterarse ahí
// y no cuando la primera persona intenta subir un documento.
func (s *S3) Verificar(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, err := s.cliente.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)})
	return err
}

// SubirPDF sube el archivo local a la clave indicada, reemplazando lo que hubiera.
func (s *S3) SubirPDF(ctx context.Context, clave, rutaLocal string) error {
	return s.subirArchivoComo(ctx, clave, rutaLocal, "application/pdf")
}

// SubirPDFBytes sube un PDF directamente desde memoria al bucket sin escribir en disco local.
func (s *S3) SubirPDFBytes(ctx context.Context, clave string, contenido []byte) error {
	return s.subirReader(ctx, clave, "application/pdf", bytes.NewReader(contenido))
}

// SubirArchivo sube un archivo local; el ContentType sale de su extensión.
func (s *S3) SubirArchivo(ctx context.Context, clave, rutaLocal string) error {
	return s.subirArchivoComo(ctx, clave, rutaLocal, contentTypePorExtension(rutaLocal))
}

// SubirBytes sube contenido en memoria con el ContentType indicado.
func (s *S3) SubirBytes(ctx context.Context, clave, contentType string, datos []byte) error {
	return s.subirReader(ctx, clave, contentType, bytes.NewReader(datos))
}

func (s *S3) subirArchivoComo(ctx context.Context, clave, rutaLocal, contentType string) error {
	f, err := os.Open(rutaLocal)
	if err != nil {
		return err
	}
	defer f.Close()
	return s.subirReader(ctx, clave, contentType, f)
}

func (s *S3) subirReader(ctx context.Context, clave, contentType string, cuerpo io.Reader) error {
	ctx, cancel := context.WithTimeout(ctx, plazoSubida)
	defer cancel()
	_, err := s.subidor.Upload(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(clave),
		Body:        cuerpo,
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("no se pudo subir %q a S3: %w", clave, err)
	}
	return nil
}

func contentTypePorExtension(ruta string) string {
	switch strings.ToLower(filepath.Ext(ruta)) {
	case ".pdf":
		return "application/pdf"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".doc":
		return "application/msword"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".json":
		return "application/json"
	}
	return "application/octet-stream"
}

// DescargarA baja el objeto a rutaLocal de forma atómica (temporal en el mismo directorio + rename).
func (s *S3) DescargarA(ctx context.Context, clave, rutaLocal string) (err error) {
	cuerpo, err := s.Abrir(ctx, clave)
	if err != nil {
		return err
	}
	defer cuerpo.Close()
	dir := filepath.Dir(rutaLocal)
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(rutaLocal)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err = io.Copy(tmp, cuerpo); err != nil {
		return fmt.Errorf("no se pudo descargar %q de S3: %w", clave, err)
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), rutaLocal)
}

// Categorías de archivos bajo la carpeta de cada candidato.
const (
	CategoriaHojasDeVida = "hojas-de-vida"
	CategoriaPerfil      = "perfil"
	CategoriaCapturas    = "capturas"
)

// ClaveCandidato arma "<cedula>/<categoria>/<nombre>" con la cédula solo en dígitos y el nombre saneado.
// Devuelve "" si la cédula no tiene dígitos.
func ClaveCandidato(cedula, categoria, nombre string) string {
	var ced strings.Builder
	for _, r := range cedula {
		if r >= '0' && r <= '9' {
			ced.WriteRune(r)
		}
	}
	if ced.Len() == 0 {
		return ""
	}
	return ced.String() + "/" + saneaSegmento(categoria) + "/" + saneaSegmento(nombre)
}

// saneaSegmento deja solo la base del nombre, con [A-Za-z0-9._-] (resto "_"), máx 120 runas, sin "." ni "..".
func saneaSegmento(n string) string {
	n = n[strings.LastIndexAny(n, `/\`)+1:]
	r := []rune(strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' {
			return c
		}
		return '_'
	}, n))
	if len(r) > 120 {
		r = r[:120]
	}
	if m := string(r); m != "" && m != "." && m != ".." {
		return m
	}
	return "_"
}

// Abrir devuelve el contenido de un archivo para leerlo en streaming; quien llama debe cerrarlo.
func (s *S3) Abrir(ctx context.Context, clave string) (io.ReadCloser, error) {
	r, err := s.cliente.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(clave)})
	if err != nil {
		if esObjetoNoEncontrado(err) {
			return nil, fmt.Errorf("%w: %s", ErrObjetoNoEncontrado, clave)
		}
		return nil, err
	}
	return r.Body, nil
}

func esObjetoNoEncontrado(err error) bool {
	var sinClave *s3types.NoSuchKey
	if errors.As(err, &sinClave) {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NotFound":
			return true
		}
	}
	var respErr *smithyhttp.ResponseError
	return errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound
}

// Borrar quita un archivo; borrar uno que no existe no es un error.
func (s *S3) Borrar(ctx context.Context, clave string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := s.cliente.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(clave)})
	return err
}
