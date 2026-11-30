package servidor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
)

type asistenciaFalsa struct{ desde, hasta string }

func (f *asistenciaFalsa) Asistentes(_ context.Context, _ almacen.FiltroPersonas, _ bool) ([]almacen.PersonaAsistencia, error) {
	return nil, nil
}

func (f *asistenciaFalsa) AsistentesEntre(_ context.Context, desde, hasta string) ([]almacen.Asistente, error) {
	f.desde, f.hasta = desde, hasta
	return []almacen.Asistente{{PostulacionID: "p-1", Fecha: "2026-11-12", Hora: "08:00", Nombre: "Carlos Ruiz", Indice: 3, VacanteID: "ABC", VacanteTitulo: "Conductor"}}, nil
}

func TestManejarAsistencia(t *testing.T) {
	falsa := &asistenciaFalsa{}
	c := &ControladorRRHH{asistencia: falsa, cfg: &configuracion.Configuracion{}}
	pedir := func(url string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		c.ManejarAsistencia(rr, httptest.NewRequest("GET", url, nil))
		return rr
	}

	rr := pedir("/api/citaciones/asistencia?desde=2026-11-09&hasta=2026-11-15")
	var lista []almacen.Asistente
	if err := json.Unmarshal(rr.Body.Bytes(), &lista); rr.Code != http.StatusOK || err != nil || len(lista) != 1 || lista[0].Nombre != "Carlos Ruiz" {
		t.Fatalf("respuesta inesperada: %d %s", rr.Code, rr.Body)
	}
	if falsa.desde != "2026-11-09" || falsa.hasta != "2026-11-15" {
		t.Errorf("rango pedido a la base: %q %q", falsa.desde, falsa.hasta)
	}

	for nombre, url := range map[string]string{
		"sin fechas":      "/api/citaciones/asistencia",
		"fecha inválida":  "/api/citaciones/asistencia?desde=ayer&hasta=2026-11-15",
		"orden invertido": "/api/citaciones/asistencia?desde=2026-11-15&hasta=2026-11-09",
		"rango enorme":    "/api/citaciones/asistencia?desde=2026-01-01&hasta=2026-12-31",
	} {
		if rr := pedir(url); rr.Code != http.StatusBadRequest {
			t.Errorf("%s: código %d, se esperaba 400", nombre, rr.Code)
		}
	}

	c.asistencia = nil
	if rr := pedir("/api/citaciones/asistencia?desde=2026-11-09&hasta=2026-11-15"); rr.Code != http.StatusServiceUnavailable {
		t.Errorf("sin base: código %d, se esperaba 503", rr.Code)
	}
}
