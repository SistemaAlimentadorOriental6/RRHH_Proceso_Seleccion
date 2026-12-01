package main

// Sonda del DOM de la página del captcha de Computrabajo usando un perfil ya logueado.
// No hace login: solo navega y vuelca HTML/texto/iframes.
//
// Uso: go run ./scratch/sonda_captcha

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"go-rrhh/configuracion"
)

func main() {
	cfg, err := configuracion.Cargar()
	if err != nil {
		log.Fatal(err)
	}
	perfil := filepath.Join(cfg.DirectorioRaiz, "perfil_test_captcha")
	_ = os.MkdirAll(perfil, 0755)

	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts,
		chromedp.Flag("headless", false),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("window-position", "-2000,-2000"),
		chromedp.Flag("lang", "es-CO"),
		chromedp.WindowSize(1366, 860),
		chromedp.UserDataDir(perfil),
	)
	alloc, stopAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer stopAlloc()
	nav, cerrar := chromedp.NewContext(alloc)
	defer cerrar()
	ctx, cancel := context.WithTimeout(nav, 90*time.Second)
	defer cancel()
	if err := chromedp.Run(ctx); err != nil {
		log.Fatal(err)
	}

	for _, u := range []string{
		"https://empresa.co.computrabajo.com/AccesControl",
		cfg.URLOfertas,
	} {
		log.Printf("=== %s ===", u)
		if err := chromedp.Run(ctx, chromedp.Navigate(u), chromedp.WaitReady("body", chromedp.ByQuery)); err != nil {
			log.Printf("navegación: %v", err)
			continue
		}
		time.Sleep(2 * time.Second)
		var e struct {
			URL, Titulo, Texto, HTML string
			Iframes                 []string
		}
		script := `(() => ({
			url: location.href,
			titulo: document.title || '',
			texto: (document.body?.innerText || '').slice(0, 2500),
			html: document.body ? document.body.innerHTML.slice(0, 8000) : '',
			iframes: Array.from(document.querySelectorAll('iframe')).map(f => f.src || f.id || '(sin src)').slice(0, 20)
		}))()`
		if err := chromedp.Run(ctx, chromedp.Evaluate(script, &e)); err != nil {
			log.Printf("evaluate: %v", err)
			continue
		}
		fmt.Printf("URL: %s\nTítulo: %s\n", e.URL, e.Titulo)
		fmt.Printf("iframes: %v\n", e.Iframes)
		fmt.Println("---- texto ----")
		fmt.Println(strings.TrimSpace(e.Texto))
		fmt.Println("---- html (recorte) ----")
		fmt.Println(strings.TrimSpace(e.HTML))
		fmt.Println("========================")
	}
}
