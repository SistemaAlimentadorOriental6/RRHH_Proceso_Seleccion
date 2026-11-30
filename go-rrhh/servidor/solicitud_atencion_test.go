package servidor

import (
	"strings"
	"testing"
)

func TestCuerpoSolicitudAtencion(t *testing.T) {
	texto, cuerpoHTML := cuerpoSolicitudAtencion([]filaAtencion{
		{Cedula: "1007500972", Nombre: "Yeison <b>Areiza</b>", Cargo: "OPERADOR"},
		{Cedula: "15679438", Nombre: "Arroyo López Luis", Cargo: "OPERADOR"},
	})
	for _, quiero := range []string{"1007500972", "Arroyo López Luis", "OPERADOR", "Cordial saludo"} {
		if !strings.Contains(texto, quiero) || !strings.Contains(cuerpoHTML, quiero) {
			t.Errorf("falta %q en el correo", quiero)
		}
	}
	if strings.Contains(cuerpoHTML, "<b>Areiza</b>") || !strings.Contains(cuerpoHTML, "&lt;b&gt;") {
		t.Error("el nombre debe ir escapado en el HTML")
	}
	if strings.Count(cuerpoHTML, "<tr>") != 3 {
		t.Errorf("se esperaban 3 filas (encabezado + 2 personas), hay %d", strings.Count(cuerpoHTML, "<tr>"))
	}
}

func TestCuerpoSIES24(t *testing.T) {
	texto, cuerpoHTML := cuerpoSIES24([]filaSIES24{
		{Nombre: "Luis Arroyo", Cedula: "15679438", Admisible: "si", Conclusiones: "SE RECOMIENDA CONTINUAR <b>x</b>"},
		{Nombre: "Flober González", Cedula: "1146439708", Admisible: "no", Conclusiones: "NO"},
	})
	for _, quiero := range []string{"Luis Arroyo", "15679438", "SI", "SE RECOMIENDA CONTINUAR"} {
		if !strings.Contains(texto, quiero) || !strings.Contains(cuerpoHTML, quiero) {
			t.Errorf("falta %q en el correo", quiero)
		}
	}
	if strings.Contains(cuerpoHTML, "<b>x</b>") {
		t.Error("las conclusiones deben ir escapadas en el HTML")
	}
	if strings.Count(cuerpoHTML, "<tr>") != 3 || !strings.Contains(cuerpoHTML, "#f4b6b6") {
		t.Error("se esperaban 3 filas y el fondo rojo para el no admisible")
	}
}
