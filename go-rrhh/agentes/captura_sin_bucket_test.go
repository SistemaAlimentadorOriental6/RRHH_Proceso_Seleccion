package agentes

import (
	"os"
	"path/filepath"
	"testing"

	"go-rrhh/modelos"
)

func TestGuardarCapturaSinBucket(t *testing.T) {
	c := &modelos.Candidato{CarpetaCandidato: t.TempDir()}
	GuardarCaptura(c, "simit", []byte("jpg"))
	ruta := CapturaDe(c, "simit")
	if ruta != filepath.Join(c.CarpetaCandidato, "capturas", "simit.jpg") {
		t.Fatalf("ruta registrada inesperada: %q", ruta)
	}
	if b, err := os.ReadFile(ruta); err != nil || string(b) != "jpg" {
		t.Fatalf("archivo no escrito: %v %q", err, b)
	}
}
