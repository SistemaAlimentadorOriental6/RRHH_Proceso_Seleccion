// Prueba de inicio de sesión en SIMA. Solo entra y reporta; no extrae datos.
// Credenciales: variables de entorno SIMA_USUARIO y SIMA_CLAVE (no se guardan ni se imprimen).
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

const urlSima = "https://sima.agxproducts.com/user"

func main() {
	usuario, clave := os.Getenv("SIMA_USUARIO"), os.Getenv("SIMA_CLAVE")
	if usuario == "" || clave == "" {
		fmt.Println("[X] Falta SIMA_USUARIO o SIMA_CLAVE en el entorno")
		os.Exit(1)
	}

	perfil, _ := filepath.Abs("perfil_sima")
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", false),
		chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"),
		chromedp.WindowSize(1366, 900),
		// Igual que perfil_adres: la sesión (cookie de Drupal) queda guardada entre corridas.
		chromedp.UserDataDir(perfil),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	ctx, cancelTimeout := context.WithTimeout(ctx, 3*time.Minute)
	defer cancelTimeout()

	var titulo, urlInicial, textoInicial string
	err := chromedp.Run(ctx,
		chromedp.Navigate(urlSima),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(2*time.Second),
		chromedp.Title(&titulo),
		chromedp.Location(&urlInicial),
		chromedp.Text("body", &textoInicial, chromedp.ByQuery),
	)
	if err != nil {
		fmt.Println("[X] No se pudo abrir la página:", err)
		os.Exit(1)
	}
	// Drupal titula "Access denied" la portada para anónimos; no es un bloqueo, el login está en la misma página.
	fmt.Printf("[i] Página inicial: título=%q url=%s\n", titulo, urlInicial)

	// Busca el campo de usuario y el de clave por tipo o nombre común.
	var camposLogin int
	err = chromedp.Run(ctx,
		chromedp.Evaluate(`document.querySelectorAll('input[type=password]').length`, &camposLogin),
	)
	if err == nil && camposLogin == 0 && !strings.Contains(textoInicial, "Access denied") {
		fmt.Println("[OK] Ya había sesión abierta en perfil_sima")
		listarEnlaces(ctx)
		return
	}
	if err != nil || camposLogin == 0 {
		fmt.Println("[X] No se encontró formulario de inicio de sesión en la página")
		os.Exit(3)
	}

	var urlFinal, tituloFinal, textoFinal string
	var clavePresente bool
	err = chromedp.Run(ctx,
		chromedp.Evaluate(fmt.Sprintf(`(() => {
			const pass = document.querySelector('input[type=password]');
			const form = pass.form;
			const user = (form ? form.querySelector('input[type=text],input[type=email],input:not([type])') : null)
				|| document.querySelector('input[type=text],input[type=email]');
			user.focus(); user.value = %q; user.dispatchEvent(new Event('input', {bubbles:true}));
			pass.focus(); pass.value = %q; pass.dispatchEvent(new Event('input', {bubbles:true}));
			const boton = (form ? form.querySelector('input[type=submit],button[type=submit],button') : null);
			if (boton) boton.click(); else if (form) form.submit();
			return true;
		})()`, usuario, clave), &clavePresente),
		chromedp.Sleep(6*time.Second),
		chromedp.Location(&urlFinal),
		chromedp.Title(&tituloFinal),
		chromedp.Text("body", &textoFinal, chromedp.ByQuery),
	)
	if err != nil {
		fmt.Println("[X] Error al enviar el formulario:", err)
		os.Exit(4)
	}

	// Un sitio que rechaza la clave suele mostrar un mensaje de error y dejar el campo de clave.
	var pasosLogin int
	_ = chromedp.Run(ctx, chromedp.Evaluate(`document.querySelectorAll('input[type=password]').length`, &pasosLogin))
	fmt.Printf("[i] Después de enviar: título=%q url=%s\n", tituloFinal, urlFinal)
	fmt.Printf("[i] Campos de clave aún visibles: %d\n", pasosLogin)
	resumen := textoFinal
	if len(resumen) > 400 {
		resumen = resumen[:400]
	}
	fmt.Printf("[i] Texto de la página (inicio): %s\n", strings.ReplaceAll(resumen, "\n", " "))
	if pasosLogin == 0 {
		fmt.Println("[OK] Parece que el inicio de sesión funcionó (ya no aparece el campo de clave)")
		listarEnlaces(ctx)
	} else {
		fmt.Println("[?] Sigue el formulario de clave: revisa el texto de arriba para ver el motivo")
	}
}

// listarEnlaces imprime los enlaces internos de la página para saber qué secciones hay para extraer.
func listarEnlaces(ctx context.Context) {
	var enlaces []string
	_ = chromedp.Run(ctx, chromedp.Evaluate(`[...new Set([...document.querySelectorAll('a[href]')]
		.filter(a => a.host === location.host && a.innerText.trim())
		.map(a => a.innerText.trim().replace(/\s+/g,' ') + ' -> ' + a.pathname + a.search))]`, &enlaces))
	fmt.Printf("[i] %d enlaces internos:\n", len(enlaces))
	for _, e := range enlaces {
		fmt.Println("    ", e)
	}
	// Opcional: `go run ./scratch/probar_sima_login /eval-list` vuelca las tablas de esa sección.
	if len(os.Args) > 1 {
		var filas [][]string
		err := chromedp.Run(ctx,
			chromedp.Navigate("https://sima.agxproducts.com"+os.Args[1]),
			chromedp.WaitReady("body", chromedp.ByQuery),
			chromedp.Evaluate(`[...document.querySelectorAll('table tr')]
				.map(tr => [...tr.cells].map(c => c.innerText.trim().replace(/\s+/g,' ')))
				.filter(f => f.some(Boolean))`, &filas),
		)
		if err != nil {
			fmt.Println("[X] No se pudo leer", os.Args[1], err)
			return
		}
		fmt.Printf("[i] %s: %d filas de tabla\n", os.Args[1], len(filas))
		for _, f := range filas {
			fmt.Println("    ", strings.Join(f, " | "))
		}
	}
}
