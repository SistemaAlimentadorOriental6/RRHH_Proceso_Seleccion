package servidor

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

const (
	// toleranciaInicioVentana: cuánto después de la hora todavía se arranca la ventana (reinicio, suspensión).
	toleranciaInicioVentana = 15 * time.Minute
	// topeSuenoPlanificador: nunca se duerme más que esto, para resistir hibernación y cambios de reloj.
	topeSuenoPlanificador = 5 * time.Minute
	// esperaTurnoAnalisis: cada cuánto se reintenta una vacante si hay otro análisis (correo, local) en curso.
	esperaTurnoAnalisis = 15 * time.Second
)

// RepositorioCorridasProgramadas guarda las corridas de las ventanas (ISP: solo lo que usa el planificador).
type RepositorioCorridasProgramadas interface {
	ReclamarCorridaVentana(ctx context.Context, claveVentana string, horaProgramadaUTC time.Time, origen string) (corrida modelos.CorridaProgramada, reclamada bool, activa *modelos.CorridaProgramada, err error)
	RegistrarCorridaOmitidaSolapamiento(ctx context.Context, claveVentana string, horaProgramadaUTC time.Time, corridaActivaID string) error
	ActualizarProgresoCorrida(ctx context.Context, id string, resumen modelos.ResumenCorridaProgramada) error
	FinalizarCorrida(ctx context.Context, id string, estado string, resumen modelos.ResumenCorridaProgramada, errMsg string) error
	RecuperarCorridasInterrumpidas(ctx context.Context) (int64, error)
}

// LectorCorridasProgramadas lista las corridas para GET /api/v2/computrabajo/corridas.
type LectorCorridasProgramadas interface {
	ListarCorridasProgramadas(ctx context.Context, limite int) ([]modelos.CorridaProgramada, error)
}

// ResultadoBarrido es lo que deja un barrido. AlertaPortal != nil significa que el portal mostró una
// señal de bloqueo y se dejó de navegar (la corrida queda detenida_alerta_portal).
type ResultadoBarrido struct {
	Resumen      modelos.ResumenCorridaProgramada
	AlertaPortal error
}

// EjecutorBarridoVentana hace el trabajo de una ventana; progreso informa los contadores parciales.
type EjecutorBarridoVentana interface {
	Ejecutar(ctx context.Context, ventana VentanaProgramada, progreso func(modelos.ResumenCorridaProgramada)) (ResultadoBarrido, error)
}

// PlanificadorVentanas dispara el barrido de Computrabajo en cada ventana programada, una sola vez por
// ventana y sin solaparse con la anterior. Reloj y espera son inyectables.
type PlanificadorVentanas struct {
	calendario *CalendarioVentanas
	repo       RepositorioCorridasProgramadas // nil sin base: la idempotencia queda en memoria
	ejecutor   EjecutorBarridoVentana
	ahora      func() time.Time
	esperar    func(ctx context.Context, d time.Duration) bool // false si se canceló
	timeout    time.Duration
	alIniciar  func() // antes del barrido (reinicia cortacircuitos, habilita la ejecución programada)
	alTerminar func() // después (deshabilita y cierra el navegador)
	emitir     func(tipo string, datos any)

	mu          sync.Mutex
	ultimaClave string
	activaID    string // corrida en curso en este proceso ("" si ninguna)
	wg          sync.WaitGroup
}

// Iniciar recupera las corridas que un reinicio dejó abiertas y queda esperando ventanas en segundo plano.
// No dispara nada al arrancar fuera de ventana.
func (p *PlanificadorVentanas) Iniciar(ctx context.Context) {
	if p.repo != nil {
		if n, err := p.repo.RecuperarCorridasInterrumpidas(ctx); err != nil {
			log.Printf("[!] Ventanas Computrabajo: no se pudieron recuperar las corridas interrumpidas: %v", err)
		} else if n > 0 {
			log.Printf("[*] Ventanas Computrabajo: %d corrida(s) interrumpida(s) por un reinicio quedaron como error", n)
		}
	}
	go p.ejecutarCiclo(ctx)
}

func (p *PlanificadorVentanas) ejecutarCiclo(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] planificador de ventanas: %v", r)
		}
	}()
	for ctx.Err() == nil {
		if !p.esperar(ctx, p.paso(ctx)) {
			break
		}
	}
	p.wg.Wait()
}

// paso dispara la ventana que toque ahora (si toca) y devuelve cuánto dormir hasta volver a mirar.
func (p *PlanificadorVentanas) paso(ctx context.Context) time.Duration {
	ahora := p.ahora()
	if v, ok := p.calendario.VentanaParaDisparo(ahora, toleranciaInicioVentana); ok {
		p.mu.Lock()
		yaProcesada := v.Clave == p.ultimaClave
		p.mu.Unlock()
		if !yaProcesada && p.dispararVentana(ctx, v) {
			p.mu.Lock()
			p.ultimaClave = v.Clave
			p.mu.Unlock()
		}
	}
	hasta := p.calendario.ProximaVentana(p.ahora()).InicioUTC.Sub(p.ahora())
	return min(max(hasta, time.Second), topeSuenoPlanificador)
}

// dispararVentana reclama la ventana y, si le toca, lanza el barrido en segundo plano.
// Devuelve false solo ante un error transitorio de BD para permitir reintentar dentro de la tolerancia.
func (p *PlanificadorVentanas) dispararVentana(ctx context.Context, v VentanaProgramada) bool {
	var id string
	if p.repo != nil {
		corrida, reclamada, activa, err := p.repo.ReclamarCorridaVentana(ctx, v.Clave, v.InicioUTC, modelos.OrigenCorridaProgramada)
		switch {
		case err != nil:
			log.Printf("[!] Ventana %s de Computrabajo no ejecutada: %v", v.Etiqueta, err)
			return false
		case activa != nil:
			log.Printf("[!] Ventana %s omitida: la corrida %s sigue en curso", v.Etiqueta, activa.ID)
			if err := p.repo.RegistrarCorridaOmitidaSolapamiento(ctx, v.Clave, v.InicioUTC, activa.ID); err != nil {
				log.Printf("[!] No se pudo registrar la ventana %s omitida: %v", v.Etiqueta, err)
			}
			p.avisar(v, "", modelos.EstadoCorridaOmitidaSolapamiento, "")
			return true
		case !reclamada:
			return true // ya se ejecutó (p. ej. antes de un reinicio): no se repite
		}
		id = corrida.ID
	}
	p.mu.Lock()
	if p.activaID != "" { // sin base de datos el solapamiento se detecta en memoria
		activa := p.activaID
		p.mu.Unlock()
		log.Printf("[!] Ventana %s omitida: la corrida %s sigue en curso", v.Etiqueta, activa)
		p.avisar(v, "", modelos.EstadoCorridaOmitidaSolapamiento, "")
		return true
	}
	if id == "" {
		id = "memoria:" + v.Clave
	}
	p.activaID = id
	p.mu.Unlock()

	p.wg.Add(1)
	go p.correr(ctx, v, id)
	return true
}

// correr ejecuta el barrido de una ventana reclamada y la cierra con su estado final.
func (p *PlanificadorVentanas) correr(ctx context.Context, v VentanaProgramada, id string) {
	defer p.wg.Done()
	defer func() {
		p.mu.Lock()
		p.activaID = ""
		p.mu.Unlock()
	}()
	conBase := p.repo != nil && !strings.HasPrefix(id, "memoria:")

	if p.alIniciar != nil {
		p.alIniciar()
	}
	log.Printf("[ventana] Computrabajo %s: inicia el barrido programado", v.Etiqueta)
	p.avisar(v, id, modelos.EstadoCorridaEnCurso, "")
	if p.emitir != nil {
		p.emitir("vacantes", map[string]bool{"parcial": true})
	}

	duracion := p.timeout
	if !v.InicioUTC.IsZero() && v.DuracionMaxima > 0 {
		if restante := v.InicioUTC.Add(v.DuracionMaxima).Sub(p.ahora().UTC()); restante > 0 && restante < duracion {
			duracion = restante
		}
	}
	ctxCorrida, cancel := context.WithTimeout(ctx, duracion)
	progreso := func(r modelos.ResumenCorridaProgramada) {
		if conBase {
			c, cl := context.WithTimeout(context.WithoutCancel(ctx), plazoLecturaBase)
			if err := p.repo.ActualizarProgresoCorrida(c, id, r); err != nil {
				log.Printf("[!] No se pudo guardar el avance de la corrida %s: %v", id, err)
			}
			cl()
		}
	}
	var res ResultadoBarrido
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("error interno en el barrido: %v", r)
			}
		}()
		res, err = p.ejecutor.Ejecutar(ctxCorrida, v, progreso)
	}()
	vencida := errors.Is(ctxCorrida.Err(), context.DeadlineExceeded)
	cancel()

	estado, motivo := estadoFinalCorrida(ctx, vencida, res, err)
	if p.alTerminar != nil {
		p.alTerminar()
	}
	if conBase {
		c, cl := context.WithTimeout(context.WithoutCancel(ctx), plazoLecturaBase)
		if errFin := p.repo.FinalizarCorrida(c, id, estado, res.Resumen, motivo); errFin != nil {
			log.Printf("[!] No se pudo cerrar la corrida %s: %v", id, errFin)
		}
		cl()
	}
	log.Printf("[ventana] Computrabajo %s: %s %s", v.Etiqueta, estado, motivo)
	p.avisar(v, id, estado, motivo)
	if p.emitir != nil {
		p.emitir("vacantes", map[string]bool{"parcial": false})
	}
}

// estadoFinalCorrida traduce el resultado del barrido al estado terminal de la corrida.
func estadoFinalCorrida(ctx context.Context, vencida bool, res ResultadoBarrido, err error) (string, string) {
	switch {
	case res.AlertaPortal != nil:
		_, msg := traducirErrorComputrabajo(res.AlertaPortal)
		return modelos.EstadoCorridaDetenidaAlertaPortal, msg + ": " + res.AlertaPortal.Error()
	case ctx.Err() != nil:
		return modelos.EstadoCorridaCancelada, "el servidor se detuvo durante la corrida"
	case vencida:
		return modelos.EstadoCorridaError, "la corrida superó el tiempo máximo de la ventana"
	case err != nil:
		return modelos.EstadoCorridaError, err.Error()
	case res.Resumen.Errores > 0:
		return modelos.EstadoCorridaCompletadaConErrores, fmt.Sprintf("%d vacante(s) con errores", res.Resumen.Errores)
	}
	return modelos.EstadoCorridaCompletada, ""
}

func (p *PlanificadorVentanas) avisar(v VentanaProgramada, id, estado, motivo string) {
	if p.emitir == nil {
		return
	}
	p.emitir("corrida_programada", map[string]string{
		"id": id, "clave_ventana": v.Clave, "ventana": v.Etiqueta, "estado": estado, "motivo": motivo,
	})
}

// --- Barrido de Computrabajo ---

// PortalBarridoComputrabajo es lo que el barrido necesita del navegador de Computrabajo (ISP).
type PortalBarridoComputrabajo interface {
	NumeroCuentas() int
	LeerOfertasCuenta(ctx context.Context, cuenta int, vistas map[string]bool) ([]ofertaConConteo, error)
	EsperarEntreVacantes(ctx context.Context) error
	AlertaPortal(cuenta int) error
	EstaExcluida(titulo string) bool
	GuardarListaVacantes(ofertas []ofertaConConteo)
	DescriptorAlertaCuenta
}

// AnalizadorProgramado analiza una vacante dentro de la ventana y espera a que termine (ServicioAnalisis v2).
type AnalizadorProgramado interface {
	AnalizarProgramado(ctx context.Context, oferta modelos.OfertaLaboral, opts orquestador.OpcionesAnalisis) (JobAnalisisV2, error)
}

// CatalogoBarrido persiste lo leído en MySQL (ServicioSincronizacion).
type CatalogoBarrido interface {
	PersistirOfertas(ctx context.Context, ofertas []ofertaConConteo, marcarAusentesInactivas bool) error
	ActualizarConteoOferta(ctx context.Context, id string, total *int) error
}

// LectorConteosPersistidos da el catálogo guardado (último conteo y si ya se analizó cada vacante).
type LectorConteosPersistidos interface {
	CatalogoVacantes(ctx context.Context, incluirExcluidas bool, origen string) ([]modelos.VacanteCatalogo, error)
}

// LectorPendientesBarrido dice qué postulaciones tienen un fallo técnico listo para reintento.
type LectorPendientesBarrido interface {
	PostulacionesParaReintento(ctx context.Context, idComputrabajo string, ahora time.Time) ([]modelos.Candidato, error)
}

// EjecutorBarridoComputrabajo recorre una cuenta completa a la vez: lee /Company/Offers, guarda el catálogo
// y analiza (una vez) solo las vacantes nuevas, con más inscritos, sin conteo visible o con pendientes.
type EjecutorBarridoComputrabajo struct {
	portal     PortalBarridoComputrabajo
	analizador AnalizadorProgramado
	catalogo   CatalogoBarrido
	conteos    LectorConteosPersistidos // opcional
	pendientes LectorPendientesBarrido  // opcional
	opciones   orquestador.OpcionesAnalisis
	ahora      func() time.Time
	esperar    func(ctx context.Context, d time.Duration) bool
	// pausaCambioCuenta se espera antes de entrar con otra cuenta tras haber usado una.
	pausaCambioCuenta time.Duration
}

var _ EjecutorBarridoVentana = (*EjecutorBarridoComputrabajo)(nil)

type estadoVacantePersistida struct {
	total     *int
	procesada bool
}

// Ejecutar hace el barrido de la ventana.
func (e *EjecutorBarridoComputrabajo) Ejecutar(ctx context.Context, _ VentanaProgramada, progreso func(modelos.ResumenCorridaProgramada)) (ResultadoBarrido, error) {
	var res ResultadoBarrido
	previas := e.leerPersistidas(ctx)
	var todas []ofertaConConteo
	vistas := map[string]bool{}
	cuentas := max(e.portal.NumeroCuentas(), 1)
	respondieron := 0
	var errUltimo error
	anterior := -1 // última cuenta con la que se entró al portal

cuentasLoop:
	for cuenta := 0; cuenta < cuentas; cuenta++ {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		// Abierto tras el reinicio de la ventana: sigue en enfriamiento por una verificación previa; no se entra.
		if e.portal.AlertaPortal(cuenta) != nil {
			res.AlertaPortal = e.alerta(cuenta, nil, "")
			log.Printf("[ventana] Cuenta %d de Computrabajo omitida: %v", cuenta+1, res.AlertaPortal)
			res.Resumen.Errores++
			progreso(res.Resumen)
			continue
		}
		if anterior >= 0 && e.pausaCambioCuenta > 0 {
			log.Printf("[ventana] Pausa de %s antes de pasar a la cuenta %d", e.pausaCambioCuenta, cuenta+1)
			if !e.esperar(ctx, e.pausaCambioCuenta) {
				return res, ctx.Err()
			}
		}
		anterior = cuenta
		ofertas, err := e.portal.LeerOfertasCuenta(ctx, cuenta, vistas)
		if err != nil {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			log.Printf("[ventana] Cuenta %d de Computrabajo: %v", cuenta+1, err)
			res.Resumen.Errores++
			errUltimo = err
			if alerta := e.alerta(cuenta, err, ""); alerta != nil {
				res.AlertaPortal = alerta
				progreso(res.Resumen)
				if alertaAfectaTodasLasCuentas(alerta) {
					break cuentasLoop
				}
				continue
			}
			progreso(res.Resumen)
			continue
		}
		respondieron++
		res.Resumen.VacantesSincronizadas += len(ofertas)
		todas = append(todas, ofertas...)

		// Primero se decide qué se analiza: lo que no se analizará conserva su conteo en la base y lo que sí,
		// el anterior (se confirma solo si el análisis termina bien, para no perder novedades).
		motivos := make([]string, len(ofertas))
		paraGuardar := make([]ofertaConConteo, len(ofertas))
		for i, o := range ofertas {
			if !e.portal.EstaExcluida(o.Titulo) {
				motivos[i] = e.motivoAnalisis(ctx, o, previas)
			}
			paraGuardar[i] = o
			if motivos[i] != "" {
				paraGuardar[i].Total, paraGuardar[i].EstadoConteo = nil, ""
			}
		}
		if err := e.catalogo.PersistirOfertas(context.WithoutCancel(ctx), paraGuardar, false); err != nil {
			log.Printf("[!] No se pudo persistir el catálogo de la cuenta %d: %v", cuenta+1, err)
		}
		progreso(res.Resumen)

		analizadas := 0
		for i, o := range ofertas {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			if motivos[i] == "" {
				continue
			}
			if analizadas > 0 {
				if err := e.portal.EsperarEntreVacantes(ctx); err != nil {
					return res, err
				}
			}
			analizadas++
			log.Printf("[ventana] Vacante %q (cuenta %d): %s", o.Titulo, cuenta+1, motivos[i])
			job, err := e.analizarConTurno(ctx, o.OfertaLaboral)
			res.Resumen.VacantesAnalizadas++
			if motivos[i] == motivoPendientes {
				res.Resumen.PendientesReintentados++
			}
			if job.Resumen != nil {
				res.Resumen.NuevosCandidatos += max(job.Resumen.Procesados-job.Resumen.Cache, 0)
			}
			if alerta := e.alerta(cuenta, err, job.Error); alerta != nil {
				// Account/Used solo detiene esa cuenta; 429/403 o desafíos detienen toda la corrida (IP compartida).
				res.AlertaPortal = alerta
				res.Resumen.Errores++
				progreso(res.Resumen)
				if alertaAfectaTodasLasCuentas(alerta) {
					break cuentasLoop
				}
				break
			}
			if err != nil || job.Estado != jobCompletado {
				if ctx.Err() != nil {
					return res, ctx.Err()
				}
				res.Resumen.Errores++
			} else if o.Total != nil {
				if err := e.catalogo.ActualizarConteoOferta(context.WithoutCancel(ctx), o.ID, o.Total); err != nil {
					log.Printf("[!] No se pudo confirmar el conteo de %q: %v", o.Titulo, err)
				}
			}
			progreso(res.Resumen)
		}
	}

	if len(todas) > 0 {
		e.portal.GuardarListaVacantes(todas)
	}
	// Solo con todas las cuentas leídas se sabe qué vacantes cerraron en el portal.
	if respondieron == cuentas && res.AlertaPortal == nil {
		cierre := make([]ofertaConConteo, len(todas))
		for i, o := range todas {
			cierre[i] = o
			cierre[i].Total, cierre[i].EstadoConteo = nil, "" // no pisa el conteo confirmado
			if p, ok := previas[o.ID]; ok && p.total != nil {
				cierre[i].EstadoConteo = "ok"
			}
		}
		if err := e.catalogo.PersistirOfertas(context.WithoutCancel(ctx), cierre, true); err != nil {
			log.Printf("[!] No se pudo cerrar el catálogo de la ventana: %v", err)
		}
	}
	if respondieron == 0 && res.AlertaPortal == nil && errUltimo != nil {
		return res, errUltimo
	}
	return res, nil
}

const motivoPendientes = "tiene postulaciones con fallos técnicos por reintentar"

// motivoAnalisis dice por qué hay que analizar la vacante ("" si se omite sin abrir su listado).
func (e *EjecutorBarridoComputrabajo) motivoAnalisis(ctx context.Context, o ofertaConConteo, previas map[string]estadoVacantePersistida) string {
	previa, conocida := previas[o.ID]
	switch {
	case !conocida || !previa.procesada:
		return "vacante nueva o sin analizar"
	case o.Total == nil:
		return "/Company/Offers no mostró su conteo"
	case previa.total == nil || *previa.total != *o.Total:
		return fmt.Sprintf("el conteo cambió (ahora %d)", *o.Total)
	}
	if e.pendientes != nil {
		lista, err := e.pendientes.PostulacionesParaReintento(ctx, o.ID, e.ahora().UTC())
		if err != nil {
			log.Printf("[!] No se pudieron leer los pendientes de %q: %v", o.Titulo, err)
		} else if hayPendientesTecnicosEn(lista, e.ahora().UTC()) {
			return motivoPendientes
		}
	}
	return ""
}

func (e *EjecutorBarridoComputrabajo) leerPersistidas(ctx context.Context) map[string]estadoVacantePersistida {
	previas := map[string]estadoVacantePersistida{}
	if e.conteos == nil {
		return previas
	}
	catalogo, err := e.conteos.CatalogoVacantes(ctx, true, "computrabajo")
	if err != nil {
		log.Printf("[!] No se pudo leer el catálogo guardado; se analizan todas las vacantes: %v", err)
		return previas
	}
	for _, v := range catalogo {
		previas[v.ID] = estadoVacantePersistida{total: v.TotalInscritosPortal, procesada: v.Procesada}
	}
	return previas
}

// analizarConTurno espera su turno si otro análisis (correo, reanálisis local) ocupa el servicio.
func (e *EjecutorBarridoComputrabajo) analizarConTurno(ctx context.Context, oferta modelos.OfertaLaboral) (JobAnalisisV2, error) {
	for {
		job, err := e.analizador.AnalizarProgramado(ctx, oferta, e.opciones)
		var conflicto ErrorConflictoJob
		if !errors.As(err, &conflicto) {
			return job, err
		}
		if !e.esperar(ctx, esperaTurnoAnalisis) {
			return job, ctx.Err()
		}
	}
}

// alerta reconoce una señal de bloqueo del portal en el error, el mensaje del job o el cortacircuitos, y le
// antepone qué cuenta fue y qué debe hacer RRHH (llega al motivo de la corrida).
func (e *EjecutorBarridoComputrabajo) alerta(cuenta int, err error, mensaje string) error {
	a := e.portal.AlertaPortal(cuenta)
	if a == nil {
		if b := bloqueoPortalEn(err, mensaje); b != nil {
			a = b
			if err != nil && errors.Is(err, b) {
				a = err
			}
		}
	}
	if a == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", e.portal.MensajeAlertaCuenta(cuenta, a), a)
}

// alertaAfectaTodasLasCuentas distingue bloqueos por IP/tasa (HTTP 429/403 o expulsiones repetidas)
// de incidentes propios de una cuenta (Account/Used o verificación reCAPTCHA en un perfil específico).
func alertaAfectaTodasLasCuentas(alerta error) bool {
	return alerta != nil && errors.Is(alerta, agentes.ErrPortalRestringido)
}

// IniciarPlanificadorVentanas arranca el barrido programado de Computrabajo (08:00, 12:00 y 17:00 L-V).
// El correo, las reanudaciones y los validadores no dependen de él: siguen 24/7.
func (c *ControladorRRHH) IniciarPlanificadorVentanas() {
	if c.cfg.ComputrabajoDesactivado || !c.cfg.ValidarCredenciales() {
		log.Printf("[ventana] Barrido programado de Computrabajo apagado (portal desactivado o sin credenciales)")
		return
	}
	cal := calendarioDesdeConfiguracion(c.cfg)
	p := &PlanificadorVentanas{
		calendario: cal,
		repo:       c.corridas,
		ejecutor:   c.nuevoEjecutorBarrido(),
		ahora:      c.ahora,
		esperar:    esperarReal,
		timeout:    cal.duracion,
		alIniciar: func() {
			// Respeta el enfriamiento: una cuenta detenida por verificación hace poco no se reabre (el barrido la omite).
			c.ReiniciarCortacircuitos()
			c.ejecucionProgramada.Store(true)
			if c.servicioSincronizacion != nil {
				c.servicioSincronizacion.MarcarCorridaProgramada(true, "")
			}
		},
		alTerminar: func() {
			c.ejecucionProgramada.Store(false)
			if c.servicioSincronizacion != nil {
				c.servicioSincronizacion.MarcarCorridaProgramada(false, "")
			}
			_ = c.AdquirirNavegador(context.Background()) // sin cancelación: no falla
			c.DescartarNavegador()
			c.LiberarNavegador()
		},
		emitir: c.cambios.emitir,
	}
	log.Printf("[ventana] Computrabajo programado: %s (%s, %s)", strings.Join(cal.Horarios(), ", "),
		strings.Join(cal.DiasHabilesNombres(), ", "), cal.ZonaHoraria())
	p.Iniciar(c.base)
}

func (c *ControladorRRHH) nuevoEjecutorBarrido() *EjecutorBarridoComputrabajo {
	opts, _ := opcionesAnalisis(nil) // las mismas opciones que usa la pantalla por defecto
	e := &EjecutorBarridoComputrabajo{
		portal:            c,
		analizador:        c.servicioAnalisis,
		catalogo:          c.servicioSincronizacion,
		opciones:          opts,
		ahora:             c.ahora,
		esperar:           esperarReal,
		pausaCambioCuenta: c.cfg.RitmoCT.PausaCambioCuenta,
	}
	if c.catalogoDB != nil {
		e.conteos = c.catalogoDB
	}
	if c.pendientesDB != nil {
		e.pendientes = c.pendientesDB
	}
	return e
}
