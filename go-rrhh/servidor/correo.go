package servidor

import (
	"context"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/almacen"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

const (
	// sondeoJobAutomatico es cada cuánto se mira si el análisis en curso ya terminó.
	sondeoJobAutomatico = 3 * time.Second
	// reintentoPendientesPorDefecto es cada cuánto se vuelven a analizar las vacantes con candidatos que
	// quedaron pendientes por una consulta fallida (portal caído, captcha). Antes solo se reintentaban al
	// llegar gente nueva, y ese reintento podía no llegar nunca.
	reintentoPendientesPorDefecto = 10 * time.Minute
	// cadaCorreoPorDefecto es cada cuánto se revisa el buzón en busca de hojas de vida nuevas.
	cadaCorreoPorDefecto = time.Minute
	// ultimasCorreoPorDefecto: en la primera lectura del buzón solo se guardan las N hojas más recientes.
	ultimasCorreoPorDefecto = 20
)

// ofertaCorreo es la vacante virtual donde caen las hojas de vida recibidas por correo.
func ofertaCorreo() modelos.OfertaLaboral {
	return modelos.OfertaLaboral{ID: agentes.IDOfertaCorreo, Titulo: agentes.TituloOfertaCorreo, URLCandidatos: "correo://buzon", Cuenta: -1}
}

// agenteCorreo devuelve el lector del buzón, creándolo la primera vez.
func (c *ControladorRRHH) agenteCorreo() *agentes.AgenteCorreo {
	c.muCorreo.Lock()
	defer c.muCorreo.Unlock()
	if c.correo == nil {
		c.correo = agentes.NuevoAgenteCorreo(c.cfg, c.agenteIA)
		c.correo.UltimasEnPrimeraLectura = enteroEnv("RRHH_CORREO_ULTIMAS", ultimasCorreoPorDefecto)
	}
	return c.correo
}

func enteroEnv(nombre string, porDefecto int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(nombre))); err == nil && n >= 0 {
		return n
	}
	return porDefecto
}

// vacanteCorreo es la vacante virtual con el número de hojas de vida que entran al flujo, o nil si
// el buzón no está configurado. Solo lee un archivo local: no toca la red.
func (c *ControladorRRHH) vacanteCorreo() *ofertaConConteo {
	if !c.cfg.CorreoActivo() {
		return nil
	}
	v := ofertaConConteo{OfertaLaboral: ofertaCorreo()}
	if hojas, err := c.agenteCorreo().HojasParaAnalizar(); err != nil {
		log.Printf("[!] No se pudo contar las hojas de vida del correo: %v", err)
		v.ErrorMsg = "no se pudo contar las hojas de vida del correo"
	} else {
		n := len(hojas)
		v.Total = &n
	}
	return &v
}

// IniciarAutomatico arranca en segundo plano lo que corre 24/7, sin intervención: el buzón se lee cada
// RRHH_CORREO_CADA_MIN minutos (1 por defecto) y sus hojas de vida se analizan cuando llega alguna; cada
// RRHH_REINTENTO_PENDIENTES_MIN se reintentan los pendientes técnicos del correo. Computrabajo NO se toca
// aquí: lo recorre el planificador de ventanas (08:00, 12:00 y 17:00 L-V).
//
// RRHH_AUTOMATICO=false lo apaga (se puede lanzar cada análisis del correo a mano desde la pantalla).
func (c *ControladorRRHH) IniciarAutomatico() {
	if c.cfg.ComputrabajoDesactivado {
		log.Printf("[!] Computrabajo DESACTIVADO (RRHH_COMPUTRABAJO_ACTIVO): sin vacantes del portal ni scraping; solo se buscan candidatos en el correo")
	} else {
		log.Printf("[*] Computrabajo activo solo en las ventanas programadas (RRHH_COMPUTRABAJO_ACTIVO=false lo desactiva)")
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("RRHH_AUTOMATICO")), "false") {
		log.Printf("[auto] Proceso automático apagado (RRHH_AUTOMATICO=false)")
		return
	}
	if !c.cfg.CorreoActivo() {
		log.Printf("[auto] Buzón NO vigilado: faltan CORREO_USUARIO y CORREO_CLAVE en el .env")
		return
	}
	go c.cicloAutomatico()
}

func (c *ControladorRRHH) cicloAutomatico() {
	ctx := c.base
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] proceso automático: %v", r)
		}
	}()
	cada := time.Duration(enteroEnv("RRHH_CORREO_CADA_MIN", int(cadaCorreoPorDefecto/time.Minute))) * time.Minute
	if cada <= 0 {
		cada = cadaCorreoPorDefecto
	}
	log.Printf("[auto] Vigilando el buzón %s cada %s (24/7)", c.cfg.CorreoUsuario, cada)
	go c.vigilarBuzon(ctx, cada)

	reintentoCada := time.Duration(enteroEnv("RRHH_REINTENTO_PENDIENTES_MIN", int(reintentoPendientesPorDefecto/time.Minute))) * time.Minute
	if reintentoCada <= 0 {
		reintentoCada = reintentoPendientesPorDefecto
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(reintentoCada):
		}
		// Un fallo inesperado en una vuelta no debe matar la vigilancia para siempre.
		protegido("reintento de pendientes del correo", func() {
			c.cambios.emitir("revision", map[string]string{"estado": "inicio"})
			defer c.cambios.emitir("revision", map[string]string{"estado": "fin"})
			c.reintentarPendientes(ctx)
		})
	}
}

// protegido ejecuta una vuelta de un ciclo de fondo registrando el pánico en vez de tumbar el ciclo.
func protegido(nombre string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] %s: %v", nombre, r)
		}
	}()
	f()
}

// vigilarBuzon lee el buzón periódicamente. Al arrancar verifica CandidatosPrevios para no relanzar
// un análisis redundante si todas las hojas guardadas ya existen en la base.
func (c *ControladorRRHH) vigilarBuzon(ctx context.Context, cada time.Duration) {
	porAnalizar := c.existenHojasCorreoSinAnalizar(ctx)
	for {
		protegido("vigilancia del buzón", func() {
			c.cicloVigilarBuzon(ctx, &porAnalizar)
		})
		select {
		case <-ctx.Done():
			return
		case <-time.After(cada):
		}
	}
}

func (c *ControladorRRHH) cicloVigilarBuzon(ctx context.Context, porAnalizar *bool) {
	revisados, guardadas, err := c.agenteCorreo().ProcesarNuevos(ctx)
	if err != nil && ctx.Err() == nil {
		log.Printf("[auto] Buzón: %v", err)
	}
	if revisados > 0 {
		log.Printf("[auto] Buzón: %d correos nuevos revisados, %d hojas de vida", revisados, guardadas)
	}
	if guardadas > 0 {
		*porAnalizar = true
		if c.servicioSincronizacion != nil && c.sincDB != nil {
			if v := c.vacanteCorreo(); v != nil {
				_ = c.servicioSincronizacion.PersistirOfertas(context.WithoutCancel(ctx), []ofertaConConteo{*v}, false)
			}
		}
	}
	if *porAnalizar && ctx.Err() == nil {
		*porAnalizar = !c.analizarYEsperar(ctx, ofertaCorreo())
	}
}

func (c *ControladorRRHH) existenHojasCorreoSinAnalizar(ctx context.Context) bool {
	hojas, err := c.agenteCorreo().HojasParaAnalizar()
	if err != nil || len(hojas) == 0 {
		return false
	}
	if c.servicioSincronizacion != nil && c.sincDB != nil {
		if v := c.vacanteCorreo(); v != nil {
			_ = c.servicioSincronizacion.PersistirOfertas(context.WithoutCancel(ctx), []ofertaConConteo{*v}, false)
		}
	}

	var previos map[string]*modelos.Candidato
	if c.pendientesDB != nil {
		previos, err = c.pendientesDB.CandidatosPrevios(ctx, ofertaCorreo())
		if err != nil {
			log.Printf("[auto] Buzón: no se pudieron consultar candidatos previos en MySQL: %v", err)
			return false
		}
	} else {
		lista, errLocal := c.candidatosDeVacante(agentes.IDOfertaCorreo, agentes.TituloOfertaCorreo, false)
		if errLocal != nil && !strings.Contains(errLocal.Error(), ErrNoEncontrado.Error()) {
			return false
		}
		previos = make(map[string]*modelos.Candidato, len(lista))
		for i := range lista {
			if lista[i].URLDetalle != "" {
				previos[lista[i].URLDetalle] = &lista[i]
			}
		}
	}

	porClave := make(map[string]bool, len(previos))
	for u := range previos {
		porClave[u] = true
		if k := utilidades.ClaveFicha(u); k != "" {
			porClave[k] = true
		}
	}
	for _, h := range hojas {
		ficha := agentes.URLFichaCorreo(h)
		if !porClave[ficha] && !porClave[utilidades.ClaveFicha(ficha)] {
			return true
		}
	}
	return false
}

// hayPendientesTecnicos dice si algún candidato quedó con fallo transitorio elegible para reintento
// (excluye pausas, datos_revision, intentos agotados y backoff aún vigente).
func hayPendientesTecnicos(lista []modelos.Candidato) bool {
	return hayPendientesTecnicosEn(lista, time.Now().UTC())
}

func hayPendientesTecnicosEn(lista []modelos.Candidato, ahora time.Time) bool {
	for i := range lista {
		c := &lista[i]
		if c.ErrorProceso == "" || modelos.EnPausa(c.EstadoProceso) {
			continue
		}
		if c.TipoErrorProceso == modelos.TipoErrorDatosRevision {
			continue
		}
		if c.ReintentosTecnicos >= almacen.MaxReintentosTecnicos {
			continue
		}
		if c.ProximoReintentoEn != nil && ahora.Before(*c.ProximoReintentoEn) {
			continue
		}
		return true
	}
	return false
}

// reintentarPendientes vuelve a analizar el correo si tiene candidatos pendientes técnicos elegibles según
// PostulacionesParaReintento (respetando backoff y excluyendo datos_revision). Corre 24/7, así que solo
// toca el correo: los pendientes de Computrabajo los reintenta el barrido de cada ventana.
func (c *ControladorRRHH) reintentarPendientes(ctx context.Context) {
	ahora := time.Now().UTC()
	var ofertas []modelos.OfertaLaboral
	if c.catalogoDB != nil {
		catalogo, err := c.catalogoDB.CatalogoVacantes(ctx, false, "todos")
		if err != nil {
			log.Printf("[auto] Error leyendo catálogo para reintentos: %v", err)
			return
		}
		for _, v := range catalogo {
			if v.Origen == "correo" {
				ofertas = append(ofertas, ofertaCorreo())
				continue
			}
			if v.ActivaPortal && !v.Excluida {
				ofertas = append(ofertas, modelos.OfertaLaboral{
					ID:            v.ID,
					Titulo:        v.Titulo,
					URLCandidatos: v.URLCandidatos,
					Cuenta:        v.CuentaIndice,
				})
			}
		}
	} else {
		cache, _ := c.ofertasEnCache()
		hayCorreo := false
		for _, o := range cache {
			ofertas = append(ofertas, o.OfertaLaboral)
			hayCorreo = hayCorreo || o.ID == agentes.IDOfertaCorreo
		}
		if !hayCorreo && c.cfg.CorreoActivo() {
			ofertas = append(ofertas, ofertaCorreo())
		}
	}

	for _, o := range ofertas {
		if ctx.Err() != nil || c.jobEnCursoActual() != nil {
			return
		}
		if o.ID != agentes.IDOfertaCorreo {
			continue
		}
		var lista []modelos.Candidato
		var err error
		if c.pendientesDB != nil {
			lista, err = c.pendientesDB.PostulacionesParaReintento(ctx, o.ID, ahora)
		} else {
			lista, err = c.candidatosDeVacante(o.ID, o.Titulo, false)
		}
		if err != nil {
			log.Printf("[auto] Error consultando pendientes de %q: %v", o.Titulo, err)
			continue
		}
		if !hayPendientesTecnicosEn(lista, ahora) {
			continue
		}
		log.Printf("[auto] Vacante %q: hay %d candidato(s) con fallo transitorio listo(s) para reintento", o.Titulo, len(lista))
		c.analizarYEsperar(ctx, o)
	}
}

// analizarYEsperar lanza el análisis de la vacante y espera a que termine. Solo hay un análisis a la
// vez: si ya hay otro en curso (p. ej. uno lanzado a mano) espera su turno.
func (c *ControladorRRHH) analizarYEsperar(ctx context.Context, oferta modelos.OfertaLaboral) bool {
	opts, _ := opcionesAnalisis(url.Values{}) // las mismas opciones que usa la pantalla por defecto
	for ctx.Err() == nil {
		job, creado := c.iniciarJobAnalisis(oferta, opts)
		esperarJob(ctx, job)
		if creado || strings.EqualFold(job.OfertaID, oferta.ID) {
			estado := job.estadoJob()
			if estado.Estado != jobCompletado {
				log.Printf("[auto] El análisis de %q terminó como %s", oferta.Titulo, estado.Estado)
			}
			return estado.Estado == jobCompletado
		}
	}
	return false
}

func esperarJob(ctx context.Context, job *JobAnalisis) {
	for job.enCurso() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(sondeoJobAutomatico):
		}
	}
}
