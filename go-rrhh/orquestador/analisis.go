package orquestador

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// Reportero recibe el avance del análisis. Emitir se llama desde varias goroutines y debe
// serializar los datos antes de volver (el candidato sigue mutando después de cada llamada).
type Reportero interface {
	Emitir(tipo string, datos any)
}

// FuenteCandidatos es lo que el análisis necesita de Computrabajo.
type FuenteCandidatos interface {
	ObtenerCandidatosStream(ctx context.Context, urlCandidatos string, limite int, alDescubrir func(*modelos.Candidato)) error
	ExtraerDetalleCandidato(ctx context.Context, c *modelos.Candidato, carpetaCandidato string) error
}

// FuenteCandidatosIncremental es opcional (ISP): recorre el listado y deja de paginar tras varios
// candidatos ya conocidos seguidos, para no volver a leer páginas ya vistas.
type FuenteCandidatosIncremental interface {
	ObtenerCandidatosStreamIncremental(ctx context.Context, urlCandidatos string, limite int, clavesConocidas map[string]struct{}, alDescubrir func(*modelos.Candidato)) error
}

// OpcionesAnalisis configura un análisis de una vacante.
type OpcionesAnalisis struct {
	Concurrencia int  `json:"concurrencia"`
	Limite       int  `json:"limite"`   // 0 = todos los postulados
	Completo     bool `json:"completo"` // true: consulta todo, sin descarte temprano
	Forzar       bool `json:"forzar"`   // true: reprocesa aunque el candidato ya esté analizado
	// Solo: URL de la ficha de una única persona a analizar; el resto de la vacante no se toca.
	Solo         string `json:"solo"`
	Antecedentes bool   `json:"antecedentes"`
	Sarlaft      bool   `json:"sarlaft"`
	Ofac         bool   `json:"ofac"`

	// SimularSinCedula dice si a esta persona se le trata como si no tuviera cédula aunque la tenga, para
	// que pase por la rama de contacto y el formulario antes de las consultas (solo personas de prueba).
	SimularSinCedula func(nombre, cedula string) bool `json:"-"`
}

// FuncionValidar consulta una fuente externa y deja el resultado en el candidato.
type FuncionValidar func(ctx context.Context, c *modelos.Candidato) error

// Validadores son las consultas externas. Runt, Simit y Adres definen la idoneidad y son obligatorios;
// el resto son informativos (alertas) y pueden ser nil.
type Validadores struct {
	Runt, Simit, Adres          FuncionValidar
	Procuraduria, Sarlaft, Ofac FuncionValidar
	// Reintegro (Administremos) mira si la cédula ya figura como empleado: quien ya fue empleado no puede
	// volver a entrar, así que es una regla que descarta. Corre antes de ADRES; nil si no hay credenciales.
	Reintegro FuncionValidar
	Cerrar    func()
}

// ResumenAnalisis son los totales de un análisis.
type ResumenAnalisis struct {
	Descubiertos       int    `json:"descubiertos"`
	Procesados         int    `json:"procesados"`
	Cache              int    `json:"cache"`
	Aptos              int    `json:"aptos"`
	NoAptos            int    `json:"no_aptos"`
	Errores            int    `json:"errores"`
	Pendientes         int    `json:"pendientes"` // sin dictamen por una consulta fallida; se reintentan al reanalizar
	DescartesTempranos int    `json:"descartes_tempranos"`
	Semilleros         int    `json:"semilleros"` // incluidos en NoAptos
	Omitidos           int    `json:"omitidos"`   // cédula ya registrada: no se consultó nada
	ListadoCompleto    bool   `json:"listado_completo"`
	Carpeta            string `json:"carpeta,omitempty"`
}

// ErrPersonaYaValidada indica que la postulación ya tiene dictamen y no se vuelve a consultar.
var ErrPersonaYaValidada = errors.New("esta persona ya fue validada: no se vuelve a consultar ninguna fuente")

// sumar cuenta a un candidato terminado. El omitido no es apto, no apto ni pendiente.
func (r *ResumenAnalisis) sumar(c *modelos.Candidato) {
	r.Procesados++
	if c.Omision != nil {
		r.Omitidos++
		return
	}
	if c.EsApto {
		r.Aptos++
	} else {
		r.NoAptos++
	}
	if c.EvaluacionIdoneidad != nil && c.EvaluacionIdoneidad.Clasificacion == modelos.ClasificacionSemillero {
		r.Semilleros++
	}
	if c.ErrorProceso != "" {
		r.Errores++
	}
	if (c.EvaluacionIdoneidad != nil && c.EvaluacionIdoneidad.VerificacionPendiente) || modelos.EnPausa(c.EstadoProceso) {
		r.Pendientes++
	}
}

// PayloadCandidato es el cuerpo del evento candidato.completo.
type PayloadCandidato struct {
	modelos.Candidato
	Cache bool `json:"cache"`
}

// Analizador procesa los postulados de UNA vacante en streaming: cada candidato se analiza apenas
// aparece en el listado y cada paso se informa al Reportero.
type Analizador struct {
	cfg    *configuracion.Configuracion
	opts   OpcionesAnalisis
	fuente FuenteCandidatos
	clasif *agentes.AgenteClasificador
	val    Validadores
	rep    Reportero

	semPerfil chan struct{}
	semRunt   chan struct{}
	semSimit  chan struct{}
	semAdres  chan struct{}
	semProcu  chan struct{}
	semOfac   chan struct{}

	ia           EvaluadorIA                   // opcional: calificación de la hoja de vida
	generosIA    sync.Map                      // nombre → género decidido por la IA
	persistencia Persistencia                  // opcional: base de datos compuesta
	escritor     EscritorCandidato             // opcional: escritura segregada (ISP)
	lectorPrev   LectorPreviosVacante          // opcional: lectura de previos (ISP)
	gestorAus    GestorAusenciasVacante        // opcional: control de ausencias persistentes (ISP)
	provVals     ProveedorValidacionesPersona  // opcional: reuso cross-vacante (ISP)
	regReint     RegistradorReintentosTecnicos // opcional: registro de backoff (ISP)
	regFichas    RegistradorFichasPostulacion  // opcional: registro de fichas adicionales (ISP)
	polReuso     PoliticaReusoAnalisis
	polFrescura  PoliticaFrescuraValidacion
	reloj        func() time.Time
	oferta       modelos.OfertaLaboral // vacante que se está analizando

	mu  sync.Mutex
	res ResumenAnalisis

	muPortal       sync.Mutex
	errPortal      error
	cancelarPortal context.CancelFunc
}

// ConPersistencia hace que cada candidato, al terminar, se guarde también en la base de datos.
func (a *Analizador) ConPersistencia(p Persistencia) *Analizador {
	a.persistencia = p
	return a
}

// ConProveedorValidaciones inyecta el proveedor de validaciones vigentes por persona (DIP).
func (a *Analizador) ConProveedorValidaciones(p ProveedorValidacionesPersona) *Analizador {
	a.provVals = p
	return a
}

// ConGestorAusencias inyecta el gestor de ausencias consecutivas y vigencia (DIP).
func (a *Analizador) ConGestorAusencias(g GestorAusenciasVacante) *Analizador {
	a.gestorAus = g
	return a
}

// ConRegistradorReintentos inyecta el registrador de reintentos técnicos (DIP).
func (a *Analizador) ConRegistradorReintentos(r RegistradorReintentosTecnicos) *Analizador {
	a.regReint = r
	return a
}

// ConRegistradorFichas inyecta el registrador de fichas adicionales (DIP).
func (a *Analizador) ConRegistradorFichas(r RegistradorFichasPostulacion) *Analizador {
	a.regFichas = r
	return a
}

// ConPoliticaFrescura configura las ventanas temporales para reuso cross-vacante.
func (a *Analizador) ConPoliticaFrescura(p PoliticaFrescuraValidacion) *Analizador {
	a.polFrescura = p
	return a
}

// ConPoliticaReuso configura la política de reuso/backoff de candidatos previos.
func (a *Analizador) ConPoliticaReuso(p PoliticaReusoAnalisis) *Analizador {
	a.polReuso = p
	return a
}

// ConReloj permite fijar la fuente de tiempo actual (útil en pruebas deterministas).
func (a *Analizador) ConReloj(fn func() time.Time) *Analizador {
	a.reloj = fn
	return a
}

func (a *Analizador) ahora() time.Time {
	if a.reloj != nil {
		return a.reloj().UTC()
	}
	return time.Now().UTC()
}

func (a *Analizador) politicaReuso() PoliticaReusoAnalisis {
	p := a.polReuso
	if p.MaxReintentos <= 0 {
		p.MaxReintentos = MaxReintentosTecnicos
	}
	return p
}

func (a *Analizador) politicaFrescura() PoliticaFrescuraValidacion {
	if a.polFrescura.VentanaPorDefecto <= 0 && len(a.polFrescura.Ventanas) == 0 {
		return NuevaPoliticaFrescuraValidacion()
	}
	return a.polFrescura
}

func (a *Analizador) escritorCandidato() EscritorCandidato {
	if a.escritor != nil {
		return a.escritor
	}
	return a.persistencia
}

func (a *Analizador) lectorPrevios() LectorPreviosVacante {
	if a.lectorPrev != nil {
		return a.lectorPrev
	}
	return a.persistencia
}

func (a *Analizador) proveedorValidaciones() ProveedorValidacionesPersona {
	if a.provVals != nil {
		return a.provVals
	}
	p, _ := a.persistencia.(ProveedorValidacionesPersona)
	return p
}

func (a *Analizador) registradorReintentos() RegistradorReintentosTecnicos {
	if a.regReint != nil {
		return a.regReint
	}
	r, _ := a.persistencia.(RegistradorReintentosTecnicos)
	return r
}

// NuevoAnalizador crea los agentes reales (RUNT, SIMIT, ADRES y los informativos pedidos).
// Cerrar libera sus navegadores; la fuente de Computrabajo no es suya y no se cierra.
func NuevoAnalizador(cfg *configuracion.Configuracion, fuente FuenteCandidatos, opts OpcionesAnalisis, rep Reportero) *Analizador {
	runt := agentes.NuevoAgenteRunt(cfg)
	simit := agentes.NuevoAgenteSimit(cfg)
	adres := agentes.NuevoAgenteAdres(cfg)
	v := Validadores{
		// El RUNT pide el primer apellido y adivinarlo del nombre del perfil falla con nombres de uno o dos
		// palabras o con el orden cambiado (APELLIDO_NO_COINCIDE para siempre). ADRES corre antes y devuelve
		// los apellidos oficiales de esa cédula: Validar los usa primero.
		Runt:  runt.Validar,
		Simit: simit.Validar,
		Adres: adres.Validar,
	}
	cerrar := []func(){simit.Cerrar, adres.Cerrar}
	if reintegro := agentes.NuevoAgenteReintegro(cfg); reintegro.Disponible() {
		v.Reintegro = reintegro.Validar
	}
	if opts.Antecedentes {
		a := agentes.NuevoAgenteProcuraduria(cfg)
		v.Procuraduria = a.Validar
		cerrar = append(cerrar, a.Cerrar)
	}
	if opts.Sarlaft {
		v.Sarlaft = agentes.NuevoAgenteSarlaft(cfg).Validar
	}
	if opts.Ofac {
		a := agentes.NuevoAgenteOfac(cfg)
		v.Ofac = a.Validar
		cerrar = append(cerrar, a.Cerrar)
	}
	agentes.PrecalentarRenderizador() // Chrome de las tarjetas de evidencia (RUNT, ONU)
	v.Cerrar = func() {
		for _, f := range cerrar {
			f()
		}
		agentes.CerrarRenderizador()
	}
	an := NuevoAnalizadorConValidadores(cfg, fuente, opts, rep, v)
	if ia := agentes.NuevoAgenteIA(cfg, ""); ia.Disponible() {
		an.ia = ia
	}
	return an
}

// NuevoAnalizadorConValidadores permite inyectar las consultas (pruebas).
func NuevoAnalizadorConValidadores(cfg *configuracion.Configuracion, fuente FuenteCandidatos, opts OpcionesAnalisis, rep Reportero, v Validadores) *Analizador {
	if opts.Concurrencia <= 0 {
		opts.Concurrencia = 1 // persona por persona
	}
	return &Analizador{
		cfg:       cfg,
		opts:      opts,
		fuente:    fuente,
		clasif:    agentes.NuevoAgenteClasificador(cfg),
		val:       v,
		rep:       rep,
		semPerfil: make(chan struct{}, 1), // una ficha de Computrabajo a la vez
		semRunt:   make(chan struct{}, min(opts.Concurrencia, 4)),
		semSimit:  make(chan struct{}, min(opts.Concurrencia, 3)),
		semAdres:  make(chan struct{}, 1), // un navegador visible a la vez (captcha)
		semProcu:  make(chan struct{}, min(opts.Concurrencia, 3)),
		semOfac:   make(chan struct{}, min(opts.Concurrencia, 4)),
	}
}

// Cerrar libera los navegadores de las consultas.
func (a *Analizador) Cerrar() {
	if a.val.Cerrar != nil {
		a.val.Cerrar()
	}
}

// Resumen devuelve los totales al momento de la llamada.
func (a *Analizador) Resumen() ResumenAnalisis {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.res
}

func (a *Analizador) contar(f func(*ResumenAnalisis)) ResumenAnalisis {
	a.mu.Lock()
	defer a.mu.Unlock()
	f(&a.res)
	return a.res
}

func (a *Analizador) registrarBloqueoPortal(err error) {
	if err == nil {
		return
	}
	a.muPortal.Lock()
	if a.errPortal == nil {
		a.errPortal = err
	}
	cancelar := a.cancelarPortal
	a.muPortal.Unlock()
	if cancelar != nil {
		cancelar()
	}
}

func (a *Analizador) bloqueoPortal() error {
	a.muPortal.Lock()
	defer a.muPortal.Unlock()
	return a.errPortal
}

// ---- Etapas -------------------------------------------------------------------------------

// Estados de una etapa en el evento candidato.etapa.
const (
	estadoIniciada   = "iniciada"
	estadoOK         = "ok"
	estadoRechazado  = "rechazado" // la regla de negocio no se cumple y descarta a la persona
	estadoSemillero  = "semillero" // no cumple la regla, pero solo la deja para semillero: el análisis sigue
	estadoAlerta     = "alerta"    // coincidencia en listas / antecedentes (informativo)
	estadoError      = "error"     // la consulta falló: no hay evidencia
	estadoOmitida    = "omitida"
	estadoReintento  = "reintentando" // la consulta falló y se vuelve a intentar
	detalleNoConsult = modelos.DetalleNoConsultado
)

type etapa struct {
	nombre   string
	sem      chan struct{}
	validar  FuncionValidar
	evaluar  func(c *modelos.Candidato) (estado string, cumple bool, detalle string)
	esNucleo bool
}

type resultadoEtapa struct {
	estado  string
	cumple  bool
	detalle string
}

func (a *Analizador) etapasNucleo() []etapa {
	return []etapa{
		{nombre: "adres", sem: a.semAdres, validar: a.val.Adres, esNucleo: true, evaluar: func(c *modelos.Candidato) (string, bool, string) {
			r := c.ResultadoAdres
			cumple, det := a.clasif.EvaluarEPS(r, a.clasif.ReglasDe(c))
			tecnico := r == nil || strings.HasPrefix(r.Estado, "ERROR") || r.Estado == "NO_APLICA"
			if tecnico && r != nil {
				det = fmt.Sprintf("ADRES no verificado (%s): %s", r.Estado, textoOr(r.Detalles, "sin detalle"))
			}
			return clasificar(cumple, tecnico), cumple, det
		}},
		{nombre: "runt", sem: a.semRunt, validar: a.val.Runt, esNucleo: true, evaluar: func(c *modelos.Candidato) (string, bool, string) {
			r := c.ResultadoRunt
			cumple, det := a.clasif.EvaluarRunt(r, a.clasif.ReglasDe(c))
			tecnico := r == nil || strings.HasPrefix(r.Estado, "ERROR") ||
				r.Estado == "NO_CONSULTADO_SIN_CEDULA" || r.Estado == "SIN_APELLIDO" || r.Estado == "APELLIDO_NO_COINCIDE"
			if tecnico && r != nil {
				det = fmt.Sprintf("RUNT no verificado (%s): %s", r.Estado, textoOr(r.Error, "sin detalle"))
			}
			return clasificar(cumple, tecnico), cumple, det
		}},
		{nombre: "simit", sem: a.semSimit, validar: a.val.Simit, esNucleo: true, evaluar: func(c *modelos.Candidato) (string, bool, string) {
			r := c.ResultadoSimit
			nivel, det := agentes.NivelSimit(r)
			tecnico := r == nil || strings.HasPrefix(r.Estado, "ERROR") || r.Estado == "NO_APLICA" || r.Estado == "SIN_CEDULA"
			if tecnico && r != nil {
				det = fmt.Sprintf("SIMIT no verificado (%s): %s", r.Estado, textoOr(r.Detalles, "sin detalle"))
			}
			switch {
			case tecnico:
				return estadoError, false, det
			case nivel == modelos.NivelDescarte:
				return estadoRechazado, false, det
			}
			return clasificar(nivel == modelos.NivelCumple, false), nivel == modelos.NivelCumple, det
		}},
	}
}

// consultarReintegro corre la validación de reintegro (Administremos) antes de ADRES. Quien ya fue (o es)
// empleado no puede volver a entrar: el resultado es "rechazado" y el proceso con esa persona termina. Si
// el servicio falla queda "error" (verificación pendiente, como cualquier consulta fallida). El segundo
// valor es false solo si se canceló el análisis. Sin credenciales de Administremos la etapa no existe.
func (a *Analizador) consultarReintegro(ctx context.Context, c *modelos.Candidato) (resultadoEtapa, bool) {
	if a.val.Reintegro == nil {
		return resultadoEtapa{estado: estadoOK, cumple: true}, true
	}
	return a.correrEtapa(ctx, c, etapa{nombre: "reintegro", validar: a.val.Reintegro, evaluar: evaluarEtapaReintegro, esNucleo: true})
}

func evaluarEtapaReintegro(c *modelos.Candidato) (string, bool, string) {
	r := c.ResultadoReintegro
	switch {
	case r == nil:
		return estadoError, false, "Sin resultado de Administremos"
	case r.Estado == modelos.ReintegroErrorConsulta:
		return estadoError, false, "Reintegro no verificado: " + r.Detalles
	case r.Alerta && c.Reglas != nil && c.Reglas.AceptaReintegros:
		return estadoOK, true, r.Detalles + ": se aceptan reintegros"
	case r.Alerta:
		return estadoRechazado, false, r.Detalles + ": no se admiten reintegros"
	}
	return estadoOK, true, r.Detalles
}

// clasificar da el estado de una regla de EPS, RUNT o SIMIT: si no se cumple, la persona queda para
// semillero y el análisis sigue (el SIMIT por encima del tope sí descarta: lo decide su etapa).
func clasificar(cumple, tecnico bool) string {
	switch {
	case tecnico:
		return estadoError
	case cumple:
		return estadoOK
	default:
		return estadoSemillero
	}
}

// etapasInformativas son las consultas que no cambian la idoneidad pero alertan al reclutador.
func (a *Analizador) etapasInformativas() []etapa {
	var lista []etapa
	if a.val.Procuraduria != nil {
		lista = append(lista, etapa{nombre: "procuraduria", sem: a.semProcu, validar: a.val.Procuraduria, evaluar: func(c *modelos.Candidato) (string, bool, string) {
			r := c.ResultadoProcuraduria
			if r == nil {
				return estadoError, true, "Sin resultado de la Procuraduría"
			}
			if r.Alerta {
				return estadoAlerta, true, textoOr(r.Detalles, r.Estado)
			}
			return estadoOK, true, textoOr(r.Detalles, r.Estado)
		}})
	}
	if a.val.Sarlaft != nil {
		lista = append(lista, etapa{nombre: "sarlaft", validar: a.val.Sarlaft, evaluar: func(c *modelos.Candidato) (string, bool, string) {
			r := c.ResultadoSarlaft
			if r == nil {
				return estadoError, true, "Sin resultado de SARLAFT"
			}
			if r.Alerta {
				return estadoAlerta, true, r.Detalles
			}
			return estadoOK, true, r.Detalles
		}})
	}
	if a.val.Ofac != nil {
		lista = append(lista, etapa{nombre: "ofac", sem: a.semOfac, validar: a.val.Ofac, evaluar: func(c *modelos.Candidato) (string, bool, string) {
			r := c.ResultadoOfac
			if r == nil {
				return estadoError, true, "Sin resultado de OFAC"
			}
			if r.Alerta {
				return estadoAlerta, true, textoOr(r.Detalles, r.Estado)
			}
			return estadoOK, true, textoOr(r.Detalles, r.Estado)
		}})
	}
	return lista
}

func textoOr(texto, alternativa string) string {
	if strings.TrimSpace(texto) != "" {
		return texto
	}
	return alternativa
}

// ---- Análisis de la vacante -----------------------------------------------------------------

// Analizar recorre los postulados de la oferta y analiza a cada uno en cuanto aparece.
// Devuelve los totales aunque haya error o cancelación. Solo debe llamarse una vez por Analizador.
func (a *Analizador) Analizar(ctx context.Context, oferta modelos.OfertaLaboral) (ResumenAnalisis, error) {
	if a.val.Runt == nil || a.val.Simit == nil || a.val.Adres == nil {
		return a.Resumen(), fmt.Errorf("faltan las consultas RUNT, SIMIT y ADRES: son las que definen la idoneidad")
	}
	a.oferta = oferta // se fija antes de lanzar las goroutines que guardan a cada candidato
	// Sin reglas legibles no se evalúa a nadie: dejarlos a todos pendientes gastaría consultas para nada.
	if f := a.fuenteReglas(); f != nil {
		if _, err := f.ParametrosVigentes(ctx); err != nil {
			return a.Resumen(), fmt.Errorf("no se pudieron leer las reglas de idoneidad (Configuración > Parámetros): %w", err)
		}
	}

	baseDescargas := os.TempDir()
	if a.cfg != nil && a.cfg.DirectorioDescargas != "" {
		baseDescargas = a.cfg.DirectorioDescargas
	}
	carpetaOferta := filepath.Join(baseDescargas, agentes.LimpiarNombre(oferta.Titulo))
	if err := os.MkdirAll(carpetaOferta, 0o755); err != nil {
		return a.Resumen(), fmt.Errorf("no se pudo crear la carpeta de la oferta: %w", err)
	}
	a.contar(func(r *ResumenAnalisis) { r.Carpeta = carpetaOferta })

	rutaResumen := filepath.Join(carpetaOferta, "candidatos.json")
	// Con base de datos, lo ya analizado sale de ahí. Si no se puede leer se detiene el análisis en
	// vez de volver a consultar a todos en silencio (cuesta captchas y tiempo).
	var previos map[string]*modelos.Candidato
	if lector := a.lectorPrevios(); lector != nil {
		var err error
		if previos, err = lector.CandidatosPrevios(ctx, oferta); err != nil {
			return a.Resumen(), fmt.Errorf("no se pudieron leer los candidatos anteriores de la base de datos: %w", err)
		}
	} else {
		previos = cargarPrevios(rutaResumen)
	}
	acum := &acumuladorResultados{ruta: rutaResumen}
	for _, p := range previos {
		if p == nil {
			continue
		}
		// Se guarda una copia independiente para evitar carreras si algún previo se reutiliza en paralelo.
		copia := *p
		acum.lista = append(acum.lista, &copia)
	}
	defer acum.finalizar()
	// Los previos se buscan por postulación (oi+ims) y no por URL exacta: el cf de la URL cambia con la categoría del listado.
	previosPorClave := make(map[string]*modelos.Candidato, len(previos))
	for u, p := range previos {
		previosPorClave[utilidades.ClaveFicha(u)] = p
	}

	ctxPortal, cancelarPortal := context.WithCancel(ctx)
	defer cancelarPortal()
	a.muPortal.Lock()
	a.errPortal = nil
	a.cancelarPortal = cancelarPortal
	a.muPortal.Unlock()

	vistos := make(map[string]bool)
	var orden []string // las fichas en el orden del listado: de ahí salen los números de las personas
	cola := make(chan turno, 4096)
	// Los ya analizados van por su propia fila: confirmarlos es inmediato y antes esperaban detrás del
	// análisis lento (captchas, portales) de quien iba delante, y la pantalla los mostraba "en cola".
	colaPrevios := make(chan turno, 4096)
	var wg sync.WaitGroup
	for i := 0; i < a.opts.Concurrencia; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range cola {
				if ctx.Err() != nil {
					continue // vaciar la cola sin procesar
				}
				if a.bloqueoPortal() != nil && (t.previoFallido == nil || len(soloDigitos(t.previoFallido.Cedula)) < 6) {
					continue // portal bloqueado: no marcar como fallidos a los candidatos pendientes de ficha
				}
				a.procesarSeguro(ctx, ctxPortal, t.c, t.previoFallido, t.version, carpetaOferta, acum)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for t := range colaPrevios {
			if ctx.Err() == nil {
				a.reutilizar(ctx, t.previo, t.c.Indice, acum)
			}
		}
	}()

	// Sin fuente (reanálisis local) se trabaja solo con lo guardado: no se abre el portal.
	if a.fuente == nil {
		a.fuente = fuentePersistida{previos: previos}
	}
	descubrir := func(c *modelos.Candidato) {
		if a.opts.Solo != "" && utilidades.ClaveFicha(c.URLDetalle) != utilidades.ClaveFicha(a.opts.Solo) {
			return
		}
		previo, hayPrevio := previosPorClave[utilidades.ClaveFicha(c.URLDetalle)]
		if hayPrevio {
			// Con la URL guardada: es la que la base y los retirados reconocen.
			c.URLDetalle = previo.URLDetalle
		}
		if vistos[c.URLDetalle] {
			return
		}
		orden = append(orden, c.URLDetalle)
		vistos[c.URLDetalle] = true
		total := a.contar(func(r *ResumenAnalisis) { r.Descubiertos++ }).Descubiertos

		t := turno{c: c}
		if hayPrevio {
			decision := a.politicaReuso().Evaluar(previo, a.opts, a.ahora())
			switch decision.Accion {
			case AccionReutilizarCompleto, AccionOmitirPorBackoff:
				t.previo = previo
			case AccionReintentarEtapasFallidas:
				t.previoFallido = previo
				t.version = versionConservada(previo)
				fmt.Printf("[cache] %s reintenta solo etapas fallidas (reglas v%d): %s\n", c.Nombre, t.version, decision.Motivo)
			default:
				// Quien ya tuvo dictamen se vuelve a evaluar con las reglas de entonces, no con las de hoy.
				t.version = versionConservada(previo)
				fmt.Printf("[cache] %s se vuelve a analizar (reglas v%d): %s\n", c.Nombre, t.version, decision.Motivo)
			}
		}
		if t.previo != nil {
			c.IdentidadEstable = identidadEstableDe(t.previo)
		} else if t.previoFallido != nil {
			c.IdentidadEstable = identidadEstableDe(t.previoFallido)
		} else {
			asegurarIdentidadEstable(c)
		}
		// "cache" avisa a la pantalla que no es una persona nueva: ya tiene resultado y solo se confirma.
		a.rep.Emitir("candidato.descubierto", map[string]any{
			"identidad_estable": c.IdentidadEstable,
			"indice":            c.Indice,
			"nombre":            c.Nombre,
			"oferta_id":         oferta.ID,
			"descubiertos":      total,
			"cache":             t.previo != nil,
		})
		destino := cola
		if t.previo != nil {
			destino = colaPrevios
		}
		select {
		case destino <- t:
		case <-ctx.Done():
		}
	}
	var errListado error
	if inc, ok := a.fuente.(FuenteCandidatosIncremental); ok && !a.opts.Forzar && a.opts.Solo == "" && len(previosPorClave) > 0 {
		conocidas := make(map[string]struct{}, len(previosPorClave))
		for k := range previosPorClave {
			conocidas[k] = struct{}{}
		}
		errListado = inc.ObtenerCandidatosStreamIncremental(ctxPortal, oferta.URLCandidatos, a.opts.Limite, conocidas, descubrir)
	} else {
		errListado = a.fuente.ObtenerCandidatosStream(ctxPortal, oferta.URLCandidatos, a.opts.Limite, descubrir)
	}
	close(cola)
	close(colaPrevios)
	wg.Wait()

	errPortal := a.bloqueoPortal()
	aMedias := errors.Is(errListado, agentes.ErrListadoIncompleto)
	if aMedias {
		// Lo leído ya se analizó; solo no sirve para saber quién se fue de la vacante.
		fmt.Printf("[!] %s: el listado de postulados se leyó a medias; nadie se retira de la vacante esta vez\n", oferta.Titulo)
		errListado = nil
	}
	listadoCompleto := errListado == nil && errPortal == nil && ctx.Err() == nil && !aMedias
	if listadoCompleto && a.opts.Limite == 0 && a.opts.Solo == "" {
		acum.conservarSoloVistos(vistos)
		if a.persistencia != nil || a.gestorAus != nil {
			ctxBase, cancel := context.WithTimeout(context.Background(), plazoPersistencia)
			if err := confirmarVigenciaVacante(ctxBase, a.persistencia, a.gestorAus, oferta, orden, previos, vistos, !listadoCompleto); err != nil {
				fmt.Printf("[!] No se pudo actualizar en la base de datos quiénes siguen postulados: %v\n", err)
			}
			cancel()
		}
	}
	res := a.contar(func(r *ResumenAnalisis) { r.ListadoCompleto = listadoCompleto })
	if listadoCompleto && a.opts.Solo == "" {
		a.rep.Emitir("listado.completo", map[string]any{"total": res.Descubiertos})
	}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	if errPortal != nil {
		return res, errPortal
	}
	if errListado != nil {
		return res, fmt.Errorf("error leyendo los postulados de la oferta: %w", errListado)
	}
	return res, nil
}

// turno es un candidato en la fila de análisis; previo != nil indica que se reutiliza su análisis anterior.
// previoFallido != nil indica un reintento parcial donde se preservan etapas ya válidas.
type turno struct {
	c             *modelos.Candidato
	previo        *modelos.Candidato
	previoFallido *modelos.Candidato
	version       int
}

// reutilizar da por bueno el análisis anterior de un candidato y lo informa como caché.
func (a *Analizador) reutilizar(ctx context.Context, previo *modelos.Candidato, indice int, acum *acumuladorResultados) {
	if previo == nil {
		return
	}
	// Copiamos antes de mutar para no competir con la serialización concurrente del acumulador.
	copia := *previo
	copia.Indice = indice
	asegurarIdentidadEstable(&copia)
	// Un apto guardado antes de la IA (o cuya calificación falló) solo completa ese paso; no se repiten las consultas.
	if a.evaluarConIA(ctx, &copia) {
		a.guardarIA(&copia)
	}
	acum.agregar(&copia)
	a.contar(func(r *ResumenAnalisis) {
		r.Cache++
		r.sumar(&copia)
	})
	a.informarCompleto(&copia, true)
}

// cargarPrevios lee el candidatos.json de una corrida anterior, indexado por la URL de la ficha.
func cargarPrevios(ruta string) map[string]*modelos.Candidato {
	var lista []*modelos.Candidato
	previos := make(map[string]*modelos.Candidato)
	if err := utilidades.LeerJSON(ruta, &lista); err != nil {
		return previos
	}
	for _, c := range lista {
		if c != nil && c.URLDetalle != "" {
			previos[c.URLDetalle] = c
		}
	}
	return previos
}

// motivoSinCache delega en PoliticaReusoAnalisis para mantener compatibilidad con tests existentes.
func (a *Analizador) motivoSinCache(c *modelos.Candidato) string {
	d := a.politicaReuso().Evaluar(c, a.opts, a.ahora())
	if d.Accion == AccionReutilizarCompleto || d.Accion == AccionOmitirPorBackoff {
		return ""
	}
	return d.Motivo
}

func (a *Analizador) cacheValido(c *modelos.Candidato) bool { return a.motivoSinCache(c) == "" }

func (a *Analizador) procesarSeguro(ctx, ctxPortal context.Context, c, previoFallido *modelos.Candidato, version int, carpetaOferta string, acum *acumuladorResultados) {
	defer func() {
		if r := recover(); r != nil {
			c.ErrorProceso = fmt.Sprintf("error inesperado: %v", r)
			c.TipoErrorProceso = modelos.TipoErrorTransitorio
			c.EsApto = false
			a.cerrarCandidato(c, carpetaOferta, acum)
		}
	}()
	a.procesar(ctx, ctxPortal, c, previoFallido, version, carpetaOferta, acum)
}

func copiarEstadoPrevioParaReintento(destino, previo *modelos.Candidato) {
	if destino == nil || previo == nil {
		return
	}
	if len(soloDigitos(destino.Cedula)) < 6 {
		destino.Cedula = previo.Cedula
	}
	if destino.Genero == "" {
		destino.Genero = previo.Genero
	}
	if destino.Edad == 0 {
		destino.Edad = previo.Edad
	}
	if destino.TextoPerfil == "" {
		destino.TextoPerfil = previo.TextoPerfil
	}
	if destino.URLFoto == "" {
		destino.URLFoto = previo.URLFoto
	}
	if destino.RutaFoto == "" {
		destino.RutaFoto = previo.RutaFoto
	}
	if destino.RutaPDF == "" {
		destino.RutaPDF = previo.RutaPDF
	}
	if destino.RutaCVOriginal == "" {
		destino.RutaCVOriginal = previo.RutaCVOriginal
	}
	if destino.RutaPerfilPDF == "" {
		destino.RutaPerfilPDF = previo.RutaPerfilPDF
	}
	if destino.URLDescargaCV == "" {
		destino.URLDescargaCV = previo.URLDescargaCV
	}
	if len(previo.Capturas) > 0 {
		destino.Capturas = make(map[string]string, len(previo.Capturas))
		for k, v := range previo.Capturas {
			destino.Capturas[k] = v
		}
	}
	destino.PostulacionID = previo.PostulacionID
	destino.PersonaID = previo.PersonaID
	destino.ReintentosTecnicos = previo.ReintentosTecnicos
	destino.ProximoReintentoEn = previo.ProximoReintentoEn
	if previo.IdentidadEstable != "" {
		destino.IdentidadEstable = previo.IdentidadEstable
	}
	destino.ResultadoReintegro = previo.ResultadoReintegro
	destino.ResultadoAdres = previo.ResultadoAdres
	destino.ResultadoRunt = previo.ResultadoRunt
	destino.ResultadoSimit = previo.ResultadoSimit
	destino.ResultadoProcuraduria = previo.ResultadoProcuraduria
	destino.ResultadoSarlaft = previo.ResultadoSarlaft
	destino.ResultadoOfac = previo.ResultadoOfac
}

// procesar analiza a un candidato con las reglas de version (0 = las vigentes al empezar).
func (a *Analizador) procesar(ctx, ctxPortal context.Context, c, previoFallido *modelos.Candidato, version int, carpetaOferta string, acum *acumuladorResultados) {
	if previoFallido != nil {
		copiarEstadoPrevioParaReintento(c, previoFallido)
	}
	carpetaCandidato := filepath.Join(carpetaOferta, fmt.Sprintf("%d_%s", c.Indice, agentes.LimpiarNombre(c.Nombre)))
	if previoFallido != nil {
		carpetaCandidato = carpetaDe(c, carpetaOferta)
	}
	_ = os.MkdirAll(carpetaCandidato, 0o755)
	c.CarpetaCandidato = carpetaCandidato // aquí dejan sus capturas los agentes

	// 0. Reglas: se fijan ahora y no cambian aunque se guarden parámetros nuevos a mitad del análisis.
	if err := a.fijarReglas(ctx, c, version); err != nil {
		if ctx.Err() != nil {
			return
		}
		c.ErrorProceso = "no se pudieron leer las reglas de idoneidad"
		c.TipoErrorProceso = modelos.TipoErrorTransitorio
		a.dejarPendiente(c, carpetaOferta, acum, nil, []string{err.Error()})
		return
	}
	reglas := c.Reglas

	// 1. Perfil de Computrabajo + hoja de vida original (se reutiliza en reintentos si ya trae cédula).
	if previoFallido != nil && len(soloDigitos(c.Cedula)) >= 6 {
		a.etapa(c, "perfil", estadoOK, fmt.Sprintf("Cédula %s · reutilizado", c.Cedula), 0)
	} else {
		if a.bloqueoPortal() != nil {
			return
		}
		a.etapa(c, "perfil", estadoIniciada, "", 0)
		liberar := adquirirCupo(ctxPortal, a.semPerfil)
		if liberar == nil {
			return
		}
		if a.bloqueoPortal() != nil {
			liberar()
			return
		}
		t0 := time.Now()
		err := a.fuente.ExtraerDetalleCandidato(ctxPortal, c, carpetaCandidato)
		liberar()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if agentes.EsErrorBloqueoPortal(err) {
				a.registrarBloqueoPortal(err)
				a.etapa(c, "perfil", estadoError, err.Error(), time.Since(t0))
				return
			}
			if a.bloqueoPortal() != nil {
				return
			}
			c.ErrorProceso = "no se pudo leer el perfil en Computrabajo"
			c.TipoErrorProceso = modelos.TipoErrorTransitorio
			a.etapa(c, "perfil", estadoError, err.Error(), time.Since(t0))
			a.dejarPendiente(c, carpetaOferta, acum, nil, []string{"no se pudo leer el perfil en Computrabajo: " + err.Error()})
			return
		}
		cv := "sin hoja de vida original"
		if c.RutaCVOriginal != "" {
			cv = "hoja de vida descargada"
		}
		a.etapa(c, "perfil", estadoOK, fmt.Sprintf("Cédula %s · %s", c.Cedula, cv), time.Since(t0))
	}

	// 2. Género (sale del perfil; no cuesta ninguna consulta externa)
	var genero, origenGenero string
	if c.Genero == "Hombre" || c.Genero == "Mujer" {
		genero = c.Genero
	} else {
		genero, origenGenero = a.determinarGenero(ctx, c)
		c.Genero = genero
	}
	generoOK := reglas.AceptaGenero(genero)
	if generoOK {
		a.etapa(c, "genero", estadoOK, genero+origenGenero, 0)
	} else {
		a.etapa(c, "genero", estadoRechazado, agentes.MotivoGenero(genero+origenGenero, reglas), 0)
	}

	simulada := generoOK && a.opts.SimularSinCedula != nil && a.opts.SimularSinCedula(c.Nombre, c.Cedula)
	sinCedula := len(soloDigitos(c.Cedula)) < 6 || simulada

	// Sin cédula en la ficha ni en la hoja de vida: antes de molestar al candidato se mira si la
	// misma persona ya se postuló y la dejó. Esa cédula no se da por buena sin comprobar que
	// ADRES la entrega a alguien con el mismo nombre.
	verificarIdentidad := previoFallido != nil && strings.HasPrefix(previoFallido.ErrorProceso, modelos.PrefijoSinConfirmar)
	if sinCedula && generoOK && !simulada { // la simulada no busca en otras postulaciones: debe pasar por el formulario
		if cedula := a.cedulaDePostulacionPrevia(c); cedula != "" {
			c.Cedula, sinCedula, verificarIdentidad = cedula, false, true
		}
	}

	// Desde que se conoce la cédula, solo su primera postulación sin dictamen puede seguir.
	if !sinCedula {
		omision, err := a.reservarCedula(ctx, c)
		if err != nil {
			if ctx.Err() == nil {
				// No se guarda: sin historial no se sabe si hay un dictamen que se pisaría.
				a.noGuardado(c, fmt.Errorf("no se pudo comprobar el historial de la cédula; no se consultó ninguna fuente: %w", err))
			}
			return
		}
		if omision != nil {
			a.omitir(c, omision, carpetaOferta, acum)
			return
		}
	}

	// La consulta completa no descarta, pero tampoco se le pide la cédula a quien las reglas ya
	// excluyen: solo se pausa a quien pasaría el género.
	if a.opts.Completo && !verificarIdentidad && !(sinCedula && generoOK) {
		a.aplicarValidacionesVigentes(ctx, c)
		a.analizarCompleto(ctx, c, carpetaOferta, acum)
		return
	}

	// Descarte temprano: se corta en la primera regla que falla, de la más barata a la más cara.
	if !generoOK {
		a.descartar(c, carpetaOferta, acum, nil, agentes.MotivoGenero(genero, reglas))
		return
	}
	if sinCedula {
		// No es un rechazo: falta un dato que solo el candidato puede dar. Se pausa y se le pide.
		a.pausarPorDatos(c, carpetaOferta, acum)
		return
	}

	if nivel, motivo := a.clasif.ReglasDe(c).NivelEdad(c.Edad); nivel == modelos.NivelDescarte {
		a.descartar(c, carpetaOferta, acum, nil, motivo)
		return
	}

	a.aplicarValidacionesVigentes(ctx, c)
	a.continuarDesdeCedula(ctx, c, carpetaOferta, acum, verificarIdentidad)
}

// interrumpido guarda como pendiente lo que las fuentes alcanzaron a responder antes del corte, para no
// volver a consultarlo; si no respondió ninguna, suelta la reserva para no dejar a la persona bloqueada.
//
// shortcut: si el proceso se cae o falla el guardado, lo respondido se pierde; guardar cada respuesta
// al llegar si eso pasa en la práctica.
func (a *Analizador) interrumpido(c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados, hechas map[string]resultadoEtapa, sinConfirmarIdentidad bool) {
	respondio := false
	for _, nombre := range []string{"reintegro", "adres", "runt", "simit", "procuraduria", "sarlaft", "ofac"} {
		respondio = respondio || resultadoValidoParaReuso(c, nombre)
	}
	if !respondio {
		a.liberarCedula(c)
		return
	}
	c.ErrorProceso = modelos.ErrorInterrumpido
	c.TipoErrorProceso = modelos.TipoErrorTransitorio
	if sinConfirmarIdentidad {
		c.ErrorProceso = modelos.PrefijoSinConfirmar + c.ErrorProceso
	}
	a.dejarPendiente(c, carpetaOferta, acum, hechas, []string{modelos.ErrorInterrumpido})
}

// sinRespuestaDeAdres dice si todavía no hubo con qué comparar el nombre con el titular de la cédula.
func sinRespuestaDeAdres(hechas map[string]resultadoEtapa) bool {
	estado := hechas["adres"].estado
	return estado == "" || estado == estadoError
}

func (a *Analizador) liberarCedula(c *modelos.Candidato) {
	if a.persistencia == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), plazoPersistencia)
	defer cancel()
	if err := a.persistencia.LiberarCedula(ctx, a.oferta, c); err != nil {
		fmt.Printf("[!] No se pudo liberar la reserva de la cédula de %s: %v\n", c.Nombre, err)
	}
}

// reservarCedula pregunta si c puede consultar las fuentes; sin base de datos no hay historial que mirar.
func (a *Analizador) reservarCedula(ctx context.Context, c *modelos.Candidato) (*modelos.Omision, error) {
	if a.persistencia == nil || len(soloDigitos(c.Cedula)) < 6 {
		return nil, nil
	}
	ctxBase, cancel := context.WithTimeout(ctx, plazoPersistencia)
	defer cancel()
	return a.persistencia.ReservarCedula(ctxBase, a.oferta, c)
}

// omitir cierra a quien ya está registrado sin consultar nada. Si es la propia postulación original,
// ya terminada, no se guarda encima de su dictamen.
//
func (a *Analizador) omitir(c *modelos.Candidato, omision *modelos.Omision, carpetaOferta string, acum *acumuladorResultados) {
	c.Omision = omision
	c.EsApto, c.EvaluacionIdoneidad, c.EvaluacionIA = false, nil, nil
	c.ErrorProceso, c.TipoErrorProceso, c.EstadoProceso = "", "", ""
	c.ReintentosTecnicos, c.ProximoReintentoEn = 0, nil
	c.ResultadoReintegro, c.ResultadoAdres, c.ResultadoRunt, c.ResultadoSimit = nil, nil, nil, nil
	c.ResultadoProcuraduria, c.ResultadoSarlaft, c.ResultadoOfac = nil, nil, nil
	c.OrigenReusoValidaciones = nil
	fmt.Printf("[=] %s no se valida (%s)\n", c.Nombre, omision.Motivo)
	// Mientras la otra entrada no se guarde no hay nada definitivo: no se graba y se vuelve a preguntar.
	if omision.Propia || omision.Motivo == modelos.OmisionValidacionEnCurso {
		asegurarIdentidadEstable(c)
		a.contar(func(r *ResumenAnalisis) { r.sumar(c) })
		a.informarCompleto(c, true)
		return
	}
	a.cerrarCandidato(c, carpetaOferta, acum)
}

// noGuardado informa un candidato que no quedó en la base.
func (a *Analizador) noGuardado(c *modelos.Candidato, err error) {
	a.etapa(c, "guardado", estadoError, err.Error(), 0)
	a.contar(func(r *ResumenAnalisis) {
		r.Procesados++
		r.Errores++
	})
	a.rep.Emitir("candidato.error_guardado", map[string]any{
		"identidad_estable": identidadEstableDe(c),
		"postulacion_id":    c.PostulacionID,
		"indice":            c.Indice,
		"nombre":            c.Nombre,
		"error":             err.Error(),
	})
	a.rep.Emitir("resumen", a.Resumen())
}

// aplicarValidacionesVigentes consulta validaciones vigentes de otra vacante para la misma cédula
// y las reutiliza si cumplen la PoliticaFrescuraValidacion.
func (a *Analizador) aplicarValidacionesVigentes(ctx context.Context, c *modelos.Candidato) {
	prov := a.proveedorValidaciones()
	if prov == nil || len(soloDigitos(c.Cedula)) < 6 {
		return
	}
	ctxBase, cancel := context.WithTimeout(ctx, plazoPersistencia)
	defer cancel()
	vigentes, err := prov.ValidacionesVigentesDePersona(ctxBase, c.Cedula, a.oferta.ID)
	if err != nil {
		fmt.Printf("[!] No se pudieron consultar validaciones vigentes de %s: %v\n", c.Nombre, err)
		return
	}
	reusadas := a.politicaFrescura().AplicarValidaciones(c, vigentes, a.ahora())
	if reusadas > 0 {
		fmt.Printf("[reuso] %s: %d validaciones vigentes reutilizadas de otra vacante\n", c.Nombre, reusadas)
	}
}

// continuarDesdeCedula aplica las reglas que dependen de la cédula y luego las consultas informativas.
// Omite consultar portales externos para etapas que ya tengan un resultado válido reutilizable.
func (a *Analizador) continuarDesdeCedula(ctx context.Context, c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados, verificarIdentidad bool) {
	// La edad es la de la ficha de Computrabajo o la del formulario: se revisa antes de gastar consultas.
	if nivel, motivo := a.clasif.ReglasDe(c).NivelEdad(c.Edad); nivel == modelos.NivelDescarte {
		a.descartar(c, carpetaOferta, acum, nil, motivo)
		return
	}
	var reintegro resultadoEtapa
	if resultadoValidoParaReuso(c, "reintegro") {
		estado, cumple, detalle := evaluarEtapaReintegro(c)
		reintegro = resultadoEtapa{estado: estado, cumple: cumple, detalle: detalle}
		if a.val.Reintegro != nil || estado == estadoRechazado {
			a.etapa(c, "reintegro", estado, detalle, 0)
		}
	} else {
		var continuar bool
		reintegro, continuar = a.consultarReintegro(ctx, c)
		if !continuar {
			a.interrumpido(c, carpetaOferta, acum, nil, verificarIdentidad)
			return // cancelado
		}
	}
	var pendientes []string
	hayErrorTransitorio := false
	hayErrorDatosRunt := false
	switch reintegro.estado {
	case estadoRechazado:
		a.descartar(c, carpetaOferta, acum, nil, "Reintegro: "+reintegro.detalle)
		return
	case estadoError:
		c.ErrorProceso = "falló la consulta de REINTEGRO"
		hayErrorTransitorio = true
		pendientes = append(pendientes, reintegro.detalle)
	}
	hechas := make(map[string]resultadoEtapa)
	for _, e := range a.etapasNucleo() {
		var r resultadoEtapa
		if resultadoValidoParaReuso(c, e.nombre) {
			estado, cumple, detalle := e.evaluar(c)
			a.etapa(c, e.nombre, estado, detalle, 0)
			r = resultadoEtapa{estado: estado, cumple: cumple, detalle: detalle}
		} else {
			var continuar bool
			r, continuar = a.correrEtapa(ctx, c, e)
			if !continuar {
				a.interrumpido(c, carpetaOferta, acum, hechas, verificarIdentidad && sinRespuestaDeAdres(hechas))
				return // cancelado
			}
		}
		hechas[e.nombre] = r
		if verificarIdentidad && e.nombre == "adres" && r.estado != estadoError {
			if confirmada, hayTitular := identidadDe(c); !confirmada {
				a.identidadEnRevision(c, carpetaOferta, acum, hechas, hayTitular)
				return
			}
		}
		switch r.estado {
		case estadoOK, estadoSemillero:
			// Semillero: no cumple esta regla, pero la búsqueda sigue con las demás.
		case estadoError:
			c.ErrorProceso = "falló la consulta de " + strings.ToUpper(e.nombre)
			if e.nombre == "runt" && EsErrorDatosRunt(c) {
				hayErrorDatosRunt = true
			} else {
				hayErrorTransitorio = true
			}
			pendientes = append(pendientes, r.detalle)
		default:
			a.descartar(c, carpetaOferta, acum, hechas, r.detalle)
			return
		}
	}
	if len(pendientes) > 0 {
		switch {
		case hayErrorDatosRunt:
			c.TipoErrorProceso = modelos.TipoErrorDatosRevision
			c.EstadoProceso = modelos.EstadoIdentidadEnRevision
		case hayErrorTransitorio:
			c.TipoErrorProceso = modelos.TipoErrorTransitorio
		}
		if verificarIdentidad && sinRespuestaDeAdres(hechas) {
			c.ErrorProceso = modelos.PrefijoSinConfirmar + c.ErrorProceso
		}
		a.dejarPendiente(c, carpetaOferta, acum, hechas, pendientes)
		return
	}

	c.ErrorProceso = ""
	c.TipoErrorProceso = ""
	c.ReintentosTecnicos = 0
	c.ProximoReintentoEn = nil

	// Reclutado o semillero: las consultas informativas, que pueden descartarlo por incidentes.
	a.correrEtapasReusablesParalelo(ctx, c, a.etapasInformativas())
	if ctx.Err() != nil {
		a.interrumpido(c, carpetaOferta, acum, hechas, false)
		return
	}
	a.clasif.Evaluar(c)
	a.evaluarConIA(ctx, c)
	a.cerrarCandidato(c, carpetaOferta, acum)
}

// analizarCompleto consulta todas las fuentes en paralelo aunque el candidato ya esté descartado.
func (a *Analizador) analizarCompleto(ctx context.Context, c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados) {
	var reintegro resultadoEtapa
	if resultadoValidoParaReuso(c, "reintegro") {
		estado, cumple, detalle := evaluarEtapaReintegro(c)
		reintegro = resultadoEtapa{estado: estado, cumple: cumple, detalle: detalle}
		if a.val.Reintegro != nil || estado == estadoRechazado {
			a.etapa(c, "reintegro", estado, detalle, 0)
		}
	} else {
		var continuar bool
		reintegro, continuar = a.consultarReintegro(ctx, c)
		if !continuar {
			a.interrumpido(c, carpetaOferta, acum, nil, false)
			return
		}
	}
	todas := append(a.etapasNucleo(), a.etapasInformativas()...)
	a.correrEtapasReusablesParalelo(ctx, c, todas)
	if ctx.Err() != nil {
		a.interrumpido(c, carpetaOferta, acum, nil, false)
		return
	}
	hayErrorTransitorio := false
	hayErrorDatosRunt := false
	if reintegro.estado == estadoError {
		c.ErrorProceso = "falló la consulta de REINTEGRO"
		hayErrorTransitorio = true
	}
	for _, e := range a.etapasNucleo() {
		if estado, _, _ := e.evaluar(c); estado == estadoError {
			c.ErrorProceso = "falló la consulta de " + strings.ToUpper(e.nombre)
			if e.nombre == "runt" && EsErrorDatosRunt(c) {
				hayErrorDatosRunt = true
			} else {
				hayErrorTransitorio = true
			}
		}
	}
	ev := a.clasif.Evaluar(c) // también descarta por reintegro, edad, incidentes y SIMIT
	switch {
	case ev.Clasificacion == modelos.ClasificacionDescartado:
		c.ErrorProceso = ""
		c.TipoErrorProceso = ""
		c.EstadoProceso = ""
		c.ReintentosTecnicos = 0
		c.ProximoReintentoEn = nil
	case c.ErrorProceso != "":
		// Sin poder comprobarlo todo no hay clasificación: queda pendiente.
		ev.EsApto, c.EsApto = false, false
		ev.VerificacionPendiente, ev.Clasificacion, ev.Semillero = true, "", nil
		if hayErrorDatosRunt {
			c.TipoErrorProceso = modelos.TipoErrorDatosRevision
			c.EstadoProceso = modelos.EstadoIdentidadEnRevision
		} else if hayErrorTransitorio {
			c.TipoErrorProceso = modelos.TipoErrorTransitorio
		}
	default:
		c.ErrorProceso = ""
		c.TipoErrorProceso = ""
		c.ReintentosTecnicos = 0
		c.ProximoReintentoEn = nil
	}
	a.evaluarConIA(ctx, c)
	a.cerrarCandidato(c, carpetaOferta, acum)
}

func (a *Analizador) correrEtapasReusablesParalelo(ctx context.Context, c *modelos.Candidato, etapas []etapa) {
	var pendientes []etapa
	for _, e := range etapas {
		if resultadoValidoParaReuso(c, e.nombre) {
			estado, _, detalle := e.evaluar(c)
			a.etapa(c, e.nombre, estado, detalle, 0)
			continue
		}
		pendientes = append(pendientes, e)
	}
	if len(pendientes) > 0 {
		a.correrParalelo(ctx, c, pendientes)
	}
}

func (a *Analizador) correrParalelo(ctx context.Context, c *modelos.Candidato, etapas []etapa) {
	var wg sync.WaitGroup
	for _, e := range etapas {
		wg.Add(1)
		go func(et etapa) {
			defer wg.Done()
			a.correrEtapa(ctx, c, et)
		}(e)
	}
	wg.Wait()
}

// correrEtapa ejecuta una consulta respetando su cupo. El segundo valor es falso si se canceló.
func (a *Analizador) correrEtapa(ctx context.Context, c *modelos.Candidato, e etapa) (resultadoEtapa, bool) {
	a.etapa(c, e.nombre, estadoIniciada, "", 0)
	if e.sem != nil {
		liberar := adquirirCupo(ctx, e.sem)
		if liberar == nil {
			return resultadoEtapa{}, false
		}
		defer liberar()
	}

	// Una falla técnica transitoria (captcha mal leído, portal lento) se reintenta una vez.
	intentos := 1
	if e.esNucleo {
		intentos = 2
	}
	t0 := time.Now()
	var estado, detalle string
	var cumple bool
	for intento := 1; intento <= intentos; intento++ {
		errValidar := e.validar(ctx, c)
		if ctx.Err() != nil {
			return resultadoEtapa{}, false
		}
		estado, cumple, detalle = e.evaluar(c)
		if errValidar != nil {
			estado, cumple, detalle = estadoError, false, fmt.Sprintf("Error en la consulta: %v", errValidar)
		}
		if estado != estadoError || intento == intentos || (e.nombre == "runt" && EsErrorDatosRunt(c)) {
			break
		}
		a.etapa(c, e.nombre, estadoReintento, detalle, time.Since(t0))
		select {
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
			return resultadoEtapa{}, false
		}
	}
	a.etapa(c, e.nombre, estado, detalle, time.Since(t0))
	return resultadoEtapa{estado: estado, cumple: cumple, detalle: detalle}, true
}

// descartar cierra al candidato como NO APTO sin consultar lo que falta. hechas son las etapas
// que sí alcanzaron a correr; motivo es la razón del descarte.
func (a *Analizador) descartar(c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados, hechas map[string]resultadoEtapa, motivo string) {
	c.ErrorProceso = ""
	c.TipoErrorProceso = ""
	c.EstadoProceso = ""
	c.ReintentosTecnicos = 0
	c.ProximoReintentoEn = nil
	a.contar(func(r *ResumenAnalisis) { r.DescartesTempranos++ })
	a.cerrarSinAptitud(c, carpetaOferta, acum, hechas, []string{motivo}, false)
}

// dejarPendiente cierra al candidato sin dictamen: alguna consulta falló y no se pudo comprobar la
// regla. No se rechaza; si el error es transitorio queda con backoff en MySQL.
func (a *Analizador) dejarPendiente(c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados, hechas map[string]resultadoEtapa, pendientes []string) {
	motivos := make([]string, len(pendientes))
	for i, p := range pendientes {
		motivos[i] = "Verificación pendiente: " + p
	}
	a.cerrarSinAptitud(c, carpetaOferta, acum, hechas, motivos, true)
}

func (a *Analizador) cerrarSinAptitud(c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados, hechas map[string]resultadoEtapa, motivos []string, pendiente bool) {
	genero := c.Genero
	if genero == "" {
		genero = a.clasif.DeterminarGenero(c.Nombre, c.TextoPerfil)
	}
	detalle := func(nombre string) (bool, string) {
		if r, ok := hechas[nombre]; ok {
			return r.cumple && r.estado == estadoOK, r.detalle
		}
		return false, detalleNoConsult
	}
	cumpleRunt, detRunt := detalle("runt")
	cumpleSimit, detSimit := detalle("simit")
	cumpleEPS, detEPS := detalle("adres")

	// Lo que ya había quedado para semillero se conserva junto al motivo del descarte.
	clasificacion := modelos.ClasificacionDescartado
	var semillero []string
	if pendiente {
		clasificacion = ""
	} else {
		if nivel, motivo := a.clasif.ReglasDe(c).NivelEdad(c.Edad); nivel == modelos.NivelSemillero {
			semillero, motivos = append(semillero, "edad"), append(motivos, motivo)
		}
		for _, nombre := range []string{"adres", "runt", "simit"} {
			if r, ok := hechas[nombre]; ok && r.estado == estadoSemillero {
				semillero, motivos = append(semillero, nombre), append(motivos, r.detalle)
			}
		}
	}

	c.Genero = genero
	c.EsApto = false
	c.EvaluacionIdoneidad = &modelos.EvaluacionIdoneidad{
		EsApto:                false,
		Genero:                genero,
		CumpleGenero:          a.clasif.ReglasDe(c).AceptaGenero(genero),
		CumpleEPS:             cumpleEPS,
		DetalleEPS:            detEPS,
		CumpleRunt:            cumpleRunt,
		DetalleRunt:           detRunt,
		CumpleSimit:           cumpleSimit,
		DetalleSimit:          detSimit,
		MotivosDescarte:       motivos,
		DescarteTemprano:      !pendiente,
		VerificacionPendiente: pendiente,
		Clasificacion:         clasificacion,
		Semillero:             semillero,
	}
	a.cerrarCandidato(c, carpetaOferta, acum)
}

// cerrarCandidato persiste primero en la base (y la calificación IA si aplica) antes de emitir
// candidato.completo con postulacion_id e identidad_estable; si MySQL falla emite candidato.error_guardado.
func (a *Analizador) cerrarCandidato(c *modelos.Candidato, carpetaOferta string, acum *acumuladorResultados) {
	if c.EvaluacionIdoneidad != nil {
		c.EsApto = c.EvaluacionIdoneidad.EsApto
		if c.Reglas != nil {
			c.EvaluacionIdoneidad.ReglaVersion = c.Reglas.Version // se guarda y se muestra con su dictamen
		}
	}
	if c.EsApto && a.cfg != nil {
		if err := a.clasif.GuardarCandidatoApto(c, carpetaOferta); err != nil {
			a.etapa(c, "guardado", estadoError, "no se pudo guardar en candidatos_aptos: "+err.Error(), 0)
		}
		if err := a.clasif.GuardarCandidatoApto(c, a.cfg.DirectorioDescargas); err != nil {
			a.etapa(c, "guardado", estadoError, "no se pudo guardar en el consolidado: "+err.Error(), 0)
		}
	}

	if err := guardarEnBase(a.escritorCandidato(), a.oferta, c); err != nil {
		if reg := a.registradorReintentos(); reg != nil && c.PostulacionID != "" && (c.ErrorProceso != "" || c.TipoErrorProceso != "") {
			tipoErr := c.TipoErrorProceso
			if tipoErr == "" {
				tipoErr = modelos.TipoErrorTransitorio
			}
			ctxReg, cancelReg := context.WithTimeout(context.Background(), plazoPersistencia)
			_ = reg.RegistrarReintentoTecnico(ctxReg, c.PostulacionID, tipoErr, c.ErrorProceso, a.ahora())
			cancelReg()
		}
		a.noGuardado(c, fmt.Errorf("no se pudo guardar en la base de datos: %w", err))
		return
	}

	asegurarIdentidadEstable(c)
	a.guardarIA(c)

	acum.agregar(c)
	a.contar(func(r *ResumenAnalisis) { r.sumar(c) })
	if c.PostulacionID != "" {
		a.rep.Emitir("candidato.guardado", map[string]any{
			"identidad_estable": c.IdentidadEstable,
			"indice":            c.Indice,
			"nombre":            c.Nombre,
			"postulacion_id":    c.PostulacionID,
		})
	}
	a.informarCompleto(c, false)
}

func identidadEstableDe(c *modelos.Candidato) string {
	if c == nil {
		return ""
	}
	if c.PostulacionID != "" {
		return "post:" + c.PostulacionID
	}
	if c.IdentidadEstable != "" {
		return c.IdentidadEstable
	}
	if h := utilidades.HashClaveFicha(c.URLDetalle); h != "" {
		return "ficha:" + h
	}
	return fmt.Sprintf("indice:%d", c.Indice)
}

func asegurarIdentidadEstable(c *modelos.Candidato) {
	if c == nil {
		return
	}
	if c.PostulacionID != "" {
		c.IdentidadEstable = "post:" + c.PostulacionID
		return
	}
	if c.IdentidadEstable == "" {
		c.IdentidadEstable = identidadEstableDe(c)
	}
}

func (a *Analizador) informarCompleto(c *modelos.Candidato, cache bool) {
	copia := *c
	asegurarIdentidadEstable(&copia)
	copia.TextoPerfil = "" // pesa miles de caracteres y ya está en /api/v2/.../candidatos
	a.rep.Emitir("candidato.completo", PayloadCandidato{Candidato: copia, Cache: cache})
	a.rep.Emitir("resumen", a.Resumen())
}

func (a *Analizador) etapa(c *modelos.Candidato, nombre, estado, detalle string, d time.Duration) {
	datos := map[string]any{
		"identidad_estable": identidadEstableDe(c),
		"indice":            c.Indice,
		"nombre":            c.Nombre,
		"etapa":             nombre,
		"estado":            estado,
	}
	if c.PostulacionID != "" {
		datos["postulacion_id"] = c.PostulacionID
	}
	if detalle != "" {
		datos["detalle"] = detalle
	}
	if d > 0 {
		datos["ms"] = d.Milliseconds()
	}
	if estado != estadoIniciada && estado != estadoReintento {
		if ruta := agentes.CapturaDe(c, nombre); ruta != "" {
			datos["captura"] = ruta
		}
	}
	a.rep.Emitir("candidato.etapa", datos)
}

func soloDigitos(texto string) string {
	var b strings.Builder
	for _, r := range texto {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
