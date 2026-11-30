//go:build ignore

// Audita los portales que scrapea el sistema. Uso desde go-rrhh:
//
//	go run scratch/auditoria_scraping.go probe     # tiempos de carga y peso por portal
//	go run scratch/auditoria_scraping.go agentes   # cronometra cada agente con la cédula de prueba
package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
)

const cedulaPrueba = "1234567899"

type portal struct{ nombre, url, listo string }

func main() {
	cfg, err := configuracion.Cargar()
	if err != nil {
		fmt.Println("config:", err)
		os.Exit(1)
	}
	switch os.Args[1] {
	case "probe":
		for _, p := range filtrar([]portal{
			{"ADRES", cfg.URLAdres, "#txtNumDoc"},
			{"OFAC", cfg.URLOfac, "#ctl00_MainContent_txtID"},
			{"PROCURADURIA", cfg.URLProcuraduria, "#ddlTipoID"},
			{"SIMIT", cfg.URLSimit, "#txtBusqueda"},
		}) {
			probar(p)
		}
	case "agentes":
		cronometrar(cfg)
	}
}

func probar(p portal) {
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts, chromedp.Flag("headless", true), chromedp.Flag("disable-gpu", true), chromedp.Flag("no-sandbox", true),
		chromedp.Flag("ignore-certificate-errors", true), chromedp.WindowSize(1366, 900))
	alloc, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, cancel2 := chromedp.NewContext(alloc)
	defer cancel2()
	ctx, cancel3 := context.WithTimeout(ctx, 100*time.Second)
	defer cancel3()

	var mu sync.Mutex
	tipo := map[network.RequestID]string{}
	bytes := map[string]int64{}
	cuenta := map[string]int{}
	ids := map[network.RequestID]bool{}
	urls := map[network.RequestID]string{}
	hostB := map[string]int64{}
	hostN := map[string]int{}
	var t0 time.Time
	var tDOM, tLoad time.Duration
	chromedp.ListenTarget(ctx, func(ev any) {
		mu.Lock()
		defer mu.Unlock()
		switch e := ev.(type) {
		case *network.EventRequestWillBeSent:
			tipo[e.RequestID] = string(e.Type)
			ids[e.RequestID] = true
			urls[e.RequestID] = e.Request.URL
		case *network.EventLoadingFinished:
			t := tipo[e.RequestID]
			if t == "" {
				t = "?"
			}
			bytes[t] += int64(e.EncodedDataLength)
			if u := urls[e.RequestID]; u != "" {
				h := strings.SplitN(strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://"), "/", 2)[0]
				hostB[h] += int64(e.EncodedDataLength)
				hostN[h]++
			}
			cuenta[t]++
		case *page.EventDomContentEventFired:
			tDOM = time.Since(t0)
		case *page.EventLoadEventFired:
			tLoad = time.Since(t0)
		}
	})
	if err := chromedp.Run(ctx, network.Enable()); err != nil {
		fmt.Printf("[%s] no arrancó Chrome: %v\n", p.nombre, err)
		return
	}
	if os.Getenv("BLOQUEAR") != "" {
		_ = chromedp.Run(ctx, network.SetBlockedURLs().WithURLPatterns([]*network.BlockPattern{
			{URLPattern: "*://*.googletagmanager.com:*/*", Block: true}, {URLPattern: "*://*.google-analytics.com:*/*", Block: true},
			{URLPattern: "*://*.doubleclick.net:*/*", Block: true}, {URLPattern: "*://*.googleadservices.com:*/*", Block: true},
			{URLPattern: "*://*.facebook.net:*/*", Block: true}, {URLPattern: "*://cdn.paymentez.com:*/*", Block: true},
			{URLPattern: "*://static.placetopay.com:*/*", Block: true}, {URLPattern: "*://*.insuit.net:*/*", Block: true},
		}))
	}
	t0 = time.Now()
	var tForm time.Duration
	var snapForm map[string]int64
	var reqForm int
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(c context.Context) error {
		_, _, errTxt, _, err := page.Navigate(p.url).Do(c)
		if err != nil {
			return err
		}
		if errTxt != "" {
			return fmt.Errorf("%s", errTxt)
		}
		return nil
	}))
	if err != nil {
		fmt.Printf("[%s] navegación falló: %v\n", p.nombre, err)
		return
	}
	tNav := time.Since(t0)
	for time.Since(t0) < 90*time.Second {
		var visible bool
		cctx, cc := context.WithTimeout(ctx, 3*time.Second)
		_ = chromedp.Run(cctx, chromedp.Evaluate(fmt.Sprintf(`!!document.querySelector(%q)`, p.listo), &visible))
		cc()
		if visible && tForm == 0 {
			tForm = time.Since(t0)
			mu.Lock()
			snapForm = map[string]int64{}
			for k, v := range bytes {
				snapForm[k] = v
			}
			reqForm = len(ids)
			mu.Unlock()
		}
		mu.Lock()
		cargado := tLoad > 0
		mu.Unlock()
		if cargado && tForm > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(1500 * time.Millisecond) // deja terminar lo que falte tras load
	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("\n[%s] navegación confirmada %.1fs | formulario visible %.1fs | DOMContentLoaded %.1fs | load %s\n",
		p.nombre, tNav.Seconds(), tForm.Seconds(), tDOM.Seconds(), segundos(tLoad))
	var ks []string
	var total, totalForm int64
	for k := range bytes {
		ks = append(ks, k)
		total += bytes[k]
	}
	for _, v := range snapForm {
		totalForm += v
	}
	sort.Strings(ks)
	var partes []string
	for _, k := range ks {
		partes = append(partes, fmt.Sprintf("%s %d (%dKB)", k, cuenta[k], bytes[k]/1024))
	}
	fmt.Printf("    peticiones totales %d (%d hasta ver el formulario); descargado %dKB (%dKB hasta el formulario)\n    por tipo: %s\n",
		len(ids), reqForm, total/1024, totalForm/1024, strings.Join(partes, ", "))
	if os.Getenv("HOSTS") != "" {
		var hs []string
		for h := range hostB {
			hs = append(hs, h)
		}
		sort.Slice(hs, func(i, j int) bool { return hostN[hs[i]] > hostN[hs[j]] })
		for _, h := range hs {
			fmt.Printf("      %-45s %3d peticiones %6dKB\n", h, hostN[h], hostB[h]/1024)
		}
	}
	prescindible := bytes["Image"] + bytes["Font"] + bytes["Media"]
	fmt.Printf("    imágenes+fuentes+media: %dKB (%.0f%% del peso)\n", prescindible/1024, 100*float64(prescindible)/float64(max(total, 1)))
}

func segundos(d time.Duration) string {
	if d == 0 {
		return "no disparó en 90s"
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func cronometrar(cfg *configuracion.Configuracion) {
	ctx := context.Background()
	ejecutar := func(nombre string, n int, f func() string) {
		for i := 1; i <= n; i++ {
			t := time.Now()
			r := f()
			fmt.Printf("[%s #%d] %.1fs → %s\n", nombre, i, time.Since(t).Seconds(), r)
		}
	}
	quien := os.Args[2:]
	quiere := func(n string) bool {
		if len(quien) == 0 {
			return true
		}
		for _, q := range quien {
			if strings.EqualFold(q, n) {
				return true
			}
		}
		return false
	}
	if quiere("simit") {
		a := agentes.NuevoAgenteSimit(cfg)
		defer a.Cerrar()
		ejecutar("SIMIT", 2, func() string {
			r, err := a.ConsultarCedula(ctx, cedulaPrueba)
			if err != nil {
				return "ERROR " + err.Error()
			}
			return fmt.Sprintf("%s deuda=%s", r.Estado, r.TotalDeuda)
		})
	}
	if quiere("ofac") {
		a := agentes.NuevoAgenteOfac(cfg)
		defer a.Cerrar()
		ejecutar("OFAC", 2, func() string {
			r, err := a.ConsultarCedula(ctx, cedulaPrueba, "")
			if err != nil {
				return "ERROR " + err.Error()
			}
			return r.Estado
		})
	}
	if quiere("procuraduria") {
		a := agentes.NuevoAgenteProcuraduria(cfg)
		defer a.Cerrar()
		ejecutar("PROCURADURIA", 2, func() string {
			r, err := a.ConsultarCedula(ctx, cedulaPrueba, "PRUEBA PRUEBA")
			if err != nil {
				return "ERROR " + err.Error()
			}
			return r.Estado
		})
	}
	if quiere("adres") {
		a := agentes.NuevoAgenteAdres(cfg)
		defer a.Cerrar()
		ejecutar("ADRES", 2, func() string {
			r, err := a.ConsultarCedula(ctx, cedulaPrueba)
			if err != nil {
				return "ERROR " + err.Error()
			}
			return fmt.Sprintf("%s eps=%s", r.Estado, r.EPS)
		})
	}
	if quiere("runt") {
		a := agentes.NuevoAgenteRunt(cfg)
		ejecutar("RUNT", 2, func() string {
			r, err := a.ConsultarCedulaConApellido(ctx, cedulaPrueba, "GOMEZ")
			if err != nil {
				return "ERROR " + err.Error()
			}
			return fmt.Sprintf("inscrito=%t estado=%s", r.Inscrito, r.EstadoPersona)
		})
	}
}

func filtrar(ps []portal) []portal {
	if len(os.Args) < 3 {
		return ps
	}
	var r []portal
	for _, p := range ps {
		if strings.EqualFold(p.nombre, os.Args[2]) {
			r = append(r, p)
		}
	}
	return r
}
