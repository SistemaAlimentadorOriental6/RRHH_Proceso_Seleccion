package orquestador

import (
	"context"
	"testing"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

const fichaBase = "https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=OFERTA&ims=PERSONA1&cf="

// fuenteUrls entrega las fichas tal cual, con la URL que tenga cada una.
type fuenteUrls struct{ fichas map[string]string } // nombre -> URL

func (f fuenteUrls) ObtenerCandidatosStream(_ context.Context, _ string, _ int, alDescubrir func(*modelos.Candidato)) error {
	i := 0
	for n, u := range f.fichas {
		i++
		alDescubrir(&modelos.Candidato{Indice: i, Nombre: n, URLDetalle: u})
	}
	return nil
}

func (f fuenteUrls) ExtraerDetalleCandidato(_ context.Context, c *modelos.Candidato, _ string) error {
	return fuenteNombres{}.ExtraerDetalleCandidato(context.Background(), c, "")
}

// La misma postulación aparece con otra categoría (cf) en la URL: no es una persona nueva, se reutiliza su análisis.
func TestMismaFichaConOtraCategoriaSeReutiliza(t *testing.T) {
	base := &baseReglasFalsa{
		vigente:  reglasV2,
		guardado: map[string]int{},
		previos: map[string]*modelos.Candidato{
			fichaBase + "A": {Nombre: "Carlos", Cedula: "10203040", URLDetalle: fichaBase + "A", Capturas: map[string]string{"perfil": "p.jpg"},
				EsApto: true, EvaluacionIdoneidad: evaluada(2, true, false)},
		},
	}
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	a := NuevoAnalizadorConValidadores(cfg, fuenteUrls{map[string]string{"Carlos": fichaBase + "B"}}, OpcionesAnalisis{}, reporteroNulo{}, validadoresQueCumplen(nil)).ConPersistencia(base)
	res, err := a.Analizar(context.Background(), modelos.OfertaLaboral{ID: "X", Titulo: "Conductor"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := base.guardado["Carlos"]; ok || res.Cache != 1 {
		t.Errorf("Carlos se reanalizó (guardado=%v, cache=%d): debía reutilizarse", base.guardado, res.Cache)
	}
}

func TestClaveFicha(t *testing.T) {
	if utilidades.ClaveFicha(fichaBase+"A") != utilidades.ClaveFicha(fichaBase+"B") {
		t.Error("el cf no debe cambiar la clave")
	}
	if utilidades.ClaveFicha(fichaBase+"A") == utilidades.ClaveFicha("https://empresa.co.computrabajo.com/Company/MatchCvDetail/MatchDetail?oi=OFERTA&ims=OTRA&cf=A") {
		t.Error("otro ims es otra persona")
	}
	if utilidades.ClaveFicha("correo:abc") != "correo:abc" {
		t.Error("sin ims la clave es la URL")
	}
}
