package utilidades

import (
	"regexp"
	"strings"
)

var (
	// reLineaAjena: renglón con el dato de otra persona (referencia, familiar, jefe) o de una empresa.
	reLineaAjena = regexp.MustCompile(`(?i)\b(ref|referencia|familiar|madre|padre|mam[aá]|pap[aá]|espos[oa]|herman[oa]|hij[oa]|t[ií][oa]|abuel[oa]|prim[oa]|cuñad[oa]|suegr[oa]|novi[oa]|pareja|c[oó]nyuge|amig[oa]|vecin[oa]|emergencia|acudiente|jefe|inmediato|supervisor|coordinador|gerente|empresa|empleador)s?(?:[^\p{L}\d]|$)`)
	// reLineaDato: renglón que continúa el dato de otro («Jefe: Pedro» y debajo «Teléfono: 300…»).
	reLineaDato = regexp.MustCompile(`(?i)^[^\p{L}\d]*(?:tel[eé]fonos?|tel|cel|celular|m[oó]vil|whats ?app|contacto|correo|e-?mail|n[uú]mero)(?:[^\p{L}]|$)|^[\s\d+().\-]+$`)
	// reEtiquetaPropia: renglón que rotula un teléfono; fuera de los datos de terceros, es el de la persona.
	reEtiquetaPropia = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:tel[eé]fonos?|tel|cel|celular|m[oó]vil|whats ?app|contacto)(?:[^\p{L}]|$)`)
	// reFechaNum: fechas y rangos de años, que unidos por guiones o barras se leerían como un celular
	// («3/2018 - 3/2020» → 3201832020).
	reFechaNum = regexp.MustCompile(`\b\d{1,2}[/.\-]\d{1,2}[/.\-]\d{2,4}\b|\b\d{1,2}/(?:19|20)\d{2}\b|\b(?:19|20)\d{2}[/\-]\d{1,2}\b|\b(?:19|20)\d{2}\s*[-–]\s*(?:19|20)\d{2}\b`)
	// reDocumento: el número que sigue a «C.C.», «Cédula», «Documento»…, para cuando no se conoce la cédula.
	reDocumento = regexp.MustCompile(`(?i)\b(?:c\.?\s?c|c[eé]dula|documento|identificaci[oó]n|nit)(?:\s+de\s+ciudadan[ií]a)?(?:\s*(?:no|n[°º]|n[uú]mero))?[^\p{L}\d\n]{0,6}[\d.,]+`)
	// reExperiencia y reFinExperiencia delimitan la experiencia laboral, donde teléfonos y correos son de
	// jefes y empresas.
	reExperiencia    = regexp.MustCompile(`(?im)^[ \t]*(experiencia|trayectoria laboral|historia laboral)\b[^\n]*$`)
	reFinExperiencia = regexp.MustCompile(`(?im)^[ \t]*(estudios|datos personales|formaci[oó]n|perfil|educaci[oó]n|conocimientos|idiomas|hoja de vida|referencias?|habilidades|competencias|cursos|informaci[oó]n personal|datos de contacto|contacto)\b`)
)

// ExtraerContactoPropio es la lectura conservadora para guardar el contacto sin revisión humana. Cada
// documento se limpia por separado (referencias y experiencia laboral se quitan dentro de su documento, así
// un título en uno no se come el texto del siguiente); se ignoran los renglones de otras personas o empresas,
// las fechas y el número de documento, y nunca se toma un fijo. Si quedan celulares en renglones distintos y
// no hay un solo renglón rotulado como propio, el celular queda vacío: mejor sin celular que escribirle a otro.
// shortcut: las secciones se reconocen por título; una experiencia sin título conocido después se come lo que
// sigue en ese documento (se pierde el dato, no se atribuye mal). Ampliar reFinExperiencia con casos reales.
func ExtraerContactoPropio(documentos []string, cedula string) ContactoCV {
	type hallado struct {
		num        string
		linea      int
		etiquetado bool
	}
	var c ContactoCV
	var hallados []hallado
	n := 0
	for _, doc := range documentos {
		doc = quitarSeccion(QuitarReferencias(doc), reExperiencia, reFinExperiencia)
		// ajena: el renglón anterior era de otra persona; conTel: y ya traía su teléfono, así que un teléfono
		// rotulado debajo («Ref: Ana 300…» / «Cel 311…») vuelve a ser el de la persona.
		ajena, conTel := false, false
		for _, l := range strings.Split(doc, "\n") {
			n++
			tieneTel := len(soloDigitos(l)) >= 7
			if reLineaAjena.MatchString(l) {
				ajena, conTel = true, tieneTel
				continue
			}
			if ajena && strings.TrimSpace(l) != "" && reLineaDato.MatchString(l) && !(conTel && tieneTel) {
				conTel = conTel || tieneTel
				continue
			}
			ajena = false
			if c.Correo == "" {
				c.Correo = primerCorreo(l)
			}
			limpia := reDocumento.ReplaceAllStringFunc(reFechaNum.ReplaceAllStringFunc(l, tapar), tapar)
			celulares, _ := TelefonosEnTexto(limpia, cedula)
			for _, cel := range celulares {
				hallados = append(hallados, hallado{cel, n, reEtiquetaPropia.MatchString(l)})
			}
		}
	}
	// Los celulares de un único renglón (o de un único renglón rotulado) se atribuyen a la persona.
	elegir := func(soloEtiquetados bool) string {
		primero, linea := "", -1
		for _, h := range hallados {
			if soloEtiquetados && !h.etiquetado {
				continue
			}
			switch {
			case primero == "":
				primero, linea = h.num, h.linea
			case h.linea != linea && h.num != primero:
				return ""
			}
		}
		return primero
	}
	if c.Telefono = elegir(false); c.Telefono == "" {
		c.Telefono = elegir(true)
	}
	return c
}

func tapar(s string) string { return strings.Repeat("#", len(s)) }
