package agentes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go-rrhh/configuracion"
)

func TestDiagnosticarEntornoComputrabajo(t *testing.T) {
	perfil1 := t.TempDir()
	rutaCookies := filepath.Join(perfil1, "Default", "Network")
	if err := os.MkdirAll(rutaCookies, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rutaCookies, "Cookies"), []byte("SQLite format 3"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(perfil1, "SingletonLock"), []byte("lock"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := &configuracion.Configuracion{
		UsuarioComputrabajo: "cuenta1@empresa.com",
		ClaveComputrabajo:   "secreta",
		DirectorioPerfilCP:  perfil1,
		RitmoCT: configuracion.RitmoComputrabajo{
			CaptchaAutomatico: true,
		},
	}
	t.Setenv("COMPUTRABAJO_USUARIO_2", "")
	t.Setenv("COMPUTRABAJO_CONTRASENA_2", "")

	diag := DiagnosticarEntornoComputrabajo(cfg)
	if len(diag.Perfiles) != 1 {
		t.Fatalf("esperaba 1 perfil, llegaron %d", len(diag.Perfiles))
	}
	p := diag.Perfiles[0]
	if !p.Existe || !p.Escribible || !p.TieneCookies || p.CookiesActualizadasEn == nil {
		t.Fatalf("perfil mal diagnosticado: %+v", p)
	}
	if len(p.CandadosActivos) != 1 || p.CandadosActivos[0] != "SingletonLock" {
		t.Fatalf("candados = %v; esperaba [SingletonLock]", p.CandadosActivos)
	}

	unido := strings.Join(diag.Advertencias, "\n")
	if !strings.Contains(unido, "candados de perfil activos") {
		t.Errorf("debía advertir sobre candados activos: %s", unido)
	}
	if !strings.Contains(unido, "RRHH_CT_CAPTCHA_AUTO") {
		t.Errorf("debía advertir sobre RRHH_CT_CAPTCHA_AUTO activo: %s", unido)
	}
}
