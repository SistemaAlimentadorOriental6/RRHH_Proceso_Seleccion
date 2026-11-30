// Lista las opciones de los desplegables del formulario de evaluado de SIMA y prueba el autocompletar de municipio.
// No guarda nada. Usa la sesión de perfil_sima.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/chromedp"
)

func main() {
	perfil, _ := filepath.Abs("perfil_sima")
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", false),
		chromedp.WindowSize(1366, 900),
		chromedp.UserDataDir(perfil),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	ctx, cancelTimeout := context.WithTimeout(ctx, 2*time.Minute)
	defer cancelTimeout()

	var opciones map[string][]string
	var lista []string
	err := chromedp.Run(ctx,
		chromedp.Navigate("https://sima.agxproducts.com/node/add/tipo-evaluado?doc_iden=CC1&Items%5B0%5D=760&auto=Evaluar"),
		chromedp.WaitVisible("#edit-field-nombre-pac-und-0-value", chromedp.ByQuery),
		chromedp.Evaluate(`Object.fromEntries([...document.querySelectorAll('select')].map(s => [s.id, [...s.options].map(o => o.value + '=' + o.text.trim())]))`, &opciones),
		chromedp.SendKeys("#edit-field-direcc-und-0-locality", "Medell", chromedp.ByQuery),
		chromedp.Sleep(4*time.Second),
		chromedp.Evaluate(`[...document.querySelectorAll('.ui-autocomplete li')].map(l => l.innerText.trim() + ' visible=' + (l.getClientRects().length > 0))`, &lista),
	)
	if err != nil {
		fmt.Println("[X]", err)
		os.Exit(1)
	}
	for _, id := range []string{"edit-field-escolaridad-und", "edit-field-categoria-licencia-cond-und", "edit-field-estado-civil-und"} {
		fmt.Println(id, opciones[id])
	}
	fmt.Println("autocompletar:", lista)
}
