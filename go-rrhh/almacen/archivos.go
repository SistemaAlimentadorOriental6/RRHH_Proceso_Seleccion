package almacen

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// archivo es un fichero del candidato en disco. La base guarda la ruta (relativa a descargas/), su
// huella SHA-256 y su tamaño; el contenido se queda en el disco.
type archivo struct {
	id     []byte
	tipo   string         // cv_original | cv_pdf | perfil_pdf | foto | captura | texto_perfil
	fuente sql.NullString // solo capturas de una fuente consultada (clave foránea a fuentes)
	etapa  sql.NullString // solo capturas: la clave con la que el candidato las guarda (perfil, adres, runt...)
	ruta   string
	sha256 string
	bytes  int64
}

// fuentesConCaptura son las fuentes (tabla fuentes) cuya captura se puede asociar por clave foránea.
var fuentesConCaptura = map[string]bool{
	"adres": true, "runt": true, "simit": true, "procuraduria": true, "ofac": true, "sarlaft": true,
}

// carpetaCandidato es la carpeta donde viven los archivos del candidato. Si el análisis vino de la
// caché o de un JSON importado no se conoce, y se deduce de la ruta de alguno de sus archivos.
func carpetaCandidato(c *modelos.Candidato) string {
	if c.CarpetaCandidato != "" {
		return c.CarpetaCandidato
	}
	for _, ruta := range []string{c.RutaPDF, c.RutaCVOriginal, c.RutaPerfilPDF, c.RutaFoto} {
		if ruta != "" {
			return filepath.Dir(ruta)
		}
	}
	return ""
}

// rutaRelativa devuelve la ruta respecto a descargas/ con barras normales; si el archivo está
// fuera de descargas/ queda absoluta.
func rutaRelativa(descargas, ruta string) string {
	abs, err := filepath.Abs(ruta)
	if err != nil {
		return filepath.ToSlash(ruta)
	}
	base, err := filepath.Abs(descargas)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	rel, err := filepath.Rel(base, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}

func huella(ruta string) (string, int64, error) {
	f, err := os.Open(ruta)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// prepararArchivos junta los archivos del candidato que existen en disco. El texto del perfil, que
// solo vivía dentro del JSON, se escribe a perfil.txt para que también quede como archivo.
func (a *Almacen) prepararArchivos(c *modelos.Candidato) []archivo {
	type candidato struct {
		tipo, ruta, fuente string
	}
	var lista []candidato
	add := func(tipo, ruta, fuente string) {
		if strings.TrimSpace(ruta) != "" {
			lista = append(lista, candidato{tipo, ruta, fuente})
		}
	}
	add("cv_pdf", c.RutaPDF, "")
	add("cv_original", c.RutaCVOriginal, "")
	add("perfil_pdf", c.RutaPerfilPDF, "")
	add("foto", c.RutaFoto, "")
	for etapa, ruta := range c.Capturas {
		add("captura", ruta, etapa)
	}
	if carpeta := carpetaCandidato(c); carpeta != "" && strings.TrimSpace(c.TextoPerfil) != "" {
		destino := filepath.Join(carpeta, "perfil.txt")
		if err := utilidades.EscribirArchivoAtomico(destino, []byte(c.TextoPerfil), 0o644); err == nil {
			add("texto_perfil", destino, "")
		}
	}

	vistos := map[string]bool{}
	var salida []archivo
	for _, it := range lista {
		info, err := os.Stat(it.ruta)
		if err != nil || info.IsDir() {
			continue
		}
		rel := rutaRelativa(a.descargas, it.ruta)
		if len(rel) > 500 || vistos[it.tipo+"|"+rel] {
			continue
		}
		sha, n, err := huella(it.ruta)
		if err != nil {
			continue
		}
		id, err := nuevoID()
		if err != nil {
			continue
		}
		vistos[it.tipo+"|"+rel] = true
		var fuente, etapa sql.NullString
		if it.tipo == "captura" {
			etapa = texto(it.fuente, 30)
			if fuentesConCaptura[it.fuente] {
				fuente = sql.NullString{String: it.fuente, Valid: true}
			}
		}
		salida = append(salida, archivo{id: id, tipo: it.tipo, fuente: fuente, etapa: etapa, ruta: rel, sha256: sha, bytes: n})
	}
	return salida
}

// claveArchivo agrupa archivos reemplazables por su rol lógico para preservar capturas previas
// cuando una ejecución parcial o limpieza de carpeta no produce archivos nuevos en disco.
func claveArchivo(tipo, etapa string) string {
	if tipo == "captura" {
		return "captura|" + strings.ToLower(strings.TrimSpace(etapa))
	}
	return tipo
}

// sincronizarArchivosTx realiza UPSERT por rol lógico sin borrar capturas ni soportes previos
// ausentes en disco, evitando que Reclutados P1 o Semilleros pierdan sus evidencias en BD.
func sincronizarArchivosTx(ctx context.Context, tx *sql.Tx, postulacion []byte, nuevos []archivo, momento time.Time) ([]byte, error) {
	filas, err := tx.QueryContext(ctx, `SELECT id, tipo, etapa FROM archivos WHERE postulacion_id = ?`, postulacion)
	if err != nil {
		return nil, err
	}
	existentes := map[string][]byte{}
	for filas.Next() {
		var id []byte
		var tipo string
		var etapa sql.NullString
		if err := filas.Scan(&id, &tipo, &etapa); err != nil {
			filas.Close()
			return nil, err
		}
		existentes[claveArchivo(tipo, etapa.String)] = id
	}
	if err := filas.Err(); err != nil {
		filas.Close()
		return nil, err
	}
	filas.Close()

	var textoID []byte
	for _, f := range nuevos {
		clave := claveArchivo(f.tipo, f.etapa.String)
		if idExistente, ok := existentes[clave]; ok {
			if err := exec(ctx, tx,
				`UPDATE archivos SET fuente_codigo = ?, etapa = ?, ruta = ?, sha256 = ?, bytes = ?, creado_en = ? WHERE id = ?`,
				f.fuente, f.etapa, f.ruta, f.sha256, f.bytes, momento, idExistente); err != nil {
				return nil, err
			}
			if f.tipo == "texto_perfil" {
				textoID = idExistente
			}
			continue
		}
		if err := exec(ctx, tx,
			`INSERT INTO archivos (id, postulacion_id, tipo, fuente_codigo, etapa, ruta, sha256, bytes, creado_en) VALUES (?,?,?,?,?,?,?,?,?)`,
			f.id, postulacion, f.tipo, f.fuente, f.etapa, f.ruta, f.sha256, f.bytes, momento); err != nil {
			return nil, err
		}
		existentes[clave] = f.id
		if f.tipo == "texto_perfil" {
			textoID = f.id
		}
	}
	if textoID == nil {
		textoID = existentes["texto_perfil"]
	}
	return textoID, nil
}
