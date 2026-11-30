package almacen

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go-rrhh/almacenamiento"
)

// NubeArchivos es el bucket (almacenamiento.S3) donde quedan los archivos del candidato; S3 es la fuente de verdad
// y descargas/ solo una caché. Los tests la reemplazan por una en memoria.
type NubeArchivos interface {
	SubirArchivo(ctx context.Context, clave, rutaLocal string) error
	DescargarA(ctx context.Context, clave, rutaLocal string) error
}

// UsarNube conecta el bucket ya creado por el servidor (no se abre un segundo cliente). nil = solo disco.
// borrarLocal quita la copia de descargas/ después de subirla y guardar su clave (S3_BORRAR_LOCAL=1).
func (a *Almacen) UsarNube(n NubeArchivos, borrarLocal bool) {
	a.nube, a.borrarLocal = n, borrarLocal
}

// rutaLocal es la ruta en disco de lo que guarda la columna ruta (relativa a descargas/, o absoluta si estaba fuera).
func (a *Almacen) rutaLocal(ruta string) string {
	if filepath.IsAbs(ruta) {
		return ruta
	}
	return filepath.Join(a.descargas, filepath.FromSlash(ruta))
}

// claveNube arma <cédula>/<categoría>/<postulación>_<archivo>; "" si la cédula no es numérica (un pasaporte "AB123"
// chocaría con "123"). El prefijo de postulación evita que dos vacantes de la misma persona se pisen.
func claveNube(cedula string, postulacion []byte, f archivo) string {
	sinPuntuacion := strings.NewReplacer(".", "", "-", "", " ", "", ",", "").Replace(cedula)
	for _, r := range sinPuntuacion {
		if r < '0' || r > '9' {
			return ""
		}
	}
	p := postulacion[max(0, len(postulacion)-4):] // los últimos bytes de un UUID v7 son aleatorios
	pre := fmt.Sprintf("%x_", p)
	ext := strings.ToLower(filepath.Ext(f.ruta))
	switch f.tipo {
	case "cv_original", "cv_pdf":
		return almacenamiento.ClaveCandidato(cedula, almacenamiento.CategoriaHojasDeVida, pre+f.tipo+ext)
	case "captura":
		return almacenamiento.ClaveCandidato(cedula, almacenamiento.CategoriaCapturas, pre+f.etapa.String+ext)
	}
	return almacenamiento.ClaveCandidato(cedula, almacenamiento.CategoriaPerfil, pre+f.tipo+ext)
}

// subirArchivos sube a S3 los archivos recién guardados y anota su clave en la fila. Un fallo solo se registra: el
// archivo local se conserva y el análisis sigue. El local solo se borra si la subida y el anotado salieron bien.
func (a *Almacen) subirArchivos(ctx context.Context, cedula string, postulacion []byte, archivos []archivo) {
	if a.nube == nil || cedula == "" {
		return
	}
	// Tope total: con S3 caído no se paga el plazo completo por cada archivo en cada guardado.
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	// Dos filas pueden compartir archivo (cv_pdf y cv_original): se borra al final, no tras la primera subida.
	var porBorrar []string
	defer func() {
		for _, l := range porBorrar {
			_ = os.Remove(l)
		}
	}()
	for _, f := range archivos {
		clave := claveNube(cedula, postulacion, f)
		if clave == "" {
			continue
		}
		local := a.rutaLocal(f.ruta)
		if err := a.nube.SubirArchivo(ctx, clave, local); err != nil {
			log.Printf("[!] S3: no se pudo subir %s (se conserva el archivo local): %v", f.ruta, err)
			if ctx.Err() != nil {
				return
			}
			continue
		}
		// shortcut: si la migración 035 (archivos.clave_almacen) aún no está aplicada el UPDATE falla; el archivo
		// ya está en S3 pero sin clave en la base no se puede volver a bajar, así que NO se borra el local.
		if _, err := a.db.ExecContext(ctx,
			`UPDATE archivos SET clave_almacen = ? WHERE postulacion_id = ? AND tipo = ? AND ruta = ?`,
			clave, postulacion, f.tipo, f.ruta); err != nil {
			log.Printf("[!] S3: subido %s pero no se pudo anotar clave_almacen (¿falta la migración 035?): %v", clave, err)
			continue
		}
		if a.borrarLocal && !filepath.IsAbs(f.ruta) {
			porBorrar = append(porBorrar, local)
		}
	}
}

// Materializar deja ruta en disco: si falta, busca su clave en archivos y la baja de S3 a la misma ruta.
// Solo baja a rutas dentro de descargas/. Sin bucket o sin clave devuelve un error que el lector puede ignorar.
func (a *Almacen) Materializar(ctx context.Context, ruta string) error {
	if a.nube == nil {
		return errors.New("sin bucket de S3")
	}
	if _, err := os.Stat(ruta); err == nil {
		return nil
	}
	rel := rutaRelativa(a.descargas, ruta)
	if filepath.IsAbs(rel) {
		return fmt.Errorf("%s está fuera de descargas", ruta)
	}
	var clave string
	if err := a.db.QueryRowContext(ctx,
		`SELECT clave_almacen FROM archivos WHERE ruta = ? AND clave_almacen IS NOT NULL ORDER BY creado_en DESC LIMIT 1`, rel).Scan(&clave); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil // nunca se subió: no hay nada que bajar
		}
		return err
	}
	return a.nube.DescargarA(ctx, clave, a.rutaLocal(rel))
}
