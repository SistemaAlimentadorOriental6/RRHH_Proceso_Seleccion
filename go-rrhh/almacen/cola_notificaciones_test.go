package almacen

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestColaNotificaciones1146SoloDeSuTabla(t *testing.T) {
	propia := &mysql.MySQLError{Number: 1146, Message: "Table 'rrhh.cola_notificaciones' doesn't exist"}
	if !errors.Is(traducirColaNotificaciones(propia), ErrColaNotificacionesPendiente) {
		t.Fatal("falta cola_notificaciones debe pedir la migración 038")
	}
	for _, tabla := range []string{"validaciones_sst", "citaciones_contrato"} {
		ajena := &mysql.MySQLError{Number: 1146, Message: "Table 'rrhh." + tabla + "' doesn't exist"}
		if errors.Is(traducirColaNotificaciones(ajena), ErrColaNotificacionesPendiente) {
			t.Fatalf("la falta de %s no es la migración 038", tabla)
		}
	}
}

// El barrido se prueba sobre el texto de las consultas (no hay base en los tests).
func TestColaNotificacionesBarridoAcotado(t *testing.T) {
	b, err := os.ReadFile("cola_notificaciones.go")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(string(b), "\r\n", "\n")
	for _, s := range []string{
		"AND NOT EXISTS (SELECT 1 FROM citaciones_contrato cc WHERE cc.postulacion_id = v.postulacion_id)", // ya citados a mano
		"JOIN validaciones_sst v ON v.postulacion_id = d.postulacion_id AND v.aceptado = 'si'",             // firma solo con SST vigente
	} {
		if !strings.Contains(src, s) {
			t.Fatalf("falta %q en el barrido", s)
		}
	}
}
