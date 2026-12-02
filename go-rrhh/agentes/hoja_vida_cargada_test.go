package agentes

import (
	"context"
	"testing"
)

func TestAgregarHojasCargadasManual(t *testing.T) {
	a := &AgenteCorreo{dir: t.TempDir()}
	m := DatosManualesCV{Nombre: "Juan Pérez Gómez", Cedula: "1012345678", Telefono: "3001234567"}
	if _, err := a.AgregarHojasCargadas(context.Background(), nil, DatosManualesCV{}); err == nil {
		t.Fatal("sin archivo ni datos debe fallar")
	}
	res, err := a.AgregarHojasCargadas(context.Background(), nil, m)
	if err != nil || res.Agregadas != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if res, _ = a.AgregarHojasCargadas(context.Background(), nil, m); res.Agregadas != 0 || res.Repetidas != 1 {
		t.Fatalf("la misma persona no se repite: %+v", res)
	}
	hojas, _ := a.HojasParaAnalizar()
	if len(hojas) != 1 || hojas[0].Cedula != "1012345678" || hojas[0].InteresConductor != ConductorSi {
		t.Fatalf("hojas=%+v", hojas)
	}
}
