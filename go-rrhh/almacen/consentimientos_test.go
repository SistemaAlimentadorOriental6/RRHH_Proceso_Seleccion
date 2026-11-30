package almacen

import (
	"encoding/base64"
	"testing"
)

func TestValidarEnvioConsentimiento(t *testing.T) {
	png := prefijoFirmaPNG + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nresto"))
	valido := func() EnvioConsentimiento {
		return EnvioConsentimiento{Fecha: "2026-11-11", Nombre: "  Daniel   Ochoa ", Cedula: "1035126774",
			Proposito: "ingreso", Acepta: true, Firma: png}
	}

	e := valido()
	firma, err := ValidarEnvioConsentimiento(&e)
	if err != nil {
		t.Fatal(err)
	}
	if e.Nombre != "Daniel Ochoa" || string(firma[:4]) != "\x89PNG" {
		t.Fatalf("nombre %q, firma %q", e.Nombre, firma)
	}

	malos := map[string]func(*EnvioConsentimiento){
		"fecha":         func(e *EnvioConsentimiento) { e.Fecha = "11/11/2026" },
		"cedula":        func(e *EnvioConsentimiento) { e.Cedula = "CC123" },
		"sin aceptar":   func(e *EnvioConsentimiento) { e.Acepta = false },
		"otro sin cuál": func(e *EnvioConsentimiento) { e.Proposito = "otro" },
		"proposito":     func(e *EnvioConsentimiento) { e.Proposito = "x" },
		"sin firma":     func(e *EnvioConsentimiento) { e.Firma = "" },
		"no es png": func(e *EnvioConsentimiento) {
			e.Firma = prefijoFirmaPNG + base64.StdEncoding.EncodeToString([]byte("GIF89a"))
		},
	}
	for nombre, romper := range malos {
		e := valido()
		romper(&e)
		if _, err := ValidarEnvioConsentimiento(&e); err == nil {
			t.Errorf("%s: debería dar error", nombre)
		}
	}

	e = valido()
	e.Proposito, e.PropositoOtro = "otro", "Ascenso"
	if _, err := ValidarEnvioConsentimiento(&e); err != nil {
		t.Errorf("otro con cuál: %v", err)
	}
}
