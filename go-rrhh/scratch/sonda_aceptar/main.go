package main

// Vuelca el formulario/estructura exacta del botón "Aceptar" de /AccesControl.
//
// Uso: go run ./scratch/sonda_aceptar

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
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
		chromedp.Flag("headless", false), chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true), chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("mute-audio", true), chromedp.Flag("window-position", "-2000,-2000"),
		chromedp.Flag("lang", "es-CO"), chromedp.WindowSize(1366, 860), chromedp.UserDataDir(perfil),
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
	if err := chromedp.Run(ctx, chromedp.Navigate("https://empresa.co.computrabajo.com/AccesControl"), chromedp.WaitReady("body", chromedp.ByQuery)); err != nil {
		log.Fatal(err)
	}
	time.Sleep(2 * time.Second)

	var r struct {
		AceptarHTML  string `json:"aceptar"`
		FormHTML     string `json:"form"`
		RecaptchaDiv string `json:"recaptcha"`
		TokenExiste  bool   `json:"token"`
		Inputs       string `json:"inputs"`
	}
	script := `(() => {
		const q = (sel, root) => (root || document).querySelector(sel);
		const todos = Array.from(document.querySelectorAll('button, input, a, span, div'));
		const txt = todos.find(b => /^\s*aceptar\s*$/i.test((b.value || b.innerText || b.textContent || '').trim()));
		const form = txt ? txt.closest('form') : null;
		const rc = q('.g-recaptcha') || q('[data-sitekey]');
		return {
			aceptar: txt ? txt.outerHTML : '(no encontrado)',
			form: form ? form.outerHTML.slice(0, 3000) : '(sin form)',
			recaptcha: rc ? rc.outerHTML.slice(0, 1000) : '(sin div recaptcha)',
			token: !!q('textarea[name="g-recaptcha-response"]'),
			inputs: form ? Array.from(form.querySelectorAll('input')).map(i => i.outerHTML.slice(0, 200)).join('\n') : ''
		};
	})()`
	if err := chromedp.Run(ctx, chromedp.Evaluate(script, &r)); err != nil {
		log.Fatal(err)
	}
	fmt.Println("=== ACEPTAR ===")
	fmt.Println(r.AceptarHTML)
	fmt.Println("=== FORM ===")
	fmt.Println(r.FormHTML)
	fmt.Println("=== RECAPTCHA DIV ===")
	fmt.Println(r.RecaptchaDiv)
	fmt.Printf("=== token textarea existe: %v ===\n", r.TokenExiste)
	fmt.Println("=== INPUTS DEL FORM ===")
	fmt.Println(r.Inputs)
}
