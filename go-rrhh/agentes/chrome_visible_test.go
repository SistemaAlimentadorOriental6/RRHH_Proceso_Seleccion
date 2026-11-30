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
