package servidor

// Copia de los documentos de cada persona a la carpeta compartida de Historia Laboral
// (RRHH_CARPETA_HISTORIA_LABORAL):
//   <base>\<año>\<mm. Mes>\<cédula> <nombre>\1. Selección\<cédula>\<cédula> <documento>[ n].pdf
// Nunca sobrescribe ni borra: un contenido distinto queda como versión 2, 3...

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"go-rrhh/almacen"
)

// titulosHistoria son los nombres de archivo; iguales a los de la página de carga (documentosCandidato.ts).
var titulosHistoria = map[string]string{
	"cedula":                 "Cédula de ciudadanía",
	"certificados_laborales": "Certificados laborales",
	"certificados_estudio":   "Certificaciones de estudios",
	"eps":                    "Certificado de afiliación a la EPS",
	"afp":                    "Certificado de afiliación a fondo de pensiones (AFP)",
	"semanas_cotizadas":      "Certificado de semanas cotizadas",
	"licencia":               "Licencia de conducción",
	"hoja_vida":              "Hoja de vida",
	"referencia_personal":    "Carta de referencia personal",
	"referencia_familiar":    "Carta de referencia familiar",
}

var meses = [...]string{"Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio", "Julio", "Agosto", "Septiembre", "Octubre", "Noviembre", "Diciembre"}

// muHistoria evita que dos copias a la vez creen dos carpetas o tomen la misma versión.
// shortcut: un solo candado para todos y válido para un solo servidor; si la red lenta hace cola, pasar a uno por cédula.
var muHistoria sync.Mutex

// nombreCarpeta quita lo que Windows no admite en un nombre (incluidos separadores y el punto final).
func nombreCarpeta(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return ' '
		}
		return r
	}, s)
	return strings.TrimRight(strings.Join(strings.Fields(s), " "), " .")
}

// carpetaPersona reutiliza la carpeta de la cédula en cualquier <año>/<mes>; si no hay, es la del mes de ahora.
func carpetaPersona(base, cedula, nombre string, ahora time.Time) (string, error) {
	anios, err := os.ReadDir(base)
	if err != nil {
		return "", err
	}
	encontrada := ""
	for _, anio := range anios {
		if !anio.IsDir() || len(anio.Name()) != 4 || soloDigitos(anio.Name()) != anio.Name() {
			continue // las carpetas de mes sueltas en la raíz son de la estructura anterior
		}
		mesesDir, err := os.ReadDir(filepath.Join(base, anio.Name()))
		if err != nil {
			return "", err
		}
		for _, mes := range mesesDir {
			if !mes.IsDir() {
				continue
			}
			ruta := filepath.Join(base, anio.Name(), mes.Name())
			personas, err := os.ReadDir(ruta)
			if err != nil {
				return "", err
			}
			for _, p := range personas {
				if p.IsDir() && (p.Name() == cedula || strings.HasPrefix(p.Name(), cedula+" ")) {
					encontrada = filepath.Join(ruta, p.Name()) // ReadDir ordena: gana el año más reciente
				}
			}
		}
	}
	if encontrada != "" {
		return encontrada, nil
	}
	return filepath.Join(base, fmt.Sprint(ahora.Year()), fmt.Sprintf("%02d. %s", ahora.Month(), meses[ahora.Month()-1]),
		nombreCarpeta(cedula+" "+nombre)), nil
}

// copiarAHistoria guarda el PDF en la carpeta de la persona. false: ya estaba ese mismo contenido.
// La ruta base debe existir: si la red está caída no se crea una carpeta fantasma.
func copiarAHistoria(base, cedula, nombre, tipo string, origen io.Reader, ahora time.Time) (bool, error) {
	titulo := titulosHistoria[tipo]
	if cedula == "" || cedula != soloDigitos(cedula) || titulo == "" {
		return false, errors.New("falta la cédula o el tipo de documento no es válido")
	}
	contenido, err := io.ReadAll(origen) // el tope de la carga es 40 MB
	if err != nil {
		return false, err
	}

	muHistoria.Lock()
	defer muHistoria.Unlock()

	persona, err := carpetaPersona(base, cedula, nombre, ahora)
	if err != nil {
		return false, err
	}
	dir := filepath.Join(persona, "1. Selección", cedula)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	for version := 1; ; version++ {
		archivo := cedula + " " + titulo
		if version > 1 {
			archivo += fmt.Sprintf(" %d", version)
		}
		ruta := filepath.Join(dir, archivo+".pdf")
		f, err := os.OpenFile(ruta, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // O_EXCL: nunca sobrescribe
		if errors.Is(err, fs.ErrExist) {
			guardado, err := os.ReadFile(ruta)
			if err != nil {
				return false, err
			}
			if bytes.Equal(guardado, contenido) {
				return false, nil
			}
			continue
		}
		if err != nil {
			return false, err
		}
		_, err = f.Write(contenido)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(ruta) // el que quedó a medias es el que acabamos de crear
			return false, err
		}
		return true, nil
	}
}

// personaHistoria devuelve la cédula y el nombre que dan nombre a la carpeta.
func (c *ControladorRRHH) personaHistoria(ctx context.Context, postulacionID string) (string, string, error) {
	if c.trabajos == nil {
		return "", "", errors.New("la base de datos no está configurada")
	}
	_, cand, err := c.trabajos.CandidatoPorPostulacion(ctx, postulacionID)
	if err != nil {
		return "", "", err
	}
	if cand == nil || soloDigitos(cand.Cedula) == "" {
		return "", "", errors.New("la persona no tiene cédula registrada")
	}
	return soloDigitos(cand.Cedula), cand.Nombre, nil
}

// copiarSubidaAHistoria copia en segundo plano el PDF recién cargado, para que una red lenta o caída no afecte a la
// persona. Si temporal es true, borra la ruta al terminar. Un fallo solo se anota: RRHH lo recupera con el botón.
func (c *ControladorRRHH) copiarSubidaAHistoria(ctx context.Context, postulacionID, tipo, ruta string, temporal bool) {
	limpiar := func() {
		if temporal {
			_ = os.Remove(ruta)
		}
	}
	base := c.cfg.CarpetaHistoriaLaboral
	if base == "" {
		limpiar()
		return
	}
	ctx = context.WithoutCancel(ctx)
	c.copiasHistoria.Add(1)
	go func() {
		defer c.copiasHistoria.Done()
		defer limpiar()
		err := func() error {
			cedula, nombre, err := c.personaHistoria(ctx, postulacionID)
			if err != nil {
				return err
			}
			f, err := os.Open(ruta)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = copiarAHistoria(base, cedula, nombre, tipo, f, time.Now())
			return err
		}()
		if err != nil {
			log.Printf("[!] No se copió a Historia Laboral el documento %q (postulación %s): %v", tipo, postulacionID, err)
		}
	}()
}

// abrirDocumento lee el PDF de un registro, del bucket o del disco.
func (c *ControladorRRHH) abrirDocumento(ctx context.Context, postulacionID string, d almacen.DocumentoCandidato) (io.ReadCloser, error) {
	switch {
	case d.ClaveAlmacen == "":
		// d.ID es un UUID (viene del registro), así que no escapa del directorio.
		return os.Open(filepath.Join(c.dirDocumentos(postulacionID), d.ID+".pdf"))
	case c.nube != nil:
		return c.nube.Abrir(ctx, d.ClaveAlmacen)
	}
	return nil, errors.New("el bucket de S3 no está configurado")
}

// ManejarCopiarHistoriaLaboral copia a la carpeta compartida lo que falte de la persona (requiere sesión).
// POST /api/postulaciones/{id}/documentos-candidato/copiar-historia-laboral
func (c *ControladorRRHH) ManejarCopiarHistoriaLaboral(w http.ResponseWriter, r *http.Request) {
	base := c.cfg.CarpetaHistoriaLaboral
	if base == "" || c.documentos == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La carpeta de Historia Laboral no está configurada (RRHH_CARPETA_HISTORIA_LABORAL)"})
		return
	}
	id, ok := c.postulacionDocumentos(w, r)
	if !ok {
		return
	}
	// Varios PDF hacia una carpeta de red tardan más que el WriteTimeout general.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(plazoEscrituraDocumento))
	cedula, nombre, err := c.personaHistoria(r.Context(), id)
	if err != nil {
		log.Printf("[!] Historia Laboral, postulación %s: %v", id, err)
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "La persona no tiene cédula registrada"})
		return
	}
	if info, err := os.Stat(base); err != nil || !info.IsDir() {
		log.Printf("[!] No se puede abrir la carpeta de Historia Laboral %q: %v", base, err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No se puede abrir la carpeta de Historia Laboral. Revisa la red y la ruta configurada."})
		return
	}
	lista, err := c.documentos.DocumentosCandidato(r.Context(), id)
	if err != nil {
		log.Printf("[!] No se pudieron leer los documentos de %s: %v", id, err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer los documentos"})
		return
	}
	// El ID es un UUID v7: ordenar por él deja las versiones en el orden en que se cargaron.
	slices.SortFunc(lista, func(a, b almacen.DocumentoCandidato) int { return strings.Compare(a.ID, b.ID) })
	var res struct {
		Copiados   int `json:"copiados"`
		Existentes int `json:"existentes"`
		Fallidos   int `json:"fallidos"`
	}
	for _, d := range lista {
		nuevo, err := func() (bool, error) {
			f, err := c.abrirDocumento(r.Context(), id, d)
			if err != nil {
				return false, err
			}
			defer f.Close()
			return copiarAHistoria(base, cedula, nombre, d.Tipo, f, time.Now())
		}()
		switch {
		case err != nil:
			log.Printf("[!] No se copió a Historia Laboral el documento %s: %v", d.ID, err)
			res.Fallidos++
		case nuevo:
			res.Copiados++
		default:
			res.Existentes++
		}
	}
	ResponderJSON(w, http.StatusOK, res)
}
