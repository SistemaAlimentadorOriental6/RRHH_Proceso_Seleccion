package almacen

import "testing"

func TestTextosDeCitacion(t *testing.T) {
	if got, want := TextoFecha("2026-11-12"), "12 de noviembre de 2026"; got != want {
		t.Errorf("TextoFecha = %q, quiero %q", got, want)
	}
	horas := map[string]string{
		"08:00": "8:00 a. m.", "10:30": "10:30 a. m.", "12:00": "12:00 p. m.",
		"14:05": "2:05 p. m.", "00:15": "12:15 a. m.",
	}
	for hora, want := range horas {
		if got := TextoHora(hora); got != want {
			t.Errorf("TextoHora(%s) = %q, quiero %q", hora, got, want)
		}
	}
	// Es el formato de la muestra de la plantilla de reagendamiento.
	if got, want := TextoOpcion(1, OpcionCita{Fecha: "2026-11-12", Hora: "08:00"}), "1. Jueves 12 de Nov a las 8:00 AM"; got != want {
		t.Errorf("TextoOpcion = %q, quiero %q", got, want)
	}
	if got, want := TextoOpcion(2, OpcionCita{Fecha: "2026-11-12", Hora: "14:00"}), "2. Jueves 12 de Nov a las 2:00 PM"; got != want {
		t.Errorf("TextoOpcion = %q, quiero %q", got, want)
	}
	// Un dato ilegible se devuelve tal cual en vez de romper el mensaje.
	if got := TextoFecha("mañana"); got != "mañana" {
		t.Errorf("TextoFecha ilegible = %q", got)
	}
}

func TestAvanzarNoValidosCierraAlTercero(t *testing.T) {
	intentos, cerrar := 0, false
	for i, quiero := range []bool{false, false, true} {
		intentos, cerrar = avanzarNoValidos(intentos)
		if cerrar != quiero {
			t.Errorf("intento %d: cerrar = %v, quiero %v", i+1, cerrar, quiero)
		}
	}
	if intentos != 3 {
		t.Errorf("intentos = %d, quiero 3", intentos)
	}
}
