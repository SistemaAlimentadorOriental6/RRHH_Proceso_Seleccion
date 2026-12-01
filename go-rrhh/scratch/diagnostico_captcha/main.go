package main

// Diagnóstico del captcha "No soy un robot" de Computrabajo tras el login.
// Usa un perfil Chrome aparte (no toca el perfil del backend) y vuelca el DOM real
// de la página del captcha, el sitekey de reCAPTCHA e intenta marcar la casilla solo.
//
// Uso: go run ./scratch/diagnostico_captcha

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
	if !cfg.ValidarCredenciales() {
		log.Fatal("faltan credenciales de Computrabajo en .env")
	}

	// Perfil aparte para no chocar con el Chrome del backend en ejecución.
	perfil := filepath.Join(cfg.DirectorioRaiz, "perfil_test_captcha")
	cfg.DirectorioPerfilCP = perfil
	_ = os.MkdirAll(perfil, 0755)
	log.Printf("Perfil de prueba: %s", perfil)

	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	opts = append(opts,
		chromedp.Flag("headless", false),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("disable-extensions", true),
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

	ctx, cancel := context.WithTimeout(nav, 3*time.Minute)
	defer cancel()
	if err := chromedp.Run(ctx); err != nil {
		log.Fatal(err)
	}

	log.Printf("Navegando a %s ...", cfg.URLLogin)
	if err := chromedp.Run(ctx, chromedp.Navigate(cfg.URLLogin)); err != nil {
		log.Fatalf("navegación: %v", err)
	}
	if err := chromedp.Run(ctx, chromedp.WaitVisible("#UserName", chromedp.ByID)); err != nil {
		log.Fatalf("formulario #UserName no visible: %v", err)
	}
	log.Print("Formulario de login visible. Rellenando credenciales...")

	err = chromedp.Run(ctx,
		chromedp.SetValue("#UserName", cfg.UsuarioComputrabajo, chromedp.ByID),
		chromedp.SetValue("input[type=password]", cfg.ClaveComputrabajo, chromedp.ByQuery),
		chromedp.Click("input[type=submit], button[type=submit]", chromedp.ByQuery),
	)
	if err != nil {
		log.Fatalf("envío de credenciales: %v", err)
	}
	log.Print("Credenciales enviadas. Esperando la respuesta (login / captcha / ofertas)...")

	// Esperar a que la página se asiente tras el submit y aparezca algo reconocible.
	var estado EstadoCaptcha
	for i := 0; i < 40; i++ {
		time.Sleep(1 * time.Second)
		estado = observar(ctx)
		if estado.URL != "" && (estado.Recaptcha || strings.Contains(estado.Texto, "usuario verificado") ||
			strings.Contains(strings.ToLower(estado.URL), "company/offers") || estado.RetoImg ||
			strings.Contains(estado.Texto, "no soy un robot") || strings.Contains(estado.Texto, "ofertas")) {
			break
		}
	}
	log.Print("Estado tras el login:")
	volcar(estado)

	// Si hay casilla reCAPTCHA visible, intentar marcarla sola.
	if estado.Recaptcha {
		log.Print(">>> Casilla reCAPTCHA detectada. Intentando marcarla automáticamente...")
		if err := marcarCasilla(ctx, estado); err != nil {
			log.Printf("Marcado automático: %v", err)
		}
		time.Sleep(3 * time.Second)
		despues := observar(ctx)
		log.Print("Estado tras intentar marcar la casilla:")
		volcar(despues)
	} else {
		log.Print("No se detectó casilla reCAPTCHA en esta corrida.")
	}
}

type EstadoCaptcha struct {
	URL      string
	Titulo   string
	Recaptcha bool
	Texto    string
	HTML     string
	Sitekey  string
	TokenLen int
	RetoImg  bool
	Boton    string
	Iframes  []string
}

func observar(ctx context.Context) EstadoCaptcha {
	var e EstadoCaptcha
	script := `(() => {
		const iframes = Array.from(document.querySelectorAll('iframe')).map(f => f.src || f.id || '(sin src)');
		const token = document.querySelector('textarea[name="g-recaptcha-response"]');
		const recaptchaAnchor = Array.from(iframes).some(s => s.includes('recaptcha') && s.includes('anchor'));
		const challenge = Array.from(iframes).some(s => s.includes('recaptcha') && (s.includes('bframe') || s.includes('challenge')));
		let sitekey = '';
		const m = (location.href + ' ' + (document.body ? document.body.innerHTML : '')).match(/[?&]k=([A-Za-z0-9_-]{20,})/);
		if (m) sitekey = m[1];
		// Botones que parezcan enviar/continuar
		const boton = Array.from(document.querySelectorAll('input[type=submit], button[type=submit], a.btn, .btn, button, input[type=button]'))
			.map(b => (b.value || b.innerText || b.textContent || '').trim())
			.filter(t => t && t.length < 40).slice(0, 10).join(' | ');
		return {
			url: location.href,
			titulo: document.title,
			recaptcha: recaptchaAnchor,
			texto: (document.body?.innerText || '').slice(0, 1500),
			html: document.body ? document.body.innerHTML.slice(0, 6000) : '',
			sitekey: sitekey,
			tokenLen: token ? token.value.length : -1,
			retoImg: challenge,
			boton: boton,
			iframes: iframes.slice(0, 20)
		};
	})()`
	if err := chromedp.Run(ctx, chromedp.Evaluate(script, &e)); err != nil {
		log.Printf("observar: %v", err)
	}
	return e
}

func volcar(e EstadoCaptcha) {
	fmt.Println("================================")
	fmt.Printf("URL     : %s\n", e.URL)
	fmt.Printf("Título  : %s\n", e.Titulo)
	fmt.Printf("reCAPTCHA visible: %v | reto de imagen: %v\n", e.Recaptcha, e.RetoImg)
	fmt.Printf("sitekey : %s\n", e.Sitekey)
	fmt.Printf("token len: %d\n", e.TokenLen)
	fmt.Printf("botones : %s\n", e.Boton)
	fmt.Printf("iframes : %v\n", e.Iframes)
	fmt.Println("---- texto visible ----")
	fmt.Println(strings.TrimSpace(e.Texto))
	fmt.Println("---- html (recorte) ----")
	fmt.Println(strings.TrimSpace(e.HTML))
	fmt.Println("================================")
}

// marcarCasilla hace un clic real del ratón sobre la casilla de reCAPTCHA.
// La casilla vive en un iframe cross-origin (google.com/recaptcha), así que se usa
// la coordenada absoluta del iframe + el offset interno del checkbox.
func marcarCasilla(ctx context.Context, e EstadoCaptcha) error {
	var pos struct {
		Ok      bool    `json:"ok"`
		X       float64 `json:"x"`
		Y       float64 `json:"y"`
		IframeX float64 `json:"iframeX"`
		IframeY float64 `json:"iframeY"`
		IframeW float64 `json:"iframeW"`
		IframeH float64 `json:"iframeH"`
	}
	script := `(() => {
		const f = Array.from(document.querySelectorAll('iframe')).find(f =>
			(f.src || '').includes('recaptcha') && (f.src || '').includes('anchor'));
		if (!f) return { ok: false };
		const r = f.getBoundingClientRect();
		// Dentro del anchor de reCAPTCHA v2 la casilla está arriba a la izquierda, ~24x24 px
		// desde el borde; el área clicable real ocupa el tercio izquierdo.
		const cx = r.left + 24;
		const cy = r.top + r.height / 2;
		return { ok: r.width > 0 && r.height > 0, x: cx, y: cy,
			iframeX: r.left, iframeY: r.top, iframeW: r.width, iframeH: r.height };
	})()`
	if err := chromedp.Run(ctx, chromedp.Evaluate(script, &pos)); err != nil {
		return err
	}
	if !pos.Ok {
		return fmt.Errorf("no se encontró el iframe del ancla de reCAPTCHA")
	}
	log.Printf("Casilla en (%v, %v); iframe (%v,%v %vx%v)", pos.X, pos.Y, pos.IframeX, pos.IframeY, pos.IframeW, pos.IframeH)
	return chromedp.Run(ctx, chromedp.MouseClickXY(pos.X, pos.Y))
}
