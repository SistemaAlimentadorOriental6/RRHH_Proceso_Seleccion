//go:build windows

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
	"go-rrhh/configuracion"
)

func main() {
	destino := flag.String("salida", "diagnosticos", "Directorio local para las capturas")
	flag.Parse()
	cfg, err := configuracion.Cargar()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.UsuarioComputrabajo == "" || cfg.ClaveComputrabajo == "" {
		log.Fatal("Faltan credenciales")
	}
	carpeta := filepath.Join(*destino, time.Now().Format("20060102-150405"))
	if err = os.MkdirAll(carpeta, 0700); err != nil {
		log.Fatal(err)
	}
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.Flag("headless", false), chromedp.Flag("window-position", "-2000,100"), chromedp.WindowSize(1100, 800))
	alloc, stopAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer stopAlloc()
	nav, cerrar := chromedp.NewContext(alloc)
	defer cerrar()
	ctx, cancel := context.WithTimeout(nav, 90*time.Second)
	defer cancel()
	if err = chromedp.Run(ctx); err != nil {
		log.Fatal(err)
	}
	var grupo sync.WaitGroup
	grupo.Add(1)
	inicio := time.Now()
	go func() {
		defer grupo.Done()
		reloj := time.NewTicker(time.Second)
		defer reloj.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-reloj.C:
				var imagen []byte
				imagen, err := capturaVentana(chromedp.FromContext(nav).Browser.Process().Pid)
				if err != nil {
					if ctx.Err() == nil {
						log.Printf("Captura omitida: %v", err)
					}
					continue
				}
				nombre := fmt.Sprintf("%06d-ms.png", time.Since(inicio).Milliseconds())
				if err = os.WriteFile(filepath.Join(carpeta, nombre), imagen, 0600); err != nil {
					log.Print(err)
					cancel()
					return
				}
			}
		}
	}()
	log.Printf("Abriendo acceso. Capturas: %s", carpeta)
	err = chromedp.Run(ctx, chromedp.Navigate(cfg.URLLogin), chromedp.WaitVisible("#UserName"))
	if err == nil {
		log.Print("Formulario encontrado")
		// Ocultar ambos valores antes de rellenar el formulario.
		err = chromedp.Run(ctx, chromedp.Evaluate(`document.querySelectorAll('input').forEach(e=>e.style.setProperty('-webkit-text-security','disc','important'))`, nil), chromedp.SetValue("#UserName", cfg.UsuarioComputrabajo), chromedp.SetValue("input[type=password]", cfg.ClaveComputrabajo), chromedp.Click("input[type=submit], button[type=submit]", chromedp.ByQuery))
		if err == nil {
			log.Print("Formulario enviado")
			err = chromedp.Run(ctx, chromedp.WaitVisible("a[href*='Logout' i], a[href*='CvList' i], a[href*='/Company/Offers' i]", chromedp.ByQuery))
		}
	}
	cancel()
	grupo.Wait()
	if err != nil {
		log.Fatalf("Acceso sin confirmar: %v", err)
	}
	log.Print("Panel confirmado")
}
