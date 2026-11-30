package servidor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-rrhh/almacen"
)

type sesionFalsa struct{ rol string }

func (s sesionFalsa) IniciarSesion(context.Context, string, string) (almacen.Usuario, string, error) {
	return almacen.Usuario{}, "", nil
}
func (s sesionFalsa) UsuarioDeSesion(context.Context, string) (almacen.Usuario, bool, error) {
	return almacen.Usuario{ID: "u", Rol: s.rol}, true, nil
}
func (sesionFalsa) CerrarSesion(context.Context, string) error { return nil }

type validacionFalsa struct{ personas []almacen.PersonaValidacion }

func (v validacionFalsa) ValidacionSemana(context.Context, string) ([]almacen.PersonaValidacion, error) {
	return v.personas, nil
}
func (validacionFalsa) ValidacionConteos(context.Context, string, string) (map[string]int, error) {
	return map[string]int{"2026-11-16": 99}, nil
}
func (v validacionFalsa) ValidacionDe(_ context.Context, id string) (*almacen.PersonaValidacion, error) {
	for _, p := range v.personas {
		if p.PostulacionID == id {
			return &p, nil
		}
	}
	return nil, nil
}
func (validacionFalsa) ValidacionSeccion(context.Context, string, string) (any, bool, error) {
	return nil, true, nil
}

type admisiblesFalso struct {
	si       map[string]bool
	llamadas int
}

func (a *admisiblesFalso) AdmisiblesSIES24(_ context.Context, ids []string) (map[string]bool, error) {
	a.llamadas++
	m := map[string]bool{}
	for _, id := range ids {
		if a.si[id] {
			m[id] = true
		}
	}
	return m, nil
}

func personaAprobada(id string) almacen.PersonaValidacion {
	est := map[string]almacen.EtapaValidacion{}
	for _, e := range []string{"consentimiento", "entrevista", "fisioterapeuta", "psicosensometrica", "conocimiento", "tecnica"} {
		est[e] = almacen.EtapaValidacion{Estado: "completo"}
	}
	est["fisioterapeuta"] = almacen.EtapaValidacion{Estado: "aprobado"}
	est["conocimiento"] = almacen.EtapaValidacion{Estado: "aprobado"}
	est["tecnica"] = almacen.EtapaValidacion{Estado: "aprobado"}
	return almacen.PersonaValidacion{PersonaAsistencia: almacen.PersonaAsistencia{PostulacionID: id, Fecha: "2026-11-16"}, Etapas: est}
}

// escenario: a = aprobada con 'si', b = aprobada sin estudio o con 'no', c = no aprobada aunque tenga 'si'.
func controladorSST(rol string) (*ControladorRRHH, *admisiblesFalso) {
	c3 := personaAprobada("c")
	c3.Etapas["tecnica"] = almacen.EtapaValidacion{Estado: "pendiente"}
	adm := &admisiblesFalso{si: map[string]bool{"a": true, "c": true}}
	return &ControladorRRHH{
		sesiones:   sesionFalsa{rol: rol},
		validacion: validacionFalsa{personas: []almacen.PersonaValidacion{personaAprobada("a"), personaAprobada("b"), c3}},
		admisibles: adm,
	}, adm
}

func pedirSST(c *ControladorRRHH, metodo, ruta string, h http.HandlerFunc) *httptest.ResponseRecorder {
	r := httptest.NewRequest(metodo, ruta, nil)
	r.AddCookie(&http.Cookie{Name: cookieSesion, Value: "t"})
	r.SetPathValue("fecha", "2026-11-16")
	w := httptest.NewRecorder()
	c.conSesion(h).ServeHTTP(w, r)
	return w
}

func idsDe(t *testing.T, w *httptest.ResponseRecorder) string {
	var l []almacen.PersonaValidacion
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, p := range l {
		s = append(s, p.PostulacionID)
	}
	return strings.Join(s, ",")
}

func TestListaSemanaPorRol(t *testing.T) {
	for rol, esperado := range map[string]string{almacen.RolSST: "a", almacen.RolSIES24: "a,b", almacen.RolRRHH: "a,b,c"} {
		c, adm := controladorSST(rol)
		w := pedirSST(c, "GET", "/api/validacion-personal/semanas/2026-11-16", c.ManejarValidacionSemana)
		if got := idsDe(t, w); got != esperado {
			t.Errorf("%s ve %q, se esperaba %q", rol, got, esperado)
		}
		if rol == almacen.RolSST && adm.llamadas != 1 {
			t.Errorf("SST: %d consultas de admisibles, se esperaba 1 (sin N+1)", adm.llamadas)
		}
		if rol != almacen.RolSST && adm.llamadas != 0 {
			t.Errorf("%s no debe consultar admisibles", rol)
		}
	}
}

func TestAccesoDirectoSST(t *testing.T) {
	ok := func(http.ResponseWriter, *http.Request) {}
	casos := []struct {
		rol, id string
		codigo  int
	}{
		{almacen.RolSST, "a", 200}, {almacen.RolSST, "b", 403}, {almacen.RolSST, "c", 403}, {almacen.RolSST, "zzz", 403},
		{almacen.RolSIES24, "b", 200}, {almacen.RolRRHH, "c", 200},
	}
	for _, k := range casos {
		c, _ := controladorSST(k.rol)
		for _, m := range []string{"GET", "PUT"} {
			recurso := "validacion-sst"
			if k.rol == almacen.RolSIES24 {
				recurso = "estudio-seguridad" // la única ruta propia de esa cuenta
			}
			r := httptest.NewRequest(m, "/api/postulaciones/"+k.id+"/"+recurso, nil)
			r.AddCookie(&http.Cookie{Name: cookieSesion, Value: "t"})
			w := httptest.NewRecorder()
			c.conSesion(http.HandlerFunc(ok)).ServeHTTP(w, r)
			if w.Code != k.codigo {
				t.Errorf("%s %s %s: %d, se esperaba %d", k.rol, m, k.id, w.Code, k.codigo)
			}
			if k.rol == almacen.RolSST && k.id == "b" && !strings.Contains(w.Body.String(), "SIES24 la aprueba") {
				t.Errorf("mensaje 403 inesperado: %s", w.Body.String())
			}
		}
	}
}

func TestConteosCalendarioSST(t *testing.T) {
	c, adm := controladorSST(almacen.RolSST)
	w := pedirSST(c, "GET", "/api/validacion-personal/conteos?desde=2026-11-09&hasta=2026-11-30", c.ManejarValidacionConteos)
	var m map[string]int
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	// 4 semanas devuelven las mismas 3 personas del falso: solo la admisible cuenta en cada una (fecha 11-16).
	if m["2026-11-16"] != 4 || len(m) != 1 {
		t.Errorf("conteos SST = %v", m)
	}
	if adm.llamadas != 1 {
		t.Errorf("%d consultas de admisibles, se esperaba 1 para todo el rango", adm.llamadas)
	}
}

// desde a mitad de semana (martes 2026-11-17): debe incluir al lunes 11-16 y llegar hasta hasta.
func TestConteosDesdeNoLunes(t *testing.T) {
	c, _ := controladorSST(almacen.RolSIES24)
	var semanas []string
	c.validacion = semanasFalsas{registro: &semanas, personas: c.validacion.(validacionFalsa).personas}
	if _, err := c.conteosAprobadas(httptest.NewRequest("GET", "/", nil), almacen.RolSIES24, "2026-11-17", "2026-11-24"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(semanas, ",") != "2026-11-16,2026-11-23" {
		t.Errorf("semanas leídas = %v, se esperaba el lunes 16 y el 23", semanas)
	}
}

type semanasFalsas struct {
	validacionFalsa
	registro *[]string
	personas []almacen.PersonaValidacion
}

func (s semanasFalsas) ValidacionSemana(_ context.Context, f string) ([]almacen.PersonaValidacion, error) {
	*s.registro = append(*s.registro, f)
	return s.personas, nil
}
