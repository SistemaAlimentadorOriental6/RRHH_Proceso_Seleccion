package orquestador

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

type fuenteBloqueoEnFicha struct {
	candidatos []*modelos.Candidato
	errorEn    int
	errBloqueo error

	mu           sync.Mutex
	extracciones int
}

func (f *fuenteBloqueoEnFicha) ObtenerCandidatosStream(_ context.Context, _ string, _ int, alDescubrir func(*modelos.Candidato)) error {
	for _, c := range f.candidatos {
		copia := *c
		alDescubrir(&copia)
	}
	return nil
}

func (f *fuenteBloqueoEnFicha) ExtraerDetalleCandidato(_ context.Context, c *modelos.Candidato, _ string) error {
	f.mu.Lock()
	f.extracciones++
	n := f.extracciones
	f.mu.Unlock()
	if n >= f.errorEn {
		return f.errBloqueo
	}
	c.Cedula = fmt.Sprintf("10370000%02d", n)
	c.Genero = "Hombre"
	c.Edad = 30
	return nil
}

type escritorRegistro struct {
	mu        sync.Mutex
	guardados []*modelos.Candidato
}

func (e *escritorRegistro) GuardarCandidato(_ context.Context, _ modelos.OfertaLaboral, c *modelos.Candidato) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	copia := *c
	e.guardados = append(e.guardados, &copia)
	return nil
}

// Ante un bloqueo del portal durante ExtraerDetalleCandidato, Analizar debe devolver ese error
// y no guardar como fallidos/pendientes a los candidatos no leídos.
func TestAnalizadorDetieneYPropagaBloqueoPortalEnFichas(t *testing.T) {
	fuente := &fuenteBloqueoEnFicha{
		candidatos: []*modelos.Candidato{
			{Indice: 1, Nombre: "Candidato Uno", URLDetalle: "https://empresa.co.computrabajo.com/Company/MatchDetail?oi=1&ims=1"},
			{Indice: 2, Nombre: "Candidato Dos", URLDetalle: "https://empresa.co.computrabajo.com/Company/MatchDetail?oi=1&ims=2"},
			{Indice: 3, Nombre: "Candidato Tres", URLDetalle: "https://empresa.co.computrabajo.com/Company/MatchDetail?oi=1&ims=3"},
		},
		errorEn:    2,
		errBloqueo: fmt.Errorf("%w: %w", agentes.ErrCortacircuitosAbierto, agentes.ErrDesafioVerificacion),
	}
	cfg := &configuracion.Configuracion{
		DirectorioDescargas:    t.TempDir(),
		EPSAutorizadas:         []string{"SURA"},
		EdadMinimaContratacion: 22,
		EdadMaximaContratacion: 49,
	}
	escritor := &escritorRegistro{}
	an := NuevoAnalizadorConValidadores(cfg, fuente, OpcionesAnalisis{Concurrencia: 1}, reporteroNulo{}, validadoresQueCumplen(nil))
	an.escritor = escritor

	res, err := an.Analizar(context.Background(), modelos.OfertaLaboral{ID: "of-1", Titulo: "Conductor", URLCandidatos: "https://ct/1"})
	if !errors.Is(err, agentes.ErrDesafioVerificacion) {
		t.Fatalf("Analizar debía devolver ErrDesafioVerificacion, fue %v", err)
	}
	if res.ListadoCompleto {
		t.Error("con bloqueo en fichas ListadoCompleto debe ser false")
	}
	escritor.mu.Lock()
	defer escritor.mu.Unlock()
	if len(escritor.guardados) != 1 || escritor.guardados[0].Nombre != "Candidato Uno" {
		t.Fatalf("solo debía guardarse el candidato 1 (los bloqueados no se ensucian): %+v", escritor.guardados)
	}
}
