package agentes

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// Grabación del recorrido de un análisis manual: un JPEG de lo visible tras cada paso en los portales.
// Muestra datos personales: se guarda solo en disco, fuera de lo que sirve la web, y se purga a los 7 días.
const (
	diasMovimientos = 7
	formatoCarpeta  = "20060102-150405"
)

var reNoNombre = regexp.MustCompile(`[^\p{L}\p{N}_-]`)

type grabador struct {
	carpeta string
	mu      sync.Mutex
	n       int
}

type claveGrabador struct{}

// ConGrabacion devuelve un contexto cuyos pasos en los portales se guardan en base/<fecha>_<id>.
// La carpeta se crea con la primera captura: un análisis que no abre ningún portal no deja carpeta vacía.
func ConGrabacion(ctx context.Context, base, id string, ahora time.Time) context.Context {
	purgarMovimientos(base, ahora)
	carpeta := filepath.Join(base, ahora.Format(formatoCarpeta)+"_"+reNoNombre.ReplaceAllString(id, "_"))
	return context.WithValue(ctx, claveGrabador{}, &grabador{carpeta: carpeta})
}

func grabadorDe(ctx context.Context) *grabador {
	g, _ := ctx.Value(claveGrabador{}).(*grabador)
	return g
}

// purgarMovimientos borra solo carpetas con el nombre que genera ConGrabacion y más de 7 días.
func purgarMovimientos(base string, ahora time.Time) {
	entradas, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, e := range entradas {
		if !e.IsDir() || len(e.Name()) <= len(formatoCarpeta) || e.Name()[len(formatoCarpeta)] != '_' {
			continue
		}
		fecha, err := time.ParseInLocation(formatoCarpeta, e.Name()[:len(formatoCarpeta)], ahora.Location())
		if err == nil && ahora.Sub(fecha) > diasMovimientos*24*time.Hour {
			_ = os.RemoveAll(filepath.Join(base, e.Name()))
		}
	}
}

func (g *grabador) guardar(paso string, jpg []byte, ahora time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.n == 0 {
		if err := os.MkdirAll(g.carpeta, 0o700); err != nil {
			log.Printf("[!] No se grabarán los movimientos: %v", err)
			return
		}
		log.Printf("[movimientos] Capturas de este análisis en %s", g.carpeta)
	}
	g.n++
	nombre := fmt.Sprintf("%03d_%s_%s.jpg", g.n, ahora.Format("150405"), reNoNombre.ReplaceAllString(paso, "_"))
	if err := os.WriteFile(filepath.Join(g.carpeta, nombre), jpg, 0o600); err != nil {
		log.Printf("[!] No se pudo guardar la captura %s: %v", nombre, err)
	}
}

// registrarMovimiento captura la pestaña tab si ctx lleva grabación. Es de mejor esfuerzo.
func registrarMovimiento(ctx, tab context.Context, paso string) {
	// Sin pestaña ya abierta no se hace nada: capturar no debe lanzar un navegador.
	if c := chromedp.FromContext(tab); grabadorDe(ctx) == nil || c == nil || c.Target == nil {
		return
	}
	cctx, cancel := context.WithTimeout(tab, plazoCaptura)
	defer cancel()
	_ = chromedp.Run(cctx, accionMovimiento(ctx, paso))
}

// accionMovimiento es registrarMovimiento para intercalarlo entre acciones de un mismo chromedp.Run.
func accionMovimiento(ctx context.Context, paso string) chromedp.Action {
	return chromedp.ActionFunc(func(c context.Context) error {
		g := grabadorDe(ctx)
		if g == nil {
			return nil
		}
		cctx, cancel := context.WithTimeout(c, plazoCaptura)
		defer cancel()
		// Solo lo visible: capturar más allá redimensiona la ventana y altera la página.
		jpg, err := page.CaptureScreenshot().
			WithFormat(page.CaptureScreenshotFormatJpeg).
			WithQuality(calidadCaptura).
			Do(cctx)
		if err == nil && len(jpg) > 0 {
			g.guardar(paso, jpg, time.Now())
		}
		return nil
	})
}
