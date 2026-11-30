package servidor

import (
	"context"
	"testing"

	"go-rrhh/almacen"
)

// Cadena completa en memoria: SST 'si' -> documentos -> firma -> una sola cita, aunque el worker siga barriendo.
func TestCadenaSSTSiEnviaTodoYRegistraCitaUnaVez(t *testing.T) {
	e := montarNotif(false, "")
	ctx := context.Background()
	e.c.sincronizarColaNotificaciones(ctx, idCola, "si")
	e.w.paso(ctx)
	e.r.avanzar(almacen.SeparacionFirma)
	for i := 0; i < 3; i++ {
		e.w.paso(ctx)
	}
	if len(e.wa.envios) != 2 || len(e.cit.reg) != 1 {
		t.Fatalf("envios=%d citas=%v", len(e.wa.envios), e.cit.reg)
	}
}

// SST 'no': nada se encola ni se envía.
func TestCadenaSSTNoNoEnviaNada(t *testing.T) {
	e := montarNotif(false, "")
	ctx := context.Background()
	e.sst.fijar("no")
	e.c.sincronizarColaNotificaciones(ctx, idCola, "no")
	e.w.paso(ctx)
	e.r.avanzar(almacen.SeparacionFirma)
	e.w.paso(ctx)
	if len(e.wa.envios) != 0 || len(e.cit.reg) != 0 || len(e.cola.filas) != 0 {
		t.Fatalf("envios=%d citas=%v filas=%+v", len(e.wa.envios), e.cit.reg, e.cola.filas)
	}
}
