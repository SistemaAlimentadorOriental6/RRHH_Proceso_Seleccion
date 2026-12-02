package agentes

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// Una hoja de vida cargada a mano (archivo o formulario) entra al mismo archivo que las del correo, así que
// recibe el mismo flujo de análisis: cédula, ADRES, RUNT, SIMIT, listas, IA, datos faltantes.

// ArchivoCV es un PDF o Word subido desde la pantalla.
type ArchivoCV struct {
	Nombre string
	Datos  []byte
}

// DatosManualesCV son los campos que escribe quien carga la hoja de vida; todos son opcionales
// salvo que sin archivo debe haber nombre o texto.
type DatosManualesCV struct {
	Nombre, Cedula, Telefono, Correo, Texto string
}

// ResultadoCargaCV cuenta lo ocurrido; SinLeer son los archivos de los que no salió texto.
type ResultadoCargaCV struct {
	Agregadas int      `json:"agregadas"`
	Repetidas int      `json:"repetidas"`
	SinLeer   []string `json:"sin_leer,omitempty"`
}

// AgregarHojasCargadas guarda cada archivo como una hoja de vida (una persona por archivo) o, sin archivos, una
// sola con los datos manuales. Con archivos, los datos manuales solo se usan si es uno solo.
func (a *AgenteCorreo) AgregarHojasCargadas(ctx context.Context, archivos []ArchivoCV, manual DatosManualesCV) (ResultadoCargaCV, error) {
	var res ResultadoCargaCV
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := os.MkdirAll(a.dir, 0o755); err != nil {
		return res, err
	}
	previas, err := a.leerHojasSinOrden()
	if err != nil {
		return res, err
	}

	nuevas := make([]modelos.HojaVidaCorreo, 0, max(1, len(archivos)))
	if len(archivos) == 0 {
		if strings.TrimSpace(manual.Nombre+manual.Texto) == "" {
			return res, fmt.Errorf("sin archivo hay que escribir al menos el nombre o el texto de la hoja de vida")
		}
		nuevas = append(nuevas, a.hojaCargada(ctx, nil, manual))
	}
	for _, ar := range archivos {
		if !esDocumentoCV(ar.Nombre) {
			return res, fmt.Errorf("%q no es PDF ni Word", ar.Nombre)
		}
		m := DatosManualesCV{}
		if len(archivos) == 1 {
			m = manual
		}
		h := a.hojaCargada(ctx, &ar, m)
		if !h.TextoLeido {
			res.SinLeer = append(res.SinLeer, ar.Nombre)
		}
		nuevas = append(nuevas, h)
	}

	for _, h := range nuevas {
		if slices.ContainsFunc(previas, func(p modelos.HojaVidaCorreo) bool { return p.MessageID == h.MessageID }) {
			res.Repetidas++
			continue
		}
		if i := slices.IndexFunc(previas, func(p modelos.HojaVidaCorreo) bool { return mismaPersona(p, h) }); i >= 0 {
			fusionarHoja(&previas[i], h)
			res.Repetidas++
			continue
		}
		previas = append(previas, h)
		res.Agregadas++
	}
	if res.Agregadas+res.Repetidas > 0 {
		if err := utilidades.EscribirJSONAtomico(a.rutaResultados(), previas, true); err != nil {
			return res, fmt.Errorf("no se pudieron guardar las hojas de vida: %w", err)
		}
	}
	return res, nil
}

func (a *AgenteCorreo) leerHojasSinOrden() ([]modelos.HojaVidaCorreo, error) {
	var hojas []modelos.HojaVidaCorreo
	err := leerJSON(a.rutaResultados(), &hojas)
	return hojas, err
}

// hojaCargada arma la hoja con el mismo orden de lectura que un correo: el texto del archivo, luego los datos
// escritos a mano (que mandan sobre lo deducido del texto).
func (a *AgenteCorreo) hojaCargada(ctx context.Context, ar *ArchivoCV, m DatosManualesCV) modelos.HojaVidaCorreo {
	ahora := time.Now()
	h := modelos.HojaVidaCorreo{Fecha: ahora, Asunto: "Carga manual", Motivo: "cargada desde la pantalla de reclutamiento"}
	texto := strings.TrimSpace(m.Texto)
	huella := sha256.New()
	if ar != nil {
		huella.Write(ar.Datos)
		carpeta := filepath.Join(a.dir, "carga_"+ahora.Format("2006-01-02"))
		if ruta, err := guardarAdjunto(carpeta, adjuntoLeido{nombre: ar.Nombre, datos: ar.Datos}); err != nil {
			fmt.Printf("[!] No se pudo guardar %q: %v\n", ar.Nombre, err)
		} else {
			h.Archivos = []string{ruta}
			t := textoDeAdjunto(ruta, adjuntoLeido{nombre: ar.Nombre, datos: ar.Datos})
			if strings.EqualFold(filepath.Ext(ar.Nombre), ".pdf") && necesitaLecturaConIA(t) && a.ia != nil && a.ia.Disponible() {
				if tr, err := a.ia.transcribirArchivo(ctx, ar.Nombre, ar.Datos); err == nil && strings.TrimSpace(tr) != "" {
					t, h.LeidoConIA = tr, true
				}
			}
			texto = strings.TrimSpace(t + "\n" + texto)
		}
		if textoIlegible(texto) {
			texto = ""
			h.AdjuntosSinLeer = []string{ar.Nombre}
		}
	}
	huella.Write([]byte(m.Nombre + m.Cedula + m.Texto))
	h.HuellaAdjuntos = fmt.Sprintf("%x", huella.Sum(nil))[:16]
	h.MessageID = "carga-" + h.HuellaAdjuntos

	h.TextoCV = acotarTexto(texto, 20000)
	h.TextoLeido = texto != ""
	h.ParecidoCV = pareceHojaDeVida(texto)
	h.Nombre = firstNonEmpty(strings.TrimSpace(m.Nombre), nombreEnCV(texto))
	h.Cedula = firstNonEmpty(strings.TrimSpace(m.Cedula), cedulaEnTexto(texto), cedulaSinEtiqueta(texto))
	c := utilidades.ExtraerContacto(texto, h.Cedula)
	h.Telefono = firstNonEmpty(strings.TrimSpace(m.Telefono), c.Telefono)
	h.Correo = strings.ToLower(firstNonEmpty(strings.TrimSpace(m.Correo), c.Correo))
	// Quien carga la hoja ya decidió que la persona es candidata: no se filtra por interés en conducir.
	h.InteresConductor, h.MotivoConductor = ConductorSi, "Cargada manualmente por RRHH"
	return h
}
