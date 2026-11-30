package almacen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Todo tipo que devuelve tipoMotivo debe estar en la última definición de ck_motivos_tipo:
// si falta uno, MySQL rechaza la transacción completa y el candidato no se guarda.
func TestTiposDeMotivoPermitidosPorLaBase(t *testing.T) {
	rutas, err := filepath.Glob("migraciones/*.sql") // ordenadas por nombre
	if err != nil {
		t.Fatal(err)
	}
	reCheck := regexp.MustCompile(`ck_motivos_tipo\s+CHECK\s*\(tipo IN \(([^)]*)\)`)
	permitidos := ""
	for _, ruta := range rutas {
		sql, err := os.ReadFile(ruta)
		if err != nil {
			t.Fatal(err)
		}
		if m := reCheck.FindSubmatch(sql); m != nil {
			permitidos = string(m[1])
		}
	}
	codigo, err := os.ReadFile("candidato.go")
	if err != nil {
		t.Fatal(err)
	}
	cuerpo := string(codigo)
	cuerpo = cuerpo[strings.Index(cuerpo, "func tipoMotivo("):]
	cuerpo = cuerpo[:strings.Index(cuerpo, "\n}")]
	for _, m := range regexp.MustCompile(`return "(\w+)"`).FindAllStringSubmatch(cuerpo, -1) {
		if !strings.Contains(permitidos, "'"+m[1]+"'") {
			t.Errorf("tipo %q no está permitido por ck_motivos_tipo (%s)", m[1], permitidos)
		}
	}
}
