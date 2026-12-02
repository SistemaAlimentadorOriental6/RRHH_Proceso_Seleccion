package servidor

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/notificaciones"
)

// Estados de una cuenta de Computrabajo que ve RRHH en la pantalla de validación.
const (
	cuentaActiva           = "activo"
	cuentaResolviendo      = "resolviendo_captcha" // el portal espera la casilla "No soy un robot" en la ventana de Chrome
	cuentaEnEnfriamiento   = "en_enfriamiento"     // detenida; se reanuda sola al cumplirse Hasta
	cuentaRequiereAtencion = "requiere_atencion"   // detenida y nadie la va a reanudar sola
)

// EstadoCuentaPortal es lo que sirve GET /api/v2/computrabajo/cuentas y el evento SSE "cuenta_portal".
type EstadoCuentaPortal struct {
	Cuenta  int        `json:"cuenta"` // 1, 2… como la ve RRHH
	Usuario string     `json:"usuario,omitempty"`
	Estado  string     `json:"estado"`
	Motivo  string     `json:"motivo,omitempty"` // causa exacta que dio el portal
	Hasta   *time.Time `json:"hasta,omitempty"`  // fin del enfriamiento (UTC)
	// Reintentos automáticos gastados en este incidente, de ReintentosMax.
	Reintentos    int    `json:"reintentos"`
	ReintentosMax int    `json:"reintentos_max"`
	Grupo         string `json:"grupo"` // lo que se reanuda al habilitarla
}

// seguimientoCuenta es el incidente en curso de una cuenta (protegido por muCuentas).
type seguimientoCuenta struct {
	verificando bool
	reintentos  int
	apertura    time.Time // última vez que se abrió el cortacircuitos: identifica el incidente
	agotada     bool      // ya no se reanuda sola
	reanudaEn   time.Time // cuándo se relanza sola una cuenta en uso (no tiene enfriamiento propio)
}

// clasificarCuenta decide el estado visible a partir del cortacircuitos y del seguimiento.
func clasificarCuenta(verificando bool, motivo error, enfriando, agotada bool) string {
	switch {
	case verificando:
		return cuentaResolviendo
	case motivo == nil:
		return cuentaActiva
	case agotada || !enfriando:
		return cuentaRequiereAtencion
	}
	return cuentaEnEnfriamiento
}

func (c *ControladorRRHH) estadoCuenta(cuenta int) EstadoCuentaPortal {
	c.muCuentas.Lock()
	s := c.cuentasCT[cuenta]
	c.muCuentas.Unlock()
	cc := c.cortacircuitosCT[cuenta]
	motivo := cc.Motivo()
	hasta := cc.EnfriamientoHasta(c.cfg.RitmoCT.Enfriamiento)
	// La cuenta en uso no enfría, pero se reintenta sola: se muestra como espera con hora de reanudación.
	if hasta.IsZero() && errors.Is(motivo, agentes.ErrCuentaEnUso) && !s.agotada && c.ahora().Before(s.reanudaEn) {
		hasta = s.reanudaEn
	}
	e := EstadoCuentaPortal{
		Cuenta: cuenta + 1, Usuario: c.usuarioCuenta(cuenta),
		Estado:     clasificarCuenta(s.verificando, motivo, !hasta.IsZero(), s.agotada),
		Reintentos: s.reintentos, ReintentosMax: c.cfg.RitmoCT.ReanudacionMax, Grupo: SlugGrupoOperadorConductor,
	}
	switch {
	case s.verificando:
		e.Motivo = "Computrabajo pide la verificación «No soy un robot»: complete la casilla y pulse Aceptar en la ventana de Chrome del servidor"
	case motivo != nil:
		e.Motivo = motivo.Error()
		if !hasta.IsZero() {
			h := hasta.UTC()
			e.Hasta = &h
		}
	}
	return e
}

// marcarVerificacion la llama el agente cuando el portal muestra /AccesControl (true) y cuando deja de esperar.
func (c *ControladorRRHH) marcarVerificacion(cuenta int, pendiente bool) {
	c.muCuentas.Lock()
	c.cuentasCT[cuenta].verificando = pendiente
	c.muCuentas.Unlock()
	if pendiente {
		log.Printf("[!] Computrabajo cuenta %d: verificación «No soy un robot» pendiente en la ventana de Chrome", cuenta+1)
	} else if c.cortacircuitosCT[cuenta].Motivo() == nil {
		log.Printf("[+] Computrabajo cuenta %d: verificación superada; el análisis continúa", cuenta+1)
	}
	c.avisarCuenta(cuenta, pendiente)
}

// alAbrirCuenta la llama el cortacircuitos al detener la cuenta: deja el motivo en el log, alerta y programa
// la reanudación al terminar el enfriamiento.
func (c *ControladorRRHH) alAbrirCuenta(cuenta int, motivo error) {
	r := c.cfg.RitmoCT
	ahora := c.ahora()
	c.muCuentas.Lock()
	s := &c.cuentasCT[cuenta]
	// Tras un buen rato sin detenciones es un incidente nuevo: recupera sus reintentos.
	if ahora.Sub(s.apertura) > max(2*time.Hour, 3*r.Enfriamiento) {
		s.reintentos, s.agotada = 0, false
	}
	s.apertura = ahora
	// Una cuenta en uso (otra sesión abierta) también se reintenta sola, tras esperar el enfriamiento.
	auto := r.ReanudacionAutomatica && !s.agotada && s.reintentos < r.ReanudacionMax
	if auto {
		s.reintentos++
		if errors.Is(motivo, agentes.ErrCuentaEnUso) {
			s.reanudaEn = ahora.Add(r.Enfriamiento)
		}
	} else {
		s.agotada = true
	}
	intento := s.reintentos
	c.muCuentas.Unlock()

	log.Printf("[!] Computrabajo detuvo la cuenta %d (%s): %v [reanudación automática: %t, intento %d/%d]",
		cuenta+1, c.usuarioCuenta(cuenta), motivo, auto, intento, r.ReanudacionMax)
	c.avisarCuenta(cuenta, true)
	if auto {
		go c.reanudarTrasEnfriamiento(cuenta, ahora)
	}
}

// reanudarTrasEnfriamiento espera el enfriamiento del incidente y relanza el análisis del grupo sin esperar a
// la siguiente ventana. Si mientras tanto alguien habilitó la cuenta o hubo otro incidente, no hace nada.
func (c *ControladorRRHH) reanudarTrasEnfriamiento(cuenta int, apertura time.Time) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] reanudación de la cuenta %d: %v", cuenta+1, r)
		}
	}()
	cc := c.cortacircuitosCT[cuenta]
	vigente := func() bool {
		c.muCuentas.Lock()
		defer c.muCuentas.Unlock()
		return c.cuentasCT[cuenta].apertura.Equal(apertura) && cc.Motivo() != nil
	}
	espera := time.Duration(0)
	if hasta := cc.EnfriamientoHasta(c.cfg.RitmoCT.Enfriamiento); !hasta.IsZero() {
		espera = hasta.Sub(c.ahora())
	} else if errors.Is(cc.Motivo(), agentes.ErrCuentaEnUso) {
		espera = c.cfg.RitmoCT.Enfriamiento
	}
	if espera > 0 && !esperarReal(c.base, espera+time.Second) {
		return
	}
	// Si otro análisis ocupa el servicio (correo, corrida programada) se le da hasta 30 min.
	for intento := 0; intento < 30 && vigente(); intento++ {
		resp, err := c.servicioAnalisis.IniciarAnalisisGrupo(c.base, SlugGrupoOperadorConductor, SolicitudIniciarAnalisisV2{}, "reanudacion-automatica")
		var conflicto ErrorConflictoJob
		if errors.As(err, &conflicto) {
			if !esperarReal(c.base, time.Minute) {
				return
			}
			continue
		}
		if err != nil {
			log.Printf("[!] Computrabajo cuenta %d: no se pudo reanudar %s tras el enfriamiento: %v", cuenta+1, SlugGrupoOperadorConductor, err)
			c.muCuentas.Lock()
			c.cuentasCT[cuenta].agotada = true
			c.muCuentas.Unlock()
		} else {
			log.Printf("[+] Computrabajo cuenta %d: enfriamiento cumplido; se reanuda %s (job %s)", cuenta+1, SlugGrupoOperadorConductor, resp.Job.ID)
		}
		c.avisarCuenta(cuenta, err != nil)
		return
	}
}

// avisarCuenta publica el estado a las pantallas abiertas y, si alerta, también por correo (RRHH_CT_ALERTA_CORREO).
func (c *ControladorRRHH) avisarCuenta(cuenta int, alerta bool) {
	e := c.estadoCuenta(cuenta)
	c.cambios.emitir("cuenta_portal", e)
	if !alerta || len(c.cfg.RitmoCT.AlertaCorreo) == 0 {
		return
	}
	m := notificaciones.Mensaje{
		Asunto: fmt.Sprintf("Computrabajo: la cuenta %d necesita atención (%s)", e.Cuenta, e.Estado),
		Cuerpo: mensajeAlertaCuenta(e, c.ahora()),
	}
	go func() {
		ctx, cancelar := context.WithTimeout(context.WithoutCancel(c.base), 30*time.Second)
		defer cancelar()
		for _, destino := range c.cfg.RitmoCT.AlertaCorreo {
			m.Destino = destino
			if err := c.notificador.Enviar(ctx, m); err != nil {
				log.Printf("[!] No se pudo enviar por correo la alerta de la cuenta %d de Computrabajo: %v", e.Cuenta, err)
			}
		}
	}()
}

func mensajeAlertaCuenta(e EstadoCuentaPortal, ahora time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Cuenta de Computrabajo: %d %s\nAnálisis afectado: %s\nHora: %s (Colombia)\nEstado: %s\nMotivo: %s\n",
		e.Cuenta, e.Usuario, e.Grupo, ahora.In(zonaColombia()).Format("02/01/2006 15:04:05"), e.Estado, e.Motivo)
	fmt.Fprintf(&b, "Reintentos automáticos: %d de %d\n\n", e.Reintentos, e.ReintentosMax)
	switch e.Estado {
	case cuentaResolviendo:
		b.WriteString("Qué hacer: en la ventana de Chrome del servidor marque «No soy un robot» y pulse Aceptar. El análisis continúa solo.")
	case cuentaEnEnfriamiento:
		fmt.Fprintf(&b, "El análisis se reanuda solo a las %s. Si ya completó la verificación, pulse «Reanudar» en la pantalla de validación para no esperar.", horaColombia(*e.Hasta))
	default:
		b.WriteString("Qué hacer: entre a Computrabajo con esa cuenta, complete la verificación (o cierre la otra sesión) y pulse «Reanudar» en la pantalla de validación.")
	}
	return b.String()
}

// ManejarCuentasComputrabajo sirve GET /api/v2/computrabajo/cuentas.
func (c *ControladorRRHH) ManejarCuentasComputrabajo(w http.ResponseWriter, _ *http.Request) {
	cuentas := make([]EstadoCuentaPortal, 0, c.numCuentas)
	for i := 0; i < c.numCuentas && i < len(c.cortacircuitosCT); i++ {
		cuentas = append(cuentas, c.estadoCuenta(i))
	}
	w.Header().Set("Cache-Control", "no-store")
	ResponderJSON(w, http.StatusOK, map[string]any{"cuentas": cuentas})
}

// ManejarHabilitarCuentaComputrabajo sirve POST /api/v2/computrabajo/cuentas/{cuenta}/habilitar: una persona
// confirma que ya completó la verificación en el portal, así que se cierra el cortacircuitos sin esperar el
// enfriamiento. La pantalla lanza enseguida el análisis del grupo; si el portal vuelve a pedir la
// verificación, la cuenta se detiene de nuevo.
func (c *ControladorRRHH) ManejarHabilitarCuentaComputrabajo(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("cuenta"))
	if err != nil || n < 1 || n > c.numCuentas || n > len(c.cortacircuitosCT) {
		responderErrorV2(w, http.StatusNotFound, "NO_ENCONTRADO", "No existe esa cuenta de Computrabajo", nil)
		return
	}
	c.muCuentas.Lock()
	if c.cuentasCT[n-1].verificando {
		c.muCuentas.Unlock()
		responderErrorV2(w, http.StatusConflict, "VERIFICACION_EN_CURSO", "Complete primero la verificación en la ventana de Chrome del servidor", nil)
		return
	}
	c.cuentasCT[n-1] = seguimientoCuenta{}
	c.muCuentas.Unlock()
	c.cortacircuitosCT[n-1].Reiniciar()
	quien := ""
	if u, ok := c.usuarioDe(r); ok {
		quien = u.Nombre
	}
	log.Printf("[+] Computrabajo cuenta %d habilitada a mano por %q", n, quien)
	c.avisarCuenta(n-1, false)
	ResponderJSON(w, http.StatusOK, c.estadoCuenta(n-1))
}
