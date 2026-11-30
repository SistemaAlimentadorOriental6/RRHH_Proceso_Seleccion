package servidor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

// --- Dobles de prueba ---

// repoCorridasFalso imita la tabla corridas_programadas: una fila por ventana y una sola en curso.
type repoCorridasFalso struct {
	mu          sync.Mutex
	filas       map[string]*modelos.CorridaProgramada // por clave de ventana
	omitidas    []string
	finales     map[string]string // id -> estado final
	motivos     map[string]string
	recuperadas int
	seq         int
}

func nuevoRepoCorridasFalso() *repoCorridasFalso {
	return &repoCorridasFalso{filas: map[string]*modelos.CorridaProgramada{}, finales: map[string]string{}, motivos: map[string]string{}}
}

func (r *repoCorridasFalso) ReclamarCorridaVentana(_ context.Context, clave string, hora time.Time, origen string) (modelos.CorridaProgramada, bool, *modelos.CorridaProgramada, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if f, ok := r.filas[clave]; ok {
		return *f, false, nil, nil
	}
	for _, f := range r.filas {
		if f.Estado == modelos.EstadoCorridaEnCurso {
			activa := *f
			return modelos.CorridaProgramada{}, false, &activa, nil
		}
	}
	r.seq++
	f := &modelos.CorridaProgramada{ID: fmt.Sprintf("c-%d", r.seq), ClaveVentana: clave, Origen: origen, HoraProgramadaUTC: hora, Estado: modelos.EstadoCorridaEnCurso}
	r.filas[clave] = f
	return *f, true, nil, nil
}

func (r *repoCorridasFalso) RegistrarCorridaOmitidaSolapamiento(_ context.Context, clave string, hora time.Time, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.omitidas = append(r.omitidas, clave)
	r.filas[clave] = &modelos.CorridaProgramada{ClaveVentana: clave, HoraProgramadaUTC: hora, Estado: modelos.EstadoCorridaOmitidaSolapamiento}
	return nil
}

func (r *repoCorridasFalso) ActualizarProgresoCorrida(context.Context, string, modelos.ResumenCorridaProgramada) error {
	return nil
}

func (r *repoCorridasFalso) FinalizarCorrida(_ context.Context, id, estado string, _ modelos.ResumenCorridaProgramada, motivo string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finales[id], r.motivos[id] = estado, motivo
	for _, f := range r.filas {
		if f.ID == id {
			f.Estado = estado
		}
	}
	return nil
}

func (r *repoCorridasFalso) RecuperarCorridasInterrumpidas(context.Context) (int64, error) {
	r.mu.Lock()
	r.recuperadas++
	r.mu.Unlock()
	return 0, nil
}

func (r *repoCorridasFalso) ListarCorridasProgramadas(context.Context, int) ([]modelos.CorridaProgramada, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var lista []modelos.CorridaProgramada
	for _, f := range r.filas {
		lista = append(lista, *f)
	}
	return lista, nil
}

// ejecutorFalso registra las ventanas que ejecutó; bloquear lo deja "corriendo" hasta que se cierre.
type ejecutorFalso struct {
	mu       sync.Mutex
	claves   []string
	bloquear chan struct{}
	empezo   chan struct{}
	res      ResultadoBarrido
	err      error
}

func (e *ejecutorFalso) Ejecutar(ctx context.Context, v VentanaProgramada, _ func(modelos.ResumenCorridaProgramada)) (ResultadoBarrido, error) {
	e.mu.Lock()
	e.claves = append(e.claves, v.Clave)
	e.mu.Unlock()
	if e.empezo != nil {
		e.empezo <- struct{}{}
	}
	if e.bloquear != nil {
		select {
		case <-e.bloquear:
		case <-ctx.Done():
		}
	}
	return e.res, e.err
}

func (e *ejecutorFalso) ejecutadas() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.claves...)
}

func horaBogota(t *testing.T, fecha string) time.Time {
	t.Helper()
	ts, err := time.ParseInLocation("2006-01-02 15:04", fecha, zonaColombia())
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

type relojPrueba struct {
	mu sync.Mutex
	t  time.Time
}

func (r *relojPrueba) ahora() time.Time  { r.mu.Lock(); defer r.mu.Unlock(); return r.t }
func (r *relojPrueba) fijar(t time.Time) { r.mu.Lock(); r.t = t; r.mu.Unlock() }

func nuevoPlanificadorPrueba(repo RepositorioCorridasProgramadas, ej EjecutorBarridoVentana, reloj *relojPrueba) (*PlanificadorVentanas, *int, *int) {
	iniciadas, terminadas := 0, 0
	p := &PlanificadorVentanas{
		calendario: calendarioPorDefecto(),
		repo:       repo,
		ejecutor:   ej,
		ahora:      reloj.ahora,
		esperar:    func(context.Context, time.Duration) bool { return true },
		timeout:    time.Minute,
		alIniciar:  func() { iniciadas++ },
		alTerminar: func() { terminadas++ },
	}
	if repo == nil {
		p.repo = nil
	}
	return p, &iniciadas, &terminadas
}

// --- Planificador ---

// Las ventanas se disparan exactamente a las 08:00, 12:00 y 17:00 de lunes a viernes (Colombia) y en
// ningún otro momento; el sueño nunca pasa del tope (resistente a hibernación).
func TestPlanificadorDisparaSoloEnVentanasHabiles(t *testing.T) {
	repo, ej, reloj := nuevoRepoCorridasFalso(), &ejecutorFalso{}, &relojPrueba{}
	p, iniciadas, terminadas := nuevoPlanificadorPrueba(repo, ej, reloj)
	ctx := context.Background()

	// 2026-11-25 es miércoles; 28 y 29, sábado y domingo.
	for _, f := range []string{"2026-11-25 07:59", "2026-11-25 10:00", "2026-11-25 16:30", "2026-11-28 08:00", "2026-11-28 12:00", "2026-11-29 17:00"} {
		reloj.fijar(horaBogota(t, f))
		p.paso(ctx)
		p.wg.Wait()
	}
	if n := len(ej.ejecutadas()); n != 0 {
		t.Fatalf("fuera de ventana o en fin de semana no debe disparar: %v", ej.ejecutadas())
	}
	for _, h := range []string{"08:00", "12:00", "17:00"} {
		reloj.fijar(horaBogota(t, "2026-11-25 "+h).Add(20 * time.Second))
		p.paso(ctx)
		p.wg.Wait()
	}
	esperadas := []string{"computrabajo:2026-11-25T08:00", "computrabajo:2026-11-25T12:00", "computrabajo:2026-11-25T17:00"}
	if got := ej.ejecutadas(); strings.Join(got, ",") != strings.Join(esperadas, ",") {
		t.Errorf("ventanas ejecutadas = %v; quería %v", got, esperadas)
	}
	if *iniciadas != 3 || *terminadas != 3 {
		t.Errorf("cada ventana reinicia el cortacircuitos y cierra el navegador: inicio=%d fin=%d", *iniciadas, *terminadas)
	}
	for id, estado := range repo.finales {
		if estado != modelos.EstadoCorridaCompletada {
			t.Errorf("corrida %s terminó %s", id, estado)
		}
	}

	reloj.fijar(horaBogota(t, "2026-11-25 07:58"))
	if d := p.paso(ctx); d != 2*time.Minute {
		t.Errorf("a las 07:58 debe dormir hasta las 08:00: %v", d)
	}
	reloj.fijar(horaBogota(t, "2026-11-27 17:30")) // viernes por la tarde: la próxima es el lunes
	if d := p.paso(ctx); d != topeSuenoPlanificador {
		t.Errorf("el sueño debe respetar el tope: %v", d)
	}
}

// Una ventana se ejecuta una sola vez (también tras un reinicio) y, si la anterior sigue viva, la nueva
// queda omitida_solapamiento en vez de correr en paralelo.
func TestPlanificadorIdempotenteYOmiteSolapamiento(t *testing.T) {
	repo, reloj := nuevoRepoCorridasFalso(), &relojPrueba{}
	ej := &ejecutorFalso{bloquear: make(chan struct{}), empezo: make(chan struct{}, 4)}
	p, _, _ := nuevoPlanificadorPrueba(repo, ej, reloj)
	ctx := context.Background()

	reloj.fijar(horaBogota(t, "2026-11-25 08:00").Add(10 * time.Second))
	p.paso(ctx)
	<-ej.empezo
	reloj.fijar(horaBogota(t, "2026-11-25 08:05"))
	p.paso(ctx) // misma ventana: no se repite

	// La corrida de las 08:00 sigue viva a las 12:00 (en otro proceso o colgada): se omite la de las 12:00.
	otro, _, _ := nuevoPlanificadorPrueba(repo, ej, reloj)
	reloj.fijar(horaBogota(t, "2026-11-25 12:00").Add(5 * time.Second))
	otro.paso(ctx)
	close(ej.bloquear)
	p.wg.Wait()
	otro.wg.Wait()

	if got := ej.ejecutadas(); len(got) != 1 || got[0] != "computrabajo:2026-11-25T08:00" {
		t.Fatalf("solo debía correr la de las 08:00: %v", got)
	}
	if len(repo.omitidas) != 1 || repo.omitidas[0] != "computrabajo:2026-11-25T12:00" {
		t.Errorf("la de las 12:00 debía quedar omitida_solapamiento: %v", repo.omitidas)
	}

	// Tras un reinicio a las 08:07 la ventana ya tiene fila: no se vuelve a ejecutar.
	reiniciado, _, _ := nuevoPlanificadorPrueba(repo, ej, reloj)
	reiniciado.Iniciar(context.Background()) // recupera corridas interrumpidas; no dispara nada solo por arrancar
	reloj.fijar(horaBogota(t, "2026-11-25 08:07"))
	reiniciado.paso(ctx)
	reiniciado.wg.Wait()
	if got := ej.ejecutadas(); len(got) != 1 {
		t.Errorf("la ventana no debe repetirse tras un reinicio: %v", got)
	}
	if repo.recuperadas != 1 {
		t.Errorf("al arrancar debe recuperar las corridas interrumpidas: %d", repo.recuperadas)
	}
}

// Sin base de datos el solapamiento se detecta en memoria.
func TestPlanificadorSinBaseOmiteSolapamientoEnMemoria(t *testing.T) {
	reloj := &relojPrueba{}
	ej := &ejecutorFalso{bloquear: make(chan struct{}), empezo: make(chan struct{}, 4)}
	p, _, _ := nuevoPlanificadorPrueba(nil, ej, reloj)
	reloj.fijar(horaBogota(t, "2026-11-25 12:00"))
	p.paso(context.Background())
	<-ej.empezo
	reloj.fijar(horaBogota(t, "2026-11-25 17:00"))
	p.paso(context.Background())
	close(ej.bloquear)
	p.wg.Wait()
	if got := ej.ejecutadas(); len(got) != 1 {
		t.Errorf("con una corrida viva no debe arrancar otra: %v", got)
	}
}

// Si el portal muestra una señal de bloqueo la corrida queda detenida_alerta_portal con el motivo.
func TestPlanificadorDetenidaAlertaPortal(t *testing.T) {
	repo, reloj := nuevoRepoCorridasFalso(), &relojPrueba{}
	ej := &ejecutorFalso{res: ResultadoBarrido{AlertaPortal: agentes.ErrPortalRestringido}}
	p, iniciadas, terminadas := nuevoPlanificadorPrueba(repo, ej, reloj)
	reloj.fijar(horaBogota(t, "2026-11-26 17:00"))
	p.paso(context.Background())
	p.wg.Wait()
	if len(repo.finales) != 1 {
		t.Fatalf("finales: %v", repo.finales)
	}
	for id, estado := range repo.finales {
		if estado != modelos.EstadoCorridaDetenidaAlertaPortal || !strings.Contains(repo.motivos[id], "restringió") {
			t.Errorf("estado %q motivo %q", estado, repo.motivos[id])
		}
	}
	if *iniciadas != 1 || *terminadas != 1 {
		t.Errorf("inicio=%d fin=%d", *iniciadas, *terminadas)
	}
	if e, _ := estadoFinalCorrida(context.Background(), false, ResultadoBarrido{Resumen: modelos.ResumenCorridaProgramada{Errores: 1}}, nil); e != modelos.EstadoCorridaCompletadaConErrores {
		t.Errorf("con errores: %s", e)
	}
	if e, _ := estadoFinalCorrida(context.Background(), true, ResultadoBarrido{}, context.DeadlineExceeded); e != modelos.EstadoCorridaError {
		t.Errorf("vencida: %s", e)
	}
}

// --- Barrido de Computrabajo ---

type portalBarridoFalso struct {
	cuentas  map[int][]ofertaConConteo
	pausas   int
	guardada []ofertaConConteo
	alertas  map[int]error // cortacircuitos abierto por cuenta (enfriamiento)
	leidas   []int
}

func (p *portalBarridoFalso) NumeroCuentas() int { return len(p.cuentas) }
func (p *portalBarridoFalso) LeerOfertasCuenta(_ context.Context, cuenta int, _ map[string]bool) ([]ofertaConConteo, error) {
	p.leidas = append(p.leidas, cuenta)
	return p.cuentas[cuenta], nil
}
func (p *portalBarridoFalso) EsperarEntreVacantes(context.Context) error { p.pausas++; return nil }
func (p *portalBarridoFalso) AlertaPortal(cuenta int) error              { return p.alertas[cuenta] }
func (p *portalBarridoFalso) MensajeAlertaCuenta(cuenta int, _ error) string {
	return fmt.Sprintf("cuenta %d", cuenta+1)
}
func (p *portalBarridoFalso) EstaExcluida(titulo string) bool {
	return strings.Contains(titulo, "Excluida")
}
func (p *portalBarridoFalso) GuardarListaVacantes(o []ofertaConConteo) { p.guardada = o }

type analizadorProgramadoFalso struct {
	ids        []string
	conflictos int // cuántas veces responde "otro job activo" antes de analizar
	errores    map[string]string
}

func (a *analizadorProgramadoFalso) AnalizarProgramado(_ context.Context, o modelos.OfertaLaboral, _ orquestador.OpcionesAnalisis) (JobAnalisisV2, error) {
	if a.conflictos > 0 {
		a.conflictos--
		return JobAnalisisV2{}, ErrorConflictoJob{JobActivo: JobAnalisisV2{ID: "correo"}}
	}
	a.ids = append(a.ids, o.ID)
	if msg := a.errores[o.ID]; msg != "" {
		return JobAnalisisV2{ID: "j-" + o.ID, Estado: jobError, Error: msg}, nil
	}
	return JobAnalisisV2{ID: "j-" + o.ID, Estado: jobCompletado, Resumen: &orquestador.ResumenAnalisis{Procesados: 3, Cache: 1}}, nil
}

type catalogoBarridoFalso struct {
	persistencias []bool // marcarAusentes de cada llamada
	confirmados   map[string]int
}

func (c *catalogoBarridoFalso) PersistirOfertas(_ context.Context, _ []ofertaConConteo, marcar bool) error {
	c.persistencias = append(c.persistencias, marcar)
	return nil
}
func (c *catalogoBarridoFalso) ActualizarConteoOferta(_ context.Context, id string, total *int) error {
	if c.confirmados == nil {
		c.confirmados = map[string]int{}
	}
	c.confirmados[id] = *total
	return nil
}

type conteosFalsos []modelos.VacanteCatalogo

func (c conteosFalsos) CatalogoVacantes(context.Context, bool, string) ([]modelos.VacanteCatalogo, error) {
	return c, nil
}

type pendientesFalsos map[string][]modelos.Candidato

func (p pendientesFalsos) PostulacionesParaReintento(_ context.Context, id string, _ time.Time) ([]modelos.Candidato, error) {
	return p[id], nil
}

func oferta(id, titulo string, total *int) ofertaConConteo {
	return ofertaConConteo{OfertaLaboral: modelos.OfertaLaboral{ID: id, Titulo: titulo, URLCandidatos: "https://ct/" + id}, Total: total}
}

func entero(n int) *int { return &n }

// El barrido omite sin abrir su listado las vacantes que no cambiaron, analiza una vez las demás y, ante
// una alerta del portal, deja el resto de esa cuenta sin tocar.
func TestBarridoOmiteSinCambiosYAbortaCuentaAnteAlerta(t *testing.T) {
	portal := &portalBarridoFalso{cuentas: map[int][]ofertaConConteo{
		0: {
			oferta("A", "Operador A", entero(10)), // igual que lo guardado: se omite
			oferta("B", "Operador B", entero(5)),  // cambió: se analiza y el portal alerta
			oferta("C", "Operador C", nil),        // ya no se toca: misma cuenta tras la alerta
		},
		1: {
			oferta("X", "Excluida X", entero(1)),
			oferta("D", "Conductor D", nil),       // sin conteo en /Company/Offers: se analiza
			oferta("E", "Conductor E", entero(7)), // sin cambios pero con pendientes técnicos
			oferta("F", "Conductor F", entero(2)), // nueva
		},
	}}
	analizador := &analizadorProgramadoFalso{conflictos: 1, errores: map[string]string{
		"B": "El análisis terminó con errores: " + agentes.ErrCuentaEnUso.Error(),
	}}
	catalogo := &catalogoBarridoFalso{}
	e := &EjecutorBarridoComputrabajo{
		portal: portal, analizador: analizador, catalogo: catalogo,
		conteos: conteosFalsos{
			{ID: "A", TotalInscritosPortal: entero(10), Procesada: true},
			{ID: "B", TotalInscritosPortal: entero(3), Procesada: true},
			{ID: "C", TotalInscritosPortal: entero(1), Procesada: true},
			{ID: "D", TotalInscritosPortal: entero(4), Procesada: true},
			{ID: "E", TotalInscritosPortal: entero(7), Procesada: true},
		},
		pendientes: pendientesFalsos{"E": {{ErrorProceso: "ADRES caído", TipoErrorProceso: modelos.TipoErrorTransitorio}}},
		ahora:      time.Now,
		esperar:    func(context.Context, time.Duration) bool { return true },
	}

	res, err := e.Ejecutar(context.Background(), VentanaProgramada{}, func(modelos.ResumenCorridaProgramada) {})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(analizador.ids, ","); got != "B,D,E,F" {
		t.Errorf("vacantes analizadas = %s; quería B,D,E,F", got)
	}
	if !errors.Is(res.AlertaPortal, agentes.ErrCuentaEnUso) {
		t.Errorf("debía quedar la alerta de cuenta en uso: %v", res.AlertaPortal)
	}
	if estado, _ := estadoFinalCorrida(context.Background(), false, res, nil); estado != modelos.EstadoCorridaDetenidaAlertaPortal {
		t.Errorf("estado final: %s", estado)
	}
	r := res.Resumen
	if r.VacantesSincronizadas != 7 || r.VacantesAnalizadas != 4 || r.PendientesReintentados != 1 || r.NuevosCandidatos != 6 || r.Errores != 1 {
		t.Errorf("resumen: %+v", r)
	}
	if portal.pausas != 2 {
		t.Errorf("pausas entre vacantes de la cuenta 1 = %d; quería 2 (D→E, E→F)", portal.pausas)
	}
	// Solo se confirma el conteo de lo que terminó bien; con alerta no se marcan vacantes cerradas.
	if catalogo.confirmados["E"] != 7 || catalogo.confirmados["F"] != 2 || len(catalogo.confirmados) != 2 {
		t.Errorf("conteos confirmados: %v", catalogo.confirmados)
	}
	for _, marcar := range catalogo.persistencias {
		if marcar {
			t.Error("con una alerta no se marcan como cerradas las vacantes ausentes")
		}
	}
	if len(portal.guardada) != 7 {
		t.Errorf("la lista para la pantalla debía guardarse: %d", len(portal.guardada))
	}
}

// Ante 429/403 o un desafío (afecta la IP compartida), el barrido detiene toda la corrida sin pasar a la cuenta 2.
func TestBarridoAbortaTodaLaCorridaAnteRestriccionPortal(t *testing.T) {
	portal := &portalBarridoFalso{cuentas: map[int][]ofertaConConteo{
		0: {oferta("B", "Operador B", entero(5)), oferta("C", "Operador C", nil)},
		1: {oferta("D", "Conductor D", entero(2))},
	}}
	analizador := &analizadorProgramadoFalso{errores: map[string]string{
		"B": "El análisis terminó con errores: " + agentes.ErrPortalRestringido.Error(),
	}}
	e := &EjecutorBarridoComputrabajo{
		portal: portal, analizador: analizador, catalogo: &catalogoBarridoFalso{},
		ahora: time.Now, esperar: func(context.Context, time.Duration) bool { return true },
	}

	res, err := e.Ejecutar(context.Background(), VentanaProgramada{}, func(modelos.ResumenCorridaProgramada) {})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(analizador.ids, ","); got != "B" {
		t.Errorf("ante restricción del portal no debía tocar cuenta 1 ni C; analizadas = %s", got)
	}
	if !errors.Is(res.AlertaPortal, agentes.ErrPortalRestringido) {
		t.Errorf("alerta esperada ErrPortalRestringido, llegó %v", res.AlertaPortal)
	}
}

// Incluso con una corrida programada activa, una llamada manual al endpoint v1 debe responder 423 y no abrir Chrome.
func TestV1AnalizarBloqueadoInclusoDuranteCorridaProgramada(t *testing.T) {
	ahora := time.Date(2026, 11, 26, 13, 5, 0, 0, time.UTC) // jueves 08:05 Colombia
	ctrl, h, aperturas := controladorVentanas(t, ahora)
	ctrl.ejecucionProgramada.Store(true)
	defer ctrl.ejecucionProgramada.Store(false)

	rec := pedirJSON(h, http.MethodGet, "/api/computrabajo/vacantes/ABCDEF0123456789/analizar", "")
	if rec.Code != http.StatusLocked {
		t.Fatalf("GET v1 analizar durante corrida = %d (%s); quería 423", rec.Code, rec.Body.String())
	}
	if *aperturas != 0 {
		t.Fatalf("no debía abrir Chrome en petición manual v1: aperturas = %d", *aperturas)
	}
}

type sincDBMinimoFalso struct{}

func (sincDBMinimoFalso) SincronizarCatalogoOfertas(context.Context, []modelos.VacanteCatalogo, bool) error {
	return nil
}
func (sincDBMinimoFalso) ActualizarConteoOferta(context.Context, string, *int, string, string) error {
	return nil
}

// Guardar únicamente la oferta de correo no debe pisar la última sincronización de Computrabajo.
func TestPersistirSoloCorreoNoActualizaUltimaSincronizacionComputrabajo(t *testing.T) {
	s := NuevoServicioSincronizacion(context.Background(), nil, sincDBMinimoFalso{}, nil, nil)
	if err := s.PersistirOfertas(context.Background(), []ofertaConConteo{
		{OfertaLaboral: modelos.OfertaLaboral{ID: agentes.IDOfertaCorreo, Titulo: "Correo"}},
	}, false); err != nil {
		t.Fatal(err)
	}
	if est := s.Estado(); est.UltimaEn != nil {
		t.Fatalf("persistir solo correo no debía actualizar ultima_en de Computrabajo: %v", est.UltimaEn)
	}
}

// Con PermiteManual=true (valor por defecto en producción), RRHH puede lanzar el análisis del grupo
// grupo-operador-conductor bajo demanda con un clic aunque esté fuera de las ventanas automáticas.
func TestAnalisisManualGrupoPermitidoConPoliticaConManual(t *testing.T) {
	ahora := time.Date(2026, 11, 28, 15, 0, 0, 0, time.UTC) // sábado 10:00 Colombia (fuera de ventana)
	ctrl, h, _ := controladorVentanas(t, ahora)
	ctrl.ConPoliticaAcceso(NuevaPoliticaAccesoComputrabajoConManual(calendarioPorDefecto()))

	recVac := pedirJSON(h, http.MethodGet, "/api/v2/vacantes", "")
	if recVac.Code != http.StatusOK || !strings.Contains(recVac.Body.String(), `"permite_manual":true`) {
		t.Fatalf("GET /api/v2/vacantes debía exponer permite_manual=true: %d %s", recVac.Code, recVac.Body.String())
	}

	recGrupo := pedirJSON(h, http.MethodPost, "/api/v2/grupos/grupo-operador-conductor/analisis", `{"limite":0,"forzar":false}`)
	if recGrupo.Code != http.StatusCreated && recGrupo.Code != http.StatusOK {
		t.Fatalf("POST análisis manual del grupo = %d (%s); quería 201/200", recGrupo.Code, recGrupo.Body.String())
	}
}

// --- Blindaje HTTP ---

// controladorVentanas arma un controlador con la política estricta de producción y el reloj fijo.
func controladorVentanas(t *testing.T, ahora time.Time) (*ControladorRRHH, http.Handler, *int) {
	t.Helper()
	cfg := &configuracion.Configuracion{
		DirectorioDescargas: t.TempDir(),
		UsuarioComputrabajo: "reclutador@empresa.com",
		ClaveComputrabajo:   "secreta",
		EPSAutorizadas:      []string{"SURA"},
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "test")
	t.Cleanup(ctrl.Detener)
	ctrl.reloj = func() time.Time { return ahora }
	aperturas := 0
	ctrl.fabricaOfertas = func(int) FuenteOfertas { aperturas++; return &ofertasFalsas{} }
	ctrl.fabricaAnalizador = func(f orquestador.FuenteCandidatos, o orquestador.OpcionesAnalisis, rep orquestador.Reportero) *orquestador.Analizador {
		return orquestador.NuevoAnalizadorConValidadores(cfg, f, o, rep, validadoresRapidosV2())
	}
	ctrl.ConfigurarAdaptadoresV2(nuevoAlmacenTrabajosFalsoV2([]modelos.VacanteCatalogo{
		{ID: "vac-op-1", IDClave: "vac-op-1", Slug: "operador-bus-1", Titulo: "Operador bus 1", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/1", Procesada: true},
		{ID: "vac-op-2", IDClave: "vac-op-2", Slug: "conductor-bus-2", Titulo: "Conductor bus 2", Origen: "computrabajo", ActivaPortal: true, URLCandidatos: "https://ct/2"},
	}))
	return ctrl, (&ServidorWeb{controlador: ctrl}).rutas(), &aperturas
}

func pedirJSON(h http.Handler, metodo, ruta, cuerpo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, ruta, bytes.NewBufferString(cuerpo))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func exigirFueraDeVentana(t *testing.T, nombre string, rec *httptest.ResponseRecorder, proxima time.Time) {
	t.Helper()
	if rec.Code != http.StatusLocked {
		t.Errorf("%s: código %d; quería 423 (%s)", nombre, rec.Code, rec.Body.String())
		return
	}
	var cuerpo struct {
		Error struct {
			Codigo   string `json:"codigo"`
			Mensaje  string `json:"mensaje"`
			Detalles struct {
				ProximaVentanaEn time.Time `json:"proxima_ventana_en"`
				Horarios         []string  `json:"horarios"`
				DiasHabiles      []string  `json:"dias_habiles"`
				ZonaHoraria      string    `json:"zona_horaria"`
			} `json:"detalles"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatalf("%s: JSON inválido: %v", nombre, err)
	}
	d := cuerpo.Error.Detalles
	if cuerpo.Error.Codigo != "FUERA_DE_VENTANA_COMPUTRABAJO" || cuerpo.Error.Mensaje == "" ||
		!d.ProximaVentanaEn.Equal(proxima) || strings.Join(d.Horarios, ",") != "08:00,12:00,17:00" ||
		strings.Join(d.DiasHabiles, ",") != "lunes,martes,miercoles,jueves,viernes" || d.ZonaHoraria != "America/Bogota" {
		t.Errorf("%s: cuerpo 423 inesperado: %s", nombre, rec.Body.String())
	}
}

// Ningún disparo manual entra a Computrabajo: ni fuera de ventana ni dentro (no hay escape manual).
func TestDisparosManualesDeComputrabajoResponden423(t *testing.T) {
	sabado := horaBogota(t, "2026-11-28 10:00")
	lunes8 := horaBogota(t, "2026-11-30 08:00").UTC()
	ctrl, h, aperturas := controladorVentanas(t, sabado)

	exigirFueraDeVentana(t, "sincronizar", pedirJSON(h, "POST", "/api/v2/computrabajo/sincronizar", ""), lunes8)
	exigirFueraDeVentana(t, "análisis de vacante", pedirJSON(h, "POST", "/api/v2/vacantes/vac-op-1/analisis", `{"limite":1}`), lunes8)
	exigirFueraDeVentana(t, "análisis de grupo", pedirJSON(h, "POST", "/api/v2/grupos/grupo-operador-conductor/analisis", `{}`), lunes8)
	exigirFueraDeVentana(t, "análisis v1", pedirJSON(h, "GET", "/api/computrabajo/vacantes/ABCDEF0123456789/analizar", ""), lunes8)

	// La lista se sirve de lo guardado, sin Chrome.
	if rec := pedirJSON(h, "GET", "/api/computrabajo/vacantes", ""); rec.Code != 200 || rec.Header().Get("X-Vacantes-Fuente") != "cache-programada" {
		t.Errorf("lista de vacantes: %d %q %s", rec.Code, rec.Header().Get("X-Vacantes-Fuente"), rec.Body.String())
	}
	// El estado anuncia el modo programado.
	var estado modelos.EstadoSincronizacion
	_ = json.Unmarshal(pedirJSON(h, "GET", "/api/v2/computrabajo/sincronizacion/estado", "").Body.Bytes(), &estado)
	if estado.Modo != "programado" || estado.EnVentana || estado.PermiteManual || estado.ProximaVentanaEn == nil || !estado.ProximaVentanaEn.Equal(lunes8) {
		t.Errorf("estado de sincronización: %+v", estado)
	}

	// Dentro de la ventana tampoco hay disparo manual: solo la ejecución programada entra.
	ctrl.reloj = func() time.Time { return horaBogota(t, "2026-11-30 08:30") }
	exigirFueraDeVentana(t, "sincronizar en ventana", pedirJSON(h, "POST", "/api/v2/computrabajo/sincronizar", ""), horaBogota(t, "2026-11-30 12:00").UTC())
	if err := ctrl.permitirComputrabajo(); err == nil {
		t.Error("sin ejecución programada el candado debe seguir cerrado")
	}
	ctrl.ejecucionProgramada.Store(true)
	if err := ctrl.permitirComputrabajo(); err != nil {
		t.Errorf("la ejecución programada dentro de la ventana sí entra: %v", err)
	}
	ctrl.ejecucionProgramada.Store(false)

	ctrl.refrescos.Wait()
	if *aperturas != 0 {
		t.Errorf("ningún endpoint debía abrir Chrome: %d aperturas", *aperturas)
	}
}

// El correo y el reanálisis local (solo_local) corren 24/7 sin tocar Computrabajo ni su semáforo.
func TestCorreoYSoloLocalCorren24x7SinComputrabajo(t *testing.T) {
	ctrl, h, aperturas := controladorVentanas(t, horaBogota(t, "2026-11-29 03:00")) // domingo de madrugada
	var mu sync.Mutex
	fuentes := map[string]orquestador.FuenteCandidatos{}
	fabrica := ctrl.fabricaAnalizador
	ctrl.fabricaAnalizador = func(f orquestador.FuenteCandidatos, o orquestador.OpcionesAnalisis, rep orquestador.Reportero) *orquestador.Analizador {
		mu.Lock()
		fuentes[o.Solo] = f
		mu.Unlock()
		return fabrica(f, o, rep)
	}
	ctrl.semComputrabajo <- struct{}{} // el navegador ocupado no debe importar
	defer func() { <-ctrl.semComputrabajo }()

	rec := pedirJSON(h, "POST", "/api/v2/vacantes/vac-op-1/analisis", `{"solo_local":true,"solo_ficha":"https://ct/ficha?oi=1&ims=2"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("solo_local: código %d (%s)", rec.Code, rec.Body.String())
	}
	esperarSinJobs(t, ctrl)
	mu.Lock()
	f, ok := fuentes["https://ct/ficha?oi=1&ims=2"]
	mu.Unlock()
	if !ok || f != nil {
		t.Errorf("solo_local debe analizar con fuente nil (datos guardados): %v %v", ok, f)
	}

	rec = pedirJSON(h, "POST", "/api/v2/vacantes/"+agentes.IDOfertaCorreo+"/analisis", `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("correo: código %d (%s)", rec.Code, rec.Body.String())
	}
	esperarSinJobs(t, ctrl)
	if *aperturas != 0 {
		t.Errorf("no debía abrir Computrabajo: %d", *aperturas)
	}
	if len(ctrl.semValidadores) != 0 {
		t.Error("los jobs deben liberar el semáforo de validadores")
	}
}

func esperarSinJobs(t *testing.T, ctrl *ControladorRRHH) {
	t.Helper()
	limite := time.Now().Add(5 * time.Second)
	for ctrl.servicioAnalisis.JobActivo() != nil {
		if time.Now().After(limite) {
			t.Fatal("el job no terminó")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// GET /api/v2/computrabajo/corridas lista las corridas guardadas.
func TestListarCorridasProgramadas(t *testing.T) {
	ctrl, h, _ := controladorVentanas(t, time.Now())
	if rec := pedirJSON(h, "GET", "/api/v2/computrabajo/corridas", ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("sin base: %d", rec.Code)
	}
	repo := nuevoRepoCorridasFalso()
	_, _, _, _ = repo.ReclamarCorridaVentana(context.Background(), "computrabajo:2026-11-25T08:00", time.Now(), modelos.OrigenCorridaProgramada)
	ctrl.lectorCorridas = repo
	rec := pedirJSON(h, "GET", "/api/v2/computrabajo/corridas?limite=10", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "computrabajo:2026-11-25T08:00") {
		t.Errorf("corridas: %d %s", rec.Code, rec.Body.String())
	}
	if rec := pedirJSON(h, "GET", "/api/v2/computrabajo/corridas?limite=0", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("límite inválido: %d", rec.Code)
	}
}

type ultimaSincronizacionFalsa struct {
	en      time.Time
	vueltas int
}

func (u *ultimaSincronizacionFalsa) UltimaSincronizacionComputrabajo(context.Context) (*time.Time, error) {
	u.vueltas++
	return &u.en, nil
}

// Tras un reinicio "ultima_en" sale de MySQL, y /api/conexiones muestra esa hora y el horario programado.
func TestUltimaSincronizacionSeHidrataDesdeLaBase(t *testing.T) {
	ctrl, h, _ := controladorVentanas(t, horaBogota(t, "2026-11-26 13:00")) // jueves
	lector := &ultimaSincronizacionFalsa{en: horaBogota(t, "2026-11-26 12:40").UTC()}
	ctrl.servicioSincronizacion.ConLectorUltimaSincronizacion(lector)

	var estado modelos.EstadoSincronizacion
	_ = json.Unmarshal(pedirJSON(h, "GET", "/api/v2/computrabajo/sincronizacion/estado", "").Body.Bytes(), &estado)
	if estado.UltimaEn == nil || !estado.UltimaEn.Equal(lector.en) || !estado.EnVentana || estado.VentanaActual == nil || *estado.VentanaActual != "12:00" {
		t.Errorf("estado: %+v", estado)
	}
	var conexiones []EstadoConexion
	_ = json.Unmarshal(pedirJSON(h, "GET", "/api/conexiones", "").Body.Bytes(), &conexiones)
	if len(conexiones) != 3 {
		t.Fatalf("conexiones: %+v", conexiones)
	}
	portal := conexiones[1]
	if portal.LeidoEn == nil || !portal.LeidoEn.Equal(lector.en) ||
		portal.Detalle != "Sincronización programada L-V 08:00, 12:00 y 17:00 · Próxima: jueves 26/11 17:00" {
		t.Errorf("portal: %+v", portal)
	}
	if lector.vueltas != 1 {
		t.Errorf("la base se consulta una sola vez: %d", lector.vueltas)
	}
}

// Al pasar de una cuenta a otra el barrido espera la pausa de cambio de cuenta (una vez por cambio).
func TestBarridoPausaAlCambiarDeCuenta(t *testing.T) {
	portal := &portalBarridoFalso{cuentas: map[int][]ofertaConConteo{
		0: {oferta("A", "Operador A", nil)},
		1: {oferta("B", "Conductor B", nil)},
	}}
	var esperas []time.Duration
	e := &EjecutorBarridoComputrabajo{
		portal: portal, analizador: &analizadorProgramadoFalso{}, catalogo: &catalogoBarridoFalso{},
		ahora:             time.Now,
		esperar:           func(_ context.Context, d time.Duration) bool { esperas = append(esperas, d); return true },
		pausaCambioCuenta: 3 * time.Minute,
	}
	if _, err := e.Ejecutar(context.Background(), VentanaProgramada{}, func(modelos.ResumenCorridaProgramada) {}); err != nil {
		t.Fatal(err)
	}
	if len(esperas) != 1 || esperas[0] != 3*time.Minute {
		t.Fatalf("esperas = %v; quería una de 3 min entre la cuenta 1 y la 2", esperas)
	}
}

// Una cuenta que sigue en enfriamiento tras una verificación no se toca; la otra se barre sin pausa.
func TestBarridoOmiteCuentaEnEnfriamiento(t *testing.T) {
	portal := &portalBarridoFalso{
		cuentas: map[int][]ofertaConConteo{
			0: {oferta("A", "Operador A", nil)},
			1: {oferta("B", "Conductor B", nil)},
		},
		alertas: map[int]error{0: agentes.ErrDesafioVerificacion},
	}
	analizador := &analizadorProgramadoFalso{}
	esperas := 0
	e := &EjecutorBarridoComputrabajo{
		portal: portal, analizador: analizador, catalogo: &catalogoBarridoFalso{},
		ahora:             time.Now,
		esperar:           func(context.Context, time.Duration) bool { esperas++; return true },
		pausaCambioCuenta: time.Minute,
	}
	res, err := e.Ejecutar(context.Background(), VentanaProgramada{}, func(modelos.ResumenCorridaProgramada) {})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(portal.leidas) != "[1]" || strings.Join(analizador.ids, ",") != "B" || esperas != 0 {
		t.Fatalf("leídas=%v analizadas=%v esperas=%d; quería solo la cuenta 2, sin pausa", portal.leidas, analizador.ids, esperas)
	}
	if !errors.Is(res.AlertaPortal, agentes.ErrDesafioVerificacion) || !strings.Contains(res.AlertaPortal.Error(), "cuenta 1") {
		t.Fatalf("la alerta debía nombrar la cuenta: %v", res.AlertaPortal)
	}
}
