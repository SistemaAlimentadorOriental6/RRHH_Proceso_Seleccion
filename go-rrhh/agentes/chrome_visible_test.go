package agentes

import "testing"

func TestChromeVisibleSoloSiSePide(t *testing.T) {
	for valor, esperado := range map[string]bool{"": false, "false": false, "true": true, " TRUE ": true} {
		t.Setenv("RRHH_CHROME_VISIBLE", valor)
		if got := chromeVisible(); got != esperado {
			t.Errorf("RRHH_CHROME_VISIBLE=%q: %v; quería %v", valor, got, esperado)
		}
	}
}

func TestModoHeadlessChromeYDisplay(t *testing.T) {
	if !sinPantallaEn("linux", "") || !sinPantallaEn("linux", "   ") {
		t.Error("Linux sin DISPLAY debe detectarse sin pantalla")
	}
	if sinPantallaEn("linux", ":99") || sinPantallaEn("windows", "") {
		t.Error("Linux con DISPLAY o Windows sí tienen pantalla")
	}

	casos := []struct {
		nombre                          string
		solicita, visible, sinPantalla  bool
		esperado                        bool
	}{
		{"linux sin DISPLAY fuerza headless aunque pida ventana", false, true, true, true},
		{"linux con xvfb y COMPUTRABAJO usa ventana real aun con visible=false", false, false, false, false},
		{"agente headless normal en windows con visible=false", true, false, false, true},
		{"agente headless normal en windows con visible=true", true, true, false, false},
	}
	for _, c := range casos {
		if got := modoHeadlessChrome(c.solicita, c.visible, c.sinPantalla); got != c.esperado {
			t.Errorf("%s: got=%v, quería %v", c.nombre, got, c.esperado)
		}
	}
}

func TestDebeOcultarVentanaFueraDePantalla(t *testing.T) {
	casos := []struct {
		nombre      string
		so          string
		sinPantalla bool
		visible     bool
		esperado    bool
	}{
		{"linux con xvfb y visible=false mantiene ventana dentro del viewport", "linux", false, false, false},
		{"linux sin pantalla no oculta porque va headless", "linux", true, false, false},
		{"windows con visible=false oculta ventana fuera de pantalla", "windows", false, false, true},
		{"windows con visible=true deja ventana visible", "windows", false, true, false},
	}
	for _, c := range casos {
		if got := debeOcultarVentanaFueraDePantalla(c.so, c.sinPantalla, c.visible); got != c.esperado {
			t.Errorf("%s: got=%v, quería %v", c.nombre, got, c.esperado)
		}
	}
}

func TestComandoCoincidePerfilExacto(t *testing.T) {
	if !comandoCoincidePerfil(`chrome.exe --user-data-dir="C:\app\perfil_computrabajo" --lang=es-CO`, `C:\app\perfil_computrabajo`) {
		t.Error("debía coincidir con la ruta exacta entre comillas")
	}
	if comandoCoincidePerfil(`chrome.exe --user-data-dir="C:\app\perfil_computrabajo_2" --lang=es-CO`, `C:\app\perfil_computrabajo`) {
		t.Error("no debía confundir perfil_computrabajo con perfil_computrabajo_2")
	}
	if !comandoCoincidePerfil(`/usr/bin/google-chrome --user-data-dir=/var/www/go-rrhh/perfil_computrabajo --no-sandbox`, `/var/www/go-rrhh/perfil_computrabajo`) {
		t.Error("debía coincidir en formato Linux")
	}
	if comandoCoincidePerfil(`/usr/bin/google-chrome --user-data-dir=/var/www/go-rrhh/perfil_computrabajo_2`, `/var/www/go-rrhh/perfil_computrabajo`) {
		t.Error("en Linux no debía confundir perfil_computrabajo con perfil_computrabajo_2")
	}
}
