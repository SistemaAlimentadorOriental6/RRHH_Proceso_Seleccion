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
