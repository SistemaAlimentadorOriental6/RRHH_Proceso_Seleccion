package servidor

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go-rrhh/modelos"
)

// VentanaProgramada es una ventana concreta (un día y una hora) en la que se puede entrar a Computrabajo.
type VentanaProgramada struct {
	Clave          string // única por ventana, con la hora local: "computrabajo:2026-11-27T08:00"
	Etiqueta       string // "08:00"
	InicioLocal    time.Time
	InicioUTC      time.Time
	DuracionMaxima time.Duration
}

// CalendarioVentanas calcula las ventanas programadas. Es puro e inmutable: no lee el reloj ni lanza goroutines,
// así que se puede compartir entre goroutines y probar con cualquier fecha.
type CalendarioVentanas struct {
	minutos    []int // minutos desde la medianoche local, ascendente y sin repetidos
	dias       [7]bool
	zona       *time.Location
	nombreZona string
	duracion   time.Duration
}

var nombresDias = [7]string{"domingo", "lunes", "martes", "miercoles", "jueves", "viernes", "sabado"}

// NuevoCalendarioVentanas valida y arma el calendario. horarios son "HH:MM" en la zona dada; duracionMaxima debe
// ser menor que la separación entre dos ventanas seguidas, para que una ventana nunca se solape con la siguiente.
func NuevoCalendarioVentanas(horarios []string, dias []time.Weekday, zona string, duracionMaxima time.Duration) (*CalendarioVentanas, error) {
	c := &CalendarioVentanas{nombreZona: strings.TrimSpace(zona), duracion: duracionMaxima}
	if c.nombreZona == "" {
		return nil, errors.New("la zona horaria de las ventanas es obligatoria")
	}
	z, err := time.LoadLocation(c.nombreZona)
	switch {
	case err == nil:
		c.zona = z
	case c.nombreZona == "America/Bogota":
		c.zona = zonaColombia() // sin base de zonas horarias (Windows)
	default:
		return nil, fmt.Errorf("zona horaria de las ventanas inválida %q: %w", zona, err)
	}

	for _, h := range horarios {
		t, err := time.Parse("15:04", strings.TrimSpace(h))
		if err != nil {
			return nil, fmt.Errorf("horario de ventana inválido %q: use HH:MM", h)
		}
		if m := t.Hour()*60 + t.Minute(); !slices.Contains(c.minutos, m) {
			c.minutos = append(c.minutos, m)
		}
	}
	if len(c.minutos) == 0 {
		return nil, errors.New("se necesita al menos un horario de ventana")
	}
	slices.Sort(c.minutos)

	for _, d := range dias {
		if d < time.Sunday || d > time.Saturday {
			return nil, fmt.Errorf("día de ventana inválido: %d (0=domingo..6=sábado)", int(d))
		}
		c.dias[d] = true
	}
	if !slices.Contains(c.dias[:], true) {
		return nil, errors.New("se necesita al menos un día de ventana")
	}

	// Separación mínima entre ventanas seguidas, contando el paso de la última del día a la primera del siguiente.
	// shortcut: mide en hora local, sin cambios de horario de verano (Colombia no tiene); revisar si se usa otra zona.
	separacion := time.Duration(24*60-c.minutos[len(c.minutos)-1]+c.minutos[0]) * time.Minute
	for i := 1; i < len(c.minutos); i++ {
		separacion = min(separacion, time.Duration(c.minutos[i]-c.minutos[i-1])*time.Minute)
	}
	if duracionMaxima <= 0 || duracionMaxima >= separacion {
		return nil, fmt.Errorf("la duración máxima de la ventana (%v) debe ser mayor que cero y menor que la separación entre ventanas (%v)", duracionMaxima, separacion)
	}
	return c, nil
}

// ventanaDel arma la ventana del día local 'dia' (desplazado 'masDias') que empieza a 'minutos' de la medianoche.
func (c *CalendarioVentanas) ventanaDel(dia time.Time, masDias, minutos int) VentanaProgramada {
	inicio := time.Date(dia.Year(), dia.Month(), dia.Day()+masDias, minutos/60, minutos%60, 0, 0, c.zona)
	return VentanaProgramada{
		Clave:          "computrabajo:" + inicio.Format("2006-01-02T15:04"),
		Etiqueta:       inicio.Format("15:04"),
		InicioLocal:    inicio,
		InicioUTC:      inicio.UTC(),
		DuracionMaxima: c.duracion,
	}
}

// ProximaVentana es la primera ventana que empieza después de 'ahora' (la que está en curso no cuenta). Salta los
// días no hábiles: un viernes a las 17:01 devuelve el lunes a las 08:00.
func (c *CalendarioVentanas) ProximaVentana(ahora time.Time) VentanaProgramada {
	local := ahora.In(c.zona)
	for d := 0; ; d++ { // siempre termina: hay al menos un día hábil cada 7
		if !c.dias[local.AddDate(0, 0, d).Weekday()] {
			continue
		}
		for _, m := range c.minutos {
			if v := c.ventanaDel(local, d, m); v.InicioUTC.After(ahora) {
				return v
			}
		}
	}
}

// VentanaEnCurso devuelve la ventana que ya empezó y cuya duración máxima no ha vencido.
func (c *CalendarioVentanas) VentanaEnCurso(ahora time.Time) (VentanaProgramada, bool) {
	local := ahora.In(c.zona)
	// Basta mirar hoy y ayer: una ventana dura menos de 24 h. La más reciente que empezó es la única candidata,
	// porque las ventanas no se solapan.
	for d := 0; d >= -1; d-- {
		if !c.dias[local.AddDate(0, 0, d).Weekday()] {
			continue
		}
		for i := len(c.minutos) - 1; i >= 0; i-- {
			if v := c.ventanaDel(local, d, c.minutos[i]); !v.InicioUTC.After(ahora) {
				return v, ahora.Before(v.InicioUTC.Add(c.duracion))
			}
		}
	}
	return VentanaProgramada{}, false
}

// VentanaParaDisparo devuelve la ventana que debe arrancarse ahora: la que empezó hace toleranciaInicio o menos.
// Pasada la tolerancia (por ejemplo, tras un reinicio a media ventana) ya no se dispara: se espera la siguiente.
func (c *CalendarioVentanas) VentanaParaDisparo(ahora time.Time, toleranciaInicio time.Duration) (VentanaProgramada, bool) {
	v, ok := c.VentanaEnCurso(ahora)
	if !ok || ahora.Sub(v.InicioUTC) > max(toleranciaInicio, 0) {
		return VentanaProgramada{}, false
	}
	return v, true
}

// Horarios devuelve los horarios "HH:MM" en orden.
func (c *CalendarioVentanas) Horarios() []string {
	res := make([]string, len(c.minutos))
	for i, m := range c.minutos {
		res[i] = fmt.Sprintf("%02d:%02d", m/60, m%60)
	}
	return res
}

// DiasHabilesNombres devuelve los días con ventana, de lunes a domingo y sin tildes ("miercoles", "sabado").
func (c *CalendarioVentanas) DiasHabilesNombres() []string {
	var res []string
	for i := 1; i <= 7; i++ {
		if d := i % 7; c.dias[d] {
			res = append(res, nombresDias[d])
		}
	}
	return res
}

// ZonaHoraria devuelve el nombre de la zona configurada ("America/Bogota").
func (c *CalendarioVentanas) ZonaHoraria() string { return c.nombreZona }

// ErrFueraDeVentanaComputrabajo es el rechazo de un acceso a Computrabajo fuera de las ventanas programadas o
// pedido a mano. Se detecta con errors.As y trae lo necesario para explicarle al usuario cuándo corre la siguiente.
type ErrFueraDeVentanaComputrabajo struct {
	ProximaVentanaEn time.Time `json:"proxima_ventana_en"` // UTC
	Horarios         []string  `json:"horarios"`
	DiasHabiles      []string  `json:"dias_habiles"`
	ZonaHoraria      string    `json:"zona_horaria"`
}

func (e *ErrFueraDeVentanaComputrabajo) Error() string {
	return fmt.Sprintf("Computrabajo solo se consulta en las ventanas programadas (%s; %s; %s) y no admite ejecución manual; próxima ventana: %s",
		strings.Join(e.Horarios, ", "), strings.Join(e.DiasHabiles, ", "), e.ZonaHoraria, e.ProximaVentanaEn.Format(time.RFC3339))
}

// PoliticaAccesoPortal decide cuándo puede el sistema entrar a cada fuente externa.
type PoliticaAccesoPortal interface {
	// PuedeAccederComputrabajo devuelve nil si se puede entrar a Computrabajo ahora, o *ErrFueraDeVentanaComputrabajo.
	PuedeAccederComputrabajo(ahora time.Time, esEjecucionProgramada bool) error
	// PuedeAccederCorreoYValidadores cubre el buzón IMAP, las reanudaciones y los validadores externos.
	PuedeAccederCorreoYValidadores() bool
	// EnriquecerEstadoSincronizacion agrega al estado los datos de las ventanas, sin tocar los campos existentes.
	EnriquecerEstadoSincronizacion(base modelos.EstadoSincronizacion, ahora time.Time) modelos.EstadoSincronizacion
}

// PoliticaAccesoComputrabajoEstricta solo deja entrar a Computrabajo a la ejecución programada y dentro de una
// ventana. No hay escape manual. El correo y los validadores no tienen restricción.
type PoliticaAccesoComputrabajoEstricta struct {
	calendario *CalendarioVentanas
}

var _ PoliticaAccesoPortal = (*PoliticaAccesoComputrabajoEstricta)(nil)

// NuevaPoliticaAccesoComputrabajoEstricta crea la política sobre un calendario ya validado.
func NuevaPoliticaAccesoComputrabajoEstricta(calendario *CalendarioVentanas) *PoliticaAccesoComputrabajoEstricta {
	return &PoliticaAccesoComputrabajoEstricta{calendario: calendario}
}

func (p *PoliticaAccesoComputrabajoEstricta) PuedeAccederComputrabajo(ahora time.Time, esEjecucionProgramada bool) error {
	if esEjecucionProgramada {
		if _, enVentana := p.calendario.VentanaEnCurso(ahora); enVentana {
			return nil
		}
	}
	return &ErrFueraDeVentanaComputrabajo{
		ProximaVentanaEn: p.calendario.ProximaVentana(ahora).InicioUTC,
		Horarios:         p.calendario.Horarios(),
		DiasHabiles:      p.calendario.DiasHabilesNombres(),
		ZonaHoraria:      p.calendario.ZonaHoraria(),
	}
}

func (p *PoliticaAccesoComputrabajoEstricta) PuedeAccederCorreoYValidadores() bool { return true }

func (p *PoliticaAccesoComputrabajoEstricta) EnriquecerEstadoSincronizacion(base modelos.EstadoSincronizacion, ahora time.Time) modelos.EstadoSincronizacion {
	return enriquecerEstadoConCalendario(p.calendario, base, ahora, false)
}

// PoliticaAccesoComputrabajoConManual mantiene los cortes automáticos en las ventanas L-V 08:00/12:00/17:00
// y además permite disparos manuales bajo demanda iniciados desde la interfaz por RRHH.
type PoliticaAccesoComputrabajoConManual struct {
	calendario *CalendarioVentanas
}

var _ PoliticaAccesoPortal = (*PoliticaAccesoComputrabajoConManual)(nil)

// NuevaPoliticaAccesoComputrabajoConManual crea la política programada con botón manual habilitado.
func NuevaPoliticaAccesoComputrabajoConManual(calendario *CalendarioVentanas) *PoliticaAccesoComputrabajoConManual {
	return &PoliticaAccesoComputrabajoConManual{calendario: calendario}
}

func (p *PoliticaAccesoComputrabajoConManual) PuedeAccederComputrabajo(ahora time.Time, esEjecucionProgramada bool) error {
	if !esEjecucionProgramada {
		return nil
	}
	if _, enVentana := p.calendario.VentanaEnCurso(ahora); enVentana {
		return nil
	}
	return &ErrFueraDeVentanaComputrabajo{
		ProximaVentanaEn: p.calendario.ProximaVentana(ahora).InicioUTC,
		Horarios:         p.calendario.Horarios(),
		DiasHabiles:      p.calendario.DiasHabilesNombres(),
		ZonaHoraria:      p.calendario.ZonaHoraria(),
	}
}

func (p *PoliticaAccesoComputrabajoConManual) PuedeAccederCorreoYValidadores() bool { return true }

func (p *PoliticaAccesoComputrabajoConManual) EnriquecerEstadoSincronizacion(base modelos.EstadoSincronizacion, ahora time.Time) modelos.EstadoSincronizacion {
	return enriquecerEstadoConCalendario(p.calendario, base, ahora, true)
}

func enriquecerEstadoConCalendario(calendario *CalendarioVentanas, base modelos.EstadoSincronizacion, ahora time.Time, permiteManual bool) modelos.EstadoSincronizacion {
	base.Modo = "programado"
	base.VentanaActual = nil
	if v, ok := calendario.VentanaEnCurso(ahora); ok {
		base.VentanaActual = &v.Etiqueta
	}
	base.EnVentana = base.VentanaActual != nil
	proxima := calendario.ProximaVentana(ahora).InicioUTC
	base.ProximaVentanaEn = &proxima
	base.Horarios = calendario.Horarios()
	base.DiasHabiles = calendario.DiasHabilesNombres()
	base.ZonaHoraria = calendario.ZonaHoraria()
	base.PermiteManual = permiteManual
	return base
}
