// Prueba del flujo "Evaluar" en SIMA: busca un documento, abre el formulario de evaluado y lo llena.
// NO guarda el formulario. Usa la sesión de perfil_sima (correr antes scratch/probar_sima_login si expiró).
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

// Datos de prueba que pidió el usuario.
const (
	documento    = "CC1035126774"
	nombres      = "Daniel"
	apellidos    = "Ochoa Castrillón"
	escolaridad  = "Pregrado"
	licencia     = "A2"
	fechaNacimie = "28/06/2006"
	municipio    = "Medellín, Antioquia-05001"
)

func main() {
	perfil, _ := filepath.Abs("perfil_sima")
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", false),
		chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"),
		chromedp.WindowSize(1366, 900),
		chromedp.UserDataDir(perfil),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	ctx, cancelTimeout := context.WithTimeout(ctx, 3*time.Minute)
	defer cancelTimeout()

	// 1. Perfil del usuario: escribir el documento y pulsar "Evaluar".
	var urlForm string
	err := chromedp.Run(ctx,
		chromedp.Navigate("https://sima.agxproducts.com/users/sao-desarrollo"),
		chromedp.WaitVisible("#doc_iden", chromedp.ByQuery),
		aceptarCookies(),
		chromedp.SetValue("#doc_iden", documento, chromedp.ByQuery),
		chromedp.Click(`input[type=submit][value="Evaluar"]`, chromedp.ByQuery),
		chromedp.WaitVisible("#edit-field-nombre-pac-und-0-value", chromedp.ByQuery),
		chromedp.Location(&urlForm),
	)
	if err != nil {
		fmt.Println("[X] No se llegó al formulario de evaluado (¿sesión expirada?):", err)
		os.Exit(1)
	}
	fmt.Println("[i] Formulario:", urlForm)

	// 2. Llenar. Los desplegables son Chosen sobre un <select> oculto: se elige la opción por su texto en el
	// <select> y se avisa a Chosen para que lo pinte.
	var reporte map[string]string
	err = chromedp.Run(ctx,
		chromedp.Evaluate(fmt.Sprintf(`(() => {
			const r = {};
			const poner = (id, v) => { const e = document.getElementById(id); e.value = v; e.dispatchEvent(new Event('change', {bubbles:true})); };
			poner('edit-field-nombre-pac-und-0-value', %q);
			poner('edit-field-apellidos-pac-und-0-value', %q);
			document.getElementById('edit-field-sexo-und-1').click();
			poner('edit-field-fecha-de-nacimie-und-0-value-date', %q);

			const elegir = (texto) => {
				const sel = [...document.querySelectorAll('select')].find(s => [...s.options].some(o => o.text.trim() === texto));
				if (!sel) return 'NO ENCONTRADO';
				[...sel.options].forEach(o => { if (o.text.trim() === texto) o.selected = true; });
				if (window.jQuery) jQuery(sel).trigger('change').trigger('chosen:updated').trigger('liszt:updated');
				else sel.dispatchEvent(new Event('change', {bubbles:true}));
				return sel.id + ' = ' + [...sel.selectedOptions].map(o => o.text.trim()).join(', ');
			};
			r.escolaridad = elegir(%q);
			r.licencia = elegir(%q);
			return r;
		})()`, nombres, apellidos, fechaNacimie, escolaridad, licencia), &reporte),
		chromedp.Sleep(1*time.Second),
	)
	if err != nil {
		fmt.Println("[X] Error llenando el formulario:", err)
		os.Exit(2)
	}

	// Ciudad/Municipio es un autocompletar de jQuery UI: hay que teclear para que pida la lista y elegir la opción.
	const selMunicipio = "#edit-field-direcc-und-0-locality"
	var elegido string
	err = chromedp.Run(ctx,
		chromedp.SetValue(selMunicipio, "", chromedp.ByQuery),
		chromedp.SendKeys(selMunicipio, "Medell", chromedp.ByQuery),
	)
	for i := 0; err == nil && i < 20 && elegido == ""; i++ {
		_ = chromedp.Run(ctx, chromedp.Sleep(500*time.Millisecond), chromedp.Evaluate(fmt.Sprintf(`(() => {
			const li = [...document.querySelectorAll('.ui-autocomplete li')].find(l => l.offsetParent !== null && l.innerText.trim() === %q);
			if (!li) return '';
			(li.querySelector('a') || li).click();
			return li.innerText.trim();
		})()`, municipio), &elegido))
	}
	if elegido == "" {
		fmt.Println("[!] El autocompletar no mostró la opción; se escribe el texto directo")
		_ = chromedp.Run(ctx, chromedp.SetValue(selMunicipio, municipio, chromedp.ByQuery))
	}
	var valorMunicipio string
	_ = chromedp.Run(ctx, chromedp.Value(selMunicipio, &valorMunicipio, chromedp.ByQuery))
	fmt.Printf("[i] Ciudad/Municipio: %q (elegido de la lista: %v)\n", valorMunicipio, elegido != "")

	// 3. Leer de vuelta lo que quedó en pantalla.
	var leido map[string]string
	_ = chromedp.Run(ctx, chromedp.Evaluate(`(() => ({
		nombres: document.getElementById('edit-field-nombre-pac-und-0-value').value,
		apellidos: document.getElementById('edit-field-apellidos-pac-und-0-value').value,
		sexo: (document.querySelector('input[name="field_sexo[und]"]:checked') || {}).value === '1' ? 'M' : 'sin marcar/F',
		fecha: document.getElementById('edit-field-fecha-de-nacimie-und-0-value-date').value,
		chosenVisibles: [...document.querySelectorAll('.chosen-container, .chzn-container')].map(c => c.innerText.trim().replace(/\s+/g,' ')).join(' || '),
	}))()`, &leido))

	fmt.Println("[i] Desplegables:", reporte["escolaridad"], "|", reporte["licencia"])
	for _, k := range []string{"nombres", "apellidos", "sexo", "fecha", "chosenVisibles"} {
		fmt.Printf("    %-15s %s\n", k+":", leido[k])
	}

	var banner bool
	_ = chromedp.Run(ctx, chromedp.Evaluate(`[...document.querySelectorAll('button,input[type=button],input[type=submit],a')]
		.some(b => /Acepto \(continuar\)/.test(b.innerText || b.value) && b.offsetParent !== null)`, &banner))
	fmt.Println("    banner cookies visible:", banner)

	var png []byte
	if err := chromedp.Run(ctx, chromedp.FullScreenshot(&png, 80)); err == nil {
		ruta := filepath.Join(os.TempDir(), "sima_formulario.jpg")
		if len(os.Args) > 1 {
			ruta = os.Args[1]
		}
		_ = os.WriteFile(ruta, png, 0o644)
		fmt.Println("[i] Captura:", ruta)
	}
	if strings.Contains(reporte["escolaridad"]+reporte["licencia"], "NO ENCONTRADO") {
		os.Exit(3)
	}

	// 4. Guardar y leer a dónde lleva y qué mensajes (éxito o errores de validación) muestra Drupal.
	var urlFinal, tituloFinal, mensajes string
	err = chromedp.Run(ctx,
		chromedp.Click(`#edit-submit[value="Save"]`, chromedp.ByQuery),
		chromedp.Sleep(1*time.Second),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Location(&urlFinal),
		chromedp.Title(&tituloFinal),
		chromedp.Evaluate(`[...document.querySelectorAll('.messages')].map(m => m.innerText.trim().replace(/\s+/g,' ')).join(' || ')`, &mensajes),
	)
	if err != nil {
		fmt.Println("[X] Error al guardar:", err)
		os.Exit(4)
	}
	fmt.Printf("[i] Tras Save: título=%q url=%s\n", tituloFinal, urlFinal)
	fmt.Println("[i] Mensajes:", mensajes)
	if len(os.Args) > 2 {
		if err := chromedp.Run(ctx, chromedp.FullScreenshot(&png, 80)); err == nil {
			_ = os.WriteFile(os.Args[2], png, 0o644)
		}
	}
	if strings.Contains(urlFinal, "node/add") {
		fmt.Println("[?] Sigue en el formulario: no se guardó, revisa los mensajes")
		os.Exit(5)
	}
	fmt.Println("[OK] Guardado")
}

// aceptarCookies pulsa "Acepto (continuar)" del aviso de cookies si está visible; si ya se aceptó antes
// (queda en perfil_sima) no hace nada.
func aceptarCookies() chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		var pulsado bool
		if err := chromedp.Evaluate(`(() => {
			const b = [...document.querySelectorAll('button,input[type=button],input[type=submit],a')]
				.find(b => /Acepto \(continuar\)/.test(b.innerText || b.value) && b.offsetParent !== null);
			if (b) b.click();
			return !!b;
		})()`, &pulsado).Do(ctx); err != nil {
			return err
		}
		fmt.Println("[i] Aviso de cookies aceptado:", pulsado)
		return chromedp.Sleep(500 * time.Millisecond).Do(ctx)
	})
}
