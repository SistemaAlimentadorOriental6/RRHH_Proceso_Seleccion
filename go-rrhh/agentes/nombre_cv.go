package agentes

import (
	"regexp"
	"strings"
	"unicode"

	"go-rrhh/utilidades"
)

var (
	reNombreRotulado    = regexp.MustCompile(`(?im)^[ \t]*(?:nombres?\s+y\s+apellidos|apellidos\s+y\s+nombres|nombre\s+completo|nombres?)[ \t]*[:\-][ \t]*(\S.*?)[ \t]*$`)
	reApellidosRotulado = regexp.MustCompile(`(?im)^[ \t]*apellidos?[ \t]*[:\-][ \t]*(\S.*?)[ \t]*$`)
)

// palabrasNoNombre descartan los encabezados y secciones que se parecen a un nombre ("Hoja de vida", "Datos personales").
var palabrasNoNombre = map[string]bool{
	"hoja": true, "vida": true, "curriculum": true, "vitae": true, "cv": true, "perfil": true, "profesional": true,
	"datos": true, "personales": true, "experiencia": true, "laboral": true, "formacion": true, "academica": true,
	"referencias": true, "conductor": true, "objetivo": true, "contacto": true, "informacion": true, "estudios": true,
	"cedula": true, "telefono": true, "celular": true, "correo": true, "direccion": true, "resumen": true,
}

// esNombrePersona acepta de 2 a 5 palabras solo con letras y sin palabras de encabezado de hoja de vida.
func esNombrePersona(s string) bool {
	palabras := strings.Fields(s)
	if len(palabras) < 2 || len(palabras) > 5 {
		return false
	}
	for _, p := range palabras {
		for _, r := range p {
			if !unicode.IsLetter(r) && r != '\'' && r != '.' {
				return false
			}
		}
	}
	for _, t := range utilidades.TokensNombre(s) {
		if palabrasNoNombre[t] {
			return false
		}
	}
	return len(utilidades.TokensNombre(s)) >= 2
}

// nombreEnCV saca el nombre de la persona del texto de su hoja de vida: el campo rotulado («Nombre completo:»)
// o, si no hay, la primera línea del encabezado que parezca un nombre. Vacío si no se encuentra: el correo
// desde el que escribió no cuenta, mucha gente envía su hoja de vida desde otra cuenta.
func nombreEnCV(texto string) string {
	if m := reNombreRotulado.FindStringSubmatch(texto); m != nil {
		nombre := m[1]
		// «Nombres: Juan» y «Apellidos: Pérez» en campos separados.
		if a := reApellidosRotulado.FindStringSubmatch(texto); a != nil && !strings.Contains(strings.ToLower(nombre), strings.ToLower(a[1])) {
			nombre += " " + a[1]
		}
		if esNombrePersona(nombre) {
			return strings.Join(strings.Fields(nombre), " ")
		}
	}
	vistas := 0
	for _, linea := range strings.Split(texto, "\n") {
		linea = strings.TrimSpace(linea)
		if linea == "" {
			continue
		}
		if vistas++; vistas > 8 {
			break
		}
		if esNombrePersona(linea) {
			return strings.Join(strings.Fields(linea), " ")
		}
	}
	return ""
}
