package orquestador

import (
	"context"
	"sync/atomic"
	"testing"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

func TestReanudarConIdentidadDeshabilitadaParaOrigenReanalisis(t *testing.T) {
	var llamadasRunt, llamadasSimit atomic.Int32
	vals := Validadores{
		Adres: func(_ context.Context, c *modelos.Candidato) error {
			// Titular oficial distinto al del perfil de Computrabajo.
			c.ResultadoAdres = &modelos.ResultadoAdres{
				Estado: "OK", Nombres: "PEDRO", Apellidos: "RUIZ", EPS: "SURA", EstadoAfiliacion: "ACTIVO",
			}
			return nil
		},
		Runt: func(_ context.Context, c *modelos.Candidato) error {
			llamadasRunt.Add(1)
			c.ResultadoRunt = &modelos.ResultadoRunt{
				Estado: "INSCRITO_ACTIVO", Inscrito: true, FechaInscripcion: "2015-01-01",
				Licencias: []modelos.LicenciaRunt{{Estado: "ACTIVA", Categorias: []string{"C2"}}},
			}
			return nil
		},
		Simit: func(_ context.Context, c *modelos.Candidato) error {
			llamadasSimit.Add(1)
			c.ResultadoSimit = &modelos.ResultadoSimit{Estado: "PAZ_Y_SALVO", PazYSalvo: true}
			return nil
		},
	}

	base := &persistenciaCrossVacante{reglas: reglasV1}
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	a := NuevoAnalizadorConValidadores(cfg, nil, OpcionesAnalisis{}, reporteroNulo{}, vals).ConPersistencia(base)

	c := &modelos.Candidato{
		Indice:           1,
		Nombre:           "Carlos Perez",
		Cedula:           "1037000111",
		Genero:           "Hombre",
		URLDetalle:       "https://x/MatchDetail?oi=OF1&ims=1",
		TipoErrorProceso: modelos.TipoErrorTransitorio,
		ErrorProceso:     "falló antes",
	}
	oferta := modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"}

	// Con verificarIdentidad=false (OrigenReanalisis) no se detiene en identidad_en_revision y termina apto.
	if err := a.ReanudarConIdentidad(context.Background(), oferta, c, false); err != nil {
		t.Fatal(err)
	}
	if llamadasRunt.Load() != 1 || llamadasSimit.Load() != 1 {
		t.Fatalf("debía continuar a RUNT y SIMIT con verificarIdentidad=false: runt=%d simit=%d", llamadasRunt.Load(), llamadasSimit.Load())
	}
	if c.EstadoProceso != "" || c.ErrorProceso != "" || c.TipoErrorProceso != "" || !c.EsApto {
		t.Fatalf("debía quedar apto y sin estado de error/pausa: %+v", c)
	}
}

func TestReanudarConIdentidadHabilitadaParaFormulario(t *testing.T) {
	var llamadasRunt, llamadasSimit atomic.Int32
	vals := Validadores{
		Adres: func(_ context.Context, c *modelos.Candidato) error {
			c.ResultadoAdres = &modelos.ResultadoAdres{
				Estado: "OK", Nombres: "PEDRO", Apellidos: "RUIZ", EPS: "SURA", EstadoAfiliacion: "ACTIVO",
			}
			return nil
		},
		Runt: func(_ context.Context, _ *modelos.Candidato) error {
			llamadasRunt.Add(1)
			return nil
		},
		Simit: func(_ context.Context, _ *modelos.Candidato) error {
			llamadasSimit.Add(1)
			return nil
		},
	}

	base := &persistenciaCrossVacante{reglas: reglasV1}
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir()}
	a := NuevoAnalizadorConValidadores(cfg, nil, OpcionesAnalisis{}, reporteroNulo{}, vals).ConPersistencia(base)

	c := &modelos.Candidato{
		Indice:        1,
		Nombre:        "Carlos Perez",
		Cedula:        "1037000111",
		Genero:        "Hombre",
		EstadoProceso: modelos.EstadoDatosRecibidos,
		URLDetalle:    "https://x/MatchDetail?oi=OF1&ims=2",
	}
	oferta := modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor"}

	// Reanudar delega con verificarIdentidad=true y detiene si el titular ADRES no coincide.
	if err := a.Reanudar(context.Background(), oferta, c); err != nil {
		t.Fatal(err)
	}
	if c.EstadoProceso != modelos.EstadoIdentidadEnRevision || c.EsApto {
		t.Fatalf("con verificarIdentidad=true debía quedar en identidad_en_revision: %+v", c)
	}
	if llamadasRunt.Load() != 0 || llamadasSimit.Load() != 0 {
		t.Errorf("no debía consultar RUNT ni SIMIT si falló la identidad: runt=%d simit=%d", llamadasRunt.Load(), llamadasSimit.Load())
	}
}
