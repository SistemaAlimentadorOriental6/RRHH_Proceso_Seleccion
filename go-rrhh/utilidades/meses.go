package utilidades

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-rrhh/modelos"
)

var (
	reAnosDuracion  = regexp.MustCompile(`(\d+)\s*a[ñn]os?`)
	reMesesDuracion = regexp.MustCompile(`(\d+)\s*mes(?:es)?`)
)

// MesesDeDuracion convierte "1 año y 11 meses", "5 años, 8 meses" o "9 meses" en meses.
func MesesDeDuracion(duracion string) (int, bool) {
	d := strings.ToLower(duracion)
	a, m := reAnosDuracion.FindStringSubmatch(d), reMesesDuracion.FindStringSubmatch(d)
	if a == nil && m == nil {
		return 0, false // "2 semanas", "actualmente" o vacío: no se puede medir
	}
	total := 0
	if a != nil {
		n, _ := strconv.Atoi(a[1])
		total += n * 12
	}
	if m != nil {
		n, _ := strconv.Atoi(m[1])
		total += n
	}
	return total, true
}

// MesesEntre cuenta los meses entre dos fechas AAAA-MM ("actual" en fin es hoy). ok es falso si falta
// una fecha, no se entiende o el fin es anterior al inicio.
func MesesEntre(inicio, fin string, hoy time.Time) (int, bool) {
	ini, ok1 := mesAbsoluto(inicio, hoy)
	fi, ok2 := mesAbsoluto(fin, hoy)
	if !ok1 || !ok2 || fi < ini {
		return 0, false
	}
	return fi - ini, true
}

func mesAbsoluto(f string, hoy time.Time) (int, bool) {
	f = strings.ToLower(strings.TrimSpace(f))
	if f == "actual" {
		return hoy.Year()*12 + int(hoy.Month()) - 1, true
	}
	t, err := time.Parse("2006-01", f)
	if err != nil {
		return 0, false
	}
	return t.Year()*12 + int(t.Month()) - 1, true
}

// MesesDeConduccion suma los meses trabajados como conductor. Solo cuentan los cargos de conducción
// (EsCargoDeConduccion). Los periodos con fechas se unen cuando se solapan, para no contar dos veces
// un mismo tiempo; los que solo traen una duración escrita se suman tal cual.
func MesesDeConduccion(experiencia []modelos.ExperienciaLaboral, hoy time.Time) int {
	type periodo struct{ ini, fin int }
	var conFechas []periodo
	sinFechas := 0
	for _, e := range experiencia {
		if !EsCargoDeConduccion(e.Cargo) {
			continue
		}
		ini, ok1 := mesAbsoluto(e.Inicio, hoy)
		fin, ok2 := mesAbsoluto(e.Fin, hoy)
		if ok1 && ok2 && fin >= ini {
			conFechas = append(conFechas, periodo{ini, fin})
			continue
		}
		if m, ok := MesesDeDuracion(e.Duracion); ok {
			sinFechas += m
		}
	}

	sort.Slice(conFechas, func(i, j int) bool { return conFechas[i].ini < conFechas[j].ini })
	total := 0
	for i := 0; i < len(conFechas); {
		ini, fin := conFechas[i].ini, conFechas[i].fin
		i++
		for i < len(conFechas) && conFechas[i].ini <= fin {
			fin = max(fin, conFechas[i].fin)
			i++
		}
		total += fin - ini
	}
	return total + sinFechas
}
