package almacen

import "testing"

func TestSemanaDe(t *testing.T) {
	for _, c := range []struct{ fecha, lunes, domingo string }{
		{"2026-11-16", "2026-11-16", "2026-11-22"}, // lunes
		{"2026-11-18", "2026-11-16", "2026-11-22"}, // miércoles
		{"2026-11-22", "2026-11-16", "2026-11-22"}, // domingo
		{"2026-12-31", "2026-12-28", "2027-01-03"}, // cruza de año
	} {
		lunes, domingo, err := semanaDe(c.fecha)
		if err != nil || lunes != c.lunes || domingo != c.domingo {
			t.Errorf("semanaDe(%s) = %s, %s, %v; quería %s, %s", c.fecha, lunes, domingo, err, c.lunes, c.domingo)
		}
	}
	if _, _, err := semanaDe("no-es-fecha"); err == nil {
		t.Error("una fecha inválida debe fallar")
	}
}
