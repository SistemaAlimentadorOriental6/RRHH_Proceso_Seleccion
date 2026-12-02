package agentes

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Errores sentinela del portal. Ninguno se reintenta: indican que hay que detener la corrida y
// avisar a RRHH (no se intenta evadir el bloqueo).
var (
	ErrCuentaEnUso           = errors.New("la cuenta de Computrabajo está en uso por otra sesión (Account/Used)")
	ErrPortalRestringido     = errors.New("Computrabajo restringió el acceso (HTTP 429/403 o expulsión repetida al login)")
	ErrDesafioVerificacion   = errors.New("Computrabajo mostró una página de verificación o bloqueo")
	ErrCortacircuitosAbierto = errors.New("cortacircuitos de Computrabajo abierto: no se harán más navegaciones en esta corrida")
)

// umbralRedireccionesLogin es cuántos episodios seguidos de expulsión a /Login (separados por una
// reautenticación y sin ninguna página válida entre ellos) abren el cortacircuitos.
const umbralRedireccionesLogin = 3

// RangoPausa es un intervalo [Min, Max] del que se sortea cada espera.
type RangoPausa struct {
	Min time.Duration
	Max time.Duration
}

// ConfiguracionRitmoComputrabajo define el ritmo de navegación y los filtros del recorrido.
type ConfiguracionRitmoComputrabajo struct {
	PausaEntrePaginas  RangoPausa
	PausaEntreFichas   RangoPausa
	PausaEntreVacantes RangoPausa
	// PausaEntreCargas separa las cargas incrementales ("cargar más"/scroll) de un mismo listado.
	PausaEntreCargas RangoPausa
	// CategoriasPermitidas acota las carpetas del embudo (parámetro cf=) que se recorren. Vacío = solo
	// la carpeta de la URL inicial (Recibidos); "todas" = todas las carpetas.
	CategoriasPermitidas []string
	// UmbralConocidosConsecutivos detiene el recorrido incremental tras K candidatos ya conocidos
	// seguidos (listado ordenado por más reciente). 0 = desactivado.
	UmbralConocidosConsecutivos int
	// EsperaVerificacion es cuánto se espera a que una persona complete la verificación en la ventana (0 = 5 min).
	EsperaVerificacion time.Duration
	// CaptchaAutomatico intenta marcar la casilla de reCAPTCHA y pulsar «Aceptar» sin ayuda humana
	// antes de caer al flujo manual. Si Google muestra el reto de imágenes, se conserva el flujo manual.
	CaptchaAutomatico bool
}

// ConfiguracionRitmoPorDefecto devuelve un ritmo prudente para una cuenta empresarial.
func ConfiguracionRitmoPorDefecto() ConfiguracionRitmoComputrabajo {
	return ConfiguracionRitmoComputrabajo{
		PausaEntrePaginas:  RangoPausa{Min: 2 * time.Second, Max: 4500 * time.Millisecond},
		PausaEntreFichas:   RangoPausa{Min: 3 * time.Second, Max: 6500 * time.Millisecond},
		PausaEntreVacantes: RangoPausa{Min: 6 * time.Second, Max: 12 * time.Second},
		PausaEntreCargas:   RangoPausa{Min: 900 * time.Millisecond, Max: 2200 * time.Millisecond},
		CaptchaAutomatico:  false,
	}
}

// categoriaPermitida indica si una página de listado (rawURL) puede recorrerse partiendo de urlInicial.
// Sin CategoriasPermitidas solo se sigue la carpeta cf= de urlInicial (Recibidos): las demás carpetas
// (Seleccionados, Descartados…) son decisiones del reclutador y recorrerlas multiplica las visitas al
// portal. "todas" vuelve a recorrer todas. Las páginas sin cf= (paginación de la vista principal)
// siempre se permiten.
func (c ConfiguracionRitmoComputrabajo) categoriaPermitida(urlInicial, rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	cf := strings.TrimSpace(u.Query().Get("cf"))
	if cf == "" {
		return true
	}
	if len(c.CategoriasPermitidas) == 0 {
		ini, err := url.Parse(urlInicial)
		return err == nil && strings.EqualFold(strings.TrimSpace(ini.Query().Get("cf")), cf)
	}
	for _, permitida := range c.CategoriasPermitidas {
		p := strings.TrimSpace(permitida)
		if strings.EqualFold(p, "todas") || strings.EqualFold(p, cf) {
			return true
		}
	}
	return false
}

// TipoPausa distingue los momentos del recorrido que llevan espera.
type TipoPausa int

const (
	PausaPagina TipoPausa = iota
	PausaFicha
	PausaVacante
	PausaCargaMas
)

// LimitadorRitmo espera entre acciones del recorrido. Devuelve ctx.Err() si se cancela.
type LimitadorRitmo interface {
	Esperar(ctx context.Context, tipo TipoPausa) error
}

// FuncionEspera duerme d respetando ctx.
type FuncionEspera func(ctx context.Context, d time.Duration) error

// LimitadorRitmoConJitter sortea cada espera dentro del rango configurado.
type LimitadorRitmoConJitter struct {
	cfg       ConfiguracionRitmoComputrabajo
	esperar   FuncionEspera
	mu        sync.Mutex // el generador inyectado puede no ser seguro para goroutines
	aleatorio func() float64
}

// NuevoLimitadorRitmoConJitter crea el limitador con reloj real y azar no determinista.
func NuevoLimitadorRitmoConJitter(cfg ConfiguracionRitmoComputrabajo) *LimitadorRitmoConJitter {
	return NuevoLimitadorRitmoConDependencias(cfg, nil, nil)
}

// NuevoLimitadorRitmoConDependencias permite inyectar la espera y el generador ([0,1)) para pruebas.
// Un argumento nil usa la implementación real.
func NuevoLimitadorRitmoConDependencias(cfg ConfiguracionRitmoComputrabajo, esperar FuncionEspera, aleatorio func() float64) *LimitadorRitmoConJitter {
	if esperar == nil {
		esperar = func(ctx context.Context, d time.Duration) error {
			if !dormir(ctx, d) {
				return ctx.Err()
			}
			return nil
		}
	}
	if aleatorio == nil {
		aleatorio = rand.Float64
	}
	return &LimitadorRitmoConJitter{cfg: cfg, esperar: esperar, aleatorio: aleatorio}
}

// Duracion sortea la espera de un tipo de pausa (expuesta para pruebas y registro).
func (l *LimitadorRitmoConJitter) Duracion(tipo TipoPausa) time.Duration {
	var r RangoPausa
	switch tipo {
	case PausaPagina:
		r = l.cfg.PausaEntrePaginas
	case PausaFicha:
		r = l.cfg.PausaEntreFichas
	case PausaVacante:
		r = l.cfg.PausaEntreVacantes
	case PausaCargaMas:
		r = l.cfg.PausaEntreCargas
	}
	if r.Min < 0 {
		r.Min = 0
	}
	if r.Max <= r.Min {
		return r.Min
	}
	l.mu.Lock()
	f := l.aleatorio()
	l.mu.Unlock()
	return r.Min + time.Duration(f*float64(r.Max-r.Min))
}

func (l *LimitadorRitmoConJitter) Esperar(ctx context.Context, tipo TipoPausa) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d := l.Duracion(tipo)
	if d <= 0 {
		return nil
	}
	return l.esperar(ctx, d)
}

// EstadoPagina es lo que se lee de la pestaña tras navegar, para decidir si el portal la bloqueó.
type EstadoPagina struct {
	URL              string
	Titulo           string
	ElementosDesafio []string // selectores de retos (captcha, challenge) presentes en el DOM
}

// EstadoCortacircuitos expone por qué y hasta cuándo se detuvo la corrida.
type EstadoCortacircuitos interface {
	Abierto() bool
	Motivo() error
	// ReintentarDespues es el instante sugerido por Retry-After; cero si el portal no lo indicó.
	ReintentarDespues() time.Time
	// EnfriamientoHasta es desde cuándo se puede volver a entrar tras una verificación o restricción
	// (enfriamiento después de abrirse, o Retry-After si es más tarde); cero si no hay que esperar.
	EnfriamientoHasta(enfriamiento time.Duration) time.Time
}

// CortacircuitosPortal decide si se puede seguir navegando y se abre ante señales de bloqueo.
type CortacircuitosPortal interface {
	EstadoCortacircuitos
	// Permitir devuelve ErrCortacircuitosAbierto (envolviendo el motivo) si ya no se debe navegar.
	Permitir() error
	EvaluarRespuestaHTTP(codigo int, cabeceras http.Header) error
	// EvaluarPagina devuelve ErrSesionExpirada ante un /Login aislado; los bloqueos abren el cortacircuitos.
	EvaluarPagina(p EstadoPagina) error
	// RegistrarAutenticacion marca un inicio de sesión exitoso (cierra el episodio de /Login vigente).
	RegistrarAutenticacion()
	// Reiniciar cierra el cortacircuitos para una corrida nueva.
	Reiniciar()
	// ReiniciarSiEnfriado cierra el cortacircuitos salvo que siga en enfriamiento; entonces lo deja
	// abierto y devuelve EnfriamientoHasta.
	ReiniciarSiEnfriado(enfriamiento time.Duration) time.Time
}

// CortacircuitosComputrabajo es seguro para uso concurrente.
type CortacircuitosComputrabajo struct {
	mu                sync.Mutex
	ahora             func() time.Time
	motivo            error
	abiertoEn         time.Time
	reintentarDespues time.Time
	episodiosLogin    int
	enEpisodioLogin   bool // varias pestañas expulsadas a la vez cuentan como un solo episodio
	alAbrir           func(motivo error)
}

// ConAvisoApertura registra a quién avisar (en otra goroutine) cada vez que el cortacircuitos se abre.
// Debe llamarse antes de usarlo.
func (c *CortacircuitosComputrabajo) ConAvisoApertura(f func(motivo error)) *CortacircuitosComputrabajo {
	c.alAbrir = f
	return c
}

func NuevoCortacircuitosComputrabajo() *CortacircuitosComputrabajo {
	return NuevoCortacircuitosComputrabajoConReloj(nil)
}

// NuevoCortacircuitosComputrabajoConReloj inyecta el reloj (nil = time.Now) para pruebas de Retry-After.
func NuevoCortacircuitosComputrabajoConReloj(ahora func() time.Time) *CortacircuitosComputrabajo {
	if ahora == nil {
		ahora = time.Now
	}
	return &CortacircuitosComputrabajo{ahora: ahora}
}

func (c *CortacircuitosComputrabajo) Abierto() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.motivo != nil
}

func (c *CortacircuitosComputrabajo) Motivo() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.motivo
}

func (c *CortacircuitosComputrabajo) ReintentarDespues() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reintentarDespues
}

func (c *CortacircuitosComputrabajo) Permitir() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.errorAbiertoLocked()
}

func (c *CortacircuitosComputrabajo) RegistrarAutenticacion() {
	c.mu.Lock()
	c.enEpisodioLogin = false
	c.mu.Unlock()
}

func (c *CortacircuitosComputrabajo) Reiniciar() {
	c.mu.Lock()
	c.reiniciarLocked()
	c.mu.Unlock()
}

func (c *CortacircuitosComputrabajo) reiniciarLocked() {
	c.motivo, c.abiertoEn, c.reintentarDespues = nil, time.Time{}, time.Time{}
	c.episodiosLogin, c.enEpisodioLogin = 0, false
}

func (c *CortacircuitosComputrabajo) EnfriamientoHasta(enfriamiento time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.enfriamientoHastaLocked(enfriamiento)
}

// ReiniciarSiEnfriado comprueba y reinicia bajo el mismo candado: una alerta que llegue en medio no se borra.
func (c *CortacircuitosComputrabajo) ReiniciarSiEnfriado(enfriamiento time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if hasta := c.enfriamientoHastaLocked(enfriamiento); !hasta.IsZero() {
		return hasta
	}
	c.reiniciarLocked()
	return time.Time{}
}

// enfriamientoHastaLocked: la cuenta en uso no enfría (es otra sesión humana, se reintenta al cerrarla).
func (c *CortacircuitosComputrabajo) enfriamientoHastaLocked(enfriamiento time.Duration) time.Time {
	if c.motivo == nil || errors.Is(c.motivo, ErrCuentaEnUso) {
		return time.Time{}
	}
	hasta := c.abiertoEn.Add(enfriamiento)
	if c.reintentarDespues.After(hasta) {
		hasta = c.reintentarDespues
	}
	if !c.ahora().Before(hasta) {
		return time.Time{}
	}
	return hasta
}

func (c *CortacircuitosComputrabajo) EvaluarRespuestaHTTP(codigo int, cabeceras http.Header) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.errorAbiertoLocked(); err != nil {
		return err
	}
	if codigo != http.StatusTooManyRequests && codigo != http.StatusForbidden {
		return nil
	}
	if cabeceras != nil {
		c.reintentarDespues = parsearRetryAfter(cabeceras.Get("Retry-After"), c.ahora())
	}
	return c.abrirLocked(fmt.Errorf("%w: HTTP %d", ErrPortalRestringido, codigo))
}

var (
	// Rutas propias de retos anti-bot conocidos (Cloudflare, PerimeterX, DataDome, Imperva...).
	fragmentosURLDesafio = []string{"/cdn-cgi/challenge-platform", "captcha", "/challenge", "/blocked", "_incapsula_resource"}
	frasesTituloDesafio  = []string{
		"just a moment", "attention required", "access denied", "acceso denegado", "verify you are human",
		"verifica que eres humano", "verificación de seguridad", "security check", "are you a robot",
	}
)

func (c *CortacircuitosComputrabajo) EvaluarPagina(p EstadoPagina) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.errorAbiertoLocked(); err != nil {
		return err
	}
	urlMin := strings.ToLower(p.URL)
	if strings.Contains(urlMin, "account/used") {
		return c.abrirLocked(ErrCuentaEnUso)
	}
	for _, f := range fragmentosURLDesafio {
		if strings.Contains(urlMin, f) {
			return c.abrirLocked(fmt.Errorf("%w: URL %s", ErrDesafioVerificacion, p.URL))
		}
	}
	if len(p.ElementosDesafio) > 0 {
		return c.abrirLocked(fmt.Errorf("%w: %s", ErrDesafioVerificacion, strings.Join(p.ElementosDesafio, ", ")))
	}
	tituloMin := strings.ToLower(p.Titulo)
	for _, f := range frasesTituloDesafio {
		if strings.Contains(tituloMin, f) {
			return c.abrirLocked(fmt.Errorf("%w: título %q", ErrDesafioVerificacion, p.Titulo))
		}
	}
	if esURLLogin(p.URL) {
		if !c.enEpisodioLogin {
			c.enEpisodioLogin = true
			c.episodiosLogin++
		}
		if c.episodiosLogin >= umbralRedireccionesLogin {
			return c.abrirLocked(fmt.Errorf("%w: %d expulsiones seguidas a /Login: %w", ErrPortalRestringido, c.episodiosLogin, ErrSesionExpirada))
		}
		return ErrSesionExpirada
	}
	c.episodiosLogin, c.enEpisodioLogin = 0, false
	return nil
}

func (c *CortacircuitosComputrabajo) abrirLocked(motivo error) error {
	if c.motivo == nil {
		c.motivo, c.abiertoEn = motivo, c.ahora()
		if c.alAbrir != nil {
			go c.alAbrir(motivo) // fuera del candado: el aviso consulta el propio cortacircuitos
		}
	}
	return c.errorAbiertoLocked()
}

func (c *CortacircuitosComputrabajo) errorAbiertoLocked() error {
	if c.motivo == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrCortacircuitosAbierto, c.motivo)
}

func esURLLogin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return strings.Contains(strings.ToLower(raw), "/login")
	}
	return strings.Contains(strings.ToLower(u.Path), "/login")
}

// parsearRetryAfter admite segundos o fecha HTTP; devuelve cero si no hay valor válido.
func parsearRetryAfter(valor string, ahora time.Time) time.Time {
	valor = strings.TrimSpace(valor)
	if valor == "" {
		return time.Time{}
	}
	if seg, err := strconv.Atoi(valor); err == nil && seg >= 0 {
		return ahora.Add(time.Duration(seg) * time.Second)
	}
	if t, err := http.ParseTime(valor); err == nil {
		return t
	}
	return time.Time{}
}

// EsErrorBloqueoPortal indica si err corresponde a una detención del portal (cortacircuitos, cuenta en uso,
// restricción HTTP 429/403 o verificación requerida) que debe frenar la corrida actual sin reintentos.
func EsErrorBloqueoPortal(err error) bool {
	return errors.Is(err, ErrCortacircuitosAbierto) ||
		errors.Is(err, ErrCuentaEnUso) ||
		errors.Is(err, ErrPortalRestringido) ||
		errors.Is(err, ErrDesafioVerificacion)
}

// esErrorPortal indica errores que deben cortar el recorrido sin reintentos ni páginas siguientes.
func esErrorPortal(err error) bool {
	return EsErrorBloqueoPortal(err) || errors.Is(err, ErrSesionExpirada)
}
