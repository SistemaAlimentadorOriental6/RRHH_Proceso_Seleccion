package servidor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-rrhh/notificaciones"
)

func TestTextoDePlantillaUsaLaDefinicionDeMeta(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"name":"plantilla_x","language":"es","components":[
			{"type":"BODY","text":"Fecha: {{fecha_asistencia}}"},
			{"type":"BUTTONS","buttons":[{"type":"QUICK_REPLY","text":"Sí"}]}]}]}`))
	}))
	defer srv.Close()
	c := &ControladorRRHH{plantillas: notificaciones.NuevoPlantillasMeta("tok", "waba", srv.URL)}

	guardado := datosPlantillaJSON(t, datosPlantilla{Plantilla: "plantilla_x", Idioma: "es", Variables: map[string]string{"fecha_asistencia": "9 de noviembre de 2026"}})
	texto := c.textoDePlantilla(context.Background(), guardado)
	if !strings.Contains(texto, "Fecha: 9 de noviembre de 2026") || !strings.Contains(texto, "Botones: Sí") {
		t.Errorf("texto armado con la definición de Meta: %q", texto)
	}

	// Un registro anterior (sin formato de datos) se devuelve tal cual.
	if got := c.textoDePlantilla(context.Background(), "Sí, asistiré"); got != "Sí, asistiré" {
		t.Errorf("registro anterior modificado: %q", got)
	}
}

func TestTextoDePlantillaSinDefinicionMuestraLosDatosReales(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusBadRequest)
	}))
	defer srv.Close()
	c := &ControladorRRHH{plantillas: notificaciones.NuevoPlantillasMeta("tok", "waba", srv.URL)}

	guardado := datosPlantillaJSON(t, datosPlantilla{Plantilla: "plantilla_x", Idioma: "es", Variables: map[string]string{"fecha_asistencia": "9 de noviembre de 2026"}})
	texto := c.textoDePlantilla(context.Background(), guardado)
	if !strings.Contains(texto, "no se pudo leer la plantilla en Meta") || !strings.Contains(texto, "9 de noviembre de 2026") {
		t.Errorf("sin definición debe decir que falló y mostrar los datos reales: %q", texto)
	}
}

func datosPlantillaJSON(t *testing.T, d datosPlantilla) string {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
