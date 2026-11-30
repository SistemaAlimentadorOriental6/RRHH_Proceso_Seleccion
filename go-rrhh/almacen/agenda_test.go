package almacen

import (
	"errors"
	"testing"
	"time"
)

func TestValidarDia(t *testing.T) {
	// Lunes 2 de noviembre de 2026 como "hoy".
	hoy := time.Date(2026, time.November, 2, 0, 0, 0, 0, time.Local)

	casos := map[string]struct {
		dia     DiaAgenda
		valido  bool
		mensaje string
	}{
		"día hábil habilitado con hora": {DiaAgenda{Fecha: "2026-11-04", Habilitado: true, Hora: "08:30", Cupo: 30}, true, ""},
		"día hábil sin habilitar":       {DiaAgenda{Fecha: "2026-11-04"}, true, ""},
		"hoy se puede configurar":       {DiaAgenda{Fecha: "2026-11-02", Habilitado: true, Hora: "09:00", Cupo: 5}, true, ""},
		"día anterior a hoy":            {DiaAgenda{Fecha: "2026-11-01", Habilitado: true, Hora: "09:00"}, false, "anterior a hoy"},
		"sábado":                        {DiaAgenda{Fecha: "2026-11-07", Habilitado: true, Hora: "09:00"}, false, "sábados ni domingos"},
		"domingo":                       {DiaAgenda{Fecha: "2026-11-08", Habilitado: true, Hora: "09:00"}, false, "sábados ni domingos"},
		"fecha mal formada":             {DiaAgenda{Fecha: "04/11/2026", Habilitado: true, Hora: "09:00"}, false, "AAAA-MM-DD"},
		"habilitado sin hora":           {DiaAgenda{Fecha: "2026-11-04", Habilitado: true}, false, "HH:MM"},
		"hora en formato de 12 horas":   {DiaAgenda{Fecha: "2026-11-04", Habilitado: true, Hora: "8:30 a. m."}, false, "HH:MM"},
		"cupo en cero":                  {DiaAgenda{Fecha: "2026-11-04", Habilitado: true, Hora: "08:30"}, false, "entre 1 y 30"},
		"cupo sobre el máximo":          {DiaAgenda{Fecha: "2026-11-04", Habilitado: true, Hora: "08:30", Cupo: 31}, false, "entre 1 y 30"},
	}
	for nombre, caso := range casos {
		_, err := ValidarDia(caso.dia, hoy)
		if caso.valido {
			if err != nil {
				t.Errorf("%s: no debía fallar: %v", nombre, err)
			}
			continue
		}
		if !errors.Is(err, ErrDiaInvalido) {
			t.Errorf("%s: quiero ErrDiaInvalido, obtuve %v", nombre, err)
		}
	}
}
