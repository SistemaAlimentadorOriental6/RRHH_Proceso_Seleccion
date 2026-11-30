package notificaciones

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCargaMensajeConBotonesEIdioma(t *testing.T) {
	w := NuevoWhatsApp(ConfigWhatsApp{URL: "x", Token: "t"})
	carga, err := w.cargaMensaje("573002473899", Mensaje{
		Plantilla: "plantilla_personal_preseleccion", Variables: map[string]string{"hora_asistencia": "10:00 a. m."},
		Botones: []string{"CIT:1:si", "CIT:1:no"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(carga, &m); err != nil {
		t.Fatal(err)
	}
	tpl := m["template"].(map[string]any)
	if tpl["language"].(map[string]any)["code"] != "es" {
		t.Errorf("idioma por defecto debía ser el de la configuración: %v", tpl["language"])
	}
	comps := tpl["components"].([]any)
	if len(comps) != 3 {
		t.Fatalf("quiero cuerpo + 2 botones, obtuve %d componentes", len(comps))
	}
	boton := comps[1].(map[string]any)
	if boton["type"] != "button" || boton["sub_type"] != "quick_reply" || boton["index"] != "0" {
		t.Errorf("botón mal formado: %v", boton)
	}
	if !strings.Contains(string(carga), `"payload":"CIT:1:si"`) {
		t.Errorf("falta el payload del botón: %s", carga)
	}
}

func TestCargaMensajeSinVariablesEIdiomaPropio(t *testing.T) {
	w := NuevoWhatsApp(ConfigWhatsApp{URL: "x", Token: "t"})
	carga, err := w.cargaMensaje("573002473899", Mensaje{Plantilla: "plantilla_personal_preseleccionado_asistencia_no", Idioma: "en"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(carga)
	if !strings.Contains(s, `"code":"en"`) {
		t.Errorf("la plantilla de no asistir debía ir en inglés: %s", s)
	}
	if strings.Contains(s, `"components":[{`) {
		t.Errorf("sin variables no debe haber cuerpo vacío: %s", s)
	}
}

func TestCargaMensajeTextoLibre(t *testing.T) {
	w := NuevoWhatsApp(ConfigWhatsApp{URL: "x", Token: "t"})
	carga, err := w.cargaMensaje("573002473899", Mensaje{Cuerpo: "Responde 1 o 2"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(carga), `"type":"text"`) || !strings.Contains(string(carga), `"body":"Responde 1 o 2"`) {
		t.Errorf("texto libre mal armado: %s", carga)
	}
}
