package main

// Prueba de extremo a extremo de la verificación automática de Computrabajo:
// login → /AccesControl → marcar casilla reCAPTCHA → pulsar Aceptar → observar redirección.
// Replica la lógica de agentes.intentarVerificacionAutomatica para validarla en vivo.
//
// Uso: go run ./scratch/prueba_auto_captcha

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/cdproto/network"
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
		chromedp.Flag("headless", false), chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true), chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("mute-audio", true), chromedp.Flag("window-position", "-2000,-2000"),
		chromedp.Flag("lang", "es-CO"), chromedp.WindowSize(1366, 860), chromedp.UserDataDir(perfil),
	)
	alloc, stopAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer stopAlloc()
	nav, cerrar := chromedp.NewContext(alloc)
	defer cerrar()
	ctx, cancel := context.WithTimeout(nav, 3*time.Minute)
	defer cancel()
	if err := chromedp.Run(ctx); err != nil {
		log.Fatal(err)
	}

	// Sesión limpia: borrar cookies para evitar el bucle de redirecciones de sesiones viejas.
	_ = chromedp.Run(ctx, network.ClearBrowserCookies())

	// 1) Login.
	log.Print("Login...")
	if err := chromedp.Run(ctx, chromedp.Navigate(cfg.URLLogin), chromedp.WaitVisible("#UserName", chromedp.ByID)); err != nil {
		log.Fatalf("login form: %v", err)
	}
	if err := chromedp.Run(ctx,
		chromedp.SetValue("#UserName", cfg.UsuarioComputrabajo, chromedp.ByID),
		chromedp.SetValue("input[type=password]", cfg.ClaveComputrabajo, chromedp.ByQuery),
		chromedp.Click("input[type=submit], button[type=submit]", chromedp.ByQuery),
	); err != nil {
		log.Fatalf("submit: %v", err)
	}
	time.Sleep(3 * time.Second)
	var url string
	_ = chromedp.Run(ctx, chromedp.Location(&url))
	log.Printf("Tras login: %s", url)

	// 2) Ir a la página del captcha.
	log.Print("Navegando a /AccesControl...")
	if err := chromedp.Run(ctx, chromedp.Navigate(cfg.URLBase+"/AccesControl"), chromedp.WaitReady("body", chromedp.ByQuery)); err != nil {
		log.Fatalf("AccesControl: %v", err)
	}
	time.Sleep(2 * time.Second)
	_ = chromedp.Run(ctx, chromedp.Location(&url))
	log.Printf("En: %s", url)

	// 3) Marcar la casilla (mismo script/coordenadas de producción).
	var casilla struct {
		Ok bool    `json:"ok"`
		X  float64 `json:"x"`
		Y  float64 `json:"y"`
	}
	localizar := `(() => {
		const f = Array.from(document.querySelectorAll('iframe')).find(f =>
			(f.src || '').includes('recaptcha') && (f.src || '').includes('anchor') &&
			!(f.src || '').includes('size=invisible'));
		if (!f) return { ok: false };
		const r = f.getBoundingClientRect();
		if (!(r.width > 0 && r.height > 0)) return { ok: false };
		return { ok: true, x: r.left + 28, y: r.top + r.height / 2 };
	})()`
	if err := chromedp.Run(ctx, chromedp.Evaluate(localizar, &casilla)); err != nil || !casilla.Ok {
		log.Fatalf("no se localizó la casilla: %v", err)
	}
	log.Printf("Clic en casilla (%v, %v)...", casilla.X, casilla.Y)
	if err := chromedp.Run(ctx, chromedp.MouseClickXY(casilla.X, casilla.Y)); err != nil {
		log.Fatalf("clic casilla: %v", err)
	}

	// 4) Esperar token.
	var token int
	plazo := time.Now().Add(15 * time.Second)
	for time.Now().Before(plazo) {
		_ = chromedp.Run(ctx, chromedp.Evaluate(`(function(){var t=document.querySelector('textarea[name="g-recaptcha-response"]');return t?t.value.length:-1})()`, &token))
		if token > 0 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	log.Printf("token tras clic: %d", token)
	if token <= 0 {
		log.Print(">>> Sin token: Google mostró el reto de imágenes o rechazó el clic (flujo manual necesario).")
		return
	}

	// 5) Pulsar Aceptar.
	var aceptar struct {
		Ok bool    `json:"ok"`
		X  float64 `json:"x"`
		Y  float64 `json:"y"`
	}
	buscar := `(() => {
		const el = Array.from(document.querySelectorAll('button, input[type=submit], input[type=button], a')).find(e =>
			/^\s*aceptar\s*$/i.test((e.value || e.innerText || e.textContent || '').trim()) &&
			e.getClientRects().length > 0);
		if (!el) return { ok: false };
		const r = el.getBoundingClientRect();
		if (!(r.width > 0 && r.height > 0)) return { ok: false };
		return { ok: true, x: r.left + r.width / 2, y: r.top + r.height / 2 };
	})()`
	if err := chromedp.Run(ctx, chromedp.Evaluate(buscar, &aceptar)); err != nil || !aceptar.Ok {
		log.Fatalf("no se localizó Aceptar: %v", err)
	}
	log.Printf("Clic en Aceptar (%v, %v)...", aceptar.X, aceptar.Y)
	if err := chromedp.Run(ctx, chromedp.MouseClickXY(aceptar.X, aceptar.Y)); err != nil {
		log.Fatalf("clic Aceptar: %v", err)
	}

	// 6) Observar a dónde redirige.
	for i := 0; i < 20; i++ {
		time.Sleep(1 * time.Second)
		_ = chromedp.Run(ctx, chromedp.Location(&url))
		fmt.Printf("[%ds] URL: %s\n", i+1, url)
		if !strings.Contains(strings.ToLower(url), "accescontrol") {
			break
		}
	}
	log.Printf("Resultado final: %s", url)
}
