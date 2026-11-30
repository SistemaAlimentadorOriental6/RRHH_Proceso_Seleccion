package almacenamiento

import (
	"strings"
	"testing"
)

func TestClaveCandidatoRechazaTraversal(t *testing.T) {
	for _, malo := range []string{"../x", "..", `..\x`, "a/../../b", "/etc/passwd", `C:\x\y`} {
		for _, k := range []string{ClaveCandidato("123", malo, "f.pdf"), ClaveCandidato("123", CategoriaPerfil, malo)} {
			if strings.Contains(k, "..") || strings.Contains(k, `\`) || strings.Count(k, "/") != 2 || !strings.HasPrefix(k, "123/") {
				t.Errorf("entrada %q produjo clave insegura %q", malo, k)
			}
		}
	}
	if k := ClaveCandidato("../9", CategoriaPerfil, "x"); k != "9/perfil/x" {
		t.Errorf("cédula con ../ debe quedar solo en dígitos, got %q", k)
	}
}
