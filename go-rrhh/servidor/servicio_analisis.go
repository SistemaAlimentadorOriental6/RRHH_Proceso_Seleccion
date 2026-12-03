package servidor

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

var reIDOfertaV2 = regexp.MustCompile(`^[A-Za-z0-9:_-]{2,128}$`)

type eventoSSEV2 struct {
	id               int64
	tipo             string
	datos            []byte
	identidadEstable string
	indice           int
	etapa            string
}

type trabajoEnVivo struct {
	id                string
	ofertaID          string
	titulo            string
	claveIdempotencia string
	solicitadoPor     string
	creadoEn          time.Time
	iniciadoEn        time.Time
	cancel            context.CancelFunc

	mu        sync.Mutex
	estado    string
	terminado *time.Time
	resumen   *orquestador.ResumenAnalisis
	errMsg    string
	eventos   []eventoSSEV2
	ultimoID  int64
	oyentes   map[chan struct{}]struct{}
	usaBase   bool
	registrar func(tipo string, cuerpo []byte) (int64, error)
	progreso  func(resumenJSON string)
}

func (t *trabajoEnVivo) Emitir(tipo string, datos any) {
	cuerpo, err := json.Marshal(datos)
	if err != nil {
		log.Printf("[!] No se pudo serializar el evento %s del job %s: %v", tipo, t.id, err)
		return
	}
	var meta struct {
		IdentidadEstable string `json:"identidad_estable"`
		PostulacionID    string `json:"postulacion_id"`
		Indice           *int   `json:"indice"`
		Etapa            string `json:"etapa"`
	}
	_ = json.Unmarshal(cuerpo, &meta)
	clavePersona := strings.TrimSpace(meta.IdentidadEstable)
	if clavePersona == "" && meta.PostulacionID != "" {
		clavePersona = "post:" + meta.PostulacionID
	}
	indice := -1
	if meta.Indice != nil {
		indice = *meta.Indice
		if clavePersona == "" {
			clavePersona = "idx:" + strconv.Itoa(indice)
		}
	}

	var idPersisted int64
	if t.usaBase && t.registrar != nil {
		var errReg error
		idPersisted, errReg = t.registrar(tipo, cuerpo)
		if errReg != nil {
			log.Printf("[!] Error persistiendo evento %s del job %s: %v", tipo, t.id, errReg)
		}
	}
	if tipo == "resumen" && t.progreso != nil {
		t.progreso(string(cuerpo))
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	if idPersisted > 0 {
		t.ultimoID = idPersisted
	} else {
		t.ultimoID++
		idPersisted = t.ultimoID
	}
	if !t.usaBase && len(t.eventos) < maxEventosJob {
		t.eventos = append(t.eventos, eventoSSEV2{
			id:               idPersisted,
			tipo:             tipo,
			datos:            cuerpo,
			identidadEstable: clavePersona,
			indice:           indice,
			etapa:            meta.Etapa,
		})
	}
	t.avisarLocked()
}

func (t *trabajoEnVivo) avisarLocked() {
	for ch := range t.oyentes {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (t *trabajoEnVivo) suscribir() (chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	t.mu.Lock()
	t.oyentes[ch] = struct{}{}
	t.mu.Unlock()
	return ch, func() {
		t.mu.Lock()
		delete(t.oyentes, ch)
		t.mu.Unlock()
	}
}

func (t *trabajoEnVivo) terminar(estado string, resumen *orquestador.ResumenAnalisis, errMsg string) {
	ahora := time.Now().UTC()
	t.mu.Lock()
	t.estado = estado
	t.terminado = &ahora
	t.resumen = resumen
	t.errMsg = errMsg
	t.avisarLocked()
	t.mu.Unlock()
}

func (t *trabajoEnVivo) dto() JobAnalisisV2 {
	t.mu.Lock()
	defer t.mu.Unlock()
	ini := t.iniciadoEn
	actualizado := t.iniciadoEn
	if t.terminado != nil {
		actualizado = *t.terminado
	}
	return JobAnalisisV2{
		ID:                t.id,
		Tipo:              "analisis_vacante",
		OfertaID:          t.ofertaID,
		Titulo:            t.titulo,
		Estado:            t.estado,
		ClaveIdempotencia: t.claveIdempotencia,
		Resumen:           t.resumen,
		Error:             t.errMsg,
		SolicitadoPor:     t.solicitadoPor,
		CreadoEn:          t.creadoEn,
		IniciadoEn:        &ini,
		ActualizadoEn:     actualizado,
		TerminadoEn:       t.terminado,
		Eventos:           int(t.ultimoID),
		URLStream:         "/api/v2/jobs/" + t.id + "/eventos",
	}
}

// SincronizadorOfertasGrupo actualiza el catálogo de ofertas del portal al iniciar el análisis de un grupo.
type SincronizadorOfertasGrupo interface {
	SincronizarAhora(ctx context.Context, contar bool) error
}

type estadoColaGrupo struct {
	slug                 string
	miembros             map[string]bool
	opciones             orquestador.OpcionesAnalisis
	solicitado           string
	pendientes           []modelos.OfertaLaboral
	analizadas           map[string]bool
	pendienteSincronizar bool
	cancelada            bool
	// cuentaAnterior es la cuenta de la última vacante del portal iniciada (-1: ninguna todavía).
	cuentaAnterior int
}

// ServicioAnalisis gestiona los jobs persistidos de análisis, su idempotencia, la cola ordenada
// de grupo y la transmisión/replay SSE desde eventos_trabajo.
type ServicioAnalisis struct {
	baseCtx          context.Context
	trabajosDB       AlmacenTrabajosAnalisisDB
	catalogoDB       CatalogoVacantesDB
	puerta           PuertaPortalComputrabajo
	grupos           ProveedorGrupos
	bus              BusEventos
	crearAnalizador  FabricaAnalizador
	resolverOferta   func(ctx context.Context, id string) (*modelos.OfertaLaboral, error)
	slugDe           func(oferta modelos.OfertaLaboral) string
	jobExternoActivo func() *JobAnalisis
	wg               *sync.WaitGroup
	politica         PoliticaAccesoPortal // nil: Computrabajo cerrado (falla cerrado)
	sincronizador    SincronizadorOfertasGrupo
	ahora            func() time.Time
	dirMovimientos   string // capturas de los análisis manuales; vacío: no se graba
	// pausaCambioCuenta se espera en la cola del grupo antes de pasar a otra cuenta del portal.
	pausaCambioCuenta time.Duration
	esperar           func(ctx context.Context, d time.Duration) bool // false si se canceló

	mu              sync.Mutex
	activos         map[string]*trabajoEnVivo
	jobActualID     string
	historial       []*trabajoEnVivo
	porIdempotencia map[string]*trabajoEnVivo
	colaGrupo       *estadoColaGrupo
}

// NuevoServicioAnalisis instancia el servicio SOLID de análisis v2.
func NuevoServicioAnalisis(
	baseCtx context.Context,
	trabajosDB AlmacenTrabajosAnalisisDB,
	catalogoDB CatalogoVacantesDB,
	puerta PuertaPortalComputrabajo,
	grupos ProveedorGrupos,
	bus BusEventos,
	crearAnalizador FabricaAnalizador,
	resolverOferta func(ctx context.Context, id string) (*modelos.OfertaLaboral, error),
	slugDe func(oferta modelos.OfertaLaboral) string,
	jobExternoActivo func() *JobAnalisis,
	wg *sync.WaitGroup,
) *ServicioAnalisis {
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	if grupos == nil {
		grupos = ProveedorGruposOperadorConductor{}
	}
	if wg == nil {
		wg = &sync.WaitGroup{}
	}
	return &ServicioAnalisis{
		baseCtx:          baseCtx,
		trabajosDB:       trabajosDB,
		catalogoDB:       catalogoDB,
		puerta:           puerta,
		grupos:           grupos,
		bus:              bus,
		crearAnalizador:  crearAnalizador,
		resolverOferta:   resolverOferta,
		slugDe:           slugDe,
		jobExternoActivo: jobExternoActivo,
		wg:               wg,
		esperar:          esperarReal,
		activos:          map[string]*trabajoEnVivo{},
		porIdempotencia:  map[string]*trabajoEnVivo{},
	}
}

// ConPoliticaAcceso inyecta la política de acceso al portal y el reloj (DIP).
func (s *ServicioAnalisis) ConPoliticaAcceso(p PoliticaAccesoPortal, ahora func() time.Time) {
	s.mu.Lock()
	s.politica, s.ahora = p, ahora
	s.mu.Unlock()
}

// ConSincronizadorOfertas inyecta el sincronizador de ofertas para descubrir vacantes nuevas al analizar un grupo.
func (s *ServicioAnalisis) ConSincronizadorOfertas(sinc SincronizadorOfertasGrupo) {
	s.mu.Lock()
	s.sincronizador = sinc
	s.mu.Unlock()
}

// accesoComputrabajo dice si se puede abrir el portal ahora; programada solo la pide el planificador.
func (s *ServicioAnalisis) accesoComputrabajo(programada bool) error {
	s.mu.Lock()
	p, ahora := s.politica, s.ahora
	s.mu.Unlock()
	if p == nil {
		return fmt.Errorf("%w: no hay política de acceso a Computrabajo", ErrReglaNegocio)
	}
	if ahora == nil {
		ahora = time.Now
	}
	return p.PuedeAccederComputrabajo(ahora(), programada)
}

// ConBases actualiza los adaptadores de base de datos tras inicializar MySQL.
func (s *ServicioAnalisis) ConBases(trabajosDB AlmacenTrabajosAnalisisDB, catalogoDB CatalogoVacantesDB) {
	s.mu.Lock()
	s.trabajosDB = trabajosDB
	s.catalogoDB = catalogoDB
	s.mu.Unlock()
}

// JobActivo devuelve el job actualmente en ejecución si existe.
func (s *ServicioAnalisis) JobActivo() *JobAnalisisV2 {
	s.mu.Lock()
	id := s.jobActualID
	vivo := s.activos[id]
	trabajosDB := s.trabajosDB
	s.mu.Unlock()

	if vivo != nil {
		dto := vivo.dto()
		if dto.Estado == jobEnCurso || dto.Estado == "pendiente" {
			return &dto
		}
	}
	if trabajosDB != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if lista, err := trabajosDB.ListarTrabajosAnalisis(ctx, jobEnCurso, 1); err == nil && len(lista) > 0 {
			dto := dtoDesdeTrabajo(lista[0])
			return &dto
		}
	}
	return nil
}

func opcionesDesdeSolicitudV2(req SolicitudIniciarAnalisisV2) (orquestador.OpcionesAnalisis, error) {
	opts := orquestador.OpcionesAnalisis{
		Concurrencia: 1,
		Limite:       req.Limite,
		Completo:     req.Completo,
		Forzar:       req.Forzar,
		Solo:         strings.TrimSpace(req.SoloFicha),
		Antecedentes: true,
		Sarlaft:      true,
		Ofac:         true,
	}
	if req.Antecedentes != nil {
		opts.Antecedentes = *req.Antecedentes
	}
	if req.Sarlaft != nil {
		opts.Sarlaft = *req.Sarlaft
	}
	if req.Ofac != nil {
		opts.Ofac = *req.Ofac
	}
	if opts.Limite < 0 {
		return opts, fmt.Errorf("%w: limite debe ser >= 0", ErrParametro)
	}
	if req.Concurrencia != 0 {
		if req.Concurrencia < 1 || req.Concurrencia > 20 {
			return opts, fmt.Errorf("%w: concurrencia debe estar entre 1 y 20", ErrParametro)
		}
		opts.Concurrencia = req.Concurrencia
	}
	return opts, nil
}

// resolverOfertaAnalisis busca la vacante en lo guardado (MySQL o la última lista); nunca abre Chrome.
// soloLocal no exige credenciales ni el portal activo: se trabaja con los datos ya persistidos.
func (s *ServicioAnalisis) resolverOfertaAnalisis(ctx context.Context, id string, soloLocal bool) (*modelos.OfertaLaboral, error) {
	if strings.EqualFold(id, agentes.IDOfertaCorreo) {
		o := ofertaCorreo()
		return &o, nil
	}
	if !soloLocal && s.puerta != nil && s.puerta.ComputrabajoDesactivado() {
		return nil, ErrComputrabajoDesactivado
	}
	if !soloLocal && s.puerta != nil && !s.puerta.CredencialesValidas() {
		return nil, ErrCredencialesNoConfiguradas
	}

	s.mu.Lock()
	catalogoDB := s.catalogoDB
	s.mu.Unlock()

	if catalogoDB != nil {
		vacantes, err := catalogoDB.CatalogoVacantes(ctx, true, "todos")
		if err != nil {
			return nil, err
		}
		for _, v := range vacantes {
			if strings.EqualFold(v.ID, id) || strings.EqualFold(v.IDClave, id) || strings.EqualFold(v.Slug, id) {
				if v.Excluida || (s.puerta != nil && s.puerta.EstaExcluida(v.Titulo)) {
					return nil, fmt.Errorf("%w: la vacante %q está excluida de análisis", ErrReglaNegocio, v.Titulo)
				}
				if urlPortalValida(v.URLCandidatos) || soloLocal {
					return &modelos.OfertaLaboral{
						ID:            v.ID,
						Titulo:        v.Titulo,
						URLCandidatos: strings.TrimSpace(v.URLCandidatos),
						Cuenta:        v.CuentaIndice,
					}, nil
				}
				break
			}
		}
	}

	if s.resolverOferta == nil {
		return nil, fmt.Errorf("%w: vacante %q", ErrNoEncontrado, id)
	}
	oferta, err := s.resolverOferta(ctx, id)
	if err != nil {
		return nil, err
	}
	if oferta == nil {
		return nil, fmt.Errorf("%w: vacante %q", ErrNoEncontrado, id)
	}
	if s.puerta != nil && s.puerta.EstaExcluida(oferta.Titulo) {
		return nil, fmt.Errorf("%w: la vacante %q está excluida de análisis", ErrReglaNegocio, oferta.Titulo)
	}
	return oferta, nil
}

// IniciarAnalisisVacante crea o recupera idempotentemente el job de análisis de una vacante.
func (s *ServicioAnalisis) IniciarAnalisisVacante(ctx context.Context, idOferta string, req SolicitudIniciarAnalisisV2, solicitadoPor string) (RespuestaInicioAnalisisV2, error) {
	idLimpio := strings.TrimSpace(idOferta)
	if idLimpio == "" || !reIDOfertaV2.MatchString(idLimpio) {
		return RespuestaInicioAnalisisV2{}, fmt.Errorf("%w: identificador de vacante inválido", ErrParametro)
	}
	opts, err := opcionesDesdeSolicitudV2(req)
	if err != nil {
		return RespuestaInicioAnalisisV2{}, err
	}
	esCorreo := strings.EqualFold(idLimpio, agentes.IDOfertaCorreo)
	soloLocal := req.SoloLocal && !esCorreo
	if !esCorreo && !soloLocal {
		if err := s.accesoComputrabajo(false); err != nil {
			return RespuestaInicioAnalisisV2{}, err
		}
	}
	oferta, err := s.resolverOfertaAnalisis(ctx, idLimpio, soloLocal)
	if err != nil {
		return RespuestaInicioAnalisisV2{}, err
	}
	if !esCorreo && !soloLocal {
		if err := s.reiniciarCortacircuitos()[oferta.Cuenta]; err != nil {
			return RespuestaInicioAnalisisV2{}, err // la cuenta sigue en enfriamiento: no se abre Chrome
		}
	}

	jobDTO, creado, err := s.iniciarTrabajo(ctx, *oferta, opts, strings.TrimSpace(req.ClaveIdempotencia), solicitadoPor, soloLocal, 0)
	if err != nil {
		return RespuestaInicioAnalisisV2{}, err
	}
	return RespuestaInicioAnalisisV2{Creado: creado, Job: jobDTO}, nil
}

// IniciarAnalisisGrupo encola secuencialmente en backend todos los miembros elegibles de un grupo.
func (s *ServicioAnalisis) IniciarAnalisisGrupo(ctx context.Context, slugGrupo string, req SolicitudIniciarAnalisisV2, solicitadoPor string) (RespuestaInicioAnalisisGrupoV2, error) {
	opts, err := opcionesDesdeSolicitudV2(req)
	if err != nil {
		return RespuestaInicioAnalisisGrupoV2{}, err
	}

	s.mu.Lock()
	catalogoDB := s.catalogoDB
	s.mu.Unlock()
	if catalogoDB == nil {
		return RespuestaInicioAnalisisGrupoV2{}, ErrBaseNoDisponible
	}

	vacantes, err := catalogoDB.CatalogoVacantes(ctx, false, "todos")
	if err != nil {
		return RespuestaInicioAnalisisGrupoV2{}, err
	}
	def, ok := s.grupos.ResolverGrupo(slugGrupo, vacantes)
	if !ok {
		return RespuestaInicioAnalisisGrupoV2{}, fmt.Errorf("%w: grupo %q", ErrNoEncontrado, slugGrupo)
	}

	var elegibles []modelos.OfertaLaboral
	var avisos []string
	idsMiembros := map[string]bool{}
	requiereCT := false
	correoExterno := s.correoEnAnalisisAutomatico()
	for _, m := range def.Miembros {
		if m.Excluida || (!m.ActivaPortal && m.Origen != "correo") {
			continue
		}
		if m.Origen == "correo" {
			if correoExterno != nil {
				continue // el análisis automático del buzón ya lo está procesando
			}
			o := ofertaCorreo()
			elegibles = append(elegibles, o)
			idsMiembros[strings.ToUpper(o.ID)] = true
			continue
		}
		if m.Origen == "carpeta" {
			continue // histórico importado desde disco: no existe como oferta navegable en Computrabajo
		}
		if s.puerta != nil && s.puerta.ComputrabajoDesactivado() {
			continue // el grupo se analiza solo con el correo
		}
		urlCand := strings.TrimSpace(m.URLCandidatos)
		if !urlPortalValida(urlCand) {
			log.Printf("[!] Grupo %q: se omite %q (%s) por URL de Computrabajo vacía o inválida (%q)", slugGrupo, m.Titulo, m.ID, m.URLCandidatos)
			avisos = append(avisos, fmt.Sprintf("Se omitió %q porque no tiene URL válida de Computrabajo", m.Titulo))
			continue
		}
		requiereCT = true
		elegibles = append(elegibles, modelos.OfertaLaboral{
			ID:            m.ID,
			Titulo:        m.Titulo,
			URLCandidatos: urlCand,
			Cuenta:        m.CuentaIndice,
		})
		idsMiembros[strings.ToUpper(m.ID)] = true
		idsMiembros[strings.ToUpper(m.IDClave)] = true
	}
	if len(elegibles) == 0 && correoExterno != nil {
		return RespuestaInicioAnalisisGrupoV2{}, ErrorConflictoJob{JobActivo: dtoDesdeEstadoJob(correoExterno.estadoJob())}
	}
	if len(elegibles) == 0 {
		return RespuestaInicioAnalisisGrupoV2{}, fmt.Errorf("%w: el grupo %q no tiene vacantes activas", ErrReglaNegocio, slugGrupo)
	}
	if correoExterno != nil {
		avisos = append(avisos, "Las hojas de vida por correo ya se están analizando de forma automática; se analizan solo las vacantes de Computrabajo")
	}
	if requiereCT {
		if err := s.accesoComputrabajo(false); err != nil {
			return RespuestaInicioAnalisisGrupoV2{}, err
		}
		// Las vacantes de una cuenta en enfriamiento se omiten; las demás cuentas siguen.
		enfriadas := s.reiniciarCortacircuitos()
		var errEnfriada error
		avisadas := map[int]bool{}
		quedan := elegibles[:0]
		for _, o := range elegibles {
			if err := enfriadas[cuentaPortal(o)]; err != nil {
				errEnfriada = err
				if !avisadas[o.Cuenta] {
					avisadas[o.Cuenta] = true
					avisos = append(avisos, err.Error()+" (se omiten sus vacantes en este análisis)")
				}
				continue
			}
			quedan = append(quedan, o)
		}
		if elegibles = quedan; len(elegibles) == 0 {
			return RespuestaInicioAnalisisGrupoV2{}, errEnfriada
		}
	}
	// Por cuenta (el correo primero): un solo cambio de cuenta por grupo y, si el portal detiene una cuenta,
	// las vacantes de las anteriores ya quedaron analizadas.
	sort.SliceStable(elegibles, func(i, j int) bool { return cuentaPortal(elegibles[i]) < cuentaPortal(elegibles[j]) })
	if requiereCT && s.puerta != nil && !s.puerta.CredencialesValidas() {
		return RespuestaInicioAnalisisGrupoV2{}, ErrCredencialesNoConfiguradas
	}

	// Si ya hay un job activo para un miembro del grupo, devolverlo idempotentemente con la cola pendiente.
	s.mu.Lock()
	if s.jobActualID != "" {
		if vivo := s.activos[s.jobActualID]; vivo != nil {
			dto := vivo.dto()
			if dto.Estado == jobEnCurso {
				if idsMiembros[strings.ToUpper(dto.OfertaID)] || (s.colaGrupo != nil && s.colaGrupo.slug == slugGrupo) {
					pend := idsPendientesCola(s.colaGrupo)
					s.mu.Unlock()
					return RespuestaInicioAnalisisGrupoV2{
						Creado:            false,
						Grupo:             slugGrupo,
						Job:               dto,
						JobActual:         dto,
						PendientesOfertas: pend,
						Avisos:            avisos,
					}, nil
				}
				s.mu.Unlock()
				return RespuestaInicioAnalisisGrupoV2{}, ErrorConflictoJob{JobActivo: dto}
			}
		}
	}
	s.mu.Unlock()

	primera := elegibles[0]
	pendientes := elegibles[1:]
	claveIdem := strings.TrimSpace(req.ClaveIdempotencia)
	if claveIdem != "" {
		claveIdem = claveIdem + ":" + primera.ID
	}

	jobDTO, creado, err := s.iniciarTrabajo(ctx, primera, opts, claveIdem, solicitadoPor, false, 0)
	if err != nil {
		return RespuestaInicioAnalisisGrupoV2{}, err
	}

	pendIDs := make([]string, len(pendientes))
	for i, o := range pendientes {
		pendIDs[i] = o.ID
	}
	s.mu.Lock()
	sincGrupo := s.sincronizador != nil && (s.puerta == nil || !s.puerta.ComputrabajoDesactivado())
	if creado && (len(pendientes) > 0 || sincGrupo) {
		s.colaGrupo = &estadoColaGrupo{
			slug:                 slugGrupo,
			miembros:             idsMiembros,
			opciones:             opts,
			solicitado:           solicitadoPor,
			pendientes:           pendientes,
			analizadas:           map[string]bool{strings.ToUpper(primera.ID): true},
			pendienteSincronizar: sincGrupo,
			cuentaAnterior:       cuentaPortal(primera),
		}
	}
	s.mu.Unlock()

	return RespuestaInicioAnalisisGrupoV2{
		Creado:            creado,
		Grupo:             slugGrupo,
		Job:               jobDTO,
		JobActual:         jobDTO,
		PendientesOfertas: pendIDs,
		Avisos:            avisos,
	}, nil
}

// urlPortalValida comprueba que una oferta del portal tenga URL http(s) navegable antes de abrir Chrome.
func urlPortalValida(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// cuentaPortal es la cuenta de Computrabajo que usa la vacante; -1 para la del correo, que no entra al portal.
func cuentaPortal(o modelos.OfertaLaboral) int {
	if strings.EqualFold(o.ID, agentes.IDOfertaCorreo) {
		return -1
	}
	return o.Cuenta
}

// reiniciarCortacircuitos cierra los cortacircuitos que ya cumplieron el enfriamiento y devuelve los que no.
func (s *ServicioAnalisis) reiniciarCortacircuitos() map[int]error {
	if rc, ok := s.puerta.(ReiniciadorCortacircuitos); ok {
		return rc.ReiniciarCortacircuitos()
	}
	return nil
}

// mensajeAlertaCuenta agrega al mensaje del job qué cuenta detuvo el portal y qué debe hacer RRHH.
func (s *ServicioAnalisis) mensajeAlertaCuenta(msg string, cuenta int, err error) string {
	if d, ok := s.puerta.(DescriptorAlertaCuenta); ok {
		return msg + ". " + d.MensajeAlertaCuenta(cuenta, err)
	}
	return msg
}

// correoEnAnalisisAutomatico devuelve el job automático del buzón si está en curso (nil si no).
func (s *ServicioAnalisis) correoEnAnalisisAutomatico() *JobAnalisis {
	if s.jobExternoActivo == nil {
		return nil
	}
	if ext := s.jobExternoActivo(); ext != nil && ext.enCurso() && strings.EqualFold(ext.OfertaID, agentes.IDOfertaCorreo) {
		return ext
	}
	return nil
}

func idsPendientesCola(cola *estadoColaGrupo) []string {
	if cola == nil || len(cola.pendientes) == 0 {
		return []string{}
	}
	ids := make([]string, len(cola.pendientes))
	for i, o := range cola.pendientes {
		ids[i] = o.ID
	}
	return ids
}

const solicitanteProgramado = "planificador"

// AnalizarProgramado analiza una vacante de Computrabajo dentro de una ventana programada y espera a que
// termine. Si el contexto vence, cancela el job y devuelve su estado final.
func (s *ServicioAnalisis) AnalizarProgramado(ctx context.Context, oferta modelos.OfertaLaboral, opts orquestador.OpcionesAnalisis) (JobAnalisisV2, error) {
	if err := s.accesoComputrabajo(true); err != nil {
		return JobAnalisisV2{}, err
	}
	dto, _, err := s.iniciarTrabajo(ctx, oferta, opts, "", solicitanteProgramado, false, 0)
	if err != nil {
		return JobAnalisisV2{}, err
	}
	return s.esperarFinTrabajo(ctx, dto.ID)
}

// esperarFinTrabajo espera a que el job termine; si ctx vence lo cancela (y le da 2 min para cerrar).
func (s *ServicioAnalisis) esperarFinTrabajo(ctx context.Context, id string) (JobAnalisisV2, error) {
	var errCtx error
	limite := (<-chan time.Time)(nil)
	for {
		s.mu.Lock()
		vivo := s.activos[id]
		s.mu.Unlock()
		if vivo == nil {
			j, err := s.ObtenerJob(context.WithoutCancel(ctx), id)
			if err != nil {
				return JobAnalisisV2{}, err
			}
			return *j, errCtx
		}
		ch, quitar := vivo.suscribir()
		dto := vivo.dto()
		if dto.Estado != jobEnCurso && dto.Estado != "pendiente" {
			quitar()
			return dto, errCtx
		}
		select {
		case <-ch:
		case <-ctx.Done():
			if errCtx == nil {
				errCtx = ctx.Err()
				vivo.cancel()
				limite = time.After(2 * time.Minute)
				ctx = context.WithoutCancel(ctx)
			}
		case <-limite:
			quitar()
			return dto, errCtx
		}
		quitar()
	}
}

// iniciarTrabajo crea el job; pausaPrevia (cambio de cuenta en la cola del grupo) se espera ya con el job vivo,
// para que cuente como análisis en curso, se pueda cancelar y no ocupe el navegador.
func (s *ServicioAnalisis) iniciarTrabajo(ctx context.Context, oferta modelos.OfertaLaboral, opts orquestador.OpcionesAnalisis, claveIdem, solicitadoPor string, soloLocal bool, pausaPrevia time.Duration) (JobAnalisisV2, bool, error) {
	if s.jobExternoActivo != nil {
		// El análisis automático del correo no usa Computrabajo: una vacante del portal puede arrancar y esperar
		// los validadores (job.en_espera) en vez de rechazarse. Cualquier otro job externo sí es conflicto.
		ext := s.jobExternoActivo()
		correoExterno := ext != nil && strings.EqualFold(ext.OfertaID, agentes.IDOfertaCorreo)
		if ext != nil && ext.enCurso() && (!correoExterno || strings.EqualFold(oferta.ID, agentes.IDOfertaCorreo)) {
			return JobAnalisisV2{}, false, ErrorConflictoJob{JobActivo: dtoDesdeEstadoJob(ext.estadoJob())}
		}
	}

	opcionesBytes, _ := json.Marshal(opts)
	opcionesJSON := string(opcionesBytes)

	s.mu.Lock()
	trabajosDB := s.trabajosDB
	s.mu.Unlock()

	if trabajosDB != nil {
		trabajo, creado, conflicto, err := trabajosDB.CrearORecuperarTrabajoAnalisis(ctx, oferta, opcionesJSON, claveIdem, solicitadoPor)
		if err != nil {
			return JobAnalisisV2{}, false, err
		}
		if conflicto != nil {
			return JobAnalisisV2{}, false, ErrorConflictoJob{JobActivo: dtoDesdeTrabajo(*conflicto)}
		}
		dto := dtoDesdeTrabajo(trabajo)
		if !creado {
			return dto, false, nil
		}

		vivo := s.nuevoTrabajoEnVivo(trabajo.ID, oferta.ID, oferta.Titulo, claveIdem, solicitadoPor, trabajo.CreadoEn, true)
		s.registrarYArrancarVivo(vivo, oferta, opts, soloLocal, pausaPrevia)
		return dto, true, nil
	}

	// Respaldo en memoria cuando MySQL no está configurado (p. ej. pruebas HTTP aisladas).
	s.mu.Lock()
	if claveIdem != "" {
		if existente, ok := s.porIdempotencia[claveIdem]; ok {
			dto := existente.dto()
			s.mu.Unlock()
			return dto, false, nil
		}
	}
	if s.jobActualID != "" {
		if activo := s.activos[s.jobActualID]; activo != nil {
			dto := activo.dto()
			if dto.Estado == jobEnCurso {
				if strings.EqualFold(dto.OfertaID, oferta.ID) {
					s.mu.Unlock()
					return dto, false, nil
				}
				s.mu.Unlock()
				return JobAnalisisV2{}, false, ErrorConflictoJob{JobActivo: dto}
			}
		}
	}
	ahora := time.Now().UTC()
	id := "job-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	vivo := s.nuevoTrabajoEnVivo(id, oferta.ID, oferta.Titulo, claveIdem, solicitadoPor, ahora, false)
	s.mu.Unlock()

	s.registrarYArrancarVivo(vivo, oferta, opts, soloLocal, pausaPrevia)
	return vivo.dto(), true, nil
}

func (s *ServicioAnalisis) nuevoTrabajoEnVivo(id, ofertaID, titulo, claveIdem, solicitadoPor string, creadoEn time.Time, usaBase bool) *trabajoEnVivo {
	vivo := &trabajoEnVivo{
		id:                id,
		ofertaID:          ofertaID,
		titulo:            titulo,
		claveIdempotencia: claveIdem,
		solicitadoPor:     solicitadoPor,
		creadoEn:          creadoEn,
		iniciadoEn:        time.Now().UTC(),
		estado:            jobEnCurso,
		oyentes:           map[chan struct{}]struct{}{},
		usaBase:           usaBase,
	}
	if usaBase {
		vivo.registrar = func(tipo string, cuerpo []byte) (int64, error) {
			s.mu.Lock()
			db := s.trabajosDB
			s.mu.Unlock()
			if db == nil {
				return 0, nil
			}
			ctxReg, cancelReg := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancelReg()
			return db.RegistrarEventoTrabajo(ctxReg, id, tipo, string(cuerpo))
		}
		vivo.progreso = func(resumenJSON string) {
			s.mu.Lock()
			db := s.trabajosDB
			s.mu.Unlock()
			if db == nil {
				return
			}
			ctxProg, cancelProg := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancelProg()
			_ = db.ActualizarProgresoTrabajoAnalisis(ctxProg, id, resumenJSON)
		}
	}
	return vivo
}

func (s *ServicioAnalisis) registrarYArrancarVivo(vivo *trabajoEnVivo, oferta modelos.OfertaLaboral, opts orquestador.OpcionesAnalisis, soloLocal bool, pausaPrevia time.Duration) {
	ctxJob, cancelJob := context.WithTimeout(s.baseCtx, timeoutAnalisis)
	vivo.cancel = cancelJob
	ctxJob = s.conGrabacionSiEsManual(ctxJob, vivo.id, vivo.solicitadoPor)

	s.mu.Lock()
	s.activos[vivo.id] = vivo
	s.jobActualID = vivo.id
	if !vivo.usaBase {
		s.historial = append(s.historial, vivo)
		if len(s.historial) > 50 {
			s.historial = s.historial[len(s.historial)-50:]
		}
		if vivo.claveIdempotencia != "" {
			s.porIdempotencia[vivo.claveIdempotencia] = vivo
		}
	}
	s.mu.Unlock()

	s.wg.Add(1)
	go s.ejecutarTrabajo(ctxJob, vivo, oferta, opts, soloLocal, pausaPrevia)
}

// conGrabacionSiEsManual graba solo lo que lanza una persona; las corridas por ventana no.
func (s *ServicioAnalisis) conGrabacionSiEsManual(ctx context.Context, id, solicitadoPor string) context.Context {
	if s.dirMovimientos == "" || solicitadoPor == solicitanteProgramado {
		return ctx
	}
	return agentes.ConGrabacion(ctx, s.dirMovimientos, id, time.Now())
}

func (s *ServicioAnalisis) ejecutarTrabajo(ctx context.Context, job *trabajoEnVivo, oferta modelos.OfertaLaboral, opts orquestador.OpcionesAnalisis, soloLocal bool, pausaPrevia time.Duration) {
	usaPortal := !soloLocal && !strings.EqualFold(oferta.ID, agentes.IDOfertaCorreo)
	defer s.wg.Done()
	defer job.cancel()
	// Corre después de liberarNavegador y de finalizar (también en el pánico), cuando la cola del
	// grupo ya arrancó al siguiente miembro: así no cierra Chrome entre dos vacantes.
	if usaPortal && job.solicitadoPor != solicitanteProgramado {
		defer s.cerrarNavegadorEnReposo()
	}

	t0 := time.Now()
	s.avisarCambioJob(job.id, oferta.ID, oferta.Titulo, jobEnCurso)

	finalizar := func(estadoFinal string, resumen *orquestador.ResumenAnalisis, errMsg string) {
		var resumenJSON string
		if resumen != nil {
			if b, err := json.Marshal(resumen); err == nil {
				resumenJSON = string(b)
			}
		}

		s.mu.Lock()
		db := s.trabajosDB
		s.mu.Unlock()
		if db != nil {
			ctxFin, cancelFin := context.WithTimeout(context.Background(), 10*time.Second)
			if err := db.ActualizarEstadoTrabajoAnalisis(ctxFin, job.id, estadoFinal, resumenJSON, errMsg); err != nil {
				log.Printf("[!] Error actualizando estado final del job %s: %v", job.id, err)
			}
			cancelFin()
		}

		job.terminar(estadoFinal, resumen, errMsg)
		s.avisarCambioJob(job.id, oferta.ID, oferta.Titulo, estadoFinal)
		s.avanzarColaGrupoSiAplica(job.id, cuentaPortal(oferta), estadoFinal, errMsg)
	}

	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] análisis v2 %s: %v", job.id, r)
			if s.puerta != nil && usaPortal {
				if s.puerta.AdquirirNavegador(context.Background()) == nil {
					s.puerta.DescartarNavegador()
					s.puerta.LiberarNavegador()
				}
			}
			msg := "error interno durante el análisis"
			job.Emitir("job.error", map[string]any{"mensaje": msg})
			finalizar(jobError, nil, msg)
		}
	}()

	slug := SlugVacante(oferta.Titulo)
	if s.slugDe != nil {
		slug = s.slugDe(oferta)
	}
	job.Emitir("job.iniciado", map[string]any{
		"job_id":   job.id,
		"oferta":   map[string]any{"id": oferta.ID, "titulo": oferta.Titulo, "slug": slug, "url_candidatos": oferta.URLCandidatos},
		"opciones": opts,
	})

	// La pausa al cambiar de cuenta vale también entre peticiones (otro clic justo tras usar la otra cuenta).
	if r, ok := s.puerta.(interface{ RestantePausaCuenta(int) time.Duration }); ok && usaPortal {
		pausaPrevia = max(pausaPrevia, r.RestantePausaCuenta(oferta.Cuenta))
	}
	if pausaPrevia > 0 {
		job.Emitir("job.en_espera", map[string]string{
			"motivo": fmt.Sprintf("pausa de %s antes de pasar a la cuenta %d de Computrabajo", pausaPrevia.Round(time.Second), oferta.Cuenta+1),
		})
		if !s.esperar(ctx, pausaPrevia) {
			job.Emitir("job.cancelado", map[string]any{"duracion_ms": time.Since(t0).Milliseconds()})
			finalizar(jobCancelado, nil, "")
			return
		}
	}

	var fuente orquestador.FuenteCandidatos
	navegadorAdquirido := false
	liberarNavegador := func() {
		if navegadorAdquirido {
			navegadorAdquirido = false
			s.puerta.LiberarNavegador()
		}
	}
	defer liberarNavegador()

	switch {
	case strings.EqualFold(oferta.ID, agentes.IDOfertaCorreo):
		fuente = s.puerta.PrepararFuenteCorreo(ctx, job.Emitir)
	case soloLocal:
		// fuente nil: el analizador trabaja solo con lo guardado en la base y S3.
		job.Emitir("job.solo_local", map[string]string{"motivo": "reanálisis con los datos guardados, sin abrir Computrabajo"})
	default:
		// Si otra sincronización o análisis ocupa Chrome, avisamos el estado en_espera mientras se libera.
		listo := make(chan error, 1)
		go func() {
			listo <- s.puerta.AdquirirNavegador(ctx)
		}()
		espera := time.NewTimer(50 * time.Millisecond)
		var errAdq error
		select {
		case errAdq = <-listo:
			espera.Stop()
		case <-espera.C:
			job.Emitir("job.en_espera", map[string]string{
				"motivo": "esperando que termine una consulta o análisis en Computrabajo",
			})
			errAdq = <-listo
		}
		if errAdq != nil {
			dur := time.Since(t0).Milliseconds()
			job.Emitir("job.cancelado", map[string]any{"duracion_ms": dur})
			finalizar(jobCancelado, nil, "")
			return
		}
		navegadorAdquirido = true

		var err error
		fuente, err = s.puerta.FuenteDeOferta(ctx, oferta.Cuenta)
		if err != nil {
			liberarNavegador()
			if ctx.Err() != nil {
				job.Emitir("job.cancelado", map[string]any{"duracion_ms": time.Since(t0).Milliseconds()})
				finalizar(jobCancelado, nil, "")
				return
			}
			msg := "No fue posible iniciar sesión en Computrabajo (" + err.Error() + "); revise usuario y contraseña"
			if _, traducido := traducirErrorComputrabajo(err); bloqueoPortalEn(err, "") != nil {
				msg = s.mensajeAlertaCuenta(traducido+" ("+err.Error()+")", oferta.Cuenta, err)
			}
			job.Emitir("job.error", map[string]any{"mensaje": msg})
			finalizar(jobError, nil, msg)
			return
		}
	}

	// Los validadores (ADRES, renderizador) se comparten con el correo y las reanudaciones.
	if cv, ok := s.puerta.(CoordinadorValidadores); ok {
		listo := make(chan error, 1)
		go func() { listo <- cv.AdquirirValidadores(ctx) }()
		espera := time.NewTimer(50 * time.Millisecond)
		var errVal error
		select {
		case errVal = <-listo:
			espera.Stop()
		case <-espera.C:
			job.Emitir("job.en_espera", map[string]string{"motivo": "esperando que terminen otras validaciones (ADRES)"})
			errVal = <-listo
		}
		if errVal != nil {
			liberarNavegador()
			job.Emitir("job.cancelado", map[string]any{"duracion_ms": time.Since(t0).Milliseconds()})
			finalizar(jobCancelado, nil, "")
			return
		}
		defer cv.LiberarValidadores()
	}

	analizador := s.crearAnalizador(fuente, opts, job)
	resumen, err := analizador.Analizar(ctx, oferta)
	analizador.Cerrar()
	duracion := time.Since(t0).Milliseconds()

	switch {
	case ctx.Err() != nil:
		if usaPortal {
			s.puerta.DescartarNavegador()
		}
		liberarNavegador()
		job.Emitir("job.cancelado", map[string]any{"resumen": resumen, "duracion_ms": duracion})
		finalizar(jobCancelado, &resumen, "")
	case err != nil:
		// Ante un bloqueo del portal el navegador se cierra al terminar la corrida, no aquí.
		if usaPortal && bloqueoPortalEn(err, "") == nil {
			s.puerta.DescartarNavegador()
		}
		liberarNavegador()
		msg := "El análisis terminó con errores: " + err.Error()
		if usaPortal && bloqueoPortalEn(err, "") != nil {
			msg = s.mensajeAlertaCuenta(msg, oferta.Cuenta, err)
		}
		job.Emitir("job.error", map[string]any{"mensaje": msg, "resumen": resumen})
		finalizar(jobError, &resumen, msg)
	default:
		liberarNavegador()
		job.Emitir("job.completado", map[string]any{"resumen": resumen, "duracion_ms": duracion})
		finalizar(jobCompletado, &resumen, "")
	}
}

// cerrarNavegadorEnReposo cierra Chrome de Computrabajo al acabar un análisis manual si nadie más lo va
// a usar: ni otro job (p. ej. el siguiente del grupo), ni la cola del grupo, ni una corrida programada.
// Se comprueba con el navegador ya tomado para que nadie lo agarre entre la comprobación y el cierre.
func (s *ServicioAnalisis) cerrarNavegadorEnReposo() {
	if s.puerta == nil || s.puerta.AdquirirNavegador(s.baseCtx) != nil {
		return
	}
	defer s.puerta.LiberarNavegador()
	if p, ok := s.puerta.(interface{ CorridaProgramadaEnCurso() bool }); ok && p.CorridaProgramadaEnCurso() {
		return
	}
	if s.jobExternoActivo != nil {
		if ext := s.jobExternoActivo(); ext != nil && ext.enCurso() {
			return
		}
	}
	s.mu.Lock()
	ocupado := s.colaGrupo != nil || s.jobActualID != ""
	s.mu.Unlock()
	if !ocupado {
		s.puerta.DescartarNavegador()
	}
}

func (s *ServicioAnalisis) avanzarColaGrupoSiAplica(jobTerminadoID string, cuentaTerminada int, estadoFinal, errMsg string) {
	s.mu.Lock()
	if s.jobActualID == jobTerminadoID {
		s.jobActualID = ""
	}
	cola := s.colaGrupo
	alerta := bloqueoPortalEn(nil, errMsg)
	bloqueoGlobal := alertaAfectaTodasLasCuentas(alerta)
	if cola == nil || cola.cancelada || estadoFinal == jobCancelado || bloqueoGlobal || s.baseCtx.Err() != nil || (len(cola.pendientes) == 0 && !cola.pendienteSincronizar) {
		s.colaGrupo = nil
		s.mu.Unlock()
		return
	}
	if cola.pendienteSincronizar {
		cola.pendienteSincronizar = false
		sinc := s.sincronizador
		slug := cola.slug
		s.mu.Unlock()
		s.sincronizarYActualizarColaGrupo(cola, sinc, slug)
		s.mu.Lock()
		if s.colaGrupo != cola || cola.cancelada || s.baseCtx.Err() != nil || len(cola.pendientes) == 0 {
			if s.colaGrupo == cola {
				s.colaGrupo = nil
			}
			s.mu.Unlock()
			return
		}
	}
	// Si una cuenta específica fue detenida (Account/Used o verificación), omitimos las vacantes
	// restantes de esa misma cuenta y seguimos con las demás cuentas activas del grupo.
	if alerta != nil && cuentaTerminada >= 0 {
		filtradas := cola.pendientes[:0]
		omitidas := 0
		for _, o := range cola.pendientes {
			if cuentaPortal(o) == cuentaTerminada {
				omitidas++
				continue
			}
			filtradas = append(filtradas, o)
		}
		cola.pendientes = filtradas
		if omitidas > 0 {
			log.Printf("[!] Grupo %q: se omiten %d vacante(s) pendiente(s) de la cuenta %d por alerta del portal; continúan las demás cuentas",
				cola.slug, omitidas, cuentaTerminada+1)
		}
		if len(cola.pendientes) == 0 {
			s.colaGrupo = nil
			s.mu.Unlock()
			return
		}
	}
	siguiente := cola.pendientes[0]
	cola.pendientes = cola.pendientes[1:]
	if cola.analizadas == nil {
		cola.analizadas = map[string]bool{}
	}
	cola.analizadas[strings.ToUpper(siguiente.ID)] = true
	opts := cola.opciones
	solicitado := cola.solicitado
	var pausa time.Duration
	if c := cuentaPortal(siguiente); c >= 0 {
		if cola.cuentaAnterior >= 0 && cola.cuentaAnterior != c {
			pausa = s.pausaCambioCuenta
		}
		cola.cuentaAnterior = c
	}
	s.mu.Unlock()

	_, _, err := s.iniciarTrabajo(context.WithoutCancel(s.baseCtx), siguiente, opts, "", solicitado, false, pausa)
	if err != nil {
		log.Printf("[!] Error iniciando siguiente miembro %q en la cola del grupo %q: %v", siguiente.Titulo, cola.slug, err)
		s.mu.Lock()
		s.colaGrupo = nil
		s.mu.Unlock()
	}
}


// sincronizarYActualizarColaGrupo descubre ofertas nuevas en Computrabajo y las incorpora a la cola activa del grupo.
func (s *ServicioAnalisis) sincronizarYActualizarColaGrupo(cola *estadoColaGrupo, sinc SincronizadorOfertasGrupo, slug string) {
	if sinc == nil {
		return
	}
	ctxSinc, cancelSinc := context.WithTimeout(s.baseCtx, timeoutVacantesComputrabajo*2)
	defer cancelSinc()
	if err := sinc.SincronizarAhora(ctxSinc, false); err != nil {
		log.Printf("[!] Grupo %q: sincronización previa de ofertas con alerta: %v", slug, err)
	}

	s.mu.Lock()
	catalogoDB := s.catalogoDB
	s.mu.Unlock()
	if catalogoDB == nil || s.grupos == nil {
		return
	}
	ctxDB, cancelDB := context.WithTimeout(context.WithoutCancel(s.baseCtx), plazoLecturaBase)
	defer cancelDB()
	vacantes, err := catalogoDB.CatalogoVacantes(ctxDB, false, "todos")
	if err != nil {
		log.Printf("[!] Grupo %q: no se pudo recargar catálogo tras sincronizar: %v", slug, err)
		return
	}
	def, ok := s.grupos.ResolverGrupo(slug, vacantes)
	if !ok {
		return
	}
	enfriadas := s.reiniciarCortacircuitos()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.colaGrupo != cola || cola.cancelada {
		return
	}
	yaEnCola := map[string]bool{}
	for id := range cola.analizadas {
		yaEnCola[id] = true
	}
	for _, p := range cola.pendientes {
		yaEnCola[strings.ToUpper(p.ID)] = true
	}
	agregadas := 0
	for _, m := range def.Miembros {
		if m.Excluida || !m.ActivaPortal || m.Origen == "correo" || m.Origen == "carpeta" {
			continue
		}
		idMay := strings.ToUpper(m.ID)
		if yaEnCola[idMay] {
			continue
		}
		urlCand := strings.TrimSpace(m.URLCandidatos)
		if !urlPortalValida(urlCand) {
			continue
		}
		o := modelos.OfertaLaboral{
			ID:            m.ID,
			Titulo:        m.Titulo,
			URLCandidatos: urlCand,
			Cuenta:        m.CuentaIndice,
		}
		if enfriadas[cuentaPortal(o)] != nil {
			continue
		}
		cola.pendientes = append(cola.pendientes, o)
		cola.miembros[idMay] = true
		cola.miembros[strings.ToUpper(m.IDClave)] = true
		yaEnCola[idMay] = true
		agregadas++
	}
	if agregadas > 0 {
		sort.SliceStable(cola.pendientes, func(i, j int) bool { return cuentaPortal(cola.pendientes[i]) < cuentaPortal(cola.pendientes[j]) })
		log.Printf("[+] Grupo %q: %d oferta(s) nueva(s) de Computrabajo agregada(s) a la cola de análisis", slug, agregadas)
	}
}

func (s *ServicioAnalisis) avisarCambioJob(id, ofertaID, titulo, estado string) {
	if s.bus == nil {
		return
	}
	s.bus.Emitir("job", map[string]string{
		"id":        id,
		"oferta_id": ofertaID,
		"titulo":    titulo,
		"estado":    estado,
	})
}

// ListarJobs lista los jobs de análisis recientes desde MySQL (o memoria sin BD).
func (s *ServicioAnalisis) ListarJobs(ctx context.Context, estado string, limite int) ([]JobAnalisisV2, error) {
	s.mu.Lock()
	db := s.trabajosDB
	s.mu.Unlock()

	if db != nil {
		lista, err := db.ListarTrabajosAnalisis(ctx, estado, limite)
		if err != nil {
			return nil, err
		}
		salida := make([]JobAnalisisV2, 0, len(lista))
		for _, t := range lista {
			salida = append(salida, dtoDesdeTrabajo(t))
		}
		return salida, nil
	}

	s.mu.Lock()
	copia := append([]*trabajoEnVivo(nil), s.historial...)
	s.mu.Unlock()
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	salida := make([]JobAnalisisV2, 0, len(copia))
	for i := len(copia) - 1; i >= 0 && len(salida) < limite; i-- {
		dto := copia[i].dto()
		if estado != "" && dto.Estado != estado {
			continue
		}
		salida = append(salida, dto)
	}
	return salida, nil
}

// ObtenerJob recupera un job por su identificador.
func (s *ServicioAnalisis) ObtenerJob(ctx context.Context, id string) (*JobAnalisisV2, error) {
	s.mu.Lock()
	db := s.trabajosDB
	vivo := s.activos[id]
	s.mu.Unlock()

	// El análisis del correo corre como job local (id no UUID) y no está en la base: se informa su estado en vivo.
	if s.jobExternoActivo != nil {
		if ext := s.jobExternoActivo(); ext != nil && ext.ID == id {
			dto := dtoDesdeEstadoJob(ext.estadoJob())
			return &dto, nil
		}
	}
	if db != nil {
		t, err := db.ObtenerTrabajoAnalisis(ctx, id)
		if err != nil {
			return nil, err
		}
		if t == nil {
			return nil, fmt.Errorf("%w: análisis %q", ErrNoEncontrado, id)
		}
		dto := dtoDesdeTrabajo(*t)
		return &dto, nil
	}
	if vivo != nil {
		dto := vivo.dto()
		return &dto, nil
	}
	return nil, fmt.Errorf("%w: análisis %q", ErrNoEncontrado, id)
}

// CancelarJob marca el trabajo como cancelado y detiene su ejecución en vivo si corre en esta instancia.
func (s *ServicioAnalisis) CancelarJob(ctx context.Context, id string) error {
	s.mu.Lock()
	db := s.trabajosDB
	vivo := s.activos[id]
	s.mu.Unlock()

	if db != nil {
		encontrado, yaTerminado, err := db.SolicitarCancelacionTrabajo(ctx, id)
		if err != nil {
			return err
		}
		if !encontrado {
			return fmt.Errorf("%w: análisis %q", ErrNoEncontrado, id)
		}
		if yaTerminado {
			return ErrConflictoJobTerminado
		}
	} else {
		if vivo == nil {
			return fmt.Errorf("%w: análisis %q", ErrNoEncontrado, id)
		}
		if dto := vivo.dto(); dto.Estado != jobEnCurso && dto.Estado != "pendiente" {
			return ErrConflictoJobTerminado
		}
	}

	s.mu.Lock()
	if s.colaGrupo != nil && s.jobActualID == id {
		s.colaGrupo.cancelada = true
	}
	s.mu.Unlock()

	if vivo != nil && vivo.cancel != nil {
		vivo.cancel()
	}
	return nil
}

// EstadoYEventosDesde retorna los eventos pendientes desde desdeID, si el job terminó y un canal de notificación.
func (s *ServicioAnalisis) EstadoYEventosDesde(ctx context.Context, jobID string, desdeID int64) (eventos []eventoSSEV2, terminado bool, canalVivo *trabajoEnVivo, err error) {
	s.mu.Lock()
	db := s.trabajosDB
	vivo := s.activos[jobID]
	s.mu.Unlock()

	if db != nil {
		t, errQ := db.ObtenerTrabajoAnalisis(ctx, jobID)
		if errQ != nil {
			return nil, false, nil, errQ
		}
		if t == nil {
			return nil, false, nil, fmt.Errorf("%w: análisis %q", ErrNoEncontrado, jobID)
		}
		terminado = t.Estado != jobEnCurso && t.Estado != "pendiente"
		evs, errEv := db.EventosTrabajoDesde(ctx, jobID, desdeID, 2000)
		if errEv != nil {
			return nil, false, nil, errEv
		}
		convertidos := make([]eventoSSEV2, 0, len(evs))
		for _, e := range evs {
			convertidos = append(convertidos, parsearEventoTrabajo(e))
		}
		return compactarEventosV2(convertidos), terminado, vivo, nil
	}

	if vivo == nil {
		return nil, false, nil, fmt.Errorf("%w: análisis %q", ErrNoEncontrado, jobID)
	}
	vivo.mu.Lock()
	terminado = vivo.estado != jobEnCurso && vivo.estado != "pendiente"
	var pendientes []eventoSSEV2
	for _, ev := range vivo.eventos {
		if ev.id > desdeID {
			pendientes = append(pendientes, ev)
		}
	}
	vivo.mu.Unlock()
	return compactarEventosV2(pendientes), terminado, vivo, nil
}

func parsearEventoTrabajo(e modelos.EventoTrabajo) eventoSSEV2 {
	ev := eventoSSEV2{
		id:     e.ID,
		tipo:   e.Tipo,
		datos:  e.Datos,
		indice: -1,
	}
	if strings.HasPrefix(e.Tipo, "candidato.") {
		var meta struct {
			IdentidadEstable string `json:"identidad_estable"`
			PostulacionID    string `json:"postulacion_id"`
			Indice           *int   `json:"indice"`
			Etapa            string `json:"etapa"`
		}
		if json.Unmarshal(e.Datos, &meta) == nil {
			clave := strings.TrimSpace(meta.IdentidadEstable)
			if clave == "" && meta.PostulacionID != "" {
				clave = "post:" + meta.PostulacionID
			}
			if meta.Indice != nil {
				ev.indice = *meta.Indice
				if clave == "" {
					clave = "idx:" + strconv.Itoa(ev.indice)
				}
			}
			ev.identidadEstable = clave
			ev.etapa = meta.Etapa
		}
	}
	return ev
}

// compactarEventosV2 reduce tandas largas de repetición preservando el último estado por persona/etapa.
func compactarEventosV2(eventos []eventoSSEV2) []eventoSSEV2 {
	if len(eventos) < minimoParaCompactar {
		return eventos
	}
	ultimoCompleto := map[string]int{}
	ultimaEtapa := map[string]int{}
	ultimoResumen := -1
	for i, ev := range eventos {
		clave := ev.identidadEstable
		if clave == "" && ev.indice >= 0 {
			clave = "idx:" + strconv.Itoa(ev.indice)
		}
		switch ev.tipo {
		case "candidato.completo", "candidato.error_guardado":
			if clave != "" {
				ultimoCompleto[clave] = i
			}
		case "candidato.etapa":
			if clave != "" {
				ultimaEtapa[clave+"|"+ev.etapa] = i
			}
		case "resumen":
			ultimoResumen = i
		}
	}
	salida := make([]eventoSSEV2, 0, len(eventos)/4)
	for i, ev := range eventos {
		conservar := true
		clave := ev.identidadEstable
		if clave == "" && ev.indice >= 0 {
			clave = "idx:" + strconv.Itoa(ev.indice)
		}
		switch ev.tipo {
		case "resumen":
			conservar = i == ultimoResumen
		case "candidato.etapa":
			if clave != "" {
				fin, termino := ultimoCompleto[clave]
				conservar = (!termino || fin < i) && ultimaEtapa[clave+"|"+ev.etapa] == i
			}
		}
		if conservar || i == len(eventos)-1 {
			salida = append(salida, ev)
		}
	}
	return salida
}

func dtoDesdeTrabajo(t modelos.TrabajoAnalisis) JobAnalisisV2 {
	var resumen *orquestador.ResumenAnalisis
	raw := strings.TrimSpace(t.ResumenJSON)
	if raw == "" {
		raw = strings.TrimSpace(t.ProgresoResumenJSON)
	}
	if raw != "" {
		var r orquestador.ResumenAnalisis
		if json.Unmarshal([]byte(raw), &r) == nil {
			resumen = &r
		}
	}
	return JobAnalisisV2{
		ID:                t.ID,
		Tipo:              t.Tipo,
		OfertaID:          t.OfertaID,
		Titulo:            t.Titulo,
		Estado:            t.Estado,
		Cancelar:          t.Cancelar,
		Intentos:          t.Intentos,
		ClaveIdempotencia: t.ClaveIdempotencia,
		Resumen:           resumen,
		Error:             t.Error,
		SolicitadoPor:     t.SolicitadoPor,
		CreadoEn:          t.CreadoEn,
		IniciadoEn:        t.IniciadoEn,
		ActualizadoEn:     t.ActualizadoEn,
		TerminadoEn:       t.TerminadoEn,
		Eventos:           t.TotalEventos,
		URLStream:         t.URLStream,
	}
}

func dtoDesdeEstadoJob(e EstadoJob) JobAnalisisV2 {
	return JobAnalisisV2{
		ID:          e.ID,
		Tipo:        "analisis_vacante",
		OfertaID:    e.OfertaID,
		Titulo:      e.Titulo,
		Estado:      e.Estado,
		Resumen:     e.Resumen,
		CreadoEn:    e.Inicio,
		IniciadoEn:  &e.Inicio,
		TerminadoEn: e.Fin,
		Eventos:     e.Eventos,
		URLStream:   "/api/v2/jobs/" + e.ID + "/eventos",
	}
}
