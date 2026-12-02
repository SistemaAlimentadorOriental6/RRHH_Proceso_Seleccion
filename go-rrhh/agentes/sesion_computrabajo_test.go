package agentes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

// La verificación reciente evita navegar; /Login, un bloqueo, el vencimiento o Cerrar la invalidan.
// La sesión es un contexto sin Chrome: si AsegurarAutenticacion intentara navegar, fallaría.
func TestAsegurarAutenticacionReusaLaVerificacionReciente(t *testing.T) {
	ses, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := &configuracion.Configuracion{UsuarioComputrabajo: "u", ClaveComputrabajo: "c", URLOfertas: "http://127.0.0.1:1/o", URLLogin: "http://127.0.0.1:1/l"}
	a := &AgenteComputrabajo{cfg: cfg, cortacircuitos: NuevoCortacircuitosComputrabajo(), sesionCtx: ses}
	ctx := context.Background()

	a.verificadaEn = time.Now()
	if err := a.AsegurarAutenticacion(ctx); err != nil {
		t.Fatalf("con verificación reciente no debe navegar: %v", err)
	}

	a.invalidarSiErrorPortal(permanente(fmt.Errorf("listado: %w", ErrSesionExpirada)))
	if !a.verificadaEn.IsZero() {
		t.Error("ErrSesionExpirada debe invalidar la verificación")
	}

	a.verificadaEn = time.Now().Add(-ttlVerificacionSesion - time.Second)
	if err := a.AsegurarAutenticacion(ctx); err == nil {
		t.Error("vencido el TTL debe volver a verificar (aquí falla: no hay Chrome)")
	}

	a.verificadaEn = time.Now()
	_ = a.cortacircuitos.EvaluarRespuestaHTTP(429, nil)
	if err := a.AsegurarAutenticacion(ctx); !errors.Is(err, ErrCortacircuitosAbierto) || !a.verificadaEn.IsZero() {
		t.Errorf("con el cortacircuitos abierto debe fallar e invalidar: %v, %v", err, a.verificadaEn)
	}

	a.verificadaEn = time.Now()
	a.Cerrar()
	if !a.verificadaEn.IsZero() {
		t.Error("Cerrar debe invalidar la verificación")
	}
}

// perfilChromePrueba crea un perfil con nombre único: limpiarLocksPerfil busca procesos por ese nombre.
// Se borra sin exigir éxito: en Windows el crashpad de Chrome puede tardar en soltar sus archivos.
func perfilChromePrueba(t *testing.T) *configuracion.Configuracion {
	dir, err := os.MkdirTemp("", "perfil-ct-prueba-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return &configuracion.Configuracion{DirectorioPerfilCP: dir}
}

func agenteConChrome(t *testing.T, cfg *configuracion.Configuracion) *AgenteComputrabajo {
	t.Helper()
	a := NuevoAgenteComputrabajo(cfg)
	if a.sesionCtx.Err() != nil {
		a.Cerrar()
		t.Skip("no se pudo arrancar Chrome local")
	}
	if !a.verificadaEn.IsZero() {
		t.Error("un Chrome recién creado no debe venir verificado")
	}
	return a
}

// Cerrar pide a Chrome que salga solo: el perfil queda marcado como cierre normal (no "Crashed"),
// así Chrome no descarta cookies ni restaura la sesión al volver a abrirlo.
func TestCerrarCierraChromeOrdenadamente(t *testing.T) {
	cfg := perfilChromePrueba(t)
	a := agenteConChrome(t, cfg)
	a.Cerrar()
	prefs, err := os.ReadFile(filepath.Join(cfg.DirectorioPerfilCP, "Default", "Preferences"))
	if err != nil {
		t.Fatalf("Chrome no escribió las preferencias al cerrar: %v", err)
	}
	if !strings.Contains(string(prefs), `"exit_type":"Normal"`) {
		t.Errorf("el perfil no quedó con cierre normal: %s", prefs)
	}
}

// Un Chrome vivo con el mismo perfil (huérfano de una ejecución anterior) impide arrancar: solo
// entonces se limpia a la fuerza y se reintenta.
func TestCrearSesionRecuperaUnPerfilOcupado(t *testing.T) {
	cfg := perfilChromePrueba(t)
	huerfano := agenteConChrome(t, cfg)
	defer huerfano.Cerrar()
	a := NuevoAgenteComputrabajo(cfg)
	defer a.Cerrar()
	if a.sesionCtx.Err() != nil {
		t.Fatal("con el perfil ocupado por un Chrome huérfano debe limpiarlo y arrancar")
	}
}

// AsegurarAutenticacion seguido de ObtenerOfertasActivas no debe recargar /Company/Offers dos veces.
func TestObtenerOfertasActivasReusaPanelYaCargado(t *testing.T) {
	var visitasOfertas atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/Company/Offers", func(w http.ResponseWriter, _ *http.Request) {
		visitasOfertas.Add(1)
		fmt.Fprint(w, `<!doctype html><html><body>
			<h1>Mis ofertas</h1>
			<article class="listacheckbox">
				<span class="fc_status_activa">Activa</span>
				<span class="test_offername">Conductor de buses alimentadores</span>
				<a href="/Company/Offers/Match?oi=ABC123">12 inscritos</a>
			</article>
		</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	t.Setenv("RRHH_CHROME_VISIBLE", "false")
	cfg := perfilChromePrueba(t)
	cfg.URLOfertas = srv.URL + "/Company/Offers"
	cfg.URLLogin = srv.URL + "/Login"
	cfg.UsuarioComputrabajo, cfg.ClaveComputrabajo = "u", "c"
	a := agenteConChrome(t, cfg)
	defer a.Cerrar()

	ctx, cancelar := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelar()
	if err := a.AsegurarAutenticacion(ctx); err != nil {
		t.Fatalf("AsegurarAutenticacion: %v", err)
	}
	ofertas, err := a.ObtenerOfertasActivas(ctx)
	if err != nil {
		t.Fatalf("ObtenerOfertasActivas: %v", err)
	}
	if len(ofertas) != 1 || ofertas[0].ID != "ABC123" {
		t.Fatalf("ofertas inesperadas: %+v", ofertas)
	}
	if n := visitasOfertas.Load(); n != 1 {
		t.Fatalf("visitas a /Company/Offers = %d; esperaba 1 (sin recarga redundante)", n)
	}
}

// Si la sesión expira justo al abrir una ficha, ExtraerDetalleCandidato reautentica una vez y completa la lectura.
func TestExtraerDetalleReautenticaAnteSesionExpirada(t *testing.T) {
	var autenticado atomic.Bool
	var intentosFicha atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/Company/Offers", func(w http.ResponseWriter, r *http.Request) {
		if !autenticado.Load() {
			http.Redirect(w, r, "/Login", http.StatusFound)
			return
		}
		fmt.Fprint(w, `<!doctype html><html><body><h1>Mis ofertas</h1><p>No hay ofertas</p></body></html>`)
	})
	mux.HandleFunc("/Login", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("ok") == "1" {
			autenticado.Store(true)
			http.Redirect(w, r, "/Company/Offers", http.StatusFound)
			return
		}
		fmt.Fprint(w, `<!doctype html><html><body><form action="/Login"><input type="hidden" name="ok" value="1"><input id="UserName"><input id="fiesta" type="password" name="Password"><button type="submit">Entrar</button></form></body></html>`)
	})
	mux.HandleFunc("/Company/MatchDetail", func(w http.ResponseWriter, r *http.Request) {
		n := intentosFicha.Add(1)
		if n == 1 && !autenticado.Load() {
			http.Redirect(w, r, "/Login", http.StatusFound)
			return
		}
		fmt.Fprint(w, `<!doctype html><html><body>
			<div class="b_detail">
				<ul>
					<li><span class="icon" title="Identificación"></span><span class="w100">1037654321</span></li>
					<li><span class="icon" title="Edad"></span><span class="w100">32 años</span></li>
					<li><span title="Género"></span><span class="w100">Hombre</span></li>
				</ul>
				<p>`+strings.Repeat("Experiencia como conductor de transporte público en Medellín. ", 10)+`</p>
			</div>
		</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	t.Setenv("RRHH_CHROME_VISIBLE", "false")
	cfg := perfilChromePrueba(t)
	cfg.URLOfertas = srv.URL + "/Company/Offers"
	cfg.URLLogin = srv.URL + "/Login"
	cfg.UsuarioComputrabajo, cfg.ClaveComputrabajo = "u", "c"
	a := agenteConChrome(t, cfg)
	defer a.Cerrar()
	a.ConConfiguracionRitmo(ConfiguracionRitmoComputrabajo{})

	ctx, cancelar := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancelar()
	cand := &modelos.Candidato{Nombre: "Carlos Perez", URLDetalle: srv.URL + "/Company/MatchDetail?oi=1&ims=1"}
	if err := a.ExtraerDetalleCandidato(ctx, cand, t.TempDir()); err != nil {
		t.Fatalf("ExtraerDetalleCandidato debía reautenticar y leer la ficha: %v", err)
	}
	if cand.Cedula != "1037654321" || cand.Edad != 32 {
		t.Fatalf("datos extraídos inesperados: cedula=%q edad=%d", cand.Cedula, cand.Edad)
	}
	if !autenticado.Load() || intentosFicha.Load() != 2 {
		t.Fatalf("autenticado=%v intentosFicha=%d; esperaba true y 2", autenticado.Load(), intentosFicha.Load())
	}
}
