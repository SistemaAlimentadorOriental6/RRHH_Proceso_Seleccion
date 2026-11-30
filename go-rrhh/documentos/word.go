// Package documentos llena las plantillas Word (.docx) de los formatos de RRHH.
package documentos

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"html"
	"image"
	_ "image/png"
	"io"
	"regexp"
	"strings"
)

//go:embed plantillas/consentimiento_informado.docx
var plantillaConsentimiento []byte

// AltoMaxFirmaCm es lo más alta que cabe la firma en el FT-RH-04 sin pasar el formato a una segunda página.
const AltoMaxFirmaCm = 0.9

// Imagen es una imagen PNG que reemplaza a un marcador, con el ancho que ocupará en el documento.
type Imagen struct {
	PNG       []byte
	AnchoCm   float64
	AltoMaxCm float64 // 0 = sin límite; si la proporción da más alto, se achica todo (no se deforma)
	Etiqueta  string  // texto alternativo
}

// ConsentimientoWord llena el formato FT-RH-04 (consentimiento informado). textos reemplaza los marcadores {{clave}}
// (sin importar espacios dentro de las llaves); firma reemplaza {{firma_digital}}.
func ConsentimientoWord(textos map[string]string, firma *Imagen) ([]byte, error) {
	imagenes := map[string]*Imagen{}
	if firma != nil && len(firma.PNG) > 0 {
		imagenes["firma_digital"] = firma
	} else {
		textos["firma_digital"] = ""
	}
	return llenarPlantilla(plantillaConsentimiento, textos, imagenes)
}

var (
	reParrafo   = regexp.MustCompile(`(?s)<w:p[ >].*?</w:p>`)
	reTexto     = regexp.MustCompile(`<w:t(?:\s[^>]*)?>([^<]*)</w:t>`)
	reMarcador  = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_]+)\s*\}\}`)
	marcaImagen = "@@IMAGEN_%s@@"
)

// llenarPlantilla copia el .docx cambiando los marcadores de word/document.xml y agregando las imágenes.
func llenarPlantilla(plantilla []byte, textos map[string]string, imagenes map[string]*Imagen) ([]byte, error) {
	lector, err := zip.NewReader(bytes.NewReader(plantilla), int64(len(plantilla)))
	if err != nil {
		return nil, fmt.Errorf("plantilla dañada: %w", err)
	}
	var salida bytes.Buffer
	escritor := zip.NewWriter(&salida)
	for _, f := range lector.File {
		contenido, err := leerEntrada(f)
		if err != nil {
			return nil, err
		}
		switch f.Name {
		case "word/document.xml":
			contenido = []byte(reemplazarMarcadores(string(contenido), textos, imagenes))
		case "word/_rels/document.xml.rels":
			contenido = agregarRelaciones(contenido, imagenes)
		}
		// Cabecera nueva y no la del original: los campos extra copiados (tamaños, zip64) dejan un .docx que Go lee
		// pero LibreOffice ("source file could not be loaded") no.
		cabecera := zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: f.Modified}
		if err := escribirEntrada(escritor, cabecera, contenido); err != nil {
			return nil, err
		}
	}
	for clave, img := range imagenes {
		cabecera := zip.FileHeader{Name: "word/media/" + clave + ".png", Method: zip.Deflate}
		if err := escribirEntrada(escritor, cabecera, img.PNG); err != nil {
			return nil, err
		}
	}
	if err := escritor.Close(); err != nil {
		return nil, err
	}
	return salida.Bytes(), nil
}

func leerEntrada(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func escribirEntrada(z *zip.Writer, cabecera zip.FileHeader, contenido []byte) error {
	w, err := z.CreateHeader(&cabecera)
	if err != nil {
		return err
	}
	_, err = w.Write(contenido)
	return err
}

// reemplazarMarcadores cambia los {{marcadores}} de cada párrafo. Word suele partir un marcador en varios <w:t>
// (p. ej. "{{" / "nombre_persona" / "}}"), así que se busca sobre el texto unido del párrafo y el valor queda en el
// <w:t> donde empieza el marcador; los demás pedazos se vacían. El formato de cada pedazo se conserva.
func reemplazarMarcadores(xml string, textos map[string]string, imagenes map[string]*Imagen) string {
	xml = reParrafo.ReplaceAllStringFunc(xml, func(parrafo string) string {
		if !strings.Contains(parrafo, "{") {
			return parrafo
		}
		trozos := reTexto.FindAllStringSubmatchIndex(parrafo, -1)
		pedazos := make([]string, len(trozos))
		var unido strings.Builder
		inicios := make([]int, len(trozos))
		largos := make([]int, len(trozos))
		for i, t := range trozos {
			pedazos[i] = parrafo[t[2]:t[3]]
			inicios[i], largos[i] = unido.Len(), len(pedazos[i])
			unido.WriteString(pedazos[i])
		}
		marcas := reMarcador.FindAllStringSubmatchIndex(unido.String(), -1)
		if len(marcas) == 0 {
			return parrafo
		}
		// De atrás hacia adelante: así las posiciones de los marcadores anteriores siguen valiendo.
		for m := len(marcas) - 1; m >= 0; m-- {
			ini, fin := marcas[m][0], marcas[m][1]
			clave := unido.String()[marcas[m][2]:marcas[m][3]]
			valor, conocido := textos[clave]
			if _, esImagen := imagenes[clave]; esImagen {
				valor, conocido = fmt.Sprintf(marcaImagen, clave), true
			}
			if !conocido {
				continue // marcador sin dato: se deja tal cual para que se note
			}
			ri, ci := ubicar(inicios, largos, ini, false)
			rj, cj := ubicar(inicios, largos, fin, true)
			if ri == rj {
				pedazos[ri] = pedazos[ri][:ci] + html.EscapeString(valor) + pedazos[ri][cj:]
				continue
			}
			pedazos[ri] = pedazos[ri][:ci] + html.EscapeString(valor)
			for k := ri + 1; k < rj; k++ {
				pedazos[k] = ""
			}
			pedazos[rj] = pedazos[rj][cj:]
		}
		var b strings.Builder
		previo := 0
		for i, t := range trozos {
			b.WriteString(parrafo[previo:t[0]])
			b.WriteString(`<w:t xml:space="preserve">`)
			b.WriteString(pedazos[i])
			b.WriteString(`</w:t>`)
			previo = t[1]
		}
		b.WriteString(parrafo[previo:])
		return b.String()
	})
	// La imagen va en el mismo <w:r> del texto: se cierra el <w:t>, se pone el dibujo y se abre otro <w:t>.
	n := 0
	for clave, img := range imagenes {
		n++
		xml = strings.ReplaceAll(xml, fmt.Sprintf(marcaImagen, clave),
			`</w:t>`+dibujoEnLinea(clave, img, 9000+n)+`<w:t xml:space="preserve">`)
	}
	return xml
}

// ubicar dice en qué pedazo (y en qué posición dentro de él) cae la posición pos del texto unido, con los largos
// originales de los pedazos. Un inicio cae dentro de un pedazo [ini, fin); un fin (exclusivo) cae en (ini, fin].
func ubicar(inicios, largos []int, pos int, esFin bool) (int, int) {
	for i := range inicios {
		desde, hasta := inicios[i], inicios[i]+largos[i]
		if (!esFin && pos >= desde && pos < hasta) || (esFin && pos > desde && pos <= hasta) {
			return i, pos - desde
		}
	}
	return len(inicios) - 1, largos[len(largos)-1]
}

func idRelacion(clave string) string { return "rIdImg_" + clave }

// agregarRelaciones registra cada imagen en word/_rels/document.xml.rels.
func agregarRelaciones(rels []byte, imagenes map[string]*Imagen) []byte {
	var nuevas strings.Builder
	for clave := range imagenes {
		fmt.Fprintf(&nuevas,
			`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/%s.png"/>`,
			idRelacion(clave), clave)
	}
	return bytes.Replace(rels, []byte("</Relationships>"), []byte(nuevas.String()+"</Relationships>"), 1)
}

// dibujoEnLinea es el <w:drawing> de una imagen en línea con el texto, del ancho pedido y su proporción original.
func dibujoEnLinea(clave string, img *Imagen, id int) string {
	const emuPorCm = 360000
	ancho := int64(img.AnchoCm * emuPorCm)
	alto := ancho / 3
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(img.PNG)); err == nil && cfg.Width > 0 {
		alto = ancho * int64(cfg.Height) / int64(cfg.Width)
	}
	if limite := int64(img.AltoMaxCm * emuPorCm); limite > 0 && alto > limite {
		ancho, alto = ancho*limite/alto, limite
	}
	return fmt.Sprintf(`<w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%[1]d" cy="%[2]d"/>`+
		`<wp:docPr id="%[3]d" name="%[4]s" descr="%[5]s"/><wp:cNvGraphicFramePr>`+
		`<a:graphicFrameLocks xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:nvPicPr><pic:cNvPr id="%[3]d" name="%[4]s.png"/><pic:cNvPicPr/></pic:nvPicPr>`+
		`<pic:blipFill><a:blip r:embed="%[6]s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%[1]d" cy="%[2]d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>`+
		`</pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing>`,
		ancho, alto, id, clave, html.EscapeString(img.Etiqueta), idRelacion(clave))
}
