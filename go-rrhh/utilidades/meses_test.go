package utilidades

import (
	"testing"
	"time"

	"go-rrhh/modelos"
)

var hoyMeses = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func TestMesesDeConduccion(t *testing.T) {
	casos := map[string]struct {
		experiencia []modelos.ExperienciaLaboral
		quiero      int
	}{
		"sin experiencia": {nil, 0},
		"solo cargos que no son de conducción no cuentan": {
			[]modelos.ExperienciaLaboral{{Cargo: "Vendedor", Inicio: "2020-01", Fin: "2024-01"}}, 0,
		},
		"un periodo con fechas": {
			[]modelos.ExperienciaLaboral{{Cargo: "Conductor", Inicio: "2020-01", Fin: "2022-01"}}, 24,
		},
		"un periodo que sigue vigente cuenta hasta hoy": {
			[]modelos.ExperienciaLaboral{{Cargo: "Conductor", Inicio: "2026-01", Fin: "actual"}}, 10,
		},
		"periodos solapados no se cuentan dos veces": {
			[]modelos.ExperienciaLaboral{
				{Cargo: "Conductor", Inicio: "2020-01", Fin: "2021-01"},
				{Cargo: "Chofer", Inicio: "2020-07", Fin: "2022-01"},
			}, 24,
		},
		"periodos separados se suman": {
			[]modelos.ExperienciaLaboral{
				{Cargo: "Conductor", Inicio: "2018-01", Fin: "2018-07"},
				{Cargo: "Conductor", Inicio: "2020-01", Fin: "2020-04"},
			}, 9,
		},
		"sin fechas se usa la duración escrita": {
			[]modelos.ExperienciaLaboral{{Cargo: "Conductor", Duracion: "1 año y 6 meses"}}, 18,
		},
		"fin anterior al inicio no cuenta": {
			[]modelos.ExperienciaLaboral{{Cargo: "Conductor", Inicio: "2022-01", Fin: "2020-01"}}, 0,
		},
	}
	for nombre, c := range casos {
		if got := MesesDeConduccion(c.experiencia, hoyMeses); got != c.quiero {
			t.Errorf("%s: quiero %d meses, salieron %d", nombre, c.quiero, got)
		}
	}
}
