package almacen

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestErrEscrituraUnica(t *testing.T) {
	otro := &mysql.MySQLError{Number: 1146}
	for _, c := range []struct{ entra, sale error }{
		{&mysql.MySQLError{Number: 1062}, ErrYaRegistrado},
		{&mysql.MySQLError{Number: 1452}, ErrPostulacionNoEncontrada},
		{otro, otro},
	} {
		if got := errEscrituraUnica(c.entra); !errors.Is(got, c.sale) {
			t.Fatalf("%v -> %v, se esperaba %v", c.entra, got, c.sale)
		}
	}
}

// Ninguna de las dos escrituras puede volver a ser un upsert, un UPDATE o un DELETE.
func TestResultadosSoloSeInsertan(t *testing.T) {
	for archivo, tabla := range map[string]string{"estudio_seguridad.go": "estudios_seguridad", "validacion_sst.go": "validaciones_sst"} {
		b, err := os.ReadFile(archivo)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if !strings.Contains(s, "INSERT INTO "+tabla) || !strings.Contains(s, "errEscrituraUnica(err)") {
			t.Fatalf("%s: falta el INSERT simple con traducción del duplicado", archivo)
		}
		for _, malo := range []string{"ON DUPLICATE", "REPLACE INTO", "INSERT IGNORE", "UPDATE " + tabla, "DELETE FROM " + tabla} {
			if strings.Contains(s, malo) {
				t.Fatalf("%s contiene %q", archivo, malo)
			}
		}
	}
}
