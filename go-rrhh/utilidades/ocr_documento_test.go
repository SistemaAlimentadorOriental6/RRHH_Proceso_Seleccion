package utilidades

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// La prueba dibuja una página con texto, la guarda como imagen (sin texto incrustado) y comprueba que el OCR la lee.
// Se omite si no hay Python con PyMuPDF o los datos de idioma de Tesseract.
func TestTextoPorOCRLeeUnaImagen(t *testing.T) {
	if carpetaTessdata() == "" {
		t.Skip("sin spa.traineddata de Tesseract")
	}
	png := filepath.Join(t.TempDir(), "hoja.png")
	const dibujar = `
import fitz, sys
doc = fitz.open()
pagina = doc.new_page()
pagina.insert_text((72, 120), "HOJA DE VIDA - Conductor de bus - Carlos Perez - Cedula 1020304050 - Experiencia 5 anos", fontsize=14)
pagina.get_pixmap(dpi=200).save(sys.argv[1])
`
	creada := false
	for _, python := range []string{"python3", "python"} {
		if _, err := exec.LookPath(python); err != nil {
			continue
		}
		if exec.Command(python, "-c", dibujar, png).Run() == nil {
			creada = true
			break
		}
	}
	if !creada {
		t.Skip("sin Python con PyMuPDF")
	}

	texto, err := TextoPorOCR(png)
	if err != nil {
		t.Fatalf("el OCR falló: %v", err)
	}
	minusculas := strings.ToLower(texto)
	for _, esperado := range []string{"conductor", "carlos", "1020304050"} {
		if !strings.Contains(minusculas, esperado) {
			t.Errorf("el OCR no leyó %q; salió: %q", esperado, texto)
		}
	}
}

func TestTextoPorOCRArchivoInexistente(t *testing.T) {
	if carpetaTessdata() == "" {
		t.Skip("sin spa.traineddata de Tesseract")
	}
	if _, err := TextoPorOCR(filepath.Join(t.TempDir(), "no-existe.pdf")); err == nil {
		t.Error("un archivo que no existe debe dar error")
	}
}
