package notificaciones

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const respuestaMeta = `{"data":[
 {"name":"plantilla_x","language":"en","components":[{"type":"BODY","text":"English {{a}}"}]},
 {"name":"plantilla_x","language":"es","components":[
   {"type":"HEADER","format":"TEXT","text":"Encabezado"},
   {"type":"BODY","text":"Fecha: {{fecha_asistencia}}\nHora: {{hora_asistencia}}"},
   {"type":"FOOTER","text":"Pie SAO6"},
   {"type":"BUTTONS","buttons":[{"type":"QUICK_REPLY","text":"Sí"},{"type":"QUICK_REPLY","text":"No"}]}]}
]}`

func TestPlantillasMetaLeeYRenderiza(t *testing.T) {
	var consultas int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		consultas++
		if r.Header.Get("Authorization") != "Bearer tok" || r.URL.Query().Get("name") != "plantilla_x" {
			t.Errorf("consulta mal armada: %s %s", r.Header.Get("Authorization"), r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(respuestaMeta))
	}))
	defer srv.Close()

	p := NuevoPlantillasMeta("tok", "waba", srv.URL)
	def, err := p.Definicion(context.Background(), "plantilla_x", "es")
	if err != nil {
		t.Fatal(err)
	}
	texto := def.Render(map[string]string{"fecha_asistencia": "9 de noviembre", "hora_asistencia": "8:00 a. m."})
	for _, q := range []string{"Encabezado", "Fecha: 9 de noviembre", "Hora: 8:00 a. m.", "Pie SAO6", "Botones: Sí · No"} {
		if !strings.Contains(texto, q) {
			t.Errorf("falta %q en:\n%s", q, texto)
		}
	}
	if strings.Contains(texto, "{{") {
		t.Errorf("queda una variable sin reemplazar:\n%s", texto)
	}

	// Segunda lectura desde la memoria: no vuelve a preguntar a Meta.
	if _, err := p.Definicion(context.Background(), "plantilla_x", "es"); err != nil || consultas != 1 {
		t.Errorf("debía usar la memoria: consultas=%d err=%v", consultas, err)
	}

	if _, err := p.Definicion(context.Background(), "plantilla_x", "fr"); err == nil {
		t.Error("una plantilla en un idioma que no existe debía fallar")
	}
}

func TestPlantillasMetaSinCredenciales(t *testing.T) {
	if _, err := NuevoPlantillasMeta("", "waba", "").Definicion(context.Background(), "x", "es"); err == nil {
		t.Error("sin token debía fallar")
	}
}
