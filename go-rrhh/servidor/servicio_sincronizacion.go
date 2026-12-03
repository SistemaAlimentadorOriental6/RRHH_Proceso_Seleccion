package servidor

import (
	"context"
	"log"
	"sync"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/almacen"
	"go-rrhh/modelos"
)

// ServicioSincronizacion coordina la actualización asíncrona de ofertas y conteos de Computrabajo hacia MySQL.
type ServicioSincronizacion struct {
	baseCtx context.Context
	puerta  PuertaPortalComputrabajo
	sincDB  SincronizadorCatalogoDB
	bus     BusEventos
	wg      *sync.WaitGroup

	politica  PoliticaAccesoPortal // nil: Computrabajo cerrado (falla cerrado)
	ahora     func() time.Time
	lectorUlt LectorUltimaSincronizacionDB

	mu          sync.Mutex
	hidratada   bool // ultima_en ya se repuso desde la base
	enCurso     bool
	iniciadaEn  *time.Time
	ultimaEn    *time.Time
	ultimoError *string
	ultimoAviso time.Time
}

// NuevoServicioSincronizacion crea el servicio de sincronización con dependencias inyectadas.
func NuevoServicioSincronizacion(
	baseCtx context.Context,
	puerta PuertaPortalComputrabajo,
	sincDB SincronizadorCatalogoDB,
	bus BusEventos,
	wg *sync.WaitGroup,
) *ServicioSincronizacion {
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	if wg == nil {
		wg = &sync.WaitGroup{}
	}
	return &ServicioSincronizacion{
		baseCtx: baseCtx,
		puerta:  puerta,
		sincDB:  sincDB,
		bus:     bus,
		wg:      wg,
	}
}

// ConSincDB actualiza el adaptador de persistencia de catálogo tras configurar la base de datos.
func (s *ServicioSincronizacion) ConSincDB(db SincronizadorCatalogoDB) {
	s.mu.Lock()
	s.sincDB = db
	s.mu.Unlock()
}

// ConPoliticaAcceso inyecta la política de acceso al portal y el reloj (DIP).
func (s *ServicioSincronizacion) ConPoliticaAcceso(p PoliticaAccesoPortal, ahora func() time.Time) {
	s.mu.Lock()
	s.politica, s.ahora = p, ahora
	s.mu.Unlock()
}

// ConLectorUltimaSincronizacion permite reponer "ultima_en" desde MySQL tras un reinicio.
func (s *ServicioSincronizacion) ConLectorUltimaSincronizacion(l LectorUltimaSincronizacionDB) {
	s.mu.Lock()
	s.lectorUlt, s.hidratada = l, false
	s.mu.Unlock()
}

func (s *ServicioSincronizacion) relojActual() time.Time {
	s.mu.Lock()
	ahora := s.ahora
	s.mu.Unlock()
	if ahora == nil {
		return time.Now()
	}
	return ahora()
}

// MarcarCorridaProgramada refleja en el estado público si el planificador tiene un corte activo.
func (s *ServicioSincronizacion) MarcarCorridaProgramada(enCurso bool, errMsg string) {
	ahora := s.relojActual().UTC() // antes de bloquear: también usa s.mu
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enCurso = enCurso
	if enCurso {
		s.iniciadaEn = &ahora
		s.ultimoError = nil
	} else if errMsg != "" {
		msg := errMsg
		s.ultimoError = &msg
	}
}

// Estado devuelve una instantánea del estado de sincronización con las ventanas programadas. Tras un
// reinicio "ultima_en" se repone una vez desde la base.
func (s *ServicioSincronizacion) Estado() modelos.EstadoSincronizacion {
	s.mu.Lock()
	lector := s.lectorUlt
	hidratar := s.ultimaEn == nil && lector != nil && !s.hidratada
	s.mu.Unlock()
	if hidratar {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(s.baseCtx), plazoLecturaBase)
		ultima, err := lector.UltimaSincronizacionComputrabajo(ctx)
		cancel()
		s.mu.Lock()
		if err != nil {
			log.Printf("[!] No se pudo leer la última sincronización de Computrabajo en MySQL: %v", err)
		} else {
			s.hidratada = true
			if s.ultimaEn == nil && ultima != nil {
				u := ultima.UTC()
				s.ultimaEn = &u
			}
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	estado, p := s.estadoLocked(), s.politica
	s.mu.Unlock()
	if p != nil {
		estado = p.EnriquecerEstadoSincronizacion(estado, s.relojActual())
	}
	return estado
}

func (s *ServicioSincronizacion) estadoLocked() modelos.EstadoSincronizacion {
	var iniciada, ultima *time.Time
	var errPtr *string
	if s.iniciadaEn != nil {
		t := *s.iniciadaEn
		iniciada = &t
	}
	if s.ultimaEn != nil {
		t := *s.ultimaEn
		ultima = &t
	}
	if s.ultimoError != nil {
		e := *s.ultimoError
		errPtr = &e
	}
	return modelos.EstadoSincronizacion{
		EnCurso:    s.enCurso,
		IniciadaEn: iniciada,
		UltimaEn:   ultima,
		Error:      errPtr,
	}
}

// Iniciar dispara la sincronización asíncrona o retorna la que ya está en curso. Con Computrabajo activo no
// hay disparo manual: devuelve *ErrFueraDeVentanaComputrabajo (la sincronizan las ventanas programadas).
func (s *ServicioSincronizacion) Iniciar(contar bool) (modelos.EstadoSincronizacion, bool, error) {
	if s.puerta == nil || (!s.puerta.ComputrabajoDesactivado() && !s.puerta.CredencialesValidas()) {
		return s.Estado(), false, ErrCredencialesNoConfiguradas
	}
	if !s.puerta.ComputrabajoDesactivado() {
		s.mu.Lock()
		p := s.politica
		s.mu.Unlock()
		if p == nil {
			return s.Estado(), false, ErrCredencialesNoConfiguradas
		}
		if err := p.PuedeAccederComputrabajo(s.relojActual(), false); err != nil {
			return s.Estado(), false, err
		}
	}

	s.mu.Lock()
	if s.enCurso {
		s.mu.Unlock()
		return s.Estado(), false, nil
	}
	ahora := time.Now().UTC()
	s.enCurso = true
	s.iniciadaEn = &ahora
	s.ultimoError = nil
	s.mu.Unlock()

	s.wg.Add(1)
	go s.ejecutarSincronizacion(contar)
	return s.Estado(), true, nil
}

func (s *ServicioSincronizacion) ejecutarSincronizacion(contar bool) {
	defer s.wg.Done()

	ctx, cancel := context.WithTimeout(s.baseCtx, timeoutVacantesComputrabajo*2)
	defer cancel()

	var errFinal error
	defer func() {
		fin := time.Now().UTC()
		s.mu.Lock()
		s.enCurso = false
		s.ultimaEn = &fin
		if errFinal != nil && s.baseCtx.Err() == nil {
			msg := errFinal.Error()
			s.ultimoError = &msg
		}
		sincDB := s.sincDB
		s.mu.Unlock()

		if s.bus != nil && s.baseCtx.Err() == nil {
			if errFinal != nil {
				_, msg := traducirErrorComputrabajo(errFinal)
				if msg == "" {
					msg = errFinal.Error()
				}
				s.bus.Emitir("vacantes", map[string]string{"error": msg})
			} else {
				s.bus.Emitir("vacantes", map[string]bool{"parcial": false})
			}
		}
		_ = sincDB
	}()

	alContar := func(id string, total *int, estado, errMsg string) {
		s.mu.Lock()
		sincDB := s.sincDB
		avisar := time.Since(s.ultimoAviso) >= intervaloAvisoConteo
		if avisar {
			s.ultimoAviso = time.Now()
		}
		s.mu.Unlock()

		if sincDB != nil {
			ctxDB, cancelDB := context.WithTimeout(context.WithoutCancel(s.baseCtx), plazoLecturaBase)
			if err := sincDB.ActualizarConteoOferta(ctxDB, id, total, estado, errMsg); err != nil {
				log.Printf("[!] No se pudo guardar conteo de vacante %s en MySQL: %v", id, err)
			}
			cancelDB()
		}
		if avisar && s.bus != nil {
			s.bus.Emitir("vacantes", map[string]bool{"parcial": true})
		}
	}

	ofertas, err := s.puerta.LeerVacantesPortal(ctx, contar, alContar)
	if err != nil {
		errFinal = err
		return
	}
	marcarAusentes := !s.puerta.ComputrabajoDesactivado()
	if verif, ok := s.puerta.(interface{ UltimaLecturaPortalCompleta() bool }); ok {
		marcarAusentes = marcarAusentes && verif.UltimaLecturaPortalCompleta()
	}
	if err := s.PersistirOfertas(context.WithoutCancel(s.baseCtx), ofertas, marcarAusentes); err != nil {
		log.Printf("[!] Error persistiendo catálogo de vacantes en MySQL: %v", err)
		errFinal = err
	}
}

// SincronizarAhora ejecuta una sincronización síncrona del catálogo de Computrabajo hacia MySQL.
// Se usa al iniciar el análisis de un grupo para descubrir ofertas nuevas antes de recorrer el portal.
func (s *ServicioSincronizacion) SincronizarAhora(ctx context.Context, contar bool) error {
	if s.puerta == nil || s.puerta.ComputrabajoDesactivado() {
		return nil
	}
	if !s.puerta.CredencialesValidas() {
		return ErrCredencialesNoConfiguradas
	}
	s.mu.Lock()
	p := s.politica
	s.mu.Unlock()
	if p == nil {
		return ErrCredencialesNoConfiguradas
	}
	if err := p.PuedeAccederComputrabajo(s.relojActual(), false); err != nil {
		return err
	}

	s.mu.Lock()
	if s.enCurso {
		s.mu.Unlock()
		return nil
	}
	ahora := time.Now().UTC()
	s.enCurso = true
	s.iniciadaEn = &ahora
	s.ultimoError = nil
	s.mu.Unlock()

	var errFinal error
	defer func() {
		fin := time.Now().UTC()
		s.mu.Lock()
		s.enCurso = false
		s.ultimaEn = &fin
		if errFinal != nil && s.baseCtx.Err() == nil {
			msg := errFinal.Error()
			s.ultimoError = &msg
		}
		s.mu.Unlock()

		if s.bus != nil && s.baseCtx.Err() == nil {
			if errFinal != nil {
				_, msg := traducirErrorComputrabajo(errFinal)
				if msg == "" {
					msg = errFinal.Error()
				}
				s.bus.Emitir("vacantes", map[string]string{"error": msg})
			} else {
				s.bus.Emitir("vacantes", map[string]bool{"parcial": false})
			}
		}
	}()

	ofertas, err := s.puerta.LeerVacantesPortal(ctx, contar, nil)
	if err != nil {
		errFinal = err
		return err
	}
	marcarAusentes := !s.puerta.ComputrabajoDesactivado()
	if verif, ok := s.puerta.(interface{ UltimaLecturaPortalCompleta() bool }); ok {
		marcarAusentes = marcarAusentes && verif.UltimaLecturaPortalCompleta()
	}
	if err := s.PersistirOfertas(context.WithoutCancel(s.baseCtx), ofertas, marcarAusentes); err != nil {
		log.Printf("[!] Error persistiendo catálogo de vacantes en MySQL: %v", err)
		errFinal = err
		return err
	}
	return nil
}

// ActualizarConteoOferta confirma en MySQL los inscritos de una vacante ya analizada en la ventana.
func (s *ServicioSincronizacion) ActualizarConteoOferta(ctx context.Context, id string, total *int) error {
	s.mu.Lock()
	sincDB := s.sincDB
	s.mu.Unlock()
	if sincDB == nil {
		return nil
	}
	estado := "pendiente"
	if total != nil {
		estado = "ok"
	}
	ctxDB, cancel := context.WithTimeout(ctx, plazoLecturaBase)
	defer cancel()
	return sincDB.ActualizarConteoOferta(ctxDB, id, total, estado, "")
}

// PersistirOfertas guarda en MySQL el catálogo obtenido y actualiza el sello de sincronización.
func (s *ServicioSincronizacion) PersistirOfertas(ctx context.Context, ofertas []ofertaConConteo, marcarAusentesInactivas bool) error {
	s.mu.Lock()
	sincDB := s.sincDB
	s.mu.Unlock()
	if sincDB == nil {
		return nil
	}

	ahora := time.Now().UTC()
	lista := make([]modelos.VacanteCatalogo, 0, len(ofertas))
	for _, o := range ofertas {
		slug := SlugVacante(o.Titulo)
		origen := "computrabajo"
		if o.ID == agentes.IDOfertaCorreo {
			origen = "correo"
		}
		estadoConteo := o.EstadoConteo
		if estadoConteo == "" {
			switch {
			case o.Incompleto:
				estadoConteo = "incompleto"
			case o.Total != nil:
				estadoConteo = "ok"
			case o.ErrorMsg != "":
				estadoConteo = "error"
			default:
				estadoConteo = "pendiente"
			}
		}
		var errPtr *string
		if o.ErrorMsg != "" {
			e := o.ErrorMsg
			errPtr = &e
		}
		var totalPtr *int
		if o.Total != nil && !o.Incompleto {
			n := *o.Total
			totalPtr = &n
		}
		excluida := false
		if s.puerta != nil && o.ID != agentes.IDOfertaCorreo {
			excluida = s.puerta.EstaExcluida(o.Titulo)
		}
		lista = append(lista, modelos.VacanteCatalogo{
			ID:                     o.ID,
			IDClave:                almacen.ClaveOferta(o.ID, slug),
			Slug:                   slug,
			Titulo:                 o.Titulo,
			Origen:                 origen,
			URLCandidatos:          o.URLCandidatos,
			CuentaIndice:           o.Cuenta,
			Excluida:               excluida,
			ActivaPortal:           true,
			TotalInscritosPortal:   totalPtr,
			EstadoConteo:           estadoConteo,
			ErrorConteo:            errPtr,
			UltimaSincronizacionEn: &ahora,
		})
	}

	ctxDB, cancelDB := context.WithTimeout(ctx, plazoLecturaBase)
	defer cancelDB()
	if err := sincDB.SincronizarCatalogoOfertas(ctxDB, lista, marcarAusentesInactivas); err != nil {
		return err
	}

	contieneComputrabajo := marcarAusentesInactivas
	for _, o := range ofertas {
		if o.ID != agentes.IDOfertaCorreo {
			contieneComputrabajo = true
			break
		}
	}
	if contieneComputrabajo {
		s.mu.Lock()
		s.ultimaEn = &ahora
		s.mu.Unlock()
	}
	return nil
}
