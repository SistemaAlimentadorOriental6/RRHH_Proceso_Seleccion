package servidor

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/almacen"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
)

// CoordinadorValidadores serializa el uso de ADRES, los demás validadores y el renderizador global (ISP):
// lo comparten el correo, los análisis de vacantes y las reanudaciones, y corre 24/7.
type CoordinadorValidadores interface {
	AdquirirValidadores(ctx context.Context) error
	LiberarValidadores()
}

// LectorUltimaSincronizacionDB repone "ultima_en" desde la base tras un reinicio.
type LectorUltimaSincronizacionDB interface {
	UltimaSincronizacionComputrabajo(ctx context.Context) (*time.Time, error)
}

// calendarioPorDefecto son las ventanas de siempre (08:00, 12:00, 17:00 L-V, America/Bogota).
func calendarioPorDefecto() *CalendarioVentanas {
	cal, err := NuevoCalendarioVentanas([]string{"08:00", "12:00", "17:00"},
		[]time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday},
		"America/Bogota", 210*time.Minute)
	if err != nil {
		panic(err) // valores fijos: solo falla si se rompe el código
	}
	return cal
}

// calendarioDesdeConfiguracion arma el calendario de la configuración; si es inválida usa el de siempre
// (nunca deja el portal abierto por un .env mal escrito).
func calendarioDesdeConfiguracion(cfg *configuracion.Configuracion) *CalendarioVentanas {
	if cfg == nil {
		return calendarioPorDefecto()
	}
	v := cfg.Ventanas
	cal, err := NuevoCalendarioVentanas(v.Horarios, v.Dias, v.ZonaHoraria, v.TimeoutCorrida)
	if err != nil {
		log.Printf("[!] Ventanas de Computrabajo inválidas (%v): se usan 08:00, 12:00 y 17:00 L-V", err)
		return calendarioPorDefecto()
	}
	return cal
}

// ReiniciadorCortacircuitos permite limpiar el estado del cortacircuitos al iniciar un análisis manual nuevo.
// Devuelve, por índice de cuenta, un *ErrCuentaEnEnfriamiento para las que siguen detenidas.
type ReiniciadorCortacircuitos interface {
	ReiniciarCortacircuitos() map[int]error
}

// DescriptorAlertaCuenta explica a RRHH una alerta del portal en una cuenta concreta.
type DescriptorAlertaCuenta interface {
	MensajeAlertaCuenta(cuenta int, alerta error) string
}

// politicaPorDefecto selecciona la política con botón manual si está habilitado en configuración, o estricta por seguridad.
func politicaPorDefecto(cfg *configuracion.Configuracion) PoliticaAccesoPortal {
	cal := calendarioDesdeConfiguracion(cfg)
	if cfg != nil && cfg.Ventanas.PermiteManual {
		return NuevaPoliticaAccesoComputrabajoConManual(cal)
	}
	return NuevaPoliticaAccesoComputrabajoEstricta(cal)
}

// ritmoDesdeConfiguracion traduce las pausas RRHH_CT_* al formato del agente.
func ritmoDesdeConfiguracion(r configuracion.RitmoComputrabajo) agentes.ConfiguracionRitmoComputrabajo {
	ritmo := agentes.ConfiguracionRitmoPorDefecto()
	rango := func(origen configuracion.RangoPausa, destino *agentes.RangoPausa) {
		if origen.Max > 0 {
			*destino = agentes.RangoPausa{Min: origen.Min, Max: origen.Max}
		}
	}
	rango(r.PausaPagina, &ritmo.PausaEntrePaginas)
	rango(r.PausaFicha, &ritmo.PausaEntreFichas)
	rango(r.PausaVacante, &ritmo.PausaEntreVacantes)
	rango(r.PausaCarga, &ritmo.PausaEntreCargas)
	ritmo.UmbralConocidosConsecutivos = r.UmbralConocidos
	ritmo.CategoriasPermitidas = r.CategoriasCF
	ritmo.EsperaVerificacion = r.EsperaVerificacion
	ritmo.CaptchaAutomatico = r.CaptchaAutomatico
	return ritmo
}

// ConPoliticaAcceso reemplaza la política de acceso al portal (las pruebas inyectan una permisiva).
func (c *ControladorRRHH) ConPoliticaAcceso(p PoliticaAccesoPortal) {
	c.politica = p
	if c.servicioSincronizacion != nil {
		c.servicioSincronizacion.ConPoliticaAcceso(p, c.ahora)
	}
	if c.servicioAnalisis != nil {
		c.servicioAnalisis.ConPoliticaAcceso(p, c.ahora)
	}
}

func (c *ControladorRRHH) ahora() time.Time { return c.ahoraSIES24() }

// permitirComputrabajo es el último candado antes de abrir el navegador del portal.
func (c *ControladorRRHH) permitirComputrabajo() error {
	if c.politica == nil {
		return errors.New("no hay política de acceso a Computrabajo configurada")
	}
	return c.politica.PuedeAccederComputrabajo(c.ahora(), c.ejecucionProgramada.Load())
}

// CorridaProgramadaEnCurso dice si el planificador tiene una ventana abierta (y usa el navegador).
func (c *ControladorRRHH) CorridaProgramadaEnCurso() bool { return c.ejecucionProgramada.Load() }

// permitirComputrabajoManual valida siempre una petición iniciada por usuario (nunca hereda el estado de corrida).
func (c *ControladorRRHH) permitirComputrabajoManual() error {
	if c.politica == nil {
		return errors.New("no hay política de acceso a Computrabajo configurada")
	}
	return c.politica.PuedeAccederComputrabajo(c.ahora(), false)
}

// AdquirirValidadores toma el semáforo de los validadores externos.
func (c *ControladorRRHH) AdquirirValidadores(ctx context.Context) error {
	select {
	case c.semValidadores <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// LiberarValidadores suelta el semáforo de los validadores externos.
func (c *ControladorRRHH) LiberarValidadores() { <-c.semValidadores }

// ReiniciarCortacircuitos cierra el cortacircuitos de cada cuenta salvo las que siguen en enfriamiento tras
// una verificación o restricción (RRHH_CT_ENFRIAMIENTO_MIN). Lo llaman el análisis manual y cada ventana.
func (c *ControladorRRHH) ReiniciarCortacircuitos() map[int]error {
	enfriadas := map[int]error{}
	for i, cc := range c.cortacircuitosCT {
		if hasta := cc.ReiniciarSiEnfriado(c.cfg.RitmoCT.Enfriamiento); !hasta.IsZero() {
			enfriadas[i] = &ErrCuentaEnEnfriamiento{
				Cuenta: i + 1, Usuario: c.usuarioCuenta(i), Hasta: hasta.UTC(), HoraLocal: horaColombia(hasta),
			}
		}
	}
	return enfriadas
}

// ErrCuentaEnEnfriamiento rechaza, antes de abrir Chrome, el análisis de una cuenta que el portal detuvo por
// verificación o restricción y que aún no cumple el enfriamiento.
type ErrCuentaEnEnfriamiento struct {
	Cuenta    int       `json:"cuenta"` // 1, 2… como la ve RRHH
	Usuario   string    `json:"usuario,omitempty"`
	Hasta     time.Time `json:"hasta"`      // UTC
	HoraLocal string    `json:"hora_local"` // HH:MM, America/Bogota
}

func (e *ErrCuentaEnEnfriamiento) Error() string {
	return "Computrabajo detuvo la " + nombreCuenta(e.Cuenta-1, e.Usuario) + " por una verificación o restricción: " +
		instruccionVerificacion(e.Hasta)
}

func nombreCuenta(cuenta int, usuario string) string {
	n := "cuenta " + strconv.Itoa(cuenta+1)
	if usuario != "" {
		n += " (" + usuario + ")"
	}
	return n
}

// horaColombia da HH:MM y, si no es hoy en Colombia, también la fecha (un Retry-After largo cae otro día).
func horaColombia(t time.Time) string {
	local := t.In(zonaColombia())
	if local.Format("2006-01-02") != ahoraColombia().Format("2006-01-02") {
		return local.Format("02/01 15:04")
	}
	return local.Format("15:04")
}

func instruccionVerificacion(hasta time.Time) string {
	msg := "entre a Computrabajo con esa cuenta en su navegador y complete la verificación"
	if !hasta.IsZero() {
		msg += "; se puede volver a analizar esa cuenta desde las " + horaColombia(hasta) + " (hora Colombia)"
	}
	return msg
}

// MensajeAlertaCuenta dice qué cuenta detuvo el portal, qué debe hacer una persona y desde qué hora reintentar.
func (c *ControladorRRHH) MensajeAlertaCuenta(cuenta int, alerta error) string {
	nombre := nombreCuenta(cuenta, c.usuarioCuenta(cuenta))
	if errors.Is(alerta, agentes.ErrCuentaEnUso) {
		return "La " + nombre + " está abierta en otra sesión de Computrabajo; ciérrela allí y vuelva a analizar"
	}
	var hasta time.Time
	if cuenta >= 0 && cuenta < len(c.cortacircuitosCT) {
		hasta = c.cortacircuitosCT[cuenta].EnfriamientoHasta(c.cfg.RitmoCT.Enfriamiento)
	}
	return "Alerta en la " + nombre + ": " + instruccionVerificacion(hasta)
}

// usuarioCuenta es el usuario de Computrabajo de la cuenta (la persona de RRHH que debe entrar).
func (c *ControladorRRHH) usuarioCuenta(cuenta int) string {
	if c.cfg == nil {
		return ""
	}
	if cuentas := c.cfg.CuentasComputrabajo(); cuenta >= 0 && cuenta < len(cuentas) {
		return cuentas[cuenta].UsuarioComputrabajo
	}
	return ""
}

// AlertaPortal devuelve el motivo si el cortacircuitos de la cuenta está abierto.
func (c *ControladorRRHH) AlertaPortal(cuenta int) error {
	if cuenta < 0 || cuenta >= len(c.cortacircuitosCT) {
		return nil
	}
	return c.cortacircuitosCT[cuenta].Motivo()
}

// erroresBloqueoPortal son las señales del portal tras las que no se sigue navegando en la corrida.
// Las causas específicas van antes que ErrCortacircuitosAbierto para no perder la clasificación
// (restricción global 429/403 vs. incidente propio de una cuenta) cuando el error llega envuelto o en texto.
var erroresBloqueoPortal = []error{
	agentes.ErrPortalRestringido, agentes.ErrCuentaEnUso, agentes.ErrDesafioVerificacion, agentes.ErrCortacircuitosAbierto,
}

// bloqueoPortalEn reconoce una señal de bloqueo en un error o, si el error ya se volvió texto (el
// mensaje final de un job), en su mensaje.
func bloqueoPortalEn(err error, mensaje string) error {
	for _, b := range erroresBloqueoPortal {
		if errors.Is(err, b) || (mensaje != "" && strings.Contains(mensaje, b.Error())) {
			return b
		}
	}
	return nil
}

// ManejarCorridasProgramadas sirve GET /api/v2/computrabajo/corridas (solo lectura).
func (c *ControladorRRHH) ManejarCorridasProgramadas(w http.ResponseWriter, r *http.Request) {
	if c.lectorCorridas == nil {
		responderErrorV2(w, http.StatusServiceUnavailable, "BASE_DATOS_NO_DISPONIBLE", "La base de datos no está disponible", nil)
		return
	}
	limite := 50
	if v := strings.TrimSpace(r.URL.Query().Get("limite")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			responderErrorV2(w, http.StatusBadRequest, "PARAMETRO_INVALIDO", "limite debe estar entre 1 y 200", nil)
			return
		}
		limite = n
	}
	lista, err := c.lectorCorridas.ListarCorridasProgramadas(r.Context(), limite)
	if errors.Is(err, almacen.ErrCorridasProgramadasPendiente) {
		responderErrorV2(w, http.StatusServiceUnavailable, "MIGRACION_PENDIENTE", err.Error(), nil)
		return
	}
	if err != nil {
		traducirErrorV2(w, err)
		return
	}
	if lista == nil {
		lista = []modelos.CorridaProgramada{}
	}
	ResponderJSON(w, http.StatusOK, map[string]any{"corridas": lista})
}
