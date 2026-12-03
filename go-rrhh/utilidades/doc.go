package utilidades

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
)

const limiteDoc = 20 << 20

var (
	reEtiquetasHTML = regexp.MustCompile(`<[^>]+>`)
	reControlRTF    = regexp.MustCompile(`\\[a-zA-Z]+-?\d* ?|\\[^a-zA-Z]|\{|\}`)
)

// ExtraerTextoDoc devuelve el texto legible de un archivo .doc (OLE2 binario, RTF o DOCX renombrado).
func ExtraerTextoDoc(ruta string) (string, error) {
	Materializar(ruta)
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return "", err
	}
	if len(datos) > limiteDoc {
		datos = datos[:limiteDoc]
	}
	if len(datos) == 0 {
		return "", fmt.Errorf("el .doc está vacío")
	}

	// Un .docx renombrado como .doc empieza con cabecera ZIP (PK..).
	if len(datos) >= 4 && datos[0] == 0x50 && datos[1] == 0x4B && datos[2] == 0x03 && datos[3] == 0x04 {
		return ExtraerTextoDocx(ruta)
	}
	inicio := strings.TrimSpace(string(datos[:min(len(datos), 64)]))
	if strings.HasPrefix(inicio, `{\rtf`) {
		texto := limpiarRTF(string(datos))
		if texto == "" {
			return "", fmt.Errorf("el .doc (RTF) no contiene texto legible")
		}
		return texto, nil
	}
	inicioMin := strings.ToLower(inicio)
	if strings.HasPrefix(inicioMin, "<!doctype html") || strings.HasPrefix(inicioMin, "<html") {
		texto := strings.TrimSpace(reEtiquetasHTML.ReplaceAllString(string(datos), " "))
		if texto == "" {
			return "", fmt.Errorf("el .doc (HTML) no contiene texto legible")
		}
		return texto, nil
	}

	var partes []string
	if u16 := extraerSegmentosUTF16LE(datos); u16 != "" {
		partes = append(partes, u16)
	}
	if len(partes) == 0 || len(partes[0]) < 80 {
		if lat := extraerSegmentosLatin1(datos); lat != "" {
			partes = append(partes, lat)
		}
	}
	texto := strings.TrimSpace(strings.Join(partes, "\n"))
	if texto == "" {
		return "", fmt.Errorf("no se pudo extraer texto legible del .doc")
	}
	return texto, nil
}

func limpiarRTF(raw string) string {
	sinCtrl := reControlRTF.ReplaceAllString(raw, " ")
	return strings.TrimSpace(strings.Join(strings.Fields(sinCtrl), " "))
}

// extraerSegmentosUTF16LE recorre bloques de texto Unicode UTF-16LE típicos de Word 97-2003.
func extraerSegmentosUTF16LE(datos []byte) string {
	var lineas []string
	vistas := map[string]bool{}
	var actual []uint16

	vaciar := func() {
		if len(actual) >= 4 {
			s := strings.TrimSpace(string(utf16.Decode(actual)))
			if esTextoUtilDoc(s) && !vistas[s] {
				vistas[s] = true
				lineas = append(lineas, s)
			}
		}
		actual = actual[:0]
	}

	for i := 0; i+1 < len(datos); i += 2 {
		u := binary.LittleEndian.Uint16(datos[i : i+2])
		r := rune(u)
		if esRunaLegibleDoc(r) {
			actual = append(actual, u)
		} else {
			vaciar()
		}
	}
	vaciar()
	return strings.Join(lineas, "\n")
}

// extraerSegmentosLatin1 rescata texto de 1 byte (Windows-1252) usado por Word 97-2003 en documentos sin Unicode.
func extraerSegmentosLatin1(datos []byte) string {
	var lineas []string
	vistas := map[string]bool{}
	var actual bytes.Buffer

	vaciar := func() {
		if actual.Len() >= 6 {
			s := strings.TrimSpace(actual.String())
			if esTextoUtilDoc(s) && !vistas[s] {
				vistas[s] = true
				lineas = append(lineas, s)
			}
		}
		actual.Reset()
	}

	for _, b := range datos {
		if (b >= 0x20 && b <= 0x7E) || b >= 0xC0 || b == '\t' || b == '\n' || b == '\r' {
			actual.WriteRune(rune(b))
		} else {
			vaciar()
		}
	}
	vaciar()
	return strings.Join(lineas, "\n")
}

func esRunaLegibleDoc(r rune) bool {
	if r == '\t' || r == '\n' || r == '\r' || r == ' ' {
		return true
	}
	if r >= 0x20 && r <= 0x7E {
		return true
	}
	if r >= 0xA0 && r <= 0x024F {
		return unicode.IsPrint(r)
	}
	return false
}

func esTextoUtilDoc(s string) bool {
	if len(s) < 4 {
		return false
	}
	switch s {
	case "Root Entry", "WordDocument", "1Table", "0Table", "Data", "CompObj", "SummaryInformation", "DocumentSummaryInformation":
		return false
	}
	letrasODigitos := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letrasODigitos++
		}
	}
	return letrasODigitos >= 3
}
