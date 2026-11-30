package almacen

import "testing"

func TestValidarEnvioPrueba(t *testing.T) {
	completas := func() map[int]string {
		m := map[int]string{}
		for n := 1; n <= preguntasPrueba; n++ {
			m[n] = "B"
		}
		return m
	}
	con := func(cambios map[int]string) map[int]string {
		m := completas()
		for n, l := range cambios {
			if l == "" {
				delete(m, n)
			} else {
				m[n] = l
			}
		}
		return m
	}

	if err := validarEnvioPrueba(EnvioPrueba{Fecha: "2026-11-10", Hora: "09:30", Respuestas: completas()}); err != nil {
		t.Fatalf("un envío completo no pasó: %v", err)
	}
	casos := map[string]EnvioPrueba{
		"fecha inválida":     {Fecha: "10/11/2026", Hora: "09:30", Respuestas: completas()},
		"hora inválida":      {Fecha: "2026-11-10", Hora: "9am", Respuestas: completas()},
		"pregunta sin letra": {Fecha: "2026-11-10", Hora: "09:30", Respuestas: con(map[int]string{4: ""})},
		"letra fuera de A-D": {Fecha: "2026-11-10", Hora: "09:30", Respuestas: con(map[int]string{3: "E"})},
		"pregunta extra":     {Fecha: "2026-11-10", Hora: "09:30", Respuestas: con(map[int]string{preguntasPrueba + 1: "A"})},
	}
	for nombre, e := range casos {
		if err := validarEnvioPrueba(e); err == nil {
			t.Errorf("%s: se aceptó un envío inválido", nombre)
		}
	}
}
