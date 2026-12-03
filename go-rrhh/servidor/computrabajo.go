package servidor

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/almacen"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

const (
	timeoutVacantesComputrabajo = 6 * time.Minute
	// conteosSimultaneos es cuántas vacantes se cuentan a la vez (una pestaña de Chrome cada una):
	// una sola, para no parecer un robot.
	conteosSimultaneos = 1
)

// FuenteOfertas es lo que el servidor necesita de Computrabajo; el agente real la implementa
// y las pruebas usan una versión falsa.
type FuenteOfertas interface {
	AsegurarAutenticacion(ctx context.Context) error
	ObtenerOfertasActivas(ctx context.Context) ([]modelos.OfertaLaboral, error)
	ContarCandidatosOferta(ctx context.Context, urlCandidatos string) (int, error)
	Cerrar()
}

// VacanteComputrabajo es una vacante activa en Computrabajo, cruzada con lo ya procesado en local.
type VacanteComputrabajo struct {
	ID            string `json:"id,omitempty"`
	Slug          string `json:"slug"`
	Titulo        string `json:"titulo"`
	URLCandidatos string `json:"url_candidatos"`
	// TotalCandidatos es el número real de personas inscritas a la oferta en Computrabajo (conteo
	// del listado en vivo, sin quienes abandonaron el proceso). Es null si no se pudo contar.
	TotalCandidatos *int   `json:"total_candidatos"`
	ErrorConteo     string `json:"error_conteo,omitempty"`
	// Excluida es verdadera si el título coincide con OfertasExcluidas: el motor la omite.
	Excluida bool `json:"excluida"`
	// Procesada es verdadera si ya hay candidatos descargados y validados de esta vacante.
	Procesada bool `json:"procesada"`
	// Origen dice de dónde vienen las personas: "computrabajo" o "correo" (hojas de vida recibidas por
	// el buzón, que se cuentan aparte).
	Origen string `json:"origen"`
	// Resumen son los totales de lo ya analizado (de la base): la lista los muestra sin tener que
	// cargar a todos los candidatos de cada vacante. Nil si la vacante no tiene nada analizado.
	Resumen *ResumenAnalizados `json:"resumen,omitempty"`
}

// ResumenAnalizados cuenta a los candidatos vigentes ya analizados de una vacante.
type ResumenAnalizados struct {
	Postulados int `json:"postulados"`
	Aptos      int `json:"aptos"`
	NoAptos    int `json:"no_aptos"` // descartados: sin contar los pendientes ni los semilleros
	Pendientes int `json:"pendientes"`
	Semilleros int `json:"semilleros"`
}

// fuenteComputrabajo devuelve el agente de Computrabajo, creándolo la primera vez. Debe llamarse
// con muCT tomado. El navegador queda abierto entre peticiones para no pagar el arranque de
// Chrome ni el login cada vez; los datos de las vacantes se piden en vivo en cada llamada.
// Solo hay un navegador abierto a la vez: pedir otra cuenta cierra el de la anterior (sesión por sesión).
func (c *ControladorRRHH) fuenteComputrabajo(cuenta int) FuenteOfertas {
	if c.cfg.ComputrabajoDesactivado {
		return nil // respaldo: nunca se abre el navegador del portal
	}
	if c.ofertasCT != nil && c.cuentaCT != cuenta {
		c.descartarFuenteComputrabajo()
	}
	if c.ofertasCT == nil {
		c.ofertasCT = c.fabricaOfertas(cuenta)
		c.cuentaCT = cuenta
	}
	return c.ofertasCT
}

// descartarFuenteComputrabajo cierra el navegador para que la próxima petición arranque uno limpio.
func (c *ControladorRRHH) descartarFuenteComputrabajo() {
	if c.ofertasCT != nil {
		c.ofertasCT.Cerrar()
		c.ofertasCT = nil
	}
}

// ofertaConConteo es una oferta de Computrabajo con su número de inscritos.
type ofertaConConteo struct {
	modelos.OfertaLaboral
	Total        *int
	ErrorMsg     string
	Incompleto   bool
	EstadoConteo string
}

// consultarVacantesComputrabajo lee las vacantes activas de todas las cuentas de Computrabajo, una
// cuenta a la vez, y cuenta los inscritos de cada una (si contar es verdadero). Si una cuenta falla
// pero otra respondió, se devuelve lo que hay; solo es error si ninguna respondió.
func (c *ControladorRRHH) consultarVacantesComputrabajo(ctx context.Context, contar bool) ([]ofertaConConteo, error) {
	return c.consultarVacantesConAviso(ctx, contar, nil)
}

func (c *ControladorRRHH) consultarVacantesConAviso(ctx context.Context, contar bool, alContar func(id string, total *int, estado, errMsg string)) ([]ofertaConConteo, error) {
	// Un solo navegador con el perfil de Computrabajo: las consultas se serializan.
	select {
	case c.semComputrabajo <- struct{}{}:
		defer func() { <-c.semComputrabajo }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return c.consultarVacantesConNavegadorAviso(ctx, contar, alContar)
}

func (c *ControladorRRHH) consultarVacantesConNavegadorAviso(ctx context.Context, contar bool, alContar func(id string, total *int, estado, errMsg string)) ([]ofertaConConteo, error) {
	if c.cfg.ComputrabajoDesactivado {
		// Solo el correo. No marca ausentes (el catálogo histórico queda intacto) ni toca la lista guardada.
		soloCorreo := c.conCorreoActual(nil)
		if c.servicioSincronizacion != nil && c.sincDB != nil {
			if err := c.servicioSincronizacion.PersistirOfertas(context.WithoutCancel(c.base), soloCorreo, false); err != nil {
				log.Printf("[!] No se pudo persistir el catálogo en MySQL: %v", err)
			}
		}
		return soloCorreo, nil
	}
	if err := c.permitirComputrabajo(); err != nil {
		return nil, err
	}
	var todas []ofertaConConteo
	vistas := map[string]bool{}
	var errUltimo error
	respondieron := 0
	totalCuentas := max(c.numCuentas, 1)
	for cuenta := 0; cuenta < totalCuentas; cuenta++ {
		resultado, err := c.consultarCuentaAviso(ctx, cuenta, contar, vistas, alContar)
		if ctx.Err() != nil {
			c.descartarFuenteComputrabajo()
			c.ultimaLecturaPortalCompleta.Store(false)
			return nil, ctx.Err()
		}
		if err != nil {
			log.Printf("[!] Cuenta %d de Computrabajo: %v", cuenta+1, err)
			errUltimo = err
			continue
		}
		respondieron++
		todas = append(todas, resultado...)
		// Persistimos cada cuenta en cuanto responde (sin marcar ausentes) para no perder sus URLs
		// si una cuenta posterior falla o el servidor se reinicia durante la pausa entre cuentas.
		if c.servicioSincronizacion != nil && c.sincDB != nil && len(resultado) > 0 {
			if err := c.servicioSincronizacion.PersistirOfertas(context.WithoutCancel(c.base), resultado, false); err != nil {
				log.Printf("[!] No se pudo persistir el catálogo parcial de la cuenta %d en MySQL: %v", cuenta+1, err)
			}
		}
	}
	completa := respondieron == totalCuentas
	c.ultimaLecturaPortalCompleta.Store(completa)
	if respondieron == 0 {
		return nil, errUltimo
	}
	// Las hojas de vida del correo son una vacante más; el número sale de un archivo local, sin red.
	if v := c.vacanteCorreo(); v != nil {
		todas = append(todas, *v)
	}
	if c.servicioSincronizacion != nil && c.sincDB != nil {
		// Solo marcamos como inactivas las ausentes si respondieron TODAS las cuentas configuradas.
		if err := c.servicioSincronizacion.PersistirOfertas(context.WithoutCancel(c.base), todas, completa); err != nil {
			log.Printf("[!] No se pudo persistir el catálogo en MySQL: %v", err)
		}
	}
	// Siempre debe haber una lista guardada: mientras un análisis usa el navegador de Computrabajo, la
	// pantalla se sirve de ella. Una lista sin conteos no pisa a otra que sí los tiene.
	if previa, _ := c.ofertasEnCache(); contar || len(previa) == 0 {
		c.guardarOfertasEnCache(todas)
	}
	return todas, nil
}

// conCorreoActual devuelve la lista con el conteo del correo al día: ese número sale de un archivo
// local y cambia cuando llegan hojas de vida, aunque la lista de Computrabajo sea de hace rato.
func (c *ControladorRRHH) conCorreoActual(lista []ofertaConConteo) []ofertaConConteo {
	salida := make([]ofertaConConteo, 0, len(lista)+1)
	for _, o := range lista {
		if o.ID != agentes.IDOfertaCorreo {
			salida = append(salida, o)
		}
	}
	if v := c.vacanteCorreo(); v != nil {
		salida = append(salida, *v)
	}
	return salida
}

// tieneConteos dice si la lista trae el número de inscritos (o el motivo de que falte) de cada vacante.
func tieneConteos(lista []ofertaConConteo) bool {
	for _, o := range lista {
		if o.ID != agentes.IDOfertaCorreo && o.Total == nil && o.ErrorMsg == "" {
			return false
		}
	}
	return len(lista) > 0
}

// consultarCuenta lee (y cuenta) las vacantes de una sola cuenta. vistas guarda los ids ya listados
// por cuentas anteriores: cuentas de una misma empresa pueden ver la misma oferta, y esa se omite
// (antes de contarla) porque el id debe ser único: el frontend lo usa como clave.
func (c *ControladorRRHH) consultarCuenta(ctx context.Context, cuenta int, contar bool, vistas map[string]bool) ([]ofertaConConteo, error) {
	return c.consultarCuentaAviso(ctx, cuenta, contar, vistas, nil)
}

func (c *ControladorRRHH) consultarCuentaAviso(ctx context.Context, cuenta int, contar bool, vistas map[string]bool, alContar func(id string, total *int, estado, errMsg string)) ([]ofertaConConteo, error) {
	if err := c.AlertaPortal(cuenta); err != nil {
		return nil, err
	}
	if err := c.entrarCuenta(ctx, cuenta); err != nil {
		return nil, err
	}
	defer c.marcarUsoCuenta(cuenta) // la sincronización pasa a la otra cuenta sin soltar el navegador
	fuente := c.fuenteComputrabajo(cuenta)
	// Autenticar primero evita redirecciones redundantes (/Company/Offers -> /Login -> /Company/Offers).
	if err := fuente.AsegurarAutenticacion(ctx); err != nil {
		if bloqueoPortalEn(err, "") == nil {
			c.descartarFuenteComputrabajo()
		}
		return nil, err
	}
	ofertas, err := fuente.ObtenerOfertasActivas(ctx)
	if errors.Is(err, agentes.ErrSesionExpirada) {
		if err = fuente.AsegurarAutenticacion(ctx); err == nil {
			ofertas, err = fuente.ObtenerOfertasActivas(ctx)
		}
	}
	if err != nil {
		// Chrome pudo quedar en mal estado: la próxima petición arranca uno nuevo. Ante un bloqueo del
		// portal no: el cortacircuitos ya detuvo la corrida y el navegador se cierra al terminarla.
		if bloqueoPortalEn(err, "") == nil {
			c.descartarFuenteComputrabajo()
		}
		return nil, err
	}
	// Los inscritos que /Company/Offers ya muestra evitan abrir el listado de cada vacante.
	var resumen map[string]int
	if r, ok := fuente.(interface{ ConteosResumenOfertas() map[string]int }); ok {
		resumen = r.ConteosResumenOfertas()
	}

	resultado := make([]ofertaConConteo, 0, len(ofertas))
	for _, o := range ofertas {
		if !c.cfg.OfertaIncluida(o.Titulo) {
			continue // solo conductores y operadores: las demás ni se listan ni se cuentan
		}
		clave := strings.ToLower(o.ID)
		if clave != "" && vistas[clave] {
			log.Printf("[*] Vacante %q ya la trae otra cuenta; se omite en la cuenta %d", o.Titulo, cuenta+1)
			continue
		}
		vistas[clave] = true
		o.Cuenta = cuenta
		occ := ofertaConConteo{OfertaLaboral: o}
		if n, ok := resumen[o.ID]; ok {
			occ.Total, occ.EstadoConteo = &n, "ok"
		}
		resultado = append(resultado, occ)
	}

	if contar {
		// Cada vacante se cuenta en su propia pestaña y en paralelo (máx. conteosSimultaneos): el
		// tiempo total pasa de la suma de las vacantes a la de la más lenta. Un fallo en una
		// vacante no invalida a las demás.
		inicio := time.Now()
		cupos := make(chan struct{}, conteosSimultaneos)
		var wg sync.WaitGroup
		for i := range resultado {
			if resultado[i].Total != nil {
				continue // ya viene del resumen: no se cuenta otra vez
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case cupos <- struct{}{}:
					defer func() { <-cupos }()
				case <-ctx.Done():
					return
				}

				inicioVacante := time.Now()
				total, errConteo := fuente.ContarCandidatosOferta(ctx, resultado[i].URLCandidatos)
				if errors.Is(errConteo, agentes.ErrListadoIncompleto) {
					log.Printf("[!] Conteo incompleto de %q: %v", resultado[i].Titulo, errConteo)
					resultado[i].Incompleto = true
					resultado[i].EstadoConteo = "incompleto"
					resultado[i].ErrorMsg = "el conteo de inscritos quedó incompleto"
					if alContar != nil {
						alContar(resultado[i].ID, nil, "incompleto", resultado[i].ErrorMsg)
					}
					return
				}
				if errConteo != nil {
					log.Printf("[!] No se pudo contar los inscritos de %q: %v", resultado[i].Titulo, errConteo)
					resultado[i].EstadoConteo = "error"
					resultado[i].ErrorMsg = "no se pudo contar los inscritos de esta vacante"
					if alContar != nil {
						alContar(resultado[i].ID, nil, "error", resultado[i].ErrorMsg)
					}
					return
				}
				resultado[i].Total = &total
				resultado[i].EstadoConteo = "ok"
				c.anotarConteo(resultado[i].ID, total)
				if alContar != nil {
					alContar(resultado[i].ID, &total, "ok", "")
				}
				log.Printf("[conteo] %q: %d inscritos en %s", resultado[i].Titulo, total, time.Since(inicioVacante).Round(time.Millisecond))
			}()
		}
		wg.Wait()
		log.Printf("[conteo] %d vacantes contadas en %s", len(resultado), time.Since(inicio).Round(time.Millisecond))
	}
	return resultado, nil
}

func (c *ControladorRRHH) estaExcluida(titulo string) bool {
	if !c.cfg.OfertaIncluida(titulo) {
		return true
	}
	bajo := strings.ToLower(titulo)
	for _, patron := range c.cfg.OfertasExcluidas {
		if strings.Contains(bajo, strings.ToLower(patron)) {
			return true
		}
	}
	return false
}

// ManejarVacantesComputrabajo lista, en vivo, las vacantes activas en Computrabajo y marca cuáles
// ya fueron procesadas localmente.
func (c *ControladorRRHH) ManejarVacantesComputrabajo(w http.ResponseWriter, r *http.Request) {
	if !c.cfg.ComputrabajoDesactivado && !c.cfg.ValidarCredenciales() {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "Credenciales de Computrabajo no configuradas (COMPUTRABAJO_USUARIO y COMPUTRABAJO_CONTRASENA en .env)",
		})
		return
	}

	// Computrabajo solo se lee en las ventanas programadas: aquí se sirve lo guardado (lista en memoria o
	// en disco y, si no hay, MySQL). Nunca se abre Chrome desde esta petición.
	var ofertas []ofertaConConteo
	cache, en := c.ofertasEnCache()
	switch {
	case c.cfg.ComputrabajoDesactivado:
		ofertas = c.conCorreoActual(nil)
		w.Header().Set("X-Vacantes-Fuente", "solo-correo")
	case len(cache) > 0:
		ofertas = c.conCorreoActual(cache)
		w.Header().Set("X-Vacantes-Fuente", "cache-programada")
		w.Header().Set("X-Vacantes-Edad", strconv.Itoa(int(time.Since(en).Seconds())))
	case c.catalogoDB != nil:
		catalogo, err := c.catalogoDB.CatalogoVacantes(r.Context(), true, "todos")
		if err != nil {
			log.Printf("[!] Error leyendo el catálogo de vacantes en MySQL: %v", err)
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "No fue posible consultar las vacantes en la base de datos"})
			return
		}
		w.Header().Set("X-Vacantes-Fuente", "cache-programada")
		ResponderJSON(w, http.StatusOK, vacantesV1DesdeCatalogo(catalogo, c.estaExcluida))
		return
	default:
		// Aún no corrió ninguna ventana: solo el correo, sin tocar el portal.
		ofertas = c.conCorreoActual(nil)
		w.Header().Set("X-Vacantes-Fuente", "cache-programada")
	}

	// Cruce con lo procesado: por el id de Computrabajo (con la base), luego por id de carpeta (el título
	// limpio, como lo guarda el análisis) y, si no, por slug (si hay carpetas duplicadas gana la más reciente).
	// Por título solo, dos vacantes con el mismo nombre mostraban los totales de la otra.
	locales := map[string]ResumenOferta{}
	porID := map[string]ResumenOferta{}
	porClave := map[string]ResumenOferta{}
	listaLocales, err := c.repositorio.ListarOfertas()
	if err != nil {
		log.Printf("[!] Error leyendo vacantes guardadas: %v", err)
		if c.catalogoDB != nil {
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Error leyendo las vacantes en la base de datos"})
			return
		}
		responderError(w, err)
		return
	}
	for _, o := range listaLocales {
		if o.IDComputrabajo != "" && !strings.HasPrefix(o.IDComputrabajo, "carpeta:") {
			porClave[o.IDComputrabajo] = o
			continue
		}
		porID[o.ID] = o // importada de los JSON (o sin base): solo se conoce por el título
		if previa, ok := locales[o.Slug]; !ok || o.ActualizadoEn.After(previa.ActualizadoEn) {
			locales[o.Slug] = o
		}
	}

	vacantes := make([]VacanteComputrabajo, 0, len(ofertas))
	for _, o := range ofertas {
		v := VacanteComputrabajo{
			ID:              o.ID,
			Slug:            SlugVacante(o.Titulo),
			Titulo:          o.Titulo,
			URLCandidatos:   o.URLCandidatos,
			TotalCandidatos: o.Total,
			ErrorConteo:     o.ErrorMsg,
			Excluida:        c.estaExcluida(o.Titulo),
			Origen:          "computrabajo",
		}
		if o.ID == agentes.IDOfertaCorreo {
			v.Origen = "correo"
		}
		local, ok := porClave[o.ID]
		if !ok {
			local, ok = porClave[almacen.ClaveOferta(o.ID, v.Slug)]
		}
		if !ok {
			if local, ok = porID[agentes.LimpiarNombre(o.Titulo)]; !ok {
				local, ok = locales[v.Slug]
			}
		}
		if ok && local.Error == "" {
			v.Slug = local.Slug // el que distingue a las vacantes con el mismo título
			v.Procesada = true
			v.Resumen = &ResumenAnalizados{
				Postulados: local.TotalCandidatos,
				Aptos:      local.TotalAptos,
				NoAptos:    max(local.TotalNoAptos-local.TotalPendientes-local.TotalSemilleros, 0),
				Pendientes: local.TotalPendientes,
				Semilleros: local.TotalSemilleros,
			}
		}
		vacantes = append(vacantes, v)
	}

	ResponderJSON(w, http.StatusOK, vacantes)
}

// intervaloAvisoConteo limita los avisos de conteos parciales: con muchas vacantes contándose a la vez
// la pantalla relee la lista como mucho una vez por intervalo.
const intervaloAvisoConteo = 2 * time.Second

// anotarConteo pone en la lista guardada el número de inscritos de una vacante en cuanto se cuenta, sin
// esperar a las demás (contarlas todas puede tardar minutos), y avisa a las pantallas ("parcial").
func (c *ControladorRRHH) anotarConteo(id string, total int) {
	c.muCache.Lock()
	var nueva []ofertaConConteo
	for i, o := range c.cacheOfertas {
		if o.ID != "" && strings.EqualFold(o.ID, id) {
			if nueva == nil { // copia: quien leyó la lista antes la sigue recorriendo
				nueva = append([]ofertaConConteo(nil), c.cacheOfertas...)
			}
			n := total
			nueva[i].Total, nueva[i].ErrorMsg = &n, ""
		}
	}
	avisar := nueva != nil && time.Since(c.ultimoAvisoConteo) >= intervaloAvisoConteo
	if nueva != nil {
		c.cacheOfertas = nueva
	}
	if avisar {
		c.ultimoAvisoConteo = time.Now()
	}
	c.muCache.Unlock()
	if avisar {
		c.cambios.emitir("vacantes", map[string]bool{"parcial": true})
	}
}

// PrecalentarSiConfigurado abría Chrome al arrancar (RRHH_PRECALENTAR_COMPUTRABAJO=true). Con las ventanas
// estrictas no se abre el portal fuera de una ejecución programada, así que no hace nada salvo avisar.
func (c *ControladorRRHH) PrecalentarSiConfigurado() {
	if !strings.EqualFold(os.Getenv("RRHH_PRECALENTAR_COMPUTRABAJO"), "true") {
		return
	}
	if err := c.permitirComputrabajo(); err != nil {
		log.Printf("[*] Precalentado de Computrabajo omitido: el portal solo se abre en las ventanas programadas")
		return
	}
}

func vacantesV1DesdeCatalogo(catalogo []modelos.VacanteCatalogo, estaExcluida func(string) bool) []VacanteComputrabajo {
	salida := make([]VacanteComputrabajo, 0, len(catalogo))
	for _, cat := range catalogo {
		excluida := cat.Excluida
		if !excluida && cat.Origen != "correo" && estaExcluida != nil {
			excluida = estaExcluida(cat.Titulo)
		}
		errMsg := ""
		if cat.ErrorConteo != nil {
			errMsg = *cat.ErrorConteo
		}
		v := VacanteComputrabajo{
			ID:              cat.ID,
			Slug:            cat.Slug,
			Titulo:          cat.Titulo,
			URLCandidatos:   cat.URLCandidatos,
			TotalCandidatos: cat.TotalInscritosPortal,
			ErrorConteo:     errMsg,
			Excluida:        excluida,
			Procesada:       cat.Procesada,
			Origen:          cat.Origen,
		}
		if cat.Resumen != nil && cat.Procesada {
			v.Resumen = &ResumenAnalizados{
				Postulados: cat.Resumen.Postulados,
				Aptos:      cat.Resumen.Aptos,
				NoAptos:    cat.Resumen.NoAptos,
				Pendientes: cat.Resumen.Pendientes,
				Semilleros: cat.Resumen.Semilleros,
			}
		}
		salida = append(salida, v)
	}
	return salida
}

// --- Adaptación de ControladorRRHH como PuertaPortalComputrabajo ---

// CredencialesValidas verifica si hay credenciales configuradas de Computrabajo.
func (c *ControladorRRHH) CredencialesValidas() bool {
	return c.cfg != nil && c.cfg.ValidarCredenciales()
}

// ComputrabajoDesactivado indica si la búsqueda en el portal está apagada por configuración.
func (c *ControladorRRHH) ComputrabajoDesactivado() bool {
	return c.cfg != nil && c.cfg.ComputrabajoDesactivado
}

// LeerVacantesPortal obtiene las vacantes activas y sus conteos serializando con semComputrabajo.
func (c *ControladorRRHH) LeerVacantesPortal(ctx context.Context, contar bool, alContar func(id string, total *int, estado, errMsg string)) ([]ofertaConConteo, error) {
	return c.consultarVacantesConAviso(ctx, contar, alContar)
}

// UltimaLecturaPortalCompleta indica si la última lectura de vacantes del portal obtuvo respuesta de todas las cuentas.
func (c *ControladorRRHH) UltimaLecturaPortalCompleta() bool {
	return c.ultimaLecturaPortalCompleta.Load()
}

// LeerVacanteCorreo retorna el conteo actual del buzón de correo.
func (c *ControladorRRHH) LeerVacanteCorreo() *ofertaConConteo {
	return c.vacanteCorreo()
}

// EstaExcluida indica si una vacante está excluida por configuración.
func (c *ControladorRRHH) EstaExcluida(titulo string) bool {
	return c.estaExcluida(titulo)
}

// AdquirirNavegador toma el semáforo exclusivo del navegador de Computrabajo.
func (c *ControladorRRHH) AdquirirNavegador(ctx context.Context) error {
	select {
	case c.semComputrabajo <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// LiberarNavegador libera el semáforo del navegador de Computrabajo.
func (c *ControladorRRHH) LiberarNavegador() {
	c.muUsoCT.Lock()
	if !c.usoCT.IsZero() {
		c.usoCT = time.Now() // la pausa de cambio de cuenta se cuenta desde que se dejó de usar el portal
	}
	c.muUsoCT.Unlock()
	<-c.semComputrabajo
}

// marcarUsoCuenta anota que el portal se está usando (o se acaba de usar) con la cuenta.
func (c *ControladorRRHH) marcarUsoCuenta(cuenta int) {
	c.muUsoCT.Lock()
	c.cuentaUsoCT, c.usoCT = cuenta, time.Now()
	c.muUsoCT.Unlock()
}

// RestantePausaCuenta es cuánto falta de RRHH_CT_PAUSA_CAMBIO_CUENTA_SEG para entrar con la cuenta tras haber
// usado otra (0 si es la misma o ya pasó).
func (c *ControladorRRHH) RestantePausaCuenta(cuenta int) time.Duration {
	c.muUsoCT.Lock()
	defer c.muUsoCT.Unlock()
	if c.usoCT.IsZero() || c.cuentaUsoCT == cuenta {
		return 0
	}
	return max(c.cfg.RitmoCT.PausaCambioCuenta-time.Since(c.usoCT), 0)
}

// entrarCuenta espera esa pausa con el navegador ya tomado (nadie más cambia de cuenta mientras tanto) y marca
// el uso. Es el paso obligado antes de fuenteComputrabajo.
func (c *ControladorRRHH) entrarCuenta(ctx context.Context, cuenta int) error {
	if d := c.RestantePausaCuenta(cuenta); d > 0 {
		log.Printf("[*] Pausa de %s antes de pasar a la cuenta %d de Computrabajo", d.Round(time.Second), cuenta+1)
		esperar := c.esperarCT
		if esperar == nil {
			esperar = esperarReal
		}
		if !esperar(ctx, d) {
			return ctx.Err()
		}
	}
	c.marcarUsoCuenta(cuenta)
	return nil
}

// FuenteDeOferta retorna y autentica la fuente de candidatos de Computrabajo para la cuenta indicada.
func (c *ControladorRRHH) FuenteDeOferta(ctx context.Context, cuenta int) (orquestador.FuenteCandidatos, error) {
	if c.cfg.ComputrabajoDesactivado {
		return nil, ErrComputrabajoDesactivado
	}
	if err := c.permitirComputrabajo(); err != nil {
		return nil, err
	}
	if err := c.entrarCuenta(ctx, cuenta); err != nil {
		return nil, err
	}
	fuente := c.fuenteComputrabajo(cuenta)
	cand, ok := fuente.(orquestador.FuenteCandidatos)
	if !ok {
		return nil, errors.New("la fuente de Computrabajo configurada no permite analizar candidatos")
	}
	if err := fuente.AsegurarAutenticacion(ctx); err != nil {
		if bloqueoPortalEn(err, "") == nil {
			c.descartarFuenteComputrabajo()
		}
		return nil, err
	}
	return cand, nil
}

// --- Adaptación de ControladorRRHH como PortalBarridoComputrabajo (barrido de las ventanas) ---

// NumeroCuentas es cuántas cuentas de Computrabajo hay configuradas.
func (c *ControladorRRHH) NumeroCuentas() int { return max(c.numCuentas, 1) }

// LeerOfertasCuenta lee /Company/Offers de una cuenta (con el conteo del resumen, sin abrir listados).
func (c *ControladorRRHH) LeerOfertasCuenta(ctx context.Context, cuenta int, vistas map[string]bool) ([]ofertaConConteo, error) {
	if c.cfg.ComputrabajoDesactivado {
		return nil, ErrComputrabajoDesactivado
	}
	if err := c.AdquirirNavegador(ctx); err != nil {
		return nil, err
	}
	defer c.LiberarNavegador()
	if err := c.permitirComputrabajo(); err != nil {
		return nil, err
	}
	return c.consultarCuentaAviso(ctx, cuenta, false, vistas, nil)
}

// EsperarEntreVacantes aplica la pausa del ritmo entre dos vacantes de la misma cuenta.
func (c *ControladorRRHH) EsperarEntreVacantes(ctx context.Context) error {
	if err := c.AdquirirNavegador(ctx); err != nil {
		return err
	}
	defer c.LiberarNavegador()
	if f, ok := c.ofertasCT.(interface{ EsperarEntreVacantes(context.Context) error }); ok {
		return f.EsperarEntreVacantes(ctx)
	}
	return nil
}

// GuardarListaVacantes deja la lista leída en la ventana para que la pantalla la sirva hasta la siguiente.
func (c *ControladorRRHH) GuardarListaVacantes(ofertas []ofertaConConteo) {
	c.guardarOfertasEnCache(c.conCorreoActual(ofertas))
}

// DescartarNavegador cierra el navegador de Computrabajo para reiniciar sesión limpia.
func (c *ControladorRRHH) DescartarNavegador() {
	c.descartarFuenteComputrabajo()
}

// PrepararFuenteCorreo sincroniza el buzón y entrega el AgenteCorreo como FuenteCandidatos.
func (c *ControladorRRHH) PrepararFuenteCorreo(ctx context.Context, emitir func(tipo string, datos any)) orquestador.FuenteCandidatos {
	buzon := c.agenteCorreo()
	if emitir != nil {
		emitir("correo.leyendo", map[string]string{"buzon": c.cfg.CorreoUsuario})
	}
	revisados, guardadas, err := buzon.ProcesarNuevos(ctx)
	if err != nil && ctx.Err() == nil {
		log.Printf("[!] Análisis correo: no se pudo leer el buzón: %v", err)
		if emitir != nil {
			emitir("correo.error", map[string]string{"mensaje": err.Error()})
		}
	} else if emitir != nil {
		emitir("correo.leido", map[string]int{"correos_revisados": revisados, "hojas_de_vida_nuevas": guardadas})
	}
	return buzon
}
