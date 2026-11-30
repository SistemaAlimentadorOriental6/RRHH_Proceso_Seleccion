package servidor

import (
	"time"

	"go-rrhh/modelos"
)

// politicaPermisivaPrueba deja entrar a Computrabajo siempre. Solo para pruebas que ejercitan otra cosa
// (el análisis, la lectura del portal); producción usa PoliticaAccesoComputrabajoEstricta.
type politicaPermisivaPrueba struct{}

func (politicaPermisivaPrueba) PuedeAccederComputrabajo(time.Time, bool) error { return nil }
func (politicaPermisivaPrueba) PuedeAccederCorreoYValidadores() bool           { return true }
func (politicaPermisivaPrueba) EnriquecerEstadoSincronizacion(b modelos.EstadoSincronizacion, _ time.Time) modelos.EstadoSincronizacion {
	return b
}
