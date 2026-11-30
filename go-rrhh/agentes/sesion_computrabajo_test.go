package agentes

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-rrhh/configuracion"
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
