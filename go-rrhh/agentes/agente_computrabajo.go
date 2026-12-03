package agentes

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	cdpruntime "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

const (
	// maxBytesCV limita el tamaño de una hoja de vida descargada (evita llenar memoria/disco).
	maxBytesCV = 25 << 20
	// maxPaginasOferta evita bucles infinitos si la paginación genera enlaces circulares.
	maxPaginasOferta  = 60
	maxPaginasOfertas = 20
	// maxPasosCarga es el tope de scrolls/clics de "cargar más" por página.
	maxPasosCarga = 40
)

var (
	reCaracteresInvalidos = regexp.MustCompile(`[\\/*?:"<>|]`)
	// Admite "C.C. No. 1.037…", "Cédula de ciudadanía N° 1037…" y "Documento de identidad: 1037…".
	reDocumentoTexto = regexp.MustCompile(`(?i)(?:c\.?c\.?|c[eé]dula(?:\s+de\s+ciudadan[ií]a)?|identificaci[oó]n|documento(?:\s+de\s+identidad)?|d\.?n\.?i\.?)\s*(?:n[oº°]\.?|n[uú]mero)?\s*[:\-#]?\s*([0-9\.\,\s]{6,15})`)
)

// ErrSesionExpirada indica que Computrabajo redirigió al login: hay que autenticar de nuevo.
var ErrSesionExpirada = errors.New("la sesión de Computrabajo expiró; vuelva a autenticar")

// ErrListadoIncompleto avisa que el listado de postulados se leyó a medias (una página falló o no salió
// nadie): lo leído sirve, pero no prueba que los que faltan se hayan ido de la vacante.
var ErrListadoIncompleto = errors.New("el listado de postulados quedó incompleto")

// AgenteComputrabajo gestiona la autenticacion, extraccion de ofertas, candidatos y descarga de PDFs.
type AgenteComputrabajo struct {
	cfg *configuracion.Configuracion

	// mu protege la (re)creación de la sesión de Chrome: ExtraerDetalleCandidato corre
	// en muchas goroutines y todas llaman a sesion().
	mu          sync.Mutex
	allocCtx    context.Context
	cancelAlloc context.CancelFunc
	sesionCtx   context.Context
	cancelSes   context.CancelFunc
	// verificadaEn es la última AsegurarAutenticacion correcta en sesionCtx; cero = hay que verificar.
	verificadaEn time.Time

	http *http.Client

	ritmo           ConfiguracionRitmoComputrabajo
	limitador       LimitadorRitmo
	limitadorPropio bool // un limitador inyectado no se sustituye al cambiar la configuración
	cortacircuitos  CortacircuitosPortal
	alVerificacion  func(pendiente bool) // opcional: ver ConAvisoVerificacion

	muConteos sync.Mutex
	conteos   map[string]int // inscritos visibles en /Company/Offers, por ID de oferta

	// muFicha reserva la pestaña de fichas reutilizable. Cuelga de sesionCtx, así que cerrar o
	// recrear la sesión la cierra también; cualquier fallo la descarta y la siguiente ficha abre otra.
	muFicha     sync.Mutex
	tabFicha    context.Context
	cancelFicha context.CancelFunc
}

// ConConfiguracionRitmo fija pausas y filtros. Debe llamarse antes de usar el agente.
func (a *AgenteComputrabajo) ConConfiguracionRitmo(cfg ConfiguracionRitmoComputrabajo) *AgenteComputrabajo {
	a.ritmo = cfg
	if !a.limitadorPropio {
		a.limitador = NuevoLimitadorRitmoConJitter(cfg)
	}
	return a
}

// ConLimitadorRitmo inyecta el limitador (nil se ignora). Debe llamarse antes de usar el agente.
func (a *AgenteComputrabajo) ConLimitadorRitmo(l LimitadorRitmo) *AgenteComputrabajo {
	if l != nil {
		a.limitador, a.limitadorPropio = l, true
	}
	return a
}

// ConCortacircuitos inyecta el cortacircuitos (nil se ignora); permite compartirlo entre instancias
// del agente para que recrear Chrome no lo cierre. Debe llamarse antes de usar el agente.
func (a *AgenteComputrabajo) ConCortacircuitos(c CortacircuitosPortal) *AgenteComputrabajo {
	if c != nil {
		a.cortacircuitos = c
	}
	return a
}

// ConAvisoVerificacion registra a quién avisar cuando el portal pide la verificación manual (true) y cuando
// deja de esperarla, resuelta o vencida (false). Debe llamarse antes de usar el agente.
func (a *AgenteComputrabajo) ConAvisoVerificacion(f func(pendiente bool)) *AgenteComputrabajo {
	a.alVerificacion = f
	return a
}

// Cortacircuitos expone el estado de bloqueo de la corrida (y Reiniciar para una corrida nueva).
func (a *AgenteComputrabajo) Cortacircuitos() CortacircuitosPortal {
	return a.cortacircuitos
}

// EsperarEntreVacantes aplica la pausa configurada entre dos vacantes.
func (a *AgenteComputrabajo) EsperarEntreVacantes(ctx context.Context) error {
	return a.limitador.Esperar(ctx, PausaVacante)
}

// ConteosResumenOfertas devuelve (copia) los inscritos que /Company/Offers mostraba por oferta en la
// última llamada a ObtenerOfertasActivas. Una oferta ausente no traía conteo visible.
func (a *AgenteComputrabajo) ConteosResumenOfertas() map[string]int {
	a.muConteos.Lock()
	defer a.muConteos.Unlock()
	copia := make(map[string]int, len(a.conteos))
	for id, n := range a.conteos {
		copia[id] = n
	}
	return copia
}

// navegar abre u en la pestaña ses si el cortacircuitos lo permite y le entrega el código HTTP del
// documento. Los bloqueos vuelven como errores permanentes: reintentar no debe insistir.
func (a *AgenteComputrabajo) navegar(ses context.Context, u string) (err error) {
	defer func() { a.invalidarSiErrorPortal(err) }()
	if err := a.cortacircuitos.Permitir(); err != nil {
		return permanente(err)
	}
	destino, errURL := url.Parse(strings.TrimSpace(u))
	if errURL != nil || (destino.Scheme != "http" && destino.Scheme != "https") || destino.Host == "" {
		return permanente(fmt.Errorf("URL de Computrabajo inválida o vacía (%q)", u))
	}
	resp, err := chromedp.RunResponse(ses, chromedp.Navigate(destino.String()))
	if err != nil {
		return err
	}
	if resp != nil {
		cab := cabecerasHTTP(resp.Headers)
		if resp.Status == http.StatusForbidden || resp.Status == http.StatusTooManyRequests {
			perfil := ""
			if a.cfg != nil {
				perfil = filepath.Base(a.cfg.DirectorioPerfilCP)
			}
			fmt.Printf("[!] Computrabajo (%s): HTTP %d en %s (headless=%t, server=%q, cf-ray=%q, cf-mitigated=%q, content-type=%q, retry-after=%q)\n",
				perfil, resp.Status, u, sinPantallaGrafica(),
				cab.Get("Server"), cab.Get("Cf-Ray"), cab.Get("Cf-Mitigated"), cab.Get("Content-Type"), cab.Get("Retry-After"))
		}
		if err := a.cortacircuitos.EvaluarRespuestaHTTP(int(resp.Status), cab); err != nil {
			return permanente(err)
		}
	}
	return chromedp.Run(ses, chromedp.WaitReady("body", chromedp.ByQuery))
}

// scriptEstadoPagina reúne URL, título y marcadores de retos anti-bot conocidos. No se usa la
// insignia invisible de reCAPTCHA v3: aparece en formularios normales y daría falsos positivos.
const scriptEstadoPagina = `
	(() => {
		const selectores = ['#challenge-form', '#challenge-running', '#cf-challenge-running', '.cf-browser-verification',
			'iframe[src*="challenges.cloudflare.com"]', '#px-captcha', 'iframe[src*="captcha-delivery.com"]',
			'iframe[src*="hcaptcha.com"]', 'iframe[src*="recaptcha"][src*="anchor"]:not([src*="size=invisible"])',
			'iframe[src*="_Incapsula_Resource"]'];
		return {
			url: location.href,
			titulo: document.title || '',
			elementos: selectores.filter(s => { try { return !!document.querySelector(s); } catch (e) { return false; } })
		};
	})()
`

// verificarPagina pasa la página actual por el cortacircuitos (login, Account/Used, retos).
func (a *AgenteComputrabajo) verificarPagina(ses context.Context) (err error) {
	defer func() { a.invalidarSiErrorPortal(err) }()
	var estado struct {
		URL       string   `json:"url"`
		Titulo    string   `json:"titulo"`
		Elementos []string `json:"elementos"`
	}
	if err := chromedp.Run(ses, chromedp.Evaluate(scriptEstadoPagina, &estado)); err != nil {
		return err
	}
	if err := a.cortacircuitos.EvaluarPagina(EstadoPagina{URL: estado.URL, Titulo: estado.Titulo, ElementosDesafio: estado.Elementos}); err != nil {
		return permanente(err)
	}
	return nil
}

// cabecerasHTTP convierte las cabeceras de CDP al tipo de net/http.
func cabecerasHTTP(h network.Headers) http.Header {
	res := make(http.Header, len(h))
	for k, v := range h {
		res.Set(k, fmt.Sprint(v))
	}
	return res
}

// comandoCoincidePerfil comprueba que una línea de comando de Chrome pertenezca exactamente a dirPerfil
// sin confundir prefijos como "perfil_computrabajo" con "perfil_computrabajo_2".
func comandoCoincidePerfil(lineaComando, dirPerfil string) bool {
	dirLimpio := strings.TrimRight(filepath.Clean(dirPerfil), `/\`)
	if dirLimpio == "" || dirLimpio == "." {
		return false
	}
	objetivo := strings.ToLower(strings.ReplaceAll(dirLimpio, `\`, `/`))
	cmd := strings.ToLower(strings.ReplaceAll(lineaComando, `\`, `/`))
	for idx := 0; idx < len(cmd); {
		pos := strings.Index(cmd[idx:], objetivo)
		if pos < 0 {
			return false
		}
		fin := idx + pos + len(objetivo)
		if fin == len(cmd) {
			return true
		}
		sig := cmd[fin]
		if sig == ' ' || sig == '"' || sig == '\'' || sig == '/' || sig == '\t' || sig == '\x00' {
			return true
		}
		idx = fin
	}
	return false
}

// limpiarLocksPerfil elimina candados residuales y procesos huérfanos que impiden el arranque de Chrome.
func limpiarLocksPerfil(dirPerfil string) {
	rutaAbs, err := filepath.Abs(dirPerfil)
	if err != nil {
		rutaAbs = dirPerfil
	}
	switch runtime.GOOS {
	case "windows":
		rutaEscapada := strings.ReplaceAll(rutaAbs, "'", "''")
		scriptPowershell := fmt.Sprintf(`$target = '%s'.TrimEnd('\','/'); Get-CimInstance Win32_Process -Filter "name = 'chrome.exe'" | Where-Object { $cl = $_.CommandLine; $cl -and ($cl -match ([regex]::Escape($target) + '(?=$|["''\s\\\/])')) } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`, rutaEscapada)
		cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", scriptPowershell)
		_ = cmd.Run()
		time.Sleep(300 * time.Millisecond)
	case "linux":
		// En Linux, terminar solo procesos chrome/chromium huérfanos con este --user-data-dir exacto.
		if salidas, err := exec.Command("ps", "-eo", "pid=,args=").Output(); err == nil {
			for _, linea := range strings.Split(string(salidas), "\n") {
				campos := strings.Fields(linea)
				if len(campos) < 2 {
					continue
				}
				cmdline := strings.Join(campos[1:], " ")
				cmdMin := strings.ToLower(cmdline)
				if (!strings.Contains(cmdMin, "chrome") && !strings.Contains(cmdMin, "chromium")) ||
					!comandoCoincidePerfil(cmdline, rutaAbs) {
					continue
				}
				_ = exec.Command("kill", "-TERM", campos[0]).Run()
			}
			time.Sleep(400 * time.Millisecond)
		}
	}

	archivosLock := []string{
		filepath.Join(dirPerfil, "lockfile"),
		filepath.Join(dirPerfil, "SingletonLock"),
		filepath.Join(dirPerfil, "SingletonCookie"),
		filepath.Join(dirPerfil, "SingletonSocket"),
	}
	for _, ruta := range archivosLock {
		_ = os.Remove(ruta)
	}
}

// NuevoAgenteComputrabajo inicializa el agente con el perfil persistente de Chrome.
func NuevoAgenteComputrabajo(cfg *configuracion.Configuracion) *AgenteComputrabajo {
	a := &AgenteComputrabajo{
		cfg:            cfg,
		http:           nuevoClienteHTTP(45 * time.Second),
		cortacircuitos: NuevoCortacircuitosComputrabajo(),
	}
	a.ConConfiguracionRitmo(ConfiguracionRitmoPorDefecto())
	a.mu.Lock()
	a.crearSesionLocked()
	a.mu.Unlock()
	return a
}

// crearSesionLocked lanza un Chrome nuevo con el perfil persistente. Requiere a.mu tomado.
func (a *AgenteComputrabajo) crearSesionLocked() {
	a.verificadaEn = time.Time{} // un Chrome nuevo no hereda la verificación del anterior
	// Solo se limpia a la fuerza si Chrome no arranca: un candado viejo de un cierre anormal lo recupera
	// Chrome solo (Windows lo suelta al morir el proceso; en Linux mira si el PID vive); lo que impide
	// arrancar es un Chrome huérfano vivo con este perfil (sale con "perfil en uso"), o un candado de otro host.
	if a.lanzarChromeLocked() == nil {
		return
	}
	a.cancelAlloc()
	limpiarLocksPerfil(a.cfg.DirectorioPerfilCP)
	if a.lanzarChromeLocked() != nil {
		a.cancelSes() // sesion() verá el contexto cancelado y lo recreará en la siguiente llamada
	}
}

// lanzarChromeLocked abre el allocator y el navegador con el perfil persistente. Requiere a.mu tomado.
func (a *AgenteComputrabajo) lanzarChromeLocked() error {
	if a.cfg != nil && strings.TrimSpace(a.cfg.DirectorioPerfilCP) != "" {
		_ = os.MkdirAll(a.cfg.DirectorioPerfilCP, 0o755)
	}
	sinPantalla := sinPantallaGrafica()
	extra := []chromedp.ExecAllocatorOption{chromedp.UserDataDir(a.cfg.DirectorioPerfilCP)}
	if debeOcultarVentanaFueraDePantalla(runtime.GOOS, sinPantalla, chromeVisible()) {
		extra = append(extra, chromedp.Flag("window-position", "-2000,-2000"))
	}
	if sinPantalla {
		fmt.Printf("[!] Computrabajo (%s): Linux sin DISPLAY; Chrome arranca en headless (el portal suele responder HTTP 403 en headless; ejecute con xvfb-run).\n",
			filepath.Base(a.cfg.DirectorioPerfilCP))
	}
	opts := opcionesChromeNativas(sinPantalla, extra...)
	a.allocCtx, a.cancelAlloc = chromedp.NewExecAllocator(context.Background(), opts...)
	a.sesionCtx, a.cancelSes = chromedp.NewContext(a.allocCtx, chromedp.WithErrorf(func(string, ...interface{}) {}))
	// Arrancar el navegador ya: las pestañas que cuelgan de una sesión sin navegador lanzan cada una
	// su propio Chrome y chromedp cierra dos veces el mismo canal ("close of closed channel").
	return chromedp.Run(a.sesionCtx)
}

func (a *AgenteComputrabajo) Nombre() string {
	return "COMPUTRABAJO"
}

// sesion devuelve el contexto de Chrome vigente, recreándolo si fue cancelado o cerrado.
// Es seguro para uso concurrente.
func (a *AgenteComputrabajo) sesion() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sesionCtx == nil || a.sesionCtx.Err() != nil {
		if a.cancelAlloc != nil {
			a.cancelAlloc()
		}
		a.crearSesionLocked()
	}
	return a.sesionCtx
}

// SesionContexto expone el contexto de sesión de Chrome para operaciones avanzadas.
func (a *AgenteComputrabajo) SesionContexto() context.Context {
	return a.sesion()
}

// plazoCierreChrome es cuánto se espera a que Chrome se cierre solo antes de matarlo.
const plazoCierreChrome = 5 * time.Second

// Cerrar cierra el navegador: primero con Browser.close (Chrome guarda cookies y perfil y sale) y,
// si no termina en plazoCierreChrome o no responde, cancelando los contextos (mata el proceso).
func (a *AgenteComputrabajo) Cerrar() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.verificadaEn = time.Time{}
	if a.sesionCtx != nil && a.sesionCtx.Err() == nil {
		ctxCierre, cancelar := context.WithTimeout(a.sesionCtx, plazoCierreChrome)
		_ = chromedp.Cancel(ctxCierre)
		cancelar()
	}
	if a.cancelSes != nil {
		a.cancelSes()
	}
	if a.cancelAlloc != nil {
		a.cancelAlloc()
	}
}

// AsegurarAutenticacion valida si la sesión existe o realiza el inicio de sesión oficial.
func (a *AgenteComputrabajo) AsegurarAutenticacion(ctx context.Context) error {
	if !a.cfg.ValidarCredenciales() {
		return fmt.Errorf("credenciales de Computrabajo no configuradas en variables de entorno")
	}

	if err := a.cortacircuitos.Permitir(); err != nil {
		a.invalidarVerificacion()
		return err
	}
	// Un grupo o una corrida autentican antes de cada vacante: si la sesión se comprobó hace poco
	// en este mismo Chrome, no se vuelve a abrir /Company/Offers.
	a.mu.Lock()
	reciente := !a.verificadaEn.IsZero() && time.Since(a.verificadaEn) < ttlVerificacionSesion &&
		a.sesionCtx != nil && a.sesionCtx.Err() == nil
	a.mu.Unlock()
	if reciente {
		return nil
	}

	ses := a.sesion()
	operacion, cancelar := context.WithCancel(ses)
	defer cancelar()
	detener := context.AfterFunc(ctx, cancelar)
	defer detener()
	// La captura diferida deja la última pantalla aunque el ingreso falle o aparezca un bloqueo.
	defer registrarMovimiento(ctx, ses, "ct_autenticacion_fin")

	err := a.navegar(operacion, a.cfg.URLOfertas)
	registrarMovimiento(ctx, ses, "ct_inicio_sesion_previa")
	if errors.Is(err, ErrCortacircuitosAbierto) {
		return err
	}
	if err == nil {
		login, err := a.esperarPanel(operacion, true)
		if err != nil {
			return err
		}
		if !login {
			a.cortacircuitos.RegistrarAutenticacion()
			a.marcarVerificada(ses)
			fmt.Println("[+] Sesión activa en Computrabajo detectada.")
			return nil
		}
	} else if strings.Contains(err.Error(), "ERR_TOO_MANY_REDIRECTS") {
		// Sesión dañada (cookies viejas): se borran para poder iniciar sesión de cero.
		_ = chromedp.Run(operacion, network.ClearBrowserCookies())
		if err := a.navegar(operacion, a.cfg.URLLogin); err != nil {
			return err
		}
	} else {
		return err
	}

	fmt.Println("[*] Autenticando en Computrabajo...")
	// Las credenciales se pasan como literales JS escapados: una contraseña con comillas,
	// barras o saltos de línea ya no rompe el script ni lo inyecta.
	scriptPassword := `
		(() => {
			const p = document.querySelector('#fiesta') || document.querySelector('input[name="Password"]');
			if (p) {
				p.value = ` + literalJS(a.cfg.ClaveComputrabajo) + `;
				p.dispatchEvent(new Event('input', { bubbles: true }));
				p.dispatchEvent(new Event('change', { bubbles: true }));
			}
		})()
	`
	scriptEnviarLogin := `
		(() => {
			const btn = document.querySelector('input[type="submit"]') || document.querySelector('button[type="submit"]');
			if (btn) btn.click();
		})()
	`

	formulario, cerrarFormulario := context.WithTimeout(operacion, 20*time.Second)
	defer cerrarFormulario()
	err = chromedp.Run(formulario,
		chromedp.WaitVisible("#UserName", chromedp.ByID),
		accionMovimiento(ctx, "ct_login_formulario"),
		chromedp.SetValue("#UserName", a.cfg.UsuarioComputrabajo, chromedp.ByID),
		chromedp.Evaluate(scriptPassword, nil),
		accionMovimiento(ctx, "ct_login_diligenciado"), // la clave se ve como puntos
		chromedp.Evaluate(scriptEnviarLogin, nil),
	)
	if err != nil {
		return fmt.Errorf("error enviando credenciales en Computrabajo: %w", err)
	}

	_, err = a.esperarPanel(operacion, false)
	registrarMovimiento(ctx, ses, "ct_login_respuesta")
	if err != nil {
		return err
	}

	a.cortacircuitos.RegistrarAutenticacion()
	a.marcarVerificada(ses)
	fmt.Println("[+] Sesión iniciada exitosamente en Computrabajo.")
	return nil
}

// ttlVerificacionSesion es cuánto vale una verificación de sesión correcta antes de repetirla.
const ttlVerificacionSesion = 5 * time.Minute

// marcarVerificada anota la verificación solo si ses sigue siendo el Chrome vigente.
func (a *AgenteComputrabajo) marcarVerificada(ses context.Context) {
	a.mu.Lock()
	if a.sesionCtx == ses {
		a.verificadaEn = time.Now()
	}
	a.mu.Unlock()
}

func (a *AgenteComputrabajo) invalidarVerificacion() {
	a.mu.Lock()
	a.verificadaEn = time.Time{}
	a.mu.Unlock()
}

// invalidarSiErrorPortal olvida la verificación ante /Login (ErrSesionExpirada) o un bloqueo del portal.
func (a *AgenteComputrabajo) invalidarSiErrorPortal(err error) {
	if esErrorPortal(err) {
		a.invalidarVerificacion()
	}
}

// estaEnPanelOfertas indica si la pestaña ses ya tiene cargado el panel de ofertas con sesión vigente,
// evitando una recarga redundante justo después de AsegurarAutenticacion.
func (a *AgenteComputrabajo) estaEnPanelOfertas(ses context.Context) bool {
	if a.cfg == nil {
		return false
	}
	a.mu.Lock()
	reciente := !a.verificadaEn.IsZero() && time.Since(a.verificadaEn) < ttlVerificacionSesion
	a.mu.Unlock()
	if !reciente {
		return false
	}
	destino, err := url.Parse(a.cfg.URLOfertas)
	if err != nil || destino.Host == "" {
		return false
	}
	var actual string
	cctx, cancelar := context.WithTimeout(ses, 3*time.Second)
	defer cancelar()
	if err := chromedp.Run(cctx, chromedp.Location(&actual)); err != nil {
		return false
	}
	u, err := url.Parse(actual)
	if err != nil {
		return false
	}
	ruta := func(p string) string { return strings.TrimRight(strings.ToLower(p), "/") }
	return u.Scheme == destino.Scheme && strings.EqualFold(u.Host, destino.Host) && ruta(u.Path) == ruta(destino.Path)
}

// ObtenerOfertasActivas extrae todas las ofertas activas recorriendo la paginación de /Company/Offers.
func (a *AgenteComputrabajo) ObtenerOfertasActivas(ctx context.Context) ([]modelos.OfertaLaboral, error) {
	scriptExtraerOfertas := `
		(() => {
			const articulos = Array.from(document.querySelectorAll('article.listacheckbox'));
			const ofertas = [];
			for (const art of articulos) {
				const status = art.querySelector('.fc_status_activa');
				if (!status || !status.innerText.toLowerCase().includes('activa')) continue;

				const titEl = art.querySelector('.test_offername') || art.querySelector('span[data-offer-title] a');
				const titulo = titEl ? titEl.innerText.trim() : 'Oferta';

				let linkCandidatos = art.querySelector('a[href*="Match"]');
				if (!linkCandidatos) {
					linkCandidatos = art.querySelector('a[href*="oi="]');
				}
				if (!linkCandidatos) continue;

				let href = linkCandidatos.getAttribute('href') || '';
				if (!href.startsWith('http')) {
					href = 'https://empresa.co.computrabajo.com' + href;
				}

				const mId = href.match(/[?&]oi=([^&#]+)/i);

				let inscritos = null;
				const reConteo = /^\s*(\d[\d.]*)\s*(inscritos?|candidatos?|postulados?|hojas de vida)\s*$/i;
				for (const el of art.querySelectorAll('a, span, strong, b, p, li, div')) {
					const t = (el.innerText || '').trim();
					const m = t.match(reConteo) || (el === linkCandidatos ? t.match(/^\s*(\d[\d.]*)\s*$/) : null);
					if (m) { inscritos = parseInt(m[1].replace(/\./g, ''), 10); break; }
				}

				ofertas.push({
					titulo: titulo,
					url_candidatos: href,
					id: mId ? mId[1] : '',
					inscritos: inscritos
				});
			}

			const actual = new URL(window.location.href);
			const sinHash = (u) => {
				const c = new URL(u.href);
				c.hash = '';
				return c.href;
			};
			const claveActual = sinHash(actual);
			const otrasPaginas = [];
			const paginadores = Array.from(document.querySelectorAll('.pagination a, .pages a, a[href*="p="], a[href*="page="]'));
			for (const p of paginadores) {
				const href = (p.getAttribute('href') || '').trim();
				if (!href || href.startsWith('javascript') || href.startsWith('#')) continue;
				let u;
				try { u = new URL(href, window.location.href); } catch (e) { continue; }
				if (u.pathname.toLowerCase() !== actual.pathname.toLowerCase()) continue;
				if (!u.searchParams.has('p') && !u.searchParams.has('page')) continue;
				const clave = sinHash(u);
				if (clave !== claveActual && !otrasPaginas.includes(clave)) {
					otrasPaginas.push(clave);
				}
			}

			return { ofertas: ofertas, otras_paginas: otrasPaginas };
		})()
	`

	type ofertaLeida struct {
		modelos.OfertaLaboral
		Inscritos *int `json:"inscritos"`
	}
	type paginaOfertas struct {
		Ofertas      []ofertaLeida `json:"ofertas"`
		OtrasPaginas []string      `json:"otras_paginas"`
	}

	ses := a.sesion()
	cola := []string{a.cfg.URLOfertas}
	visitadas := map[string]bool{}
	vistasOfertas := map[string]bool{}
	var ofertas []modelos.OfertaLaboral
	conteos := make(map[string]int)

	for idx := 0; idx < len(cola) && len(visitadas) < maxPaginasOfertas; idx++ {
		pagina := cola[idx]
		if visitadas[pagina] {
			continue
		}
		visitadas[pagina] = true
		if len(visitadas) > 1 {
			if err := a.limitador.Esperar(ctx, PausaPagina); err != nil {
				return nil, err
			}
		}

		var res paginaOfertas
		err := reintentar(ctx, 2, 2*time.Second, func(intento int) error {
			observacion, cancelar := context.WithCancel(ses)
			defer cancelar()
			detener := context.AfterFunc(ctx, cancelar)
			defer detener()

			yaEnOfertas := idx == 0 && intento == 1 && a.estaEnPanelOfertas(observacion)
			if !yaEnOfertas {
				if err := a.navegar(observacion, pagina); err != nil {
					return err
				}
				login, err := a.esperarPanel(observacion, true)
				if err != nil {
					return err
				}
				if login {
					return a.verificarPagina(observacion)
				}
			}
			esperarCondicion(observacion, `document.querySelectorAll('article.listacheckbox').length > 0`, 15*time.Second, 400*time.Millisecond)
			if err := a.verificarPagina(observacion); err != nil {
				return err
			}
			if idx == 0 {
				registrarMovimiento(ctx, ses, "ct_ofertas")
			}
			return chromedp.Run(observacion, chromedp.Evaluate(scriptExtraerOfertas, &res))
		})
		if err != nil {
			if strings.Contains(err.Error(), "ERR_TOO_MANY_REDIRECTS") {
				_ = chromedp.Run(ses, network.ClearBrowserCookies())
				a.invalidarVerificacion()
				return nil, fmt.Errorf("error al obtener ofertas activas (%v): %w", err, ErrSesionExpirada)
			}
			if idx == 0 || ctx.Err() != nil || esErrorPortal(err) {
				return nil, fmt.Errorf("error al obtener ofertas activas: %w", err)
			}
			fmt.Printf("[!] No se pudo leer página %d de ofertas (%s): %v\n", len(visitadas), pagina, err)
			break
		}

		for _, o := range res.Ofertas {
			clave := strings.ToLower(strings.TrimSpace(o.ID))
			if clave == "" {
				clave = strings.ToLower(strings.TrimSpace(o.URLCandidatos))
			}
			if clave != "" && vistasOfertas[clave] {
				continue
			}
			if clave != "" {
				vistasOfertas[clave] = true
			}
			ofertas = append(ofertas, o.OfertaLaboral)
			if o.Inscritos != nil && *o.Inscritos >= 0 && o.ID != "" {
				conteos[o.ID] = *o.Inscritos
			}
		}
		for _, siguiente := range res.OtrasPaginas {
			if !visitadas[siguiente] {
				cola = append(cola, siguiente)
			}
		}
	}

	a.muConteos.Lock()
	a.conteos = conteos
	a.muConteos.Unlock()

	fmt.Printf("[+] Total ofertas activas detectadas (%d páginas): %d\n", len(visitadas), len(ofertas))
	return ofertas, nil
}

// ContarCandidatosOferta devuelve cuántas personas se inscribieron a la oferta en Computrabajo,
// recorriendo el listado completo (scroll y paginación) sin abrir la ficha de cada una.
// No cuenta a quienes abandonaron el proceso, igual que el motor.
// Recorre todas las carpetas cf= a propósito: suple al total de inscritos del resumen de /Company/Offers.
// Es seguro llamarla en paralelo: cada conteo usa su propia pestaña, sin imágenes ni trackers.
func (a *AgenteComputrabajo) ContarCandidatosOferta(ctx context.Context, urlCandidatos string) (int, error) {
	tabCtx, cancelTab := chromedp.NewContext(a.sesion())
	defer cancelTab()
	detener := context.AfterFunc(ctx, cancelTab)
	defer detener()

	ctxTimeout, cancelTimeout := context.WithTimeout(tabCtx, 3*time.Minute)
	defer cancelTimeout()

	if err := chromedp.Run(ctxTimeout, bloquearRecursosPesados()); err != nil {
		return 0, err
	}
	candidatos, incompleto, err := a.obtenerCandidatos(ctx, ctxTimeout, urlCandidatos, 0, false, nil, opcionesRecorrido{})
	if err != nil {
		return 0, err
	}
	if incompleto {
		return len(candidatos), ErrListadoIncompleto
	}
	return len(candidatos), nil
}

// ObtenerCandidatosStream recorre el listado de la oferta y entrega cada candidato a alDescubrir
// apenas aparece en pantalla (durante el scroll), sin esperar a que el listado termine de cargar.
// Los candidatos llegan en orden de descubrimiento con su Indice definitivo (1, 2, 3…); respeta
// limite (0 = sin límite). Usa su propia pestaña, así que puede correr junto a las fichas.
// alDescubrir se invoca desde esta goroutine: si bloquea, el recorrido espera.
func (a *AgenteComputrabajo) ObtenerCandidatosStream(ctx context.Context, urlCandidatos string, limite int, alDescubrir func(*modelos.Candidato)) error {
	return a.ObtenerCandidatosStreamIncremental(ctx, urlCandidatos, limite, nil, alDescubrir)
}

// ObtenerCandidatosStreamIncremental es ObtenerCandidatosStream con el filtro de CategoriasPermitidas
// (cf=) y parada temprana: con clavesConocidas (utilidades.ClaveFicha de cada URL) y
// UmbralConocidosConsecutivos > 0, deja de recorrer tras esa cantidad de conocidos seguidos.
// Los conocidos vistos sí se entregan. Una parada temprana devuelve ErrListadoIncompleto: lo no
// recorrido no prueba que esas personas dejaran la vacante.
func (a *AgenteComputrabajo) ObtenerCandidatosStreamIncremental(ctx context.Context, urlCandidatos string, limite int, clavesConocidas map[string]struct{}, alDescubrir func(*modelos.Candidato)) error {
	tabCtx, cancelTab := chromedp.NewContext(a.sesion())
	defer cancelTab()
	detener := context.AfterFunc(ctx, cancelTab)
	defer detener()

	ctxTimeout, cancelTimeout := context.WithTimeout(tabCtx, 20*time.Minute)
	defer cancelTimeout()

	if err := chromedp.Run(ctxTimeout, bloquearRecursosPesados()); err != nil {
		return err
	}
	opciones := opcionesRecorrido{
		categorias:  func(p string) bool { return a.ritmo.categoriaPermitida(urlCandidatos, p) },
		conocidas:   clavesConocidas,
		umbralParar: a.ritmo.UmbralConocidosConsecutivos,
	}
	candidatos, incompleto, err := a.obtenerCandidatos(ctx, ctxTimeout, urlCandidatos, limite, false, alDescubrir, opciones)
	// Si la sesión expiró antes de leer la primera página (p. ej. TTL de verificación aún activo),
	// reautenticamos una vez y repetimos el listado en lugar de abortar la vacante.
	if errors.Is(err, ErrSesionExpirada) && len(candidatos) == 0 && !a.cortacircuitos.Abierto() {
		a.invalidarVerificacion()
		if errAuth := a.AsegurarAutenticacion(ctx); errAuth != nil {
			return errAuth
		}
		candidatos, incompleto, err = a.obtenerCandidatos(ctx, ctxTimeout, urlCandidatos, limite, false, alDescubrir, opciones)
	}
	if err == nil && (incompleto || len(candidatos) == 0) {
		return ErrListadoIncompleto
	}
	return err
}

type candidatoListado struct {
	Nombre     string `json:"nombre"`
	URLDetalle string `json:"url_detalle"`
	FotoURL    string `json:"foto_url"`
}

type paginaCandidatos struct {
	Candidatos   []candidatoListado `json:"candidatos"`
	OtrasPaginas []string           `json:"otras_paginas"`
}

const scriptExtraerCandidatos = `
	(() => {
		const rows = Array.from(document.querySelectorAll('article.rowuser'));
		const candidatos = [];
		for (const r of rows) {
			// Ignorar postulaciones de usuarios que abandonaron el proceso
			if (r.querySelector('.fila_not_available') || (r.innerText || '').includes('abandonado el proceso')) {
				continue;
			}

			const link = r.querySelector('a[href*="MatchDetail"], a.js-o-link');
			if (!link) continue;

			let href = link.getAttribute('href') || '';
			if (!href.startsWith('http')) {
				href = 'https://empresa.co.computrabajo.com' + href;
			}

			const nombre = link.innerText.trim().split('\n')[0].trim();
			const img = r.querySelector('img[src*="candidates"]');
			const foto = img ? img.getAttribute('src') : '';

			candidatos.push({
				nombre: nombre,
				url_detalle: href,
				foto_url: foto
			});
		}

		// Solo páginas del MISMO listado: misma ruta y misma oferta (oi). Antes cualquier enlace con
		// "p=" o "page=" (filtros, otras ofertas) se visitaba y alargaba el recorrido.
		// Los enlaces con "cf=" son las otras categorías de la oferta (Recibidos, Descartados…): se
		// devuelven todos y Go decide cuáles seguir (categoriaPermitida); los repetidos se descartan por URL.
		const actual = new URL(window.location.href);
		const oiActual = actual.searchParams.get('oi');
		// Sin fragmento ni orden (by/o): ordenar una categoría por nombre, fecha, etc. muestra los mismos
		// candidatos, y visitar cada variante multiplicaba las páginas por ocho.
		const sinHash = (u) => {
			const c = new URL(u.href);
			c.hash = '';
			c.searchParams.delete('by');
			c.searchParams.delete('o');
			return c.href;
		};
		const paginadores = Array.from(document.querySelectorAll('.pagination a, .pages a, a[href*="p="], a[href*="page="], a[href*="cf="]'));
		const otrasPaginas = [];
		for (const p of paginadores) {
			const href = (p.getAttribute('href') || '').trim();
			if (!href || href.startsWith('javascript') || href.startsWith('#')) continue;
			let u;
			try { u = new URL(href, window.location.href); } catch (e) { continue; }
			if (u.pathname !== actual.pathname) continue;
			const oi = u.searchParams.get('oi');
			if (oiActual && oi && oi !== oiActual) continue;
			const clave = sinHash(u);
			if (clave !== sinHash(actual) && !otrasPaginas.includes(clave)) {
				otrasPaginas.push(clave);
			}
		}

		return { candidatos: candidatos, otras_paginas: otrasPaginas };
	})()
`

// scriptCargarMas hace scroll al final y pulsa el botón "cargar más" si existe. Solo hace clic en
// botones o enlaces sin destino real: un enlace "ver más" con href sacaría la página del listado.
const scriptCargarMas = `
	(() => {
		window.scrollTo(0, document.body.scrollHeight);
		const elementos = Array.from(document.querySelectorAll('button, a'));
		for (const b of elementos) {
			if (b.offsetParent === null) continue;
			const t = (b.innerText || '').toLowerCase();
			const esBoton = b.classList.contains('js_more_candidates') ||
				t.includes('cargar más') || t.includes('ver más') || t.includes('más candidatos');
			if (!esBoton) continue;
			const href = (b.getAttribute('href') || '').trim();
			const sinDestino = b.tagName === 'BUTTON' || href === '' || href.startsWith('#') || href.startsWith('javascript');
			if (sinDestino || b.classList.contains('js_more_candidates')) {
				b.click();
				return true;
			}
		}
		return false;
	})()
`

// normalizarURLPagina quita el fragmento para detectar páginas repetidas.
func normalizarURLPagina(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	return u.String()
}

// ObtenerCandidatosDeOferta extrae los candidatos de la oferta, recorriendo scroll y paginación de las
// carpetas que permite CategoriasPermitidas (por defecto, solo la de urlCandidatos).
// El orden y el índice de los candidatos son deterministas (orden de descubrimiento en la plataforma).
func (a *AgenteComputrabajo) ObtenerCandidatosDeOferta(ctx context.Context, urlCandidatos string, limite int) ([]*modelos.Candidato, error) {
	op := opcionesRecorrido{categorias: func(p string) bool { return a.ritmo.categoriaPermitida(urlCandidatos, p) }}
	lista, _, err := a.obtenerCandidatos(ctx, a.sesion(), urlCandidatos, limite, true, nil, op)
	return lista, err
}

// opcionesRecorrido ajusta obtenerCandidatos; el valor cero recorre todo, como siempre.
type opcionesRecorrido struct {
	categorias  func(urlPagina string) bool // nil = todas las categorías cf=
	conocidas   map[string]struct{}
	umbralParar int
}

// seguidorConocidos cuenta conocidos consecutivos en orden de descubrimiento.
type seguidorConocidos struct {
	conocidas map[string]struct{}
	umbral    int
	seguidos  int
}

// ver registra una clave y devuelve true cuando ya se alcanzó el umbral de conocidos seguidos.
func (s *seguidorConocidos) ver(clave string) bool {
	if s.umbral <= 0 || len(s.conocidas) == 0 {
		return false
	}
	if _, ok := s.conocidas[clave]; ok {
		s.seguidos++
	} else {
		s.seguidos = 0
	}
	return s.seguidos >= s.umbral
}

// acumuladorListado deduplica postulaciones, entrega las nuevas en orden y aplica la parada temprana.
type acumuladorListado struct {
	limite      int
	alDescubrir func(*modelos.Candidato)
	seguidor    seguidorConocidos
	orden       []string
	porURL      map[string]candidatoListado
	vistas      map[string]bool // ClaveFicha de lo ya entregado
	parado      bool            // se alcanzó el umbral de conocidos seguidos
}

func nuevoAcumuladorListado(limite int, alDescubrir func(*modelos.Candidato), op opcionesRecorrido) *acumuladorListado {
	return &acumuladorListado{
		limite:      limite,
		alDescubrir: alDescubrir,
		seguidor:    seguidorConocidos{conocidas: op.conocidas, umbral: op.umbralParar},
		porURL:      make(map[string]candidatoListado),
		vistas:      make(map[string]bool),
	}
}

func (ac *acumuladorListado) lleno() bool {
	return ac.parado || (ac.limite > 0 && len(ac.orden) >= ac.limite)
}

func (ac *acumuladorListado) agregar(lista []candidatoListado) {
	for _, c := range lista {
		if ac.parado {
			return
		}
		if c.URLDetalle == "" {
			continue
		}
		// La misma postulación se ve en varias categorías con distinto cf: es una sola persona.
		clave := utilidades.ClaveFicha(c.URLDetalle)
		if ac.vistas[clave] {
			continue
		}
		ac.vistas[clave] = true
		if ac.alDescubrir != nil && ac.limite > 0 && len(ac.orden) >= ac.limite {
			return
		}
		ac.porURL[c.URLDetalle] = c
		ac.orden = append(ac.orden, c.URLDetalle)
		if ac.alDescubrir != nil {
			ac.alDescubrir(&modelos.Candidato{
				Indice:     len(ac.orden),
				Nombre:     c.Nombre,
				URLDetalle: c.URLDetalle,
				URLFoto:    c.FotoURL,
			})
		}
		if ac.seguidor.ver(clave) {
			ac.parado = true
		}
	}
}

// resultado arma la lista final con índices definitivos respetando limite.
func (ac *acumuladorListado) resultado() []*modelos.Candidato {
	res := make([]*modelos.Candidato, 0, len(ac.orden))
	for i, urlDetalle := range ac.orden {
		if ac.limite > 0 && len(res) >= ac.limite {
			break
		}
		datos := ac.porURL[urlDetalle]
		res = append(res, &modelos.Candidato{
			Indice:     i + 1,
			Nombre:     datos.Nombre,
			URLDetalle: urlDetalle,
			URLFoto:    datos.FotoURL,
		})
	}
	return res
}

// paginasPorVisitar filtra los enlaces de otras páginas: ni repetidas ni de categorías cf= excluidas.
// omitidas avisa que se dejó alguna carpeta sin leer.
func paginasPorVisitar(otras []string, visitadas map[string]bool, permitida func(string) bool) (res []string, omitidas bool) {
	for _, p := range otras {
		if visitadas[normalizarURLPagina(p)] {
			continue
		}
		if permitida != nil && !permitida(p) {
			omitidas = true
			continue
		}
		res = append(res, p)
	}
	return res, omitidas
}

// obtenerCandidatos recorre el listado de una oferta en la pestaña ses. verbose imprime avance por consola.
// Si alDescubrir no es nil, cada candidato nuevo se entrega en cuanto aparece (también mientras se
// hace scroll) y se respeta limite al entregarlos; el resultado devuelto sigue siendo la lista completa.
// incompleto es verdadero si alguna página no se pudo leer, no apareció nadie, hubo parada temprana
// o se omitió alguna carpeta cf= por CategoriasPermitidas.
// Un bloqueo del portal o una sesión expirada cortan el recorrido entero con error.
func (a *AgenteComputrabajo) obtenerCandidatos(ctx context.Context, ses context.Context, urlCandidatos string, limite int, verbose bool, alDescubrir func(*modelos.Candidato), op opcionesRecorrido) (_ []*modelos.Candidato, incompleto bool, _ error) {
	if verbose {
		fmt.Printf("[*] Navegando a la oferta para extraer todos los candidatos inscritos: %s\n", urlCandidatos)
	}

	var (
		ac        = nuevoAcumuladorListado(limite, alDescubrir, op)
		visitadas = make(map[string]bool)
		cola      = []string{urlCandidatos}
		paginas   int
	)

	// extraerVisibles entrega los candidatos que ya están en el DOM (solo en modo streaming).
	// Devuelve true si hay que dejar de hacer scroll por parada temprana.
	extraerVisibles := func() bool {
		if alDescubrir == nil {
			return false
		}
		var visibles paginaCandidatos
		if err := chromedp.Run(ses, chromedp.Evaluate(scriptExtraerCandidatos, &visibles)); err == nil {
			ac.agregar(visibles.Candidatos)
		}
		return ac.parado
	}

	for len(cola) > 0 && paginas < maxPaginasOferta && !ac.lleno() {
		if ctx.Err() != nil {
			return nil, true, ctx.Err()
		}

		paginaURL := cola[0]
		cola = cola[1:]
		clave := normalizarURLPagina(paginaURL)
		if visitadas[clave] {
			continue
		}
		visitadas[clave] = true
		paginas++
		if paginas > 1 {
			if err := a.limitador.Esperar(ctx, PausaPagina); err != nil {
				return nil, true, err
			}
		}

		var pagina paginaCandidatos
		var incompletoPagina bool
		err := reintentar(ctx, 2, 2*time.Second, func(int) error {
			incompletoPagina = false
			if err := a.navegar(ses, paginaURL); err != nil {
				return fmt.Errorf("error al navegar a la oferta: %w", err)
			}

			// Esperar la primera fila; una oferta sin postulados simplemente devuelve lista vacía.
			esperarCondicion(ses, `document.querySelectorAll('article.rowuser').length > 0`, 12*time.Second, 120*time.Millisecond)
			registrarMovimiento(ctx, ses, "ct_postulados_pagina")
			if err := a.verificarPagina(ses); err != nil {
				return fmt.Errorf("listado de la oferta: %w", err)
			}

			incompletoPagina = a.cargarTodasLasFilas(ctx, ses, limite, extraerVisibles)

			if err := chromedp.Run(ses, chromedp.Evaluate(scriptExtraerCandidatos, &pagina)); err != nil {
				return fmt.Errorf("error extrayendo candidatos del DOM: %w", err)
			}
			return nil
		})
		if err != nil {
			if paginas == 1 || esErrorPortal(err) {
				return nil, true, err // la página principal es obligatoria; un bloqueo detiene todo
			}
			fmt.Printf("[!] No se pudo leer la página %s: %v\n", paginaURL, err)
			incompleto = true
			continue
		}
		if incompletoPagina {
			incompleto = true
		}

		ac.agregar(pagina.Candidatos)
		siguientes, omitidas := paginasPorVisitar(pagina.OtrasPaginas, visitadas, op.categorias)
		if omitidas {
			// Quien el reclutador movió a otra carpeta no se vio, pero sigue postulado: sin esto se
			// contaría como ausente y se cerraría su postulación (ausencias_consecutivas → activa = 0).
			incompleto = true
		}
		cola = append(cola, siguientes...)
	}
	if ac.parado || (len(cola) > 0 && (limite == 0 || len(ac.orden) < limite)) {
		incompleto = true
	}

	resultado := ac.resultado()
	if verbose {
		fmt.Printf("[+] Total candidatos extraídos de la oferta: %d (%d páginas)\n", len(resultado), paginas)
	}
	return resultado, incompleto, nil
}

// cargarTodasLasFilas hace scroll y pulsa "cargar más" hasta que el número de filas deja de crecer
// o se alcanza el límite. Devuelve true si el listado quedó incompleto (error de scroll, clic fallido o tope de pasos).
// alCrecer devuelve true para dejar de cargar (parada temprana).
func (a *AgenteComputrabajo) cargarTodasLasFilas(ctx context.Context, ses context.Context, limite int, alCrecer func() bool) bool {
	contar := func() (int, error) {
		var n int
		err := chromedp.Run(ses, chromedp.Evaluate(`document.querySelectorAll('article.rowuser').length`, &n))
		return n, err
	}

	previo, err := contar()
	if err != nil {
		return true
	}
	if alCrecer != nil && alCrecer() {
		return false
	}
	for paso := 0; paso < maxPasosCarga; paso++ {
		if ctx.Err() != nil {
			return true
		}
		if limite > 0 && previo >= limite {
			return false
		}
		// Pausa de ritmo entre cargas incrementales (no antes de la primera) para no encadenar peticiones.
		if paso > 0 {
			if err := a.limitador.Esperar(ctx, PausaCargaMas); err != nil {
				return true
			}
		}

		var clic bool
		if err := chromedp.Run(ses, chromedp.Evaluate(scriptCargarMas, &clic)); err != nil {
			return true
		}

		// Se espera a que lleguen filas nuevas y se continúa en cuanto aparecen (sondeo cada 100 ms)
		// en vez de dormir un tiempo fijo. Si no crecen, se da por terminado el listado: tras un clic
		// en "cargar más" se concede más tiempo porque hay una petición de red de por medio.
		espera := 900 * time.Millisecond
		if clic {
			espera = 3 * time.Second
		}
		crecio := esperarCondicion(ses,
			fmt.Sprintf(`document.querySelectorAll('article.rowuser').length > %d`, previo),
			espera, 100*time.Millisecond)
		if clic || crecio {
			registrarMovimiento(ctx, ses, "ct_postulados_cargar_mas")
		}
		if !crecio {
			if ctx.Err() != nil || clic {
				return true
			}
			_, errContar := contar()
			return errContar != nil
		}
		nuevo, err := contar()
		if err != nil {
			return true
		}
		previo = nuevo
		if alCrecer != nil && alCrecer() {
			return false
		}
	}
	return !(limite > 0 && previo >= limite)
}

// datosFicha agrupa lo extraído de la ficha HTML del candidato.
type datosFicha struct {
	Doc    string `json:"doc"`
	Edad   int    `json:"edad"` // años que declara la ficha; 0 si no la trae
	Gen    string `json:"gen"`
	URLCV  string `json:"url_cv"`
	Perfil string `json:"perfil"`
}

const scriptDatosFicha = `
	(() => {
		let doc = '';
		let gen = '';
		let edad = 0;

		// 1. Datos de contacto de la ficha: cada <li> trae un icono con title ("Identificación", "Edad",
		// "E-mail"…) y el valor en span.w100. Se lee por la etiqueta del icono, nunca por la forma del
		// número: un celular de 10 dígitos sin separadores se confundiría con una cédula.
		const norm = (s) => (s || '').normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
		for (const li of document.querySelectorAll('li')) {
			const icono = li.querySelector('span.icon[title], i.icon[title]');
			const valor = li.querySelector('span.w100');
			if (!icono || !valor) continue;
			const etiqueta = norm(icono.getAttribute('title'));
			const txt = valor.innerText.trim();
			if (!doc && /identificacion|cedula|documento/.test(etiqueta)) {
				// Se aceptan puntos, comas y espacios entre miles ("1.020.486.502"); letras no (pasaportes).
				if (/^[0-9][0-9.,\s]{4,16}$/.test(txt)) doc = txt.replace(/[^0-9]/g, '');
			} else if (!edad && etiqueta === 'edad') {
				const m = txt.match(/^(\d{1,3})\s*a[nñ]os?$/i);
				if (m) edad = parseInt(m[1], 10);
			}
		}

		// 2. Cédula: respaldo con etiqueta explícita en el texto de la ficha (la etiqueta debe ser una
		// palabra completa: "dirección" contiene "cc" y arrastraba números de la dirección).
		if (!doc) {
			const cabecera = document.querySelector('.b_detail, .box_user, .user_header, main')?.innerText || document.body.innerText;
			const matchGeneral = cabecera.match(/(?:\bc\.?c\.?|\bc[eé]dula|\bidentificaci[oó]n|\bdocumento|\bd\.?n\.?i\.?)\s*[:\-#]?\s*([0-9][0-9\.\,\s]{5,14})/i);
			if (matchGeneral) {
				doc = matchGeneral[1].replace(/[^0-9]/g, '');
			}
		}

		// 5. Detección de género
		const selectoresGen = [
			'span[title*="Género"]',
			'span[title*="Genero"]',
			'span[title*="Sexo"]',
			'i[title*="Género"]'
		];
		for (const sel of selectoresGen) {
			const el = document.querySelector(sel);
			if (el) {
				const contenedor = el.closest('li, div, p');
				if (contenedor) {
					const spanW = contenedor.querySelector('span.w100, strong, b, span');
					if (spanW) {
						gen = spanW.innerText.trim();
						break;
					}
				}
			}
		}
		if (!gen) {
			const textoGeneral = document.querySelector('.b_detail, .box_user')?.innerText || '';
			const mGen = textoGeneral.match(/(?:g[eé]nero|sexo)\s*[:\-]?\s*(hombre|mujer|masculino|femenino)/i);
			if (mGen) {
				gen = mGen[1];
			}
		}

		// Búsqueda del enlace de descarga de la hoja de vida original (PDF o DOCX)
		let urlCV = '';
		const btnDescarga = document.querySelector('a.js_download_file, a[href*="CvDownloader"], a[href*="CvDetail/Download"]');
		if (btnDescarga) {
			let h = btnDescarga.getAttribute('href') || btnDescarga.href || '';
			if (h && !h.startsWith('http')) {
				h = 'https://empresa.co.computrabajo.com' + h;
			}
			urlCV = h;
		}
		if (!urlCV) {
			const enlaces = Array.from(document.querySelectorAll('a'));
			for (const a of enlaces) {
				const h = a.getAttribute('href') || '';
				if (h.includes('CvDownloader') || h.includes('CvDetail/Download')) {
					urlCV = h.startsWith('http') ? h : ('https://empresa.co.computrabajo.com' + h);
					break;
				}
			}
		}

		// 6. Extraer texto completo del perfil (experiencia, educación, habilidades)
		let perfil = '';
		const secciones = document.querySelectorAll('#candidato, .box_detail, .b_detail, .box_m, article, section, .box');
		const textos = new Set();
		secciones.forEach(sec => {
			const t = sec.innerText.trim();
			if (t.length > 20 && !textos.has(t)) {
				textos.add(t);
			}
		});
		if (textos.size > 0) {
			perfil = Array.from(textos).join('\n\n');
		} else {
			const main = document.querySelector('main, #candidato, body');
			if (main) perfil = main.innerText;
		}
		// Limitar a 5000 chars para no sobrecargar
		if (perfil.length > 5000) perfil = perfil.substring(0, 5000);

		return { doc: doc, edad: edad, gen: gen, url_cv: urlCV, perfil: perfil };
	})()
`

// fichaCandidato es el resultado completo de visitar la ficha de un postulante.
type fichaCandidato struct {
	Datos   datosFicha
	PDF     []byte
	Captura []byte // JPEG de la ficha tal como se ve en pantalla
	RutaCV  string
}

// cargarFicha extrae datos de la ficha del candidato, genera el PDF del perfil y descarga la hoja de
// vida original. Usa la pestaña de fichas reutilizable (abrir y cerrar una cuesta ~2 s); si otra ficha
// la está usando, abre una propia como antes. La pestaña se cierra si ctx se cancela o algo falla.
func (a *AgenteComputrabajo) cargarFicha(ctx context.Context, urlDetalle, carpeta, nombreLimpio string) (*fichaCandidato, error) {
	if err := a.cortacircuitos.Permitir(); err != nil {
		return nil, err
	}
	if err := a.limitador.Esperar(ctx, PausaFicha); err != nil {
		return nil, err
	}

	// Cada ficha navega en una pestaña que nadie más usa a la vez: evita ERR_ABORTED por navegaciones simultáneas.
	var tabCtx context.Context
	var cancelTab context.CancelFunc
	conservar, nueva := false, false // conservar: la ficha terminó bien y dejó la pestaña en about:blank
	if a.muFicha.TryLock() {
		defer a.muFicha.Unlock()
		if nueva = a.tabFicha == nil || a.tabFicha.Err() != nil; nueva {
			a.tabFicha, a.cancelFicha = chromedp.NewContext(a.sesion())
		}
		tabCtx, cancelTab = a.tabFicha, a.cancelFicha
		defer func() {
			if !conservar {
				cancelTab()
			}
		}()
	} else {
		tabCtx, cancelTab = chromedp.NewContext(a.sesion())
		defer cancelTab()
	}
	detener := context.AfterFunc(ctx, cancelTab) // propagar la cancelación del llamador
	defer detener()

	// La primera Run de la pestaña reutilizable va sin plazo: su bucle de eventos vive lo que viva ese contexto.
	if nueva {
		if err := chromedp.Run(tabCtx); err != nil {
			return nil, fmt.Errorf("error abriendo la pestaña de fichas: %w", err)
		}
	}

	ctxTimeout, cancelTimeout := context.WithTimeout(tabCtx, 90*time.Second)
	defer cancelTimeout()

	if err := chromedp.Run(ctxTimeout, bloquearTrackers()); err != nil {
		return nil, fmt.Errorf("error preparando la pestaña de la ficha: %w", err)
	}

	ficha := &fichaCandidato{}
	var cookies []*network.Cookie
	var userAgent string

	if err := a.navegar(ctxTimeout, urlDetalle); err != nil {
		return nil, fmt.Errorf("error navegando a la ficha: %w", err)
	}

	// Esperar a que la ficha renderice contenido real (la página es dinámica) en vez de dormir fijo.
	esperarCondicion(ctxTimeout,
		`document.readyState === 'complete' && (document.body.innerText || '').length > 300`,
		10*time.Second, 250*time.Millisecond)
	registrarMovimiento(ctx, ctxTimeout, "ct_ficha_"+nombreLimpio)
	if err := a.verificarPagina(ctxTimeout); err != nil {
		return nil, fmt.Errorf("ficha del candidato: %w", err)
	}

	err := chromedp.Run(ctxTimeout,
		chromedp.Evaluate(scriptDatosFicha, &ficha.Datos),
		chromedp.Evaluate(`navigator.userAgent`, &userAgent),
		chromedp.ActionFunc(func(c context.Context) error {
			// Cookies de la sesión autenticada para descargar el archivo adjunto
			if cks, err := network.GetCookies().Do(c); err == nil {
				cookies = cks
			}

			// Captura rápida de la ficha (evidencia visual del perfil y del género)
			ficha.Captura = capturarEnAccion(c)

			// Generar PDF nativo del perfil de Computrabajo
			buf, _, err := page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				Do(c)
			if err == nil && len(buf) > 0 {
				ficha.PDF = buf
			}
			return nil
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("error extrayendo detalle de candidato: %w", err)
	}

	// Una ficha sin contenido indica que la página no cargó bien: se reintenta con pestaña nueva.
	if len(strings.TrimSpace(ficha.Datos.Perfil)) < 50 && len(ficha.PDF) == 0 {
		return nil, fmt.Errorf("la ficha del candidato llegó vacía")
	}

	// Hoja de vida original: primero fetch dentro del Chrome autenticado (misma sesión y pila TLS);
	// net/http solo como respaldo y nunca tras un bloqueo del portal.
	if ficha.Datos.URLCV != "" {
		ruta, errDesc := a.descargarCVViaBrowser(ctxTimeout, ficha.Datos.URLCV, carpeta, nombreLimpio)
		if errDesc != nil && !esErrorPortal(errDesc) {
			// Se conservan los dos errores: el log debe mostrar por qué falló cada vía, no solo la última.
			errNavegador := errDesc
			ruta, errDesc = a.descargarArchivoOriginal(ctx, ficha.Datos.URLCV, cookies, userAgent, carpeta, nombreLimpio)
			if errDesc != nil {
				errDesc = fmt.Errorf("navegador: %v; HTTP directo: %w", errNavegador, errDesc)
			}
		}
		if esErrorPortal(errDesc) {
			return nil, errDesc
		}
		if errDesc == nil {
			ficha.RutaCV = ruta
		} else {
			fmt.Printf("[!] No se pudo descargar la hoja de vida de %s: %v\n", nombreLimpio, errDesc)
		}
	}

	// about:blank deja de correr el JS del portal entre fichas y garantiza que la siguiente no lea esta
	// página si su navegación no llega; si falla (plazo vencido, pestaña colgada) la pestaña se descarta.
	conservar = chromedp.Run(ctxTimeout, chromedp.Navigate("about:blank")) == nil && ctx.Err() == nil
	return ficha, nil
}

// ExtraerDetalleCandidato navega a la ficha del postulante, extrae cédula, género, descarga el CV original (PDF o DOCX) y genera el perfil impreso.
func (a *AgenteComputrabajo) ExtraerDetalleCandidato(ctx context.Context, c *modelos.Candidato, carpetaCandidato string) error {
	nombreLimpio := LimpiarNombre(c.Nombre)

	var ficha *fichaCandidato
	reautenticado := false
	err := reintentar(ctx, 2, 3*time.Second, func(int) error {
		f, err := a.cargarFicha(ctx, c.URLDetalle, carpetaCandidato, nombreLimpio)
		if errors.Is(err, ErrSesionExpirada) && !reautenticado && !a.cortacircuitos.Abierto() {
			reautenticado = true
			a.invalidarVerificacion()
			if errAuth := a.AsegurarAutenticacion(ctx); errAuth != nil {
				return permanente(errAuth)
			}
			f, err = a.cargarFicha(ctx, c.URLDetalle, carpetaCandidato, nombreLimpio)
		}
		if esErrorPortal(err) {
			return permanente(err)
		}
		if err != nil {
			return err
		}
		ficha = f
		return nil
	})
	if err != nil {
		return fmt.Errorf("error extrayendo detalle de candidato: %w", err)
	}

	// La cédula se busca por varias vías, de la más confiable a la menos; cada intento queda
	// registrado para saber, si no aparece, qué se probó antes de pedírsela al candidato.
	c.IntentosCedula = nil
	c.Cedula = "No especificada"
	intento := func(metodo, cedula string) {
		c.IntentosCedula = append(c.IntentosCedula, modelos.IntentoCedula{Metodo: metodo, Hallada: cedula != ""})
		if cedula != "" && c.Cedula == "No especificada" {
			c.Cedula = cedula
		}
	}
	doc := soloDigitos(ficha.Datos.Doc)
	if len(doc) < 6 || len(doc) > 12 {
		doc = ""
	}
	intento("ficha_html", doc)

	// La edad solo se toma tal cual la declara la ficha; fuera de un rango laboral plausible se descarta.
	c.Edad = 0
	if e := ficha.Datos.Edad; e >= 16 && e <= 85 {
		c.Edad = e
	}

	c.CarpetaCandidato = carpetaCandidato
	GuardarCaptura(c, "perfil", ficha.Captura)
	AliasCaptura(c, "genero", "perfil") // el género se lee de esta misma ficha

	c.TextoPerfil = ficha.Datos.Perfil
	if g := strings.TrimSpace(ficha.Datos.Gen); g != "" && c.Genero == "" {
		c.Genero = g
	}

	// 1. Guardar perfil nativo de Computrabajo en PDF
	rutaPerfilPDF := filepath.Join(carpetaCandidato, fmt.Sprintf("perfil_computrabajo_%s.pdf", nombreLimpio))
	if len(ficha.PDF) > 0 {
		if err := utilidades.EscribirArchivoAtomico(rutaPerfilPDF, ficha.PDF, 0o644); err == nil {
			c.RutaPerfilPDF = rutaPerfilPDF
			c.RutaPDF = rutaPerfilPDF
		}
	}

	// 2. Hoja de vida original (PDF o DOCX)
	if ficha.Datos.URLCV != "" {
		c.URLDescargaCV = ficha.Datos.URLCV
	}
	if ficha.RutaCV != "" {
		c.RutaCVOriginal = ficha.RutaCV
		if strings.HasSuffix(strings.ToLower(ficha.RutaCV), ".pdf") {
			c.RutaPDF = ficha.RutaCV
		}
	}

	// 3. Si la ficha no la trae, buscarla en los textos: hoja de vida (PDF o Word), perfil impreso y
	// el texto de la ficha. Solo se prueba la siguiente vía si la anterior no la encontró.
	sinCedula := func() bool { return c.Cedula == "No especificada" }
	textoDe := func(ruta string, leer func(string) (string, error)) string {
		if ruta == "" {
			return ""
		}
		texto, err := leer(ruta)
		if err != nil {
			return ""
		}
		return texto
	}
	if sinCedula() && strings.HasSuffix(strings.ToLower(c.RutaCVOriginal), ".pdf") {
		intento("texto_pdf_cv", cedulaEnTexto(textoDe(c.RutaCVOriginal, utilidades.ExtraerTextoPDF)))
	}
	if sinCedula() && strings.HasSuffix(strings.ToLower(c.RutaCVOriginal), ".docx") {
		intento("texto_docx", cedulaEnTexto(textoDe(c.RutaCVOriginal, utilidades.ExtraerTextoDocx)))
	}
	if sinCedula() && strings.HasSuffix(strings.ToLower(c.RutaCVOriginal), ".doc") {
		intento("texto_doc", cedulaEnTexto(textoDe(c.RutaCVOriginal, utilidades.ExtraerTextoDoc)))
	}
	if sinCedula() && c.RutaPerfilPDF != "" {
		intento("texto_pdf_perfil", cedulaEnTexto(textoDe(c.RutaPerfilPDF, utilidades.ExtraerTextoPDF)))
	}
	if sinCedula() {
		intento("texto_perfil", cedulaEnTexto(c.TextoPerfil))
	}

	return nil
}

// cedulaEnTexto busca en un texto libre el primer número de documento plausible (6 a 12 dígitos)
// que siga a una etiqueta como "C.C.", "cédula" o "documento". Toma el primer grupo de la captura
// para no pegarle a la cédula el número que venga después ("C.C. 1035126774 311 234 5678").
func cedulaEnTexto(texto string) string {
	for _, m := range reDocumentoTexto.FindAllStringSubmatch(texto, -1) {
		if len(m) < 2 {
			continue
		}
		captura := strings.TrimSpace(m[1])
		candidatas := []string{captura}
		if grupos := strings.Fields(captura); len(grupos) > 1 {
			candidatas = []string{grupos[0], captura}
		}
		for _, candidata := range candidatas {
			if n := soloDigitos(candidata); len(n) >= 6 && len(n) <= 12 {
				return n
			}
		}
	}
	return ""
}

// detectarExtension decide .pdf/.docx/.doc por cabeceras HTTP y, si no son concluyentes, por los
// bytes mágicos del archivo.
func detectarExtension(cuerpo []byte, disposicion, tipoContenido string) string {
	disp := strings.ToLower(disposicion)
	ct := strings.ToLower(tipoContenido)

	switch {
	case strings.Contains(disp, ".docx") || strings.Contains(ct, "wordprocessingml"):
		return ".docx"
	case strings.Contains(disp, ".doc") || strings.Contains(ct, "msword"):
		return ".doc"
	}

	if len(cuerpo) >= 4 {
		switch {
		case cuerpo[0] == 0x25 && cuerpo[1] == 0x50 && cuerpo[2] == 0x44 && cuerpo[3] == 0x46: // %PDF
			return ".pdf"
		case cuerpo[0] == 0x50 && cuerpo[1] == 0x4B && cuerpo[2] == 0x03 && cuerpo[3] == 0x04: // PK.. (ZIP/DOCX)
			return ".docx"
		case cuerpo[0] == 0xD0 && cuerpo[1] == 0xCF && cuerpo[2] == 0x11 && cuerpo[3] == 0xE0: // OLE2 (DOC)
			return ".doc"
		}
	}
	return ".pdf"
}

// pareceHTML detecta cuando el servidor devolvió una página (p. ej. login) en lugar del archivo.
func pareceHTML(cuerpo []byte, tipoContenido string) bool {
	if strings.Contains(strings.ToLower(tipoContenido), "text/html") {
		return true
	}
	inicio := strings.ToLower(strings.TrimSpace(string(cuerpo[:min(len(cuerpo), 64)])))
	return strings.HasPrefix(inicio, "<!doctype html") || strings.HasPrefix(inicio, "<html")
}

// guardarCV valida el contenido descargado y lo persiste de forma atómica.
func guardarCV(cuerpo []byte, disposicion, tipoContenido, carpeta, nombreCandidato string) (string, error) {
	if len(cuerpo) < 10 {
		return "", fmt.Errorf("el archivo descargado está vacío o corrupto")
	}
	if pareceHTML(cuerpo, tipoContenido) {
		return "", fmt.Errorf("el servidor devolvió una página HTML en lugar del archivo (¿sesión expirada?)")
	}
	extension := detectarExtension(cuerpo, disposicion, tipoContenido)
	ruta := filepath.Join(carpeta, fmt.Sprintf("hoja_de_vida_original_%s%s", nombreCandidato, extension))
	if err := utilidades.EscribirArchivoAtomico(ruta, cuerpo, 0o644); err != nil {
		return "", fmt.Errorf("error guardando hoja de vida original: %w", err)
	}
	return ruta, nil
}

// descargarCVViaBrowser usa fetch dentro del navegador (con las cookies de sesión) y recibe el
// archivo como base64 mediante FileReader: mucho más liviano que serializar un array de bytes.
func (a *AgenteComputrabajo) descargarCVViaBrowser(
	ctx context.Context,
	urlDescarga string,
	carpetaDestino string,
	nombreCandidato string,
) (string, error) {
	if urlDescarga == "" {
		return "", fmt.Errorf("URL de descarga vacía")
	}

	scriptFetch := fmt.Sprintf(`
		(async () => {
			try {
				const resp = await fetch(%s, { credentials: 'include' });
				if (!resp.ok) return { error: 'HTTP ' + resp.status, status: resp.status, retryAfter: resp.headers.get('retry-after') || '' };
				const blob = await resp.blob();
				const dataUrl = await new Promise((ok, fail) => {
					const r = new FileReader();
					r.onload = () => ok(r.result);
					r.onerror = () => fail(r.error);
					r.readAsDataURL(blob);
				});
				return {
					base64: String(dataUrl).split(',')[1] || '',
					contentType: resp.headers.get('content-type') || '',
					disposition: resp.headers.get('content-disposition') || ''
				};
			} catch (e) {
				return { error: String(e && e.message || e) };
			}
		})()
	`, literalJS(urlDescarga))

	var resultado struct {
		Error       string `json:"error"`
		Status      int    `json:"status"`
		RetryAfter  string `json:"retryAfter"`
		Base64      string `json:"base64"`
		ContentType string `json:"contentType"`
		Disposition string `json:"disposition"`
	}
	if err := a.cortacircuitos.Permitir(); err != nil {
		return "", err
	}
	if err := chromedp.Run(ctx, chromedp.Evaluate(scriptFetch, &resultado, func(p *cdpruntime.EvaluateParams) *cdpruntime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		return "", fmt.Errorf("error ejecutando fetch en browser: %w", err)
	}
	if err := a.cortacircuitos.EvaluarRespuestaHTTP(resultado.Status, http.Header{"Retry-After": {resultado.RetryAfter}}); err != nil {
		return "", err
	}
	if resultado.Error != "" {
		return "", fmt.Errorf("error en fetch: %s", resultado.Error)
	}

	cuerpo, err := base64.StdEncoding.DecodeString(resultado.Base64)
	if err != nil {
		return "", fmt.Errorf("respuesta fetch inválida: %w", err)
	}
	if len(cuerpo) > maxBytesCV {
		return "", fmt.Errorf("archivo demasiado grande (%d bytes)", len(cuerpo))
	}
	return guardarCV(cuerpo, resultado.Disposition, resultado.ContentType, carpetaDestino, nombreCandidato)
}

// cookiesParaURL deja solo las cookies de Chrome que el navegador mismo enviaría a destino y que
// pertenecen a computrabajo.com: dominio (host exacto o sufijo con punto), ruta y Secure.
// Un destino fuera de computrabajo.com no recibe ninguna cookie de sesión.
func cookiesParaURL(cookies []*network.Cookie, destino *url.URL) []*http.Cookie {
	host := strings.ToLower(destino.Hostname())
	if !dominioComputrabajo(host) {
		return nil
	}
	ruta := destino.EscapedPath()
	if ruta == "" {
		ruta = "/"
	}
	var res []*http.Cookie
	for _, ck := range cookies {
		dominio := strings.ToLower(ck.Domain)
		if !dominioComputrabajo(strings.TrimPrefix(dominio, ".")) {
			continue
		}
		if strings.HasPrefix(dominio, ".") {
			if host != dominio[1:] && !strings.HasSuffix(host, dominio) {
				continue
			}
		} else if host != dominio { // cookie host-only
			continue
		}
		if !rutaCoincide(ruta, ck.Path) || (ck.Secure && destino.Scheme != "https") {
			continue
		}
		// Sanitizar valor para asegurar compatibilidad estricta con HTTP
		valLimpio := strings.Map(func(r rune) rune {
			if r < 32 || r >= 127 {
				return -1
			}
			return r
		}, ck.Value)
		if valLimpio != "" {
			res = append(res, &http.Cookie{Name: ck.Name, Value: valLimpio})
		}
	}
	return res
}

func dominioComputrabajo(host string) bool {
	return host == "computrabajo.com" || strings.HasSuffix(host, ".computrabajo.com")
}

// rutaCoincide aplica la coincidencia de rutas de RFC 6265 §5.1.4.
func rutaCoincide(rutaPeticion, rutaCookie string) bool {
	if rutaCookie == "" || rutaCookie == "/" || rutaPeticion == rutaCookie {
		return true
	}
	if !strings.HasPrefix(rutaPeticion, rutaCookie) {
		return false
	}
	return strings.HasSuffix(rutaCookie, "/") || rutaPeticion[len(rutaCookie)] == '/'
}

// descargarArchivoOriginal es el respaldo net/http de descargarCVViaBrowser: usa solo las cookies de
// Computrabajo aplicables a la URL y el UA real del navegador. Reintenta cortes de red y 5xx; un
// 429/403 abre el cortacircuitos y se detiene.
func (a *AgenteComputrabajo) descargarArchivoOriginal(
	ctx context.Context,
	urlDescarga string,
	cookies []*network.Cookie,
	userAgent string,
	carpetaDestino string,
	nombreCandidato string,
) (string, error) {
	if urlDescarga == "" {
		return "", fmt.Errorf("URL de descarga vacía")
	}
	destino, err := url.Parse(urlDescarga)
	if err != nil || (destino.Scheme != "https" && destino.Scheme != "http") {
		return "", fmt.Errorf("URL de descarga inválida: %q", urlDescarga)
	}
	if userAgent == "" {
		userAgent = userAgentChrome
	}
	cookiesDestino := cookiesParaURL(cookies, destino)

	var rutaFinal string
	err = reintentar(ctx, 3, time.Second, func(int) error {
		if err := a.cortacircuitos.Permitir(); err != nil {
			return permanente(err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlDescarga, nil)
		if err != nil {
			return permanente(err)
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Referer", "https://empresa.co.computrabajo.com/")
		for _, ck := range cookiesDestino {
			req.AddCookie(ck)
		}

		resp, err := a.http.Do(req)
		if err != nil {
			return fmt.Errorf("error al descargar archivo adjunto: %w", err)
		}
		defer resp.Body.Close()

		if err := a.cortacircuitos.EvaluarRespuestaHTTP(resp.StatusCode, resp.Header); err != nil {
			return permanente(err)
		}
		switch {
		case resp.StatusCode >= 500:
			return fmt.Errorf("código HTTP transitorio al descargar archivo: %d", resp.StatusCode)
		case resp.StatusCode != http.StatusOK:
			return permanente(fmt.Errorf("código HTTP no exitoso al descargar archivo: %d", resp.StatusCode))
		}

		cuerpo, err := io.ReadAll(io.LimitReader(resp.Body, maxBytesCV+1))
		if err != nil {
			return fmt.Errorf("error leyendo bytes del archivo descargado: %w", err)
		}
		if len(cuerpo) > maxBytesCV {
			return permanente(fmt.Errorf("archivo demasiado grande (> %d MB)", maxBytesCV>>20))
		}

		ruta, err := guardarCV(cuerpo, resp.Header.Get("Content-Disposition"), resp.Header.Get("Content-Type"), carpetaDestino, nombreCandidato)
		if err != nil {
			return permanente(err)
		}
		rutaFinal = ruta
		return nil
	})
	if err != nil {
		return "", err
	}
	return rutaFinal, nil
}

// LimpiarNombre sanitiza cadenas para su uso como nombres de archivo y carpeta.
func LimpiarNombre(texto string) string {
	limpio := reCaracteresInvalidos.ReplaceAllString(strings.TrimSpace(texto), "_")
	limpio = reEspacios.ReplaceAllString(limpio, "_")
	// Windows no admite nombres terminados en punto o espacio.
	return strings.TrimRight(limpio, ". ")
}
