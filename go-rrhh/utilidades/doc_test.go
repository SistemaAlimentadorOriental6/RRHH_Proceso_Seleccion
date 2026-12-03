package utilidades

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestExtraerTextoDocOLE2UTF16(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, "cv.doc")
	// Cabecera OLE2 + texto UTF-16LE embebido simulando Word 97-2003
	var buf []byte
	buf = append(buf, 0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1)
	buf = append(buf, make([]byte, 32)...)
	for _, u := range utf16.Encode([]rune("Alex Mejia C.C. 71234567 Conductor")) {
		b := make([]byte, 2)
		binary.LittleEndian.PutUint16(b, u)
		buf = append(buf, b...)
	}
	if err := os.WriteFile(ruta, buf, 0o600); err != nil {
		t.Fatal(err)
	}
	texto, err := ExtraerTextoDoc(ruta)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if !strings.Contains(texto, "71234567") || !strings.Contains(texto, "Alex Mejia") {
		t.Errorf("texto extraído incompleto: %q", texto)
	}
}

func TestExtraerTextoDocRTF(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, "cv_rtf.doc")
	if err := os.WriteFile(ruta, []byte(`{\rtf1\ansi Alex Mejia C.C. 98765432}`), 0o600); err != nil {
		t.Fatal(err)
	}
	texto, err := ExtraerTextoDoc(ruta)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if !strings.Contains(texto, "98765432") {
		t.Errorf("no extrajo cédula de RTF: %q", texto)
	}
}
