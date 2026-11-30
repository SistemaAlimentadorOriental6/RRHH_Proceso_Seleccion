// Genera un consentimiento de muestra para revisarlo: go run ./scratch/generar_consentimiento salida.docx
// (y salida.pdf al lado, si hay LibreOffice).
package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"

	"go-rrhh/documentos"
)

func main() {
	// Del tamaño de la firma real: el lienzo es de ~800×220 px a doble densidad.
	img := image.NewRGBA(image.Rect(0, 0, 1600, 440))
	for x := 80; x < 1520; x++ {
		img.Set(x, 220+(x%160)-80, color.RGBA{30, 58, 138, 255})
	}
	var firma bytes.Buffer
	_ = png.Encode(&firma, img)
	doc, err := documentos.ConsentimientoWord(map[string]string{
		"lugar": "Medellín", "fecha": "11/11/2026", "nombre_persona": "DANIEL OCHOA CASTRILLÓN",
		"cedula_persona": "1035126774", "x1": "", "x2": "X", "resultado_cual": "",
	}, &documentos.Imagen{PNG: firma.Bytes(), AnchoCm: 5, AltoMaxCm: documentos.AltoMaxFirmaCm, Etiqueta: "Firma"})
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(os.Args[1], doc, 0o644); err != nil {
		panic(err)
	}
	pdf, err := documentos.WordAPDF(context.Background(), documentos.RutaLibreOffice(os.Getenv("RRHH_SOFFICE")), doc)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(strings.TrimSuffix(os.Args[1], ".docx")+".pdf", pdf, 0o644); err != nil {
		panic(err)
	}
}
