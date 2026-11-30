package utilidades

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	maxPaginasOCR      = 5  // una hoja de vida rara vez pasa de unas pocas páginas
	minCaracteresOCR   = 50 // menos que esto se toma como «no encontró texto»
	tiempoMaxOCR       = 2 * time.Minute
	idiomaOCRPrincipal = "spa"
)

// rutasTessdata son las carpetas donde suele estar el idioma español de Tesseract.
var rutasTessdata = []string{
	`C:\Program Files\Tesseract-OCR\tessdata`,
	"/usr/share/tesseract-ocr/5/tessdata",
	"/usr/share/tesseract-ocr/4.00/tessdata",
	"/usr/share/tessdata",
	"/usr/local/share/tessdata",
}

// scriptOCR lee con Tesseract (a través de PyMuPDF) un PDF escaneado o una imagen. La ruta, el idioma y la
// carpeta de datos viajan como argumentos, no incrustados en el código.
const scriptOCR = `
import fitz, sys
sys.stdout.reconfigure(encoding='utf-8')
ruta, tessdata, idioma, max_paginas = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4])
try:
    doc = fitz.open(ruta)
    partes = []
    for pagina in list(doc)[:max_paginas]:
        ocr = pagina.get_textpage_ocr(language=idioma, dpi=200, full=True, tessdata=tessdata)
        partes.append(pagina.get_text(textpage=ocr))
    print('\n'.join(partes))
except Exception as e:
    sys.stderr.write(str(e))
    sys.exit(1)
`

// carpetaTessdata devuelve la carpeta con spa.traineddata (TESSDATA_PREFIX primero), o "" si no hay.
func carpetaTessdata() string {
	for _, base := range append([]string{os.Getenv("TESSDATA_PREFIX")}, rutasTessdata...) {
		if base == "" {
			continue
		}
		for _, dir := range []string{base, filepath.Join(base, "tessdata")} {
			if _, err := os.Stat(filepath.Join(dir, idiomaOCRPrincipal+".traineddata")); err == nil {
				return dir
			}
		}
	}
	return ""
}

// TextoPorOCR lee con OCR el texto de un PDF escaneado o de una foto. Necesita Python con PyMuPDF y los datos
// de idioma de Tesseract (spa.traineddata); si falta algo devuelve un error que lo explica.
func TextoPorOCR(ruta string) (string, error) {
	tessdata := carpetaTessdata()
	if tessdata == "" {
		return "", errors.New("OCR no disponible: no se encontró spa.traineddata de Tesseract (instálalo o define TESSDATA_PREFIX)")
	}
	idioma := idiomaOCRPrincipal
	if _, err := os.Stat(filepath.Join(tessdata, "eng.traineddata")); err == nil {
		idioma += "+eng"
	}
	ctx, cancel := context.WithTimeout(context.Background(), tiempoMaxOCR)
	defer cancel()

	ultimo := errors.New("OCR no disponible: no se encontró Python")
	for _, python := range []string{"python3", "python"} {
		if _, err := exec.LookPath(python); err != nil {
			continue
		}
		cmd := exec.CommandContext(ctx, python, "-c", scriptOCR, ruta, tessdata, idioma, strconv.Itoa(maxPaginasOCR))
		var salida, errores bytes.Buffer
		cmd.Stdout, cmd.Stderr = &salida, &errores
		if err := cmd.Run(); err != nil {
			detalle := strings.TrimSpace(errores.String())
			ultimo = fmt.Errorf("falló el OCR (%s): %w %s", python, err, detalle[:min(len(detalle), 200)])
			continue // en Windows «python3» puede ser solo un acceso directo a la tienda
		}
		texto := limpiarTexto(salida.String())
		if len(strings.TrimSpace(texto)) < minCaracteresOCR {
			return "", errors.New("el OCR no encontró texto legible")
		}
		return texto, nil
	}
	return "", ultimo
}

// TextoPorOCRBytes es TextoPorOCR para un archivo que aún no está en disco; nombre da la extensión.
func TextoPorOCRBytes(nombre string, datos []byte) (string, error) {
	archivo, err := os.CreateTemp("", "ocr-*"+filepath.Ext(nombre))
	if err != nil {
		return "", err
	}
	defer os.Remove(archivo.Name())
	if _, err := archivo.Write(datos); err != nil {
		archivo.Close()
		return "", err
	}
	if err := archivo.Close(); err != nil {
		return "", err
	}
	return TextoPorOCR(archivo.Name())
}
