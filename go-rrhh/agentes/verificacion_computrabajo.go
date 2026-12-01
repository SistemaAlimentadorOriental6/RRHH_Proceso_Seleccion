package agentes

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// intentarVerificacionAutomatica intenta resolver la casilla «No soy un robot» de /AccesControl sin ayuda
// humana: marca la casilla de reCAPTCHA con un clic real del ratón (Input.dispatchMouseEvent →
// isTrusted=true) y, si Google emite el token, pulsa «Aceptar». Devuelve true solo si completó el paso.
// Si Google muestra el reto de imágenes o no hay token, devuelve false para que siga el flujo manual.
func (a *AgenteComputrabajo) intentarVerificacionAutomatica(ses context.Context) bool {
	// 1) Localizar la casilla dentro del iframe del ancla de reCAPTCHA (cross-origin, por eso se
	// hace clic por coordenadas y no por selector).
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
	ctx, cancel := context.WithTimeout(ses, 25*time.Second)
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Evaluate(localizar, &casilla)); err != nil || !casilla.Ok {
		return false
	}
	if err := chromedp.Run(ctx, chromedp.MouseClickXY(casilla.X, casilla.Y)); err != nil {
		return false
	}

	// 2) Esperar a que Google emita el token (casilla marcada sin reto) o a que venza el plazo.
	plazo := time.Now().Add(15 * time.Second)
	var token int
	for time.Now().Before(plazo) {
		_ = chromedp.Run(ctx,
			chromedp.Evaluate(`(function(){var t=document.querySelector('textarea[name="g-recaptcha-response"]');return t?t.value.length:-1})()`, &token),
		)
		if token > 0 {
			break
		}
		if !dormir(ctx, 500*time.Millisecond) {
			return false
		}
	}
	if token <= 0 {
		// Sin token: Google mostró el reto de imágenes o rechazó el clic.
		return false
	}

	// 3) Pulsar «Aceptar» para que la página envíe el token y continúe.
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
		return false
	}
	return chromedp.Run(ctx, chromedp.MouseClickXY(aceptar.X, aceptar.Y)) == nil
}

// esperarPanel observa la misma pestaña incluso cuando Aceptar reemplaza el documento.
// login solo se devuelve cuando el formulario normal está listo para recibir credenciales.
func (a *AgenteComputrabajo) esperarPanel(ses context.Context, admitirLogin bool) (login bool, err error) {
	defer func() { a.invalidarSiErrorPortal(err) }()
	destino, err := url.Parse(a.cfg.URLOfertas)
	if err != nil || destino.Host == "" {
		return false, fmt.Errorf("URL de ofertas inválida")
	}
	script := `(() => {
		const p = ` + scriptEstadoPagina + `;
		const destino = new URL(` + literalJS(destino.String()) + `);
		const ruta = u => u.pathname.toLowerCase().replace(/\/+$/, '');
		const esOfertas = u => u.origin === destino.origin && ruta(u) === ruta(destino);
		const visible = e => e && e.getClientRects().length > 0 && getComputedStyle(e).visibility !== 'hidden';
		const texto = (document.body?.innerText || '').toLowerCase();
		const casilla = 'iframe[src*="recaptcha"][src*="anchor"]:not([src*="size=invisible"])';
		const manual = Array.from(document.querySelectorAll(casilla)).some(visible) ||
			texto.includes('usuario verificado y no un robot');
		const enlace = Array.from(document.links).some(a => visible(a) && esOfertas(new URL(a.href, location.href)));
		const listado = Array.from(document.querySelectorAll('article.listacheckbox,h1,h2,h3')).some(e =>
			visible(e) && (e.matches('article.listacheckbox') || /ofertas|vacantes/i.test(e.innerText)));
		return {...p, manual, enlace, panel: esOfertas(location) && (listado || enlace || /(?:no tienes|no hay) ofertas/.test(texto)),
			formulario: visible(document.querySelector('#UserName'))};
	})()`
	limite := time.Now().Add(20 * time.Second)
	espera := a.ritmo.EsperaVerificacion
	if espera <= 0 {
		espera = 5 * time.Minute
	}
	var asistida, redirigida, intentoAuto bool
	defer func() { // resuelta, vencida o cancelada: ya no se espera a nadie
		if asistida && a.alVerificacion != nil {
			a.alVerificacion(false)
		}
	}()
	for {
		if err := ses.Err(); err != nil {
			return false, err
		}
		if err := a.cortacircuitos.Permitir(); err != nil {
			return false, permanente(err)
		}
		if time.Now().After(limite) {
			if asistida {
				err := a.cortacircuitos.EvaluarPagina(EstadoPagina{ElementosDesafio: []string{fmt.Sprintf("verificación manual pendiente tras %s de espera", espera)}})
				return false, permanente(err)
			}
			return false, permanente(errors.New("Computrabajo no confirmó el panel de ofertas en 20 segundos; revise el acceso de la cuenta"))
		}
		var p struct {
			URL, Titulo                       string
			Elementos                         []string
			Manual, Enlace, Panel, Formulario bool
		}
		lectura, cancelar := context.WithDeadline(ses, limite)
		err := chromedp.Run(lectura, chromedp.Evaluate(script, &p))
		cancelar()
		if err == nil {
			actual, err := url.Parse(p.URL)
			if err != nil {
				return false, err
			}
			local := actual.Scheme == destino.Scheme && strings.EqualFold(actual.Host, destino.Host)
			estado := EstadoPagina{URL: p.URL, Titulo: p.Titulo, ElementosDesafio: p.Elementos}
			if local && p.Manual && !strings.Contains(strings.ToLower(actual.Path), "account/used") {
				// Antes de pedir ayuda humana, intentar resolver la casilla sin nadie.
				if !intentoAuto && a.ritmo.CaptchaAutomatico {
					intentoAuto = true
					if a.intentarVerificacionAutomatica(ses) {
						fmt.Printf("[+] Computrabajo (%s): verificación «No soy un robot» completada automáticamente.\n", filepath.Base(a.cfg.DirectorioPerfilCP))
						continue
					}
					fmt.Printf("[!] Computrabajo (%s): la casilla automática no bastó (reto de imagen o sin token); sigue el flujo manual.\n", filepath.Base(a.cfg.DirectorioPerfilCP))
				}
				if !chromeVisible() {
					estado.ElementosDesafio = append(estado.ElementosDesafio, "reinicie con RRHH_CHROME_VISIBLE=true para verificar la cuenta")
					return false, permanente(a.cortacircuitos.EvaluarPagina(estado))
				}
				if !asistida {
					fmt.Printf("[!] Computrabajo (%s): complete la casilla, pulse Aceptar y abra Ofertas en esta ventana. Espera máxima: %s.\n", filepath.Base(a.cfg.DirectorioPerfilCP), espera)
					limite = time.Now().Add(espera)
					asistida = true
					if a.alVerificacion != nil {
						a.alVerificacion(true)
					}
				}
			} else {
				// El formulario de login es una transición normal durante la autenticación.
				esLogin := esURLLogin(p.URL)
				if !esLogin || len(p.Elementos) != 0 {
					if err := a.cortacircuitos.EvaluarPagina(estado); err != nil {
						return false, permanente(err)
					}
				}
				if local && p.Panel {
					return false, nil
				}
				if local && esLogin && admitirLogin && p.Formulario {
					return true, nil
				}
				if local && !esLogin && p.Enlace && !redirigida {
					if err := a.navegar(ses, destino.String()); err != nil {
						return false, err
					}
					redirigida = true
				}
			}
		} else if !errors.Is(err, context.DeadlineExceeded) &&
			!strings.Contains(err.Error(), "execution context") && !strings.Contains(err.Error(), "Cannot find context") {
			return false, err
		}
		if !dormir(ses, 500*time.Millisecond) {
			return false, ses.Err()
		}
	}
}
