package servidor

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-rrhh/almacen"
)

func TestColaHTTPEstadoIdInvalidoYSinCola(t *testing.T) {
	c := &ControladorRRHH{colaExamenes: nuevaCola(time.Now)}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", "no-es-uuid")
	rec := httptest.NewRecorder()
	c.ManejarEstadoNotificacionExamenes(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("id inválido: %d", rec.Code)
	}
	req.SetPathValue("id", idCola)
	rec = httptest.NewRecorder()
	c.ManejarEstadoNotificacionExamenes(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sin_cola"`) {
		t.Fatalf("sin cola: %d %s", rec.Code, rec.Body.String())
	}
}

func TestColaHTTPGuardarEstudioSiEncola(t *testing.T) {
	cola := nuevaCola(time.Now)
	c := &ControladorRRHH{colaExamenes: cola, estudioSeguridad: &estudioFalso{}}
	c.sesionesVistas.guardar("tok", almacen.Usuario{ID: "u", Rol: almacen.RolSIES24})
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"admisible":"si","conclusiones":"x"}`))
	req.SetPathValue("id", idCola)
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "tok"})
	rec := httptest.NewRecorder()
	c.ManejarGuardarEstudioSeguridad(rec, req)
	if rec.Code != http.StatusOK || cola.estado(idCola).Estado != "pendiente" {
		t.Fatalf("%d %s %+v", rec.Code, rec.Body.String(), cola.estado(idCola))
	}
}
