package servidor

import (
	"testing"

	"go-rrhh/almacen"
)

func TestProcesoAprobado(t *testing.T) {
	ok := func() map[string]almacen.EtapaValidacion {
		return map[string]almacen.EtapaValidacion{
			"consentimiento": {Estado: "completo"}, "entrevista": {Estado: "completo"}, "fisioterapeuta": {Estado: "aprobado"},
			"psicosensometrica": {Estado: "completo"}, "conocimiento": {Estado: "aprobado"}, "tecnica": {Estado: "aprobado"},
			"psicotecnica": {Estado: "pendiente"}, // no cuenta
		}
	}
	if !(almacen.PersonaValidacion{Etapas: ok()}).ProcesoAprobado() {
		t.Error("con las seis etapas listas debe estar habilitada, aunque la psicotécnica esté pendiente")
	}
	for _, malo := range []string{"pendiente", "reprobado"} {
		e := ok()
		e["tecnica"] = almacen.EtapaValidacion{Estado: malo}
		if (almacen.PersonaValidacion{Etapas: e}).ProcesoAprobado() {
			t.Errorf("con la técnica %s no debe habilitarse", malo)
		}
	}
	if (almacen.PersonaValidacion{}).ProcesoAprobado() {
		t.Error("sin etapas no debe habilitarse")
	}
}

func TestIDPostulacionDeRuta(t *testing.T) {
	if id, ok := idPostulacionDeRuta("/api/postulaciones/abc/estudio-seguridad"); !ok || id != "abc" {
		t.Errorf("id = %q %v", id, ok)
	}
	if _, ok := idPostulacionDeRuta("/api/validacion-personal/conteos"); ok {
		t.Error("esa ruta no es de una postulación")
	}
}
