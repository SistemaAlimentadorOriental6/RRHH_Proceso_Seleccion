package almacen

import (
	"testing"
	"time"

	"go-rrhh/modelos"
)

func TestDecidirCedula(t *testing.T) {
	casos := []struct {
		nombre string
		s      situacionCedula
		motivo string // "" = puede validar
		propia bool
	}{
		{"primera vez: reservó su propia ficha", situacionCedula{mismaOferta: true, mismaFicha: true}, "", false},
		{"la original pendiente puede terminar", situacionCedula{mismaOferta: true, esLaOriginal: true, hayOriginal: true}, "", false},
		{"la original terminada no repite", situacionCedula{mismaOferta: true, esLaOriginal: true, hayOriginal: true, conDictamen: true}, modelos.OmisionValidacionPrevia, true},
		{"otra vacante, original terminada", situacionCedula{hayOriginal: true, conDictamen: true}, modelos.OmisionValidacionPrevia, false},
		{"otra vacante, original pendiente", situacionCedula{hayOriginal: true}, modelos.OmisionPostulacionPrevia, false},
		{"otra vacante, la primera aún no se guarda", situacionCedula{}, modelos.OmisionValidacionEnCurso, false},
		{"otra ficha de la misma oferta sin guardar", situacionCedula{mismaOferta: true}, modelos.OmisionValidacionEnCurso, false},
		{"otra ficha de la misma oferta ya guardada", situacionCedula{mismaOferta: true, hayOriginal: true}, modelos.OmisionPostulacionPrevia, false},
		{"misma ficha en otra vacante no la hace dueña", situacionCedula{mismaFicha: true, hayOriginal: true}, modelos.OmisionPostulacionPrevia, false},
	}
	for _, c := range casos {
		motivo, propia := decidirCedula(c.s)
		if motivo != c.motivo || propia != c.propia {
			t.Errorf("%s: (%q, %v), quería (%q, %v)", c.nombre, motivo, propia, c.motivo, c.propia)
		}
	}
}

// Cortar un análisis no es un fallo del portal: no gasta reintentos ni programa espera.
func TestInterrupcionNoGastaReintentos(t *testing.T) {
	for _, texto := range []string{modelos.ErrorInterrumpido, modelos.PrefijoSinConfirmar + modelos.ErrorInterrumpido} {
		c := &modelos.Candidato{ErrorProceso: texto, TipoErrorProceso: modelos.TipoErrorTransitorio}
		tipo, reintentos, proximo := calcularEstadoReintento(c, 2, time.Now())
		if tipo.String != modelos.TipoErrorTransitorio || reintentos != 2 || proximo.Valid {
			t.Errorf("%q: %s %d %v", texto, tipo.String, reintentos, proximo)
		}
	}
}
