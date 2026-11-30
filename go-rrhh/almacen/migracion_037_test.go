package almacen

import (
	"os"
	"strings"
	"testing"
)

func TestMigracion037IndiceDelBarrido(t *testing.T) {
	b, err := os.ReadFile("migraciones/037_cola_notificacion_examenes.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "CREATE INDEX IF NOT EXISTS ix_estudios_seguridad_admisible ON estudios_seguridad (admisible, actualizado_en)") {
		t.Fatal("falta el índice del barrido")
	}
}
