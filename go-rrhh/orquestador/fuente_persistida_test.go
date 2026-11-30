package orquestador

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

const urlFichaGuardada = "https://empresa.computrabajo.com/Company/Candidates/Detail?oi=OF1&ims=ABC&cf=1"

// guardarPrevio deja en disco el candidato ya analizado de la vacante, como lo dejaría un análisis anterior.
func guardarPrevio(t *testing.T, cfg *configuracion.Configuracion, oferta modelos.OfertaLaboral) {
	t.Helper()
	previo := []*modelos.Candidato{{
		Indice: 1, Nombre: "Andrés Pérez", URLDetalle: urlFichaGuardada, Cedula: "1035126774",
		TextoPerfil: "Conductor con licencia C2", Genero: "Hombre", Edad: 30,
	}}
	ruta := filepath.Join(cfg.DirectorioDescargas, agentes.LimpiarNombre(oferta.Titulo), "candidatos.json")
	if err := utilidades.EscribirJSONAtomico(ruta, previo, false); err != nil {
		t.Fatal(err)
	}
}

func validadoresContados(adres *atomic.Int32) Validadores {
	return Validadores{
		Adres: func(_ context.Context, c *modelos.Candidato) error {
			adres.Add(1)
			c.ResultadoAdres = &modelos.ResultadoAdres{Estado: "OK", EPS: "SURA", EstadoAfiliacion: "ACTIVO"}
			return nil
		},
		Runt: func(_ context.Context, c *modelos.Candidato) error {
			c.ResultadoRunt = &modelos.ResultadoRunt{Estado: "INSCRITO_ACTIVO", Inscrito: true}
			return nil
		},
		Simit: func(_ context.Context, c *modelos.Candidato) error {
			c.ResultadoSimit = &modelos.ResultadoSimit{Estado: "OK", PazYSalvo: true}
			return nil
		},
	}
}

// Sin fuente (reanálisis local) se revalida con lo guardado: no hace falta Computrabajo y nadie se
// retira de la vacante, porque lo guardado no dice quién sigue postulado.
func TestAnalisisSinFuenteReanalizaConLoGuardado(t *testing.T) {
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir(), EPSAutorizadas: []string{"SURA"}}
	oferta := modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor articulado"}
	guardarPrevio(t, cfg, oferta)

	var adres atomic.Int32
	opts := OpcionesAnalisis{Forzar: true, Solo: urlFichaGuardada}
	a := NuevoAnalizadorConValidadores(cfg, nil, opts, &reporteroGrabador{}, validadoresContados(&adres))
	res, err := a.Analizar(context.Background(), oferta)
	if err != nil {
		t.Fatalf("análisis local: %v", err)
	}
	if res.Descubiertos != 1 || res.Procesados != 1 || res.ListadoCompleto {
		t.Errorf("resumen: %+v", res)
	}
	if adres.Load() != 1 {
		t.Errorf("debía revalidar ADRES una vez con la cédula guardada: %d", adres.Load())
	}
}

// fuenteIncrementalGrabadora registra qué variante del listado se usó y con qué conocidos.
type fuenteIncrementalGrabadora struct {
	conocidas map[string]struct{}
	plano     int
	incr      int
}

func (f *fuenteIncrementalGrabadora) ObtenerCandidatosStream(context.Context, string, int, func(*modelos.Candidato)) error {
	f.plano++
	return nil
}

func (f *fuenteIncrementalGrabadora) ObtenerCandidatosStreamIncremental(_ context.Context, _ string, _ int, conocidas map[string]struct{}, _ func(*modelos.Candidato)) error {
	f.incr++
	f.conocidas = conocidas
	return nil
}

func (f *fuenteIncrementalGrabadora) ExtraerDetalleCandidato(context.Context, *modelos.Candidato, string) error {
	return nil
}

// Con candidatos ya conocidos se usa el recorrido incremental (parada temprana); forzando, el completo.
func TestAnalisisUsaElListadoIncrementalConLosConocidos(t *testing.T) {
	cfg := &configuracion.Configuracion{DirectorioDescargas: t.TempDir(), EPSAutorizadas: []string{"SURA"}}
	oferta := modelos.OfertaLaboral{ID: "OF1", Titulo: "Conductor articulado", URLCandidatos: "https://x/Match?oi=OF1"}
	guardarPrevio(t, cfg, oferta)
	var adres atomic.Int32

	f := &fuenteIncrementalGrabadora{}
	if _, err := NuevoAnalizadorConValidadores(cfg, f, OpcionesAnalisis{}, &reporteroGrabador{}, validadoresContados(&adres)).Analizar(context.Background(), oferta); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.conocidas[utilidades.ClaveFicha(urlFichaGuardada)]; f.incr != 1 || f.plano != 0 || !ok {
		t.Errorf("debía usar el incremental con el conocido: incr=%d plano=%d conocidas=%v", f.incr, f.plano, f.conocidas)
	}

	f = &fuenteIncrementalGrabadora{}
	if _, err := NuevoAnalizadorConValidadores(cfg, f, OpcionesAnalisis{Forzar: true}, &reporteroGrabador{}, validadoresContados(&adres)).Analizar(context.Background(), oferta); err != nil {
		t.Fatal(err)
	}
	if f.incr != 0 || f.plano != 1 {
		t.Errorf("forzando debía recorrer el listado completo: incr=%d plano=%d", f.incr, f.plano)
	}
}
