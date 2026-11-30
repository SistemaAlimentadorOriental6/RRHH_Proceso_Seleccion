package utilidades

import (
	"fmt"
	"regexp"
	"strings"
)

// TrabajoCV es un empleo leído de un bloque «Empresa / Cargo / Tiempo laborado» de la hoja de vida.
type TrabajoCV struct {
	Empresa  string
	Cargo    string
	Duracion string // tal como figura: «4 años 6 meses»
	// Inicio y Fin (AAAA-MM; Fin "actual" si sigue vigente) cuando el texto trae las fechas; vacíos si no.
	Inicio, Fin string
}

// reEtiquetaTrabajo marca los campos de un bloque de experiencia. «Jefe inmediato» y «Teléfono» solo sirven
// para saber dónde termina el valor anterior (cuando el texto viene en una sola línea).
var reEtiquetaTrabajo = regexp.MustCompile(`(?i)\b(empresa|cargo|jefe\s+inmediato|tiempo\s+laborado|tel[eé]fono)\s*:`)

// reCargoConduccion: cargos que llevan al candidato al volante. «Operador» es ambiguo (también hay de
// maquinaria o de call center): por eso solo se anota y la IA decide de qué vehículo se trata.
var reCargoConduccion = regexp.MustCompile(`(?i)\b(conductor|conductora|chofer|operador|operadora|piloto)\b`)

// TrabajosDeCV lee los bloques de experiencia con la forma
//
//	Empresa : ALIANZA MAI
//	Cargo : Operador
//	Tiempo laborado : 4 años 6 meses
//
// aunque vengan en una sola línea. Cada «Empresa» abre un trabajo nuevo. Los formatos que no sigan esa
// forma no se leen aquí: los resuelve la IA con el texto completo.
func TrabajosDeCV(texto string) []TrabajoCV {
	marcas := reEtiquetaTrabajo.FindAllStringSubmatchIndex(texto, -1)
	var trabajos []TrabajoCV
	for i, m := range marcas {
		fin := len(texto)
		if i+1 < len(marcas) {
			fin = marcas[i+1][0]
		}
		valor := texto[m[1]:fin]
		if salto := strings.IndexByte(valor, '\n'); salto >= 0 {
			valor = valor[:salto]
		}
		valor = strings.TrimSpace(valor)
		switch strings.Fields(strings.ToLower(texto[m[2]:m[3]]))[0] {
		case "empresa":
			trabajos = append(trabajos, TrabajoCV{Empresa: valor})
		case "cargo":
			if n := len(trabajos); n > 0 && trabajos[n-1].Cargo == "" {
				trabajos[n-1].Cargo = valor
			}
		case "tiempo":
			if n := len(trabajos); n > 0 && trabajos[n-1].Duracion == "" {
				trabajos[n-1].Duracion = valor
			}
		}
	}
	return trabajos
}

// EsCargoDeConduccion dice si el cargo es de conductor, chofer u operador.
func EsCargoDeConduccion(cargo string) bool {
	return reCargoConduccion.MatchString(cargo)
}

// reReferencias es el título de la sección de referencias (familiares, personales o laborales); reSeccion, el
// de las secciones que pueden venir después. Los datos de las referencias (su ocupación y la empresa donde
// trabajan) no son experiencia de la persona.
var (
	reReferencias = regexp.MustCompile(`(?im)^[ \t]*referencias?\b[^\n]*$`)
	reSeccion     = regexp.MustCompile(`(?im)^[ \t]*(experiencia|estudios|datos personales|formaci[oó]n|perfil|educaci[oó]n|conocimientos|idiomas|hoja de vida)\b`)
)

// QuitarReferencias saca del texto las secciones de referencias, desde su título hasta la siguiente sección
// conocida (o el final). shortcut: si después de las referencias sigue otro contenido sin título conocido,
// también se pierde; ampliar reSeccion si aparece un formato así.
func QuitarReferencias(texto string) string { return quitarSeccion(texto, reReferencias, reSeccion) }

// quitarSeccion saca del texto cada sección que abre titulo, hasta la siguiente que abre fin (o el final).
func quitarSeccion(texto string, titulo, fin *regexp.Regexp) string {
	var b strings.Builder
	for {
		i := titulo.FindStringIndex(texto)
		if i == nil {
			b.WriteString(texto)
			return b.String()
		}
		b.WriteString(texto[:i[0]])
		resto := texto[i[1]:]
		j := fin.FindStringIndex(resto)
		if j == nil {
			return b.String()
		}
		texto = resto[j[0]:]
	}
}

const nombresMeses = "enero|febrero|marzo|abril|mayo|junio|julio|agosto|septiembre|setiembre|octubre|noviembre|diciembre"

// rePeriodoPerfil lee «Marzo de 2023 - Julio de 2025 ( 2 años y 4 meses )» (el texto ya sin saltos de línea).
// La duración entre paréntesis distingue un empleo de un estudio, que no la trae.
var rePeriodoPerfil = regexp.MustCompile(`(?i)\b(` + nombresMeses + `) de (\d{4})\s*-\s*(?:(` + nombresMeses + `) de (\d{4})|(?:la )?actualidad|presente)\s*\(\s*([^)]+?)\s*\)`)

func numeroMes(nombre string) string {
	n := map[string]int{"enero": 1, "febrero": 2, "marzo": 3, "abril": 4, "mayo": 5, "junio": 6, "julio": 7,
		"agosto": 8, "septiembre": 9, "setiembre": 9, "octubre": 10, "noviembre": 11, "diciembre": 12}[strings.ToLower(nombre)]
	return fmt.Sprintf("%02d", n)
}

// trabajosDePerfil lee la experiencia del perfil de Computrabajo impreso en PDF: cada empleo es
// «Cargo / Empresa · · Sector / Descripción de funciones: …» y las fechas salen aparte, antes, en el mismo
// orden. Se emparejan por posición solo si hay al menos tantos periodos como empleos.
// shortcut: depende de ese orden del PDF; si Computrabajo lo cambia, los empleos quedan sin fechas.
func trabajosDePerfil(texto string) []TrabajoCV {
	lineas := strings.Split(strings.ReplaceAll(texto, "\r", ""), "\n")
	var trabajos []TrabajoCV
	for i := 1; i+1 < len(lineas); i++ {
		sig := strings.ToLower(strings.TrimSpace(lineas[i+1]))
		if !strings.Contains(lineas[i], " · ") || !(strings.HasPrefix(sig, "descripción de funciones") || strings.HasPrefix(sig, "descripcion de funciones")) {
			continue
		}
		trabajos = append(trabajos, TrabajoCV{
			Empresa: strings.TrimSpace(strings.SplitN(lineas[i], " · ", 2)[0]),
			Cargo:   strings.TrimSpace(lineas[i-1]),
		})
	}
	periodos := rePeriodoPerfil.FindAllStringSubmatch(strings.Join(strings.Fields(texto), " "), -1)
	if len(trabajos) == 0 || len(periodos) < len(trabajos) {
		return trabajos
	}
	for k := range trabajos {
		p := periodos[k]
		trabajos[k].Inicio = p[2] + "-" + numeroMes(p[1])
		trabajos[k].Fin = "actual"
		if p[4] != "" {
			trabajos[k].Fin = p[4] + "-" + numeroMes(p[3])
		}
		trabajos[k].Duracion = p[5]
	}
	return trabajos
}

// TrabajosHojaDeVida junta los empleos del perfil de Computrabajo (con fechas) y los del bloque «Empresa /
// Cargo» de la hoja de vida adjunta, sin repetir el mismo empleo, e ignora las referencias personales.
func TrabajosHojaDeVida(texto string) []TrabajoCV {
	texto = QuitarReferencias(texto)
	trabajos := trabajosDePerfil(texto)
	for _, t := range TrabajosDeCV(texto) {
		repetido := false
		for _, p := range trabajos {
			a, b := strings.ToLower(strings.TrimSpace(p.Empresa)), strings.ToLower(strings.TrimSpace(t.Empresa))
			if a != "" && b != "" && (strings.Contains(a, b) || strings.Contains(b, a)) {
				repetido = true
				break
			}
		}
		if !repetido {
			trabajos = append(trabajos, t)
		}
	}
	return trabajos
}
