package configuracion

import "testing"

func TestComputrabajoDesactivado(t *testing.T) {
	for valor, desactivado := range map[string]bool{
		"": false, "true": false, " SI ": false, "1": false,
		"false": true, "no": true, "0": true, "off": true, "flase": true,
	} {
		if got := computrabajoDesactivado(valor); got != desactivado {
			t.Errorf("computrabajoDesactivado(%q) = %v", valor, got)
		}
	}
	c := &Configuracion{UsuarioComputrabajo: "u", ClaveComputrabajo: "p", ComputrabajoDesactivado: true}
	if c.ValidarCredenciales() {
		t.Error("desactivado no debe dar las credenciales por válidas")
	}
}
