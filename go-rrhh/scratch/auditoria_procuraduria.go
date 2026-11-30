//go:build ignore

// Mide la pregunta de seguridad de la Procuraduría: qué fracción sabe responder el sistema y cuánto
// tarda cada refresco. Uso desde go-rrhh: go run scratch/auditoria_procuraduria.go
package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/chromedp/chromedp"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
)

func main() {
	cfg, _ := configuracion.Cargar()
	res := agentes.NuevoResolvedorPreguntas()
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.Flag("headless", true), chromedp.Flag("no-sandbox", true), chromedp.Flag("disable-gpu", true))
	alloc, c1 := chromedp.NewExecAllocator(context.Background(), opts...)
	defer c1()
	ctx, c2 := chromedp.NewContext(alloc, chromedp.WithErrorf(func(string, ...any) {}))
	defer c2()
	ctx, c3 := context.WithTimeout(ctx, 150*time.Second)
	defer c3()
	t := time.Now()
	if err := chromedp.Run(ctx, chromedp.Navigate(cfg.URLProcuraduria), chromedp.WaitVisible("#ddlTipoID", chromedp.ByID),
		chromedp.SetValue("#ddlTipoID", "1", chromedp.ByID), chromedp.SetValue("#txtNumID", "1234567899", chromedp.ByID)); err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("carga del formulario: %.1fs\n", time.Since(t).Seconds())
	conocidas, total := 0, 0
	var refrescos []float64
	vistas := map[string]int{}
	for i := 0; i < 25; i++ {
		var q string
		_ = chromedp.Run(ctx, chromedp.Text("#lblPregunta", &q, chromedp.ByID))
		total++
		_, ok := res.Resolver(q, "1234567899", "PRUEBA PRUEBA")
		if ok {
			conocidas++
		}
		clave := strings.Join(strings.Fields(q), " ")
		if len(clave) > 70 {
			clave = clave[:70]
		}
		if !ok {
			vistas[clave]++
		}
		t := time.Now()
		_ = chromedp.Run(ctx, chromedp.Click("#ImageButton1", chromedp.ByID))
		cambio := false
		for time.Since(t) < 6*time.Second {
			var n string
			_ = chromedp.Run(ctx, chromedp.Text("#lblPregunta", &n, chromedp.ByID))
			if n != q {
				cambio = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if cambio {
			refrescos = append(refrescos, time.Since(t).Seconds())
		}
	}
	sort.Float64s(refrescos)
	fmt.Printf("preguntas conocidas: %d de %d (%.0f%%)\n", conocidas, total, 100*float64(conocidas)/float64(total))
	if len(refrescos) > 0 {
		fmt.Printf("refresco de pregunta: mediana %.2fs, máx %.2fs (%d cambios)\n", refrescos[len(refrescos)/2], refrescos[len(refrescos)-1], len(refrescos))
	}
	for k, v := range vistas {
		fmt.Printf("  NO sabe responder (%dx): %q\n", v, k)
	}
}
