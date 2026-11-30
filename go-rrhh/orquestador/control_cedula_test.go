package orquestador

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

type persistenciaControl struct {
	persistenciaCrossVacante
	omision  *modelos.Omision
	err      error
	previos  map[string]*modelos.Candidato
	reservas  int
	liberadas int
}

func (p *persistenciaControl) ReservarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) (*modelos.Omision, error) {
	p.reservas++
	if p.omision == nil {
		return nil, p.err
	}
	copia := *p.omision
	return &copia, p.err
}

func (p *persistenciaControl) LiberarCedula(context.Context, modelos.OfertaLaboral, *modelos.Candidato) error {
	p.liberadas++
	return nil
}

func (p *persistenciaControl) CandidatosPrevios(context.Context, modelos.OfertaLaboral) (map[string]*modelos.Candidato, error) {
	if p.previos == nil {
		return map[string]*modelos.Candidato{}, nil
	}
	return p.previos, nil
}

type fuenteUna struct{ c modelos.Candidato }

func (f fuenteUna) ObtenerCandidatosStream(_ context.Context, _ string, _ int, al func(*modelos.Candidato)) error {
	copia := f.c
	al(&copia)
	return nil
}

func (f fuenteUna) ExtraerDetalleCandidato(context.Context, *modelos.Candidato, string) error {
	return nil
}

func validadoresDeControl(n *atomic.Int32) Validadores {
	contar := func(context.Context, *modelos.Candidato) error {
		n.Add(1)
		return errors.New("portal de prueba")
	}
	return Validadores{Reintegro: contar, Adres: contar, Runt: contar, Simit: contar, Procuraduria: contar, Ofac: contar, Sarlaft: contar}
}

var personaConCedula = modelos.Candidato{Indice: 1, Nombre: "Carlos Perez", Cedula: "1037000111", Genero: "Hombre", Edad: 30,
	URLDetalle: "https://empresa.co.computrabajo.com/Company/MatchCvDetail?oi=A&ims=B"}

func analizadorControl(t *testing.T, opts OpcionesAnalisis, p *persistenciaControl, llamadas *atomic.Int32) *Analizador {
	p.reglas = modelos.ReglasIdoneidad{Version: 1, EdadMinima: 18, EdadMaxima: 60, GenerosAceptados: []string{"masculino"}}
	return NuevoAnalizadorConValidadores(&configuracion.Configuracion{DirectorioDescargas: t.TempDir()},
		fuenteUna{personaConCedula}, opts, reporteroNulo{}, validadoresDeControl(llamadas)).ConPersistencia(p)
}

func TestCedulaRegistradaNoLlamaAValidadores(t *testing.T) {
	for nombre, opts := range map[string]OpcionesAnalisis{
		"normal": {}, "forzar": {Forzar: true}, "completo": {Completo: true},
	} {
		t.Run(nombre, func(t *testing.T) {
			var llamadas atomic.Int32
			p := &persistenciaControl{omision: &modelos.Omision{Motivo: modelos.OmisionValidacionPrevia, PostulacionID: "original"}}
			a := analizadorControl(t, opts, p, &llamadas)
			res, err := a.Analizar(context.Background(), modelos.OfertaLaboral{ID: "B", Titulo: "Conductor"})
			if err != nil {
				t.Fatal(err)
			}
			if llamadas.Load() != 0 {
				t.Fatalf("llamadas a validadores = %d; quería 0", llamadas.Load())
			}
			if res.Omitidos != 1 || res.Aptos+res.NoAptos+res.Pendientes != 0 {
				t.Fatalf("resumen = %+v", res)
			}
			if p.guardado == nil || p.guardado.Omision == nil || p.guardado.EvaluacionIdoneidad != nil {
				t.Fatalf("se esperaba guardar la aparición sin dictamen: %+v", p.guardado)
			}
		})
	}
}

func TestHistorialInaccesibleNoValidaNiGuarda(t *testing.T) {
	var llamadas atomic.Int32
	p := &persistenciaControl{err: errors.New("mysql caído")}
	res, err := analizadorControl(t, OpcionesAnalisis{}, p, &llamadas).
		Analizar(context.Background(), modelos.OfertaLaboral{ID: "B", Titulo: "Conductor"})
	if err != nil {
		t.Fatal(err)
	}
	if llamadas.Load() != 0 || p.guardado != nil || res.Errores != 1 {
		t.Fatalf("llamadas=%d guardado=%v resumen=%+v", llamadas.Load(), p.guardado, res)
	}
}

func TestReanudarCedulaRegistrada(t *testing.T) {
	for _, propia := range []bool{false, true} {
		var llamadas atomic.Int32
		p := &persistenciaControl{omision: &modelos.Omision{Motivo: modelos.OmisionValidacionPrevia, Propia: propia}}
		a := analizadorControl(t, OpcionesAnalisis{}, p, &llamadas)
		c := personaConCedula
		err := a.ReanudarConIdentidad(context.Background(), modelos.OfertaLaboral{ID: "B", Titulo: "Conductor"}, &c, true)
		if llamadas.Load() != 0 {
			t.Fatalf("propia=%v: llamadas = %d", propia, llamadas.Load())
		}
		if propia && (!errors.Is(err, ErrPersonaYaValidada) || p.guardado != nil) {
			t.Fatalf("la original terminada no se toca: err=%v guardado=%v", err, p.guardado)
		}
		if !propia && (err != nil || p.guardado == nil || p.guardado.Omision == nil) {
			t.Fatalf("la otra postulación queda omitida: err=%v guardado=%v", err, p.guardado)
		}
	}
}

func TestForzarNoRepiteLoYaConsultado(t *testing.T) {
	conCedula := modelos.Candidato{Cedula: "1037000111"}
	forzar := OpcionesAnalisis{Forzar: true, Completo: true}

	terminado := conCedula
	terminado.EvaluacionIdoneidad = &modelos.EvaluacionIdoneidad{DescarteTemprano: true}
	omitido := conCedula
	omitido.Omision = &modelos.Omision{Motivo: modelos.OmisionPostulacionPrevia}
	for nombre, c := range map[string]modelos.Candidato{"con dictamen": terminado, "omitido": omitido} {
		if d := (PoliticaReusoAnalisis{}).Evaluar(&c, forzar, time.Now()); d.Accion != AccionReutilizarCompleto {
			t.Errorf("%s: %s", nombre, d.Accion)
		}
	}

	pendiente := conCedula
	pendiente.EvaluacionIdoneidad = &modelos.EvaluacionIdoneidad{VerificacionPendiente: true}
	if d := (PoliticaReusoAnalisis{}).Evaluar(&pendiente, forzar, time.Now()); d.Accion != AccionReintentarEtapasFallidas {
		t.Errorf("pendiente: %s; debe conservar lo ya consultado", d.Accion)
	}
}

func TestForzarNoSaltaLaRevisionDeIdentidad(t *testing.T) {
	for nombre, c := range map[string]modelos.Candidato{
		"identidad en revisión": {Cedula: "1037000111", EstadoProceso: modelos.EstadoIdentidadEnRevision},
		"datos recibidos":       {Cedula: "1037000111", EstadoProceso: modelos.EstadoDatosRecibidos},
		"datos por revisar":     {Cedula: "1037000111", TipoErrorProceso: modelos.TipoErrorDatosRevision, ErrorProceso: "APELLIDO_NO_COINCIDE"},
	} {
		if d := (PoliticaReusoAnalisis{}).Evaluar(&c, OpcionesAnalisis{Forzar: true, Completo: true}, time.Now()); d.Accion != AccionReutilizarCompleto {
			t.Errorf("%s: %s; forzar no puede consultar sin la revisión", nombre, d.Accion)
		}
	}
}

// Mientras la otra entrada no se guarde no hay nada definitivo: no se persiste y se vuelve a preguntar.
func TestValidacionEnCursoNoQuedaGrabada(t *testing.T) {
	var llamadas atomic.Int32
	p := &persistenciaControl{omision: &modelos.Omision{Motivo: modelos.OmisionValidacionEnCurso}}
	res, err := analizadorControl(t, OpcionesAnalisis{}, p, &llamadas).
		Analizar(context.Background(), modelos.OfertaLaboral{ID: "B", Titulo: "Conductor"})
	if err != nil || llamadas.Load() != 0 || p.guardado != nil || res.Omitidos != 1 {
		t.Fatalf("err=%v llamadas=%d guardado=%v resumen=%+v", err, llamadas.Load(), p.guardado, res)
	}

	c := personaConCedula
	err = analizadorControl(t, OpcionesAnalisis{}, p, &llamadas).
		ReanudarConIdentidad(context.Background(), modelos.OfertaLaboral{ID: "B", Titulo: "Conductor"}, &c, true)
	if err == nil || p.guardado != nil || llamadas.Load() != 0 {
		t.Fatalf("la cola debe reintentar: err=%v guardado=%v", err, p.guardado)
	}
}

// Lo que ya respondió una fuente se guarda aunque el análisis se corte; si no respondió ninguna, se
// suelta la reserva para no dejar a la persona bloqueada.
func TestAnalisisCortadoConservaLoRespondido(t *testing.T) {
	for _, respondeAdres := range []bool{true, false} {
		ctx, cancelar := context.WithCancel(context.Background())
		cortar := func(context.Context, *modelos.Candidato) error { cancelar(); return context.Canceled }
		v := Validadores{Adres: cortar, Runt: cortar, Simit: cortar}
		if respondeAdres {
			v.Adres = func(_ context.Context, c *modelos.Candidato) error {
				c.ResultadoAdres = &modelos.ResultadoAdres{Estado: "OK", EPS: "EPS SURAMERICANA S.A.", EstadoAfiliacion: "ACTIVO"}
				return nil
			}
		}
		p := &persistenciaControl{}
		p.reglas = reglasV1
		a := NuevoAnalizadorConValidadores(&configuracion.Configuracion{DirectorioDescargas: t.TempDir()},
			fuenteUna{personaConCedula}, OpcionesAnalisis{}, reporteroNulo{}, v).ConPersistencia(p)
		_, _ = a.Analizar(ctx, modelos.OfertaLaboral{ID: "B", Titulo: "Conductor"})

		if respondeAdres {
			if p.guardado == nil || p.guardado.ResultadoAdres == nil || p.guardado.ErrorProceso == "" || p.liberadas != 0 {
				t.Fatalf("debe quedar pendiente con ADRES: guardado=%+v liberadas=%d", p.guardado, p.liberadas)
			}
		} else if p.guardado != nil || p.liberadas != 1 {
			t.Fatalf("sin respuestas no se guarda y se libera: guardado=%v liberadas=%d", p.guardado, p.liberadas)
		}
	}
}

// Una cédula que no se vio en el perfil sigue sin confirmar tras un fallo o un corte: la marca se guarda
// y el reintento vuelve a comparar el nombre antes de consultar nada más.
func TestIdentidadSinConfirmarSobreviveAlReintento(t *testing.T) {
	oferta := modelos.OfertaLaboral{ID: "B", Titulo: "Conductor"}
	for _, corte := range []bool{false, true} {
		ctx, cancelar := context.WithCancel(context.Background())
		falla := func(context.Context, *modelos.Candidato) error {
			if corte {
				cancelar()
			}
			return errors.New("portal caído")
		}
		v := Validadores{Adres: falla, Runt: falla, Simit: falla,
			Reintegro: func(_ context.Context, c *modelos.Candidato) error {
				c.ResultadoReintegro = &modelos.ResultadoReintegro{Estado: modelos.ReintegroSinRegistro}
				return nil
			}}
		p := &persistenciaControl{}
		p.reglas = reglasV1
		c := personaConCedula
		_ = NuevoAnalizadorConValidadores(&configuracion.Configuracion{DirectorioDescargas: t.TempDir()},
			nil, OpcionesAnalisis{}, reporteroNulo{}, v).ConPersistencia(p).ReanudarConIdentidad(ctx, oferta, &c, true)
		cancelar()
		if p.guardado == nil || !strings.HasPrefix(p.guardado.ErrorProceso, modelos.PrefijoSinConfirmar) || p.guardado.EstadoProceso != "" {
			t.Fatalf("corte=%v: %+v", corte, p.guardado)
		}
	}

	previo := personaConCedula
	previo.ErrorProceso = modelos.PrefijoSinConfirmar + "falló la consulta de ADRES"
	previo.TipoErrorProceso = modelos.TipoErrorTransitorio
	var despues atomic.Int32
	v := validadoresDeControl(&despues)
	v.Reintegro = nil
	v.Adres = func(_ context.Context, c *modelos.Candidato) error {
		c.ResultadoAdres = &modelos.ResultadoAdres{Estado: "OK", Nombres: "OTRA", Apellidos: "PERSONA", EPS: "EPS SURAMERICANA S.A.", EstadoAfiliacion: "ACTIVO"}
		return nil
	}
	p := &persistenciaControl{previos: map[string]*modelos.Candidato{previo.URLDetalle: &previo}}
	p.reglas = reglasV1
	a := NuevoAnalizadorConValidadores(&configuracion.Configuracion{DirectorioDescargas: t.TempDir()},
		fuenteUna{personaConCedula}, OpcionesAnalisis{Completo: true}, reporteroNulo{}, v).ConPersistencia(p)
	if _, err := a.Analizar(context.Background(), oferta); err != nil {
		t.Fatal(err)
	}
	if despues.Load() != 0 || p.guardado == nil || p.guardado.EstadoProceso != modelos.EstadoIdentidadEnRevision {
		t.Fatalf("llamadas tras ADRES=%d guardado=%+v", despues.Load(), p.guardado)
	}
}
