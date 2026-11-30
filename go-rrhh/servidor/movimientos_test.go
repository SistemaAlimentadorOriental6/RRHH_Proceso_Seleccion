package servidor

import (
	"context"
	"testing"
)

func TestSoloSeGrabaElAnalisisManual(t *testing.T) {
	s := &ServicioAnalisis{dirMovimientos: t.TempDir()}
	ctx := context.Background()
	if s.conGrabacionSiEsManual(ctx, "job-ventana", solicitanteProgramado) != ctx {
		t.Fatal("la corrida programada no debía grabarse")
	}
	if s.conGrabacionSiEsManual(ctx, "job-manual", "rrhh@ejemplo.com") == ctx {
		t.Fatal("el análisis manual debía grabarse")
	}
}
