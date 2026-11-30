package agentes

import (
	"testing"

	"go-rrhh/modelos"
)

func TestNombreEnCV(t *testing.T) {
	casos := map[string]struct{ texto, want string }{
		"rotulado":            {"HOJA DE VIDA\nNombre completo: Juan Carlos Pérez Gómez\nCédula: 1037123456", "Juan Carlos Pérez Gómez"},
		"campos separados":    {"Nombres: Juan Carlos\nApellidos: Pérez Gómez\nTeléfono: 3145515276", "Juan Carlos Pérez Gómez"},
		"encabezado":          {"HOJA DE VIDA\n\nMARÍA FERNANDA LÓPEZ\nCelular: 3145515276\nExperiencia laboral", "MARÍA FERNANDA LÓPEZ"},
		"sin nombre":          {"HOJA DE VIDA\nDatos personales\nCédula: 1037123456\nExperiencia laboral", ""},
		"un solo nombre":      {"Nombre: Juan\nCédula: 1037123456", ""},
		"correo no es nombre": {"juan.perez@gmail.com\n3145515276", ""},
	}
	for caso, c := range casos {
		if got := nombreEnCV(c.texto); got != c.want {
			t.Errorf("%s: nombreEnCV = %q, se esperaba %q", caso, got, c.want)
		}
	}
}

// El nombre de la cuenta de correo no es el de la persona: solo vale el de su hoja de vida.
func TestNombreDeIgnoraElRemitente(t *testing.T) {
	casos := map[string]struct {
		h    modelos.HojaVidaCorreo
		want string
	}{
		"sin nombre de hoja":    {modelos.HojaVidaCorreo{NombreRemitente: "Mamá de Juan", Remitente: "mama.juan@gmail.com"}, "Sin nombre"},
		"el de la hoja gana":    {modelos.HojaVidaCorreo{Nombre: "Juan Pérez", NombreRemitente: "Mamá de Juan"}, "Juan Pérez"},
		"hoja guardada antes":   {modelos.HojaVidaCorreo{Nombre: "Mamá de Juan", NombreRemitente: "Mamá de Juan", TextoCV: "Nombre completo: Juan Pérez Soto"}, "Juan Pérez Soto"},
		"guardada y sin nombre": {modelos.HojaVidaCorreo{Nombre: "Mamá de Juan", NombreRemitente: "Mamá de Juan"}, "Sin nombre"},
	}
	for caso, c := range casos {
		if got := nombreDe(c.h); got != c.want {
			t.Errorf("%s: nombreDe = %q, se esperaba %q", caso, got, c.want)
		}
	}
}
