package servidor

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

// controladorReposo arma un controlador con dos vacantes del grupo operador/conductor; aperturas
// cuenta cuántos navegadores de Computrabajo se abrieron.
func controladorReposo(t *testing.T) (*ControladorRRHH, http.Handler, *int) {
	t.Helper()
	cfg := &configuracion.Configuracion{
		DirectorioDescargas: t.TempDir(),
		UsuarioComputrabajo: "reclutador@empresa.com",
		ClaveComputrabajo:   "secreta",
		EPSAutorizadas:      []string{"SURA"},
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	t.Cleanup(ctrl.Detener)
	ctrl.ConPoliticaAcceso(politicaPermisivaPrueba{})
	aperturas := 0 // fabricaOfertas corre con el navegador tomado: no hace falta otro candado
	ctrl.fabricaOfertas = func(int) FuenteOfertas {
		aperturas++
		return &fuenteOfertasPausableV2{}
	}
	ctrl.fabricaAnalizador = func(fuente orquestador.FuenteCandidatos, opts orquestador.OpcionesAnalisis, rep orquestador.Reportero) *orquestador.Analizador {
		opts.Antecedentes, opts.Sarlaft, opts.Ofac = false, false, false
		return orquestador.NuevoAnalizadorConValidadores(cfg, fuente, opts, rep, validadoresRapidosV2())
	}
	ctrl.ConfigurarAdaptadoresV2(nuevoAlmacenTrabajosFalsoV2([]modelos.VacanteCatalogo{
		{ID: "vac-op-1", IDClave: "vac-op-1", Slug: "operador-bus-1", Titulo: "Operador bus 1", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/1"},
		{ID: "vac-op-2", IDClave: "vac-op-2", Slug: "conductor-bus-2", Titulo: "Conductor bus 2", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/2"},
	}))
	return ctrl, (&ServidorWeb{controlador: ctrl}).rutas(), &aperturas
}

func postAnalisis(t *testing.T, h http.Handler, ruta string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, ruta, bytes.NewBufferString(`{"limite":2}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST %s = %d (%s)", ruta, rec.Code, rec.Body.String())
	}
}

// Un análisis manual de grupo usa un solo navegador para todas sus vacantes y lo cierra al final.
func TestAnalisisManualDeGrupoCierraChromeSoloAlFinal(t *testing.T) {
	ctrl, h, aperturas := controladorReposo(t)
	postAnalisis(t, h, "/api/v2/grupos/grupo-operador-conductor/analisis")
	ctrl.refrescos.Wait() // los dos jobs y sus cierres en reposo

	if *aperturas != 1 {
		t.Errorf("navegadores abiertos = %d; quería 1 (no se cierra entre vacantes del grupo)", *aperturas)
	}
	if ctrl.ofertasCT != nil {
		t.Error("al terminar el grupo el navegador de Computrabajo debe quedar cerrado")
	}
}

// Con una corrida programada en curso el análisis manual no cierra el navegador: la ventana lo usa.
func TestAnalisisManualNoCierraChromeDuranteCorridaProgramada(t *testing.T) {
	ctrl, h, _ := controladorReposo(t)
	ctrl.ejecucionProgramada.Store(true)
	postAnalisis(t, h, "/api/v2/vacantes/vac-op-1/analisis")
	ctrl.refrescos.Wait()

	if ctrl.ofertasCT == nil {
		t.Error("durante una corrida programada el navegador debe seguir abierto")
	}
}
