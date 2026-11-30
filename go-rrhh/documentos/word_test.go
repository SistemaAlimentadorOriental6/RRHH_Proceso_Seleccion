package documentos

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestConsentimientoWord(t *testing.T) {
	var firma bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 400, 100))
	img.Set(10, 10, color.Black)
	if err := png.Encode(&firma, img); err != nil {
		t.Fatal(err)
	}

	doc, err := ConsentimientoWord(map[string]string{
		"lugar": "Medellín", "fecha": "11/11/2026", "nombre_persona": "DANIEL OCHOA & CÍA",
		"cedula_persona": "1035126774", "x1": "X", "x2": "", "resultado_cual": "",
	}, &Imagen{PNG: firma.Bytes(), AnchoCm: 5, Etiqueta: "Firma"})
	if err != nil {
		t.Fatal(err)
	}

	z, err := zip.NewReader(bytes.NewReader(doc), int64(len(doc)))
	if err != nil {
		t.Fatal(err)
	}
	archivos := map[string][]byte{}
	for _, f := range z.File {
		r, _ := f.Open()
		archivos[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	documento := string(archivos["word/document.xml"])

	// XML bien formado: si no, Word no abre el archivo.
	for nombre, contenido := range map[string][]byte{"document.xml": archivos["word/document.xml"], "rels": archivos["word/_rels/document.xml.rels"]} {
		d := xml.NewDecoder(bytes.NewReader(contenido))
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s mal formado: %v", nombre, err)
			}
		}
	}

	texto := regexp.MustCompile(`<[^>]+>`).ReplaceAllString(documento, "")
	if strings.Contains(texto, "{{") || strings.Contains(texto, "}}") {
		t.Errorf("quedaron marcadores: %q", texto[strings.Index(texto, "{"):][:60])
	}
	for _, quiere := range []string{"Medellín", "11/11/2026", "DANIEL OCHOA &amp; CÍA", "1035126774"} {
		if !strings.Contains(texto, quiere) {
			t.Errorf("falta %q en el documento", quiere)
		}
	}
	if strings.Count(texto, "1035126774") < 2 || strings.Count(texto, "DANIEL OCHOA") < 2 {
		t.Error("el nombre y la cédula van dos veces (párrafo y pie de firma)")
	}
	if !strings.Contains(documento, `r:embed="rIdImg_firma_digital"`) || len(archivos["word/media/firma_digital.png"]) == 0 {
		t.Error("falta la imagen de la firma")
	}
	if !strings.Contains(string(archivos["word/_rels/document.xml.rels"]), `Id="rIdImg_firma_digital"`) {
		t.Error("falta la relación de la imagen")
	}

	// Conversión a PDF: solo donde haya LibreOffice instalado.
	soffice := RutaLibreOffice(os.Getenv("RRHH_SOFFICE"))
	if soffice == "" {
		t.Skip("sin LibreOffice: no se prueba la conversión a PDF")
	}
	pdf, err := WordAPDF(context.Background(), soffice, doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("no es un PDF: %q", pdf[:min(len(pdf), 20)])
	}
}
