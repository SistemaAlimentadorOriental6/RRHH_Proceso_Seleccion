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
	var asistida, redirigida bool
	for {
		if err := ses.Err(); err != nil {
			return false, err
		}
		if err := a.cortacircuitos.Permitir(); err != nil {
			return false, permanente(err)
		}
		if time.Now().After(limite) {
			if asistida {
				err := a.cortacircuitos.EvaluarPagina(EstadoPagina{ElementosDesafio: []string{"verificación manual pendiente tras cinco minutos"}})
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
				if !chromeVisible() {
					estado.ElementosDesafio = append(estado.ElementosDesafio, "reinicie con RRHH_CHROME_VISIBLE=true para verificar la cuenta")
					return false, permanente(a.cortacircuitos.EvaluarPagina(estado))
				}
				if !asistida {
					fmt.Printf("[!] Computrabajo (%s): complete la casilla, pulse Aceptar y abra Ofertas en esta ventana. Espera máxima: cinco minutos.\n", filepath.Base(a.cfg.DirectorioPerfilCP))
					limite = time.Now().Add(5 * time.Minute)
					asistida = true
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
