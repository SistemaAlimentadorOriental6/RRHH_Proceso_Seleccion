package agentes

import "testing"

func TestInterpretarJSONSimit(t *testing.T) {
	const conComparendo = `{"multas":[{"comparendo":true,"valorPagar":737717}],"comparendos":[],"resoluciones":[],"acuerdosPago":[],"totalGeneral":737717,"pazSalvo":true}`
	r, ok := interpretarJSONSimit([]byte(conComparendo))
	if !ok || r.Estado != "CON_COMPARENDOS" || r.CantidadComparendos != 1 || r.TotalDeuda != "$737.717" || r.PazYSalvo || !r.Alerta {
		t.Fatalf("con comparendo: %+v ok=%v", r, ok)
	}

	const limpio = `{"multas":[],"comparendos":[],"resoluciones":[],"acuerdosPago":[],"totalGeneral":0,"pazSalvo":true}`
	r, ok = interpretarJSONSimit([]byte(limpio))
	if !ok || r.Estado != "PAZ_Y_SALVO" || !r.PazYSalvo || r.Alerta || r.TotalDeuda != "$0" {
		t.Fatalf("limpio: %+v ok=%v", r, ok)
	}

	const resolucion = `{"multas":[{"comparendo":false}],"acuerdosPago":[{}],"totalGeneral":1250000,"pazSalvo":false}`
	r, ok = interpretarJSONSimit([]byte(resolucion))
	if !ok || r.Estado != "CON_MULTAS" || r.CantidadMultas != 1 || r.CantidadAcuerdos != 1 || r.TotalDeuda != "$1.250.000" {
		t.Fatalf("resolución: %+v ok=%v", r, ok)
	}

	if _, ok := interpretarJSONSimit([]byte(`{"mensaje":"error"}`)); ok {
		t.Fatal("un JSON sin totalGeneral no es una consulta")
	}
}
