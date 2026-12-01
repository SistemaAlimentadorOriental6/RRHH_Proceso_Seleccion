package servidor

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"go-rrhh/agentes"
)

const urlCaptcha = "https://empresa.co.computrabajo.com/captcha"

func estadoCuentaHTTP(t *testing.T, h http.Handler, cuenta int) EstadoCuentaPortal {
	t.Helper()
	rec := pedirJSON(h, http.MethodGet, "/api/v2/computrabajo/cuentas", "")
	var resp struct{ Cuentas []EstadoCuentaPortal }
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Cuentas) <= cuenta {
		t.Fatalf("GET cuentas = %d (%s)", rec.Code, rec.Body.String())
	}
	return resp.Cuentas[cuenta]
}

func esperarEstadoCuenta(t *testing.T, h http.Handler, cuenta int, quiere string) EstadoCuentaPortal {
	t.Helper()
	var e EstadoCuentaPortal
	for limite := time.Now().Add(5 * time.Second); time.Now().Before(limite); time.Sleep(20 * time.Millisecond) {
		if e = estadoCuentaHTTP(t, h, cuenta); e.Estado == quiere {
			return e
		}
	}
	t.Fatalf("cuenta %d quedó en %+v; quería %s", cuenta+1, e, quiere)
	return e
}

func TestClasificarCuenta(t *testing.T) {
	bloqueo := errors.New("captcha")
	casos := []struct {
		verificando, enfriando, agotada bool
		motivo                          error
		quiere                          string
	}{
		{quiere: cuentaActiva},
		{verificando: true, quiere: cuentaResolviendo},
		{motivo: bloqueo, enfriando: true, quiere: cuentaEnEnfriamiento},
		{motivo: bloqueo, enfriando: true, agotada: true, quiere: cuentaRequiereAtencion},
		{motivo: bloqueo, quiere: cuentaRequiereAtencion},
	}
	for _, c := range casos {
		if got := clasificarCuenta(c.verificando, c.motivo, c.enfriando, c.agotada); got != c.quiere {
			t.Errorf("clasificarCuenta(%+v) = %s; quería %s", c, got, c.quiere)
		}
	}
}

// Captcha sin reanudación automática: la cuenta pide atención con el motivo exacto y, cuando una persona la
// habilita, vuelve a quedar activa y analizable sin esperar el enfriamiento.
func TestCuentaDetenidaSeHabilitaAMano(t *testing.T) {
	ctrl, h, _, _ := controladorDosCuentas(t)
	ctrl.cfg.RitmoCT.Enfriamiento = 30 * time.Minute
	ctrl.cfg.RitmoCT.ReanudacionAutomatica = false
	_ = ctrl.cortacircuitosCT[1].EvaluarPagina(agentes.EstadoPagina{URL: urlCaptcha})

	e := esperarEstadoCuenta(t, h, 1, cuentaRequiereAtencion)
	if !strings.Contains(e.Motivo, "verificación o bloqueo") || e.Hasta == nil || e.Usuario != "rrhh2@empresa.com" {
		t.Fatalf("estado sin motivo, hora o usuario: %+v", e)
	}
	if otra := estadoCuentaHTTP(t, h, 0); otra.Estado != cuentaActiva {
		t.Fatalf("la cuenta 1 no debía verse afectada: %+v", otra)
	}

	rec := pedirJSON(h, http.MethodPost, "/api/v2/computrabajo/cuentas/2/habilitar", "")
	if rec.Code != http.StatusOK || ctrl.cortacircuitosCT[1].Abierto() {
		t.Fatalf("habilitar = %d (%s); el cortacircuitos debía cerrarse", rec.Code, rec.Body.String())
	}
	if e := estadoCuentaHTTP(t, h, 1); e.Estado != cuentaActiva || e.Reintentos != 0 {
		t.Fatalf("tras habilitar: %+v", e)
	}
	if rec := pedirJSON(h, http.MethodPost, "/api/v2/computrabajo/cuentas/9/habilitar", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("cuenta inexistente = %d", rec.Code)
	}
}

// Con reanudación automática, al cumplirse el enfriamiento el análisis del grupo se relanza solo; agotados los
// reintentos, el siguiente captcha deja la cuenta en requiere_atencion.
func TestCuentaSeReanudaSolaTrasElEnfriamiento(t *testing.T) {
	ctrl, h, db, _ := controladorDosCuentas(t)
	ctrl.cfg.RitmoCT.Enfriamiento = 50 * time.Millisecond
	ctrl.cfg.RitmoCT.ReanudacionAutomatica = true
	ctrl.cfg.RitmoCT.ReanudacionMax = 1
	_ = ctrl.cortacircuitosCT[1].EvaluarPagina(agentes.EstadoPagina{URL: urlCaptcha})

	esperarCompletados(t, db, 1) // lo lanzó la reanudación, nadie pulsó nada
	if e := esperarEstadoCuenta(t, h, 1, cuentaActiva); e.Reintentos != 1 {
		t.Fatalf("debía constar un reintento automático: %+v", e)
	}

	ctrl.cfg.RitmoCT.Enfriamiento = 30 * time.Minute
	_ = ctrl.cortacircuitosCT[1].EvaluarPagina(agentes.EstadoPagina{URL: urlCaptcha})
	esperarEstadoCuenta(t, h, 1, cuentaRequiereAtencion)
}

// Mientras el portal espera la casilla, la cuenta se ve como resolviendo_captcha y no se puede habilitar.
func TestCuentaResolviendoCaptcha(t *testing.T) {
	ctrl, h, _, _ := controladorDosCuentas(t)
	ctrl.marcarVerificacion(0, true)
	if e := estadoCuentaHTTP(t, h, 0); e.Estado != cuentaResolviendo || !strings.Contains(e.Motivo, "No soy un robot") {
		t.Fatalf("estado = %+v", e)
	}
	if rec := pedirJSON(h, http.MethodPost, "/api/v2/computrabajo/cuentas/1/habilitar", ""); rec.Code != http.StatusConflict {
		t.Fatalf("habilitar durante la verificación = %d", rec.Code)
	}
	ctrl.marcarVerificacion(0, false)
	if e := estadoCuentaHTTP(t, h, 0); e.Estado != cuentaActiva {
		t.Fatalf("tras resolver = %+v", e)
	}
}
