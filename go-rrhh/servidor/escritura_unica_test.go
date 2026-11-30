package servidor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-rrhh/almacen"
)

// unaVez imita la clave primaria: el segundo guardado de la misma postulación da ErrYaRegistrado.
type unaVez struct {
	mu    sync.Mutex
	dato  map[string]string
	veces int
}

func (u *unaVez) poner(id, v string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.dato == nil {
		u.dato = map[string]string{}
	}
	if _, ya := u.dato[id]; ya {
		return false
	}
	u.dato[id] = v
	u.veces++
	return true
}

type estudioUnaVez struct{ unaVez }

func (e *estudioUnaVez) EstudioSeguridadDe(_ context.Context, id string) (almacen.EstudioSeguridad, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return almacen.EstudioSeguridad{PostulacionID: id, Admisible: e.dato[id]}, nil
}
func (e *estudioUnaVez) GuardarEstudioSeguridad(_ context.Context, _, id, adm, conc string) (almacen.EstudioSeguridad, error) {
	if !e.poner(id, adm) {
		return almacen.EstudioSeguridad{}, almacen.ErrYaRegistrado
	}
	return almacen.EstudioSeguridad{PostulacionID: id, Admisible: adm, Conclusiones: conc}, nil
}

type sstUnaVez struct{ unaVez }

func (s *sstUnaVez) ValidacionSSTDe(_ context.Context, id string) (almacen.ValidacionSST, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return almacen.ValidacionSST{PostulacionID: id, Aceptado: s.dato[id]}, nil
}
func (s *sstUnaVez) GuardarValidacionSST(_ context.Context, _, id, acp, obs, _ string) (almacen.ValidacionSST, error) {
	if !s.poner(id, acp) {
		return almacen.ValidacionSST{}, almacen.ErrYaRegistrado
	}
	return almacen.ValidacionSST{PostulacionID: id, Aceptado: acp, Observaciones: obs}, nil
}

const msgYaRegistrado = "Este resultado ya fue registrado y no se puede modificar"

func escenarioUnaVez() (*ControladorRRHH, *estudioUnaVez, *sstUnaVez, *colaFalsa, *colaNotifFalsa) {
	est, sst := &estudioUnaVez{}, &sstUnaVez{}
	ce, cn := nuevaCola(time.Now), nuevaColaNotif(time.Now)
	c := &ControladorRRHH{estudioSeguridad: est, validacionSST: sst, colaExamenes: ce, colaNotif: cn}
	conSoporteSST(c)
	for _, rol := range []string{almacen.RolRRHH, almacen.RolPESV, almacen.RolFisioterapeuta, almacen.RolSIES24, almacen.RolSST} {
		c.sesionesVistas.guardar(rol, almacen.Usuario{ID: "u-" + rol, Rol: rol})
	}
	return c, est, sst, ce, cn
}

func put(h http.HandlerFunc, tok, cuerpo string) (int, string) {
	lector, tipo := cuerpoPeticion(cuerpo)
	req := httptest.NewRequest(http.MethodPut, "/", lector)
	req.Header.Set("Content-Type", tipo)
	req.SetPathValue("id", idCola)
	if tok != "" {
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: tok})
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec.Code, rec.Body.String()
}

func TestEstudioSeguridadEscrituraUnica(t *testing.T) {
	c, est, _, cola, _ := escenarioUnaVez()
	h := c.ManejarGuardarEstudioSeguridad
	for _, rol := range []string{almacen.RolRRHH, almacen.RolPESV, almacen.RolFisioterapeuta, almacen.RolSST} {
		if code, body := put(h, rol, `{"admisible":"si","conclusiones":"x"}`); code != 403 || !strings.Contains(body, "Solo la cuenta de SIES24") {
			t.Fatalf("%s: %d %s", rol, code, body)
		}
	}
	if code, _ := put(h, "", `{"admisible":"si"}`); code != 401 {
		t.Fatalf("sin sesión: %d", code)
	}
	if len(est.dato) != 0 || len(cola.filas) != 0 {
		t.Fatal("403/401 no deben guardar ni encolar")
	}
	if code, _ := put(h, almacen.RolSIES24, `{"admisible":"si","conclusiones":"x"}`); code != 200 || cola.estado(idCola).Estado != "pendiente" {
		t.Fatalf("primer PUT: %d %+v", code, cola.estado(idCola))
	}
	cola.filas = map[string]*almacen.EstadoColaExamenes{} // se vacía la cola para ver que el 409 no encola de nuevo
	code, body := put(h, almacen.RolSIES24, `{"admisible":"no","conclusiones":"otro"}`)
	if code != 409 || !strings.Contains(body, msgYaRegistrado) || est.dato[idCola] != "si" || len(cola.filas) != 0 {
		t.Fatalf("segundo PUT: %d %s dato=%v cola=%v", code, body, est.dato, cola.filas)
	}
	// RRHH sigue leyendo.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", idCola)
	rec := httptest.NewRecorder()
	c.ManejarEstudioSeguridad(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"admisible":"si"`) {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body.String())
	}
}

func TestValidacionSSTEscrituraUnica(t *testing.T) {
	c, _, sst, _, cola := escenarioUnaVez()
	h := c.ManejarGuardarValidacionSST
	for _, rol := range []string{almacen.RolRRHH, almacen.RolPESV, almacen.RolFisioterapeuta, almacen.RolSIES24} {
		if code, body := put(h, rol, `{"aceptado":"si"}`); code != 403 || !strings.Contains(body, "Solo la cuenta de SST") {
			t.Fatalf("%s: %d %s", rol, code, body)
		}
	}
	if code, _ := put(h, "", `{"aceptado":"si"}`); code != 401 {
		t.Fatalf("sin sesión: %d", code)
	}
	if len(sst.dato) != 0 || len(cola.filas) != 0 {
		t.Fatal("403/401 no deben guardar ni encolar")
	}
	if code, _ := put(h, almacen.RolSST, `{"aceptado":"si","observaciones":"x"}`); code != 200 || cola.estado(idCola, almacen.NotifDocumentos).Estado != "pendiente" {
		t.Fatalf("primer PUT: %d %+v", code, cola.filas)
	}
	cola.filas = map[string]*filaNotif{}
	code, body := put(h, almacen.RolSST, `{"aceptado":"no"}`)
	if code != 409 || !strings.Contains(body, msgYaRegistrado) || sst.dato[idCola] != "si" || len(cola.filas) != 0 {
		t.Fatalf("segundo PUT: %d %s dato=%v cola=%v", code, body, sst.dato, cola.filas)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", idCola)
	rec := httptest.NewRecorder()
	c.ManejarValidacionSST(rec, req)
	if rec.Code != 200 {
		t.Fatalf("GET: %d", rec.Code)
	}
}

func TestEscrituraUnicaConcurrente(t *testing.T) {
	c, est, sst, _, _ := escenarioUnaVez()
	casos := []struct {
		h        http.HandlerFunc
		tok, cue string
		veces    *unaVez
	}{
		{c.ManejarGuardarEstudioSeguridad, almacen.RolSIES24, `{"admisible":"si"}`, &est.unaVez},
		{c.ManejarGuardarValidacionSST, almacen.RolSST, `{"aceptado":"si"}`, &sst.unaVez},
	}
	for _, k := range casos {
		const n = 20
		codigos := make(chan int, n)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); code, _ := put(k.h, k.tok, k.cue); codigos <- code }()
		}
		wg.Wait()
		close(codigos)
		ok, conflicto := 0, 0
		for code := range codigos {
			switch code {
			case 200:
				ok++
			case 409:
				conflicto++
			}
		}
		if ok != 1 || conflicto != n-1 || k.veces.veces != 1 {
			t.Fatalf("%s: 200=%d 409=%d escrituras=%d", k.tok, ok, conflicto, k.veces.veces)
		}
	}
}
