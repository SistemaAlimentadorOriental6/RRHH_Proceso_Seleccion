package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/notificaciones"
)

var _ colaExamenesBase = (*almacen.Almacen)(nil) // si el almacén deja de cumplirla, la cola no se activaría

const idCola = "0190f0a2-7c3e-7d4a-9b1e-2f6a8c9d0e11"

// colaFalsa imita la tabla: el reclamo es atómico bajo el mutex, igual que el UPDATE real.
type colaFalsa struct {
	mu    sync.Mutex
	filas map[string]*almacen.EstadoColaExamenes
	prox  map[string]time.Time
	rec   map[string]string
	n     int
	ahora func() time.Time
	err   error // se devuelve en todas las operaciones (tabla ausente)
}

func nuevaCola(ahora func() time.Time) *colaFalsa {
	return &colaFalsa{filas: map[string]*almacen.EstadoColaExamenes{}, prox: map[string]time.Time{}, rec: map[string]string{}, ahora: ahora}
}

func (f *colaFalsa) EncolarExamenes(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if _, ok := f.filas[id]; !ok {
		f.filas[id], f.prox[id] = &almacen.EstadoColaExamenes{Estado: "pendiente"}, f.ahora()
	}
	return nil
}
func (f *colaFalsa) CancelarExamenesPendiente(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if r := f.filas[id]; r != nil && r.Estado == "pendiente" {
		delete(f.filas, id)
	}
	return nil
}
func (f *colaFalsa) EncolarExamenesFaltantes(context.Context, time.Time) (int, error) { return 0, f.err }
func (f *colaFalsa) ReclamarExamenes(_ context.Context, limite int) ([]almacen.TrabajoExamenes, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	var res []almacen.TrabajoExamenes
	for id, r := range f.filas {
		if len(res) < limite && r.Estado == "pendiente" && !f.prox[id].After(f.ahora()) {
			r.Estado = "enviando"
			f.n++
			f.rec[id] = "m" + string(rune('0'+f.n%10)) + id
			res = append(res, almacen.TrabajoExamenes{PostulacionID: id, Intentos: r.Intentos, Reclamo: f.rec[id]})
		}
	}
	return res, nil
}
// propia: solo quien tiene la marca del reclamo puede cerrar la fila (igual que el UPDATE real).
func (f *colaFalsa) propia(t almacen.TrabajoExamenes) bool {
	r := f.filas[t.PostulacionID]
	return r != nil && r.Estado == "enviando" && f.rec[t.PostulacionID] == t.Reclamo
}
func (f *colaFalsa) ConfirmarExamenes(_ context.Context, t almacen.TrabajoExamenes, fecha string, prueba bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.propia(t) {
		now := f.ahora()
		*f.filas[t.PostulacionID] = almacen.EstadoColaExamenes{Estado: "enviado", Intentos: t.Intentos, Fecha: fecha, ModoPrueba: prueba, EnviadoEn: &now}
	}
	return nil
}
func (f *colaFalsa) ReprogramarExamenes(_ context.Context, t almacen.TrabajoExamenes, intentos int, prox time.Time, motivo string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.propia(t) {
		*f.filas[t.PostulacionID] = almacen.EstadoColaExamenes{Estado: "pendiente", Intentos: intentos, Error: motivo}
		f.prox[t.PostulacionID] = prox
	}
	return nil
}
func (f *colaFalsa) FallarExamenes(_ context.Context, t almacen.TrabajoExamenes, intentos int, motivo string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.propia(t) {
		*f.filas[t.PostulacionID] = almacen.EstadoColaExamenes{Estado: "fallido", Intentos: intentos, Error: motivo}
	}
	return nil
}
func (f *colaFalsa) EstadoExamenes(_ context.Context, id string) (almacen.EstadoColaExamenes, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return almacen.EstadoColaExamenes{}, f.err
	}
	if r := f.filas[id]; r != nil {
		return *r, nil
	}
	return almacen.EstadoColaExamenes{Estado: "sin_cola"}, nil
}
func (f *colaFalsa) ReintentarExamenes(_ context.Context, id string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.filas[id]; r != nil && r.Estado == "fallido" {
		*r = almacen.EstadoColaExamenes{Estado: "pendiente", Intentos: almacen.MaxIntentosExamenes - 1}
		f.prox[id] = f.ahora()
		return true, nil
	}
	return false, nil
}
func (f *colaFalsa) estado(id string) almacen.EstadoColaExamenes {
	e, _ := f.EstadoExamenes(context.Background(), id)
	return e
}

// relojFalso avanza solo cuando el worker espera.
type relojFalso struct {
	mu      sync.Mutex
	t       time.Time
	esperas []time.Duration
}

func (r *relojFalso) ahora() time.Time { r.mu.Lock(); defer r.mu.Unlock(); return r.t }
func (r *relojFalso) avanzar(d time.Duration) {
	r.mu.Lock()
	r.t = r.t.Add(d)
	r.mu.Unlock()
}
func (r *relojFalso) esperar(ctx context.Context, d time.Duration) bool {
	r.mu.Lock()
	r.esperas = append(r.esperas, d)
	r.t = r.t.Add(d)
	r.mu.Unlock()
	return ctx.Err() == nil
}

// miercoles 10:00 Colombia.
func relojMediodia() *relojFalso {
	return &relojFalso{t: time.Date(2026, 11, 25, 10, 0, 0, 0, zonaColombia())}
}

func trabajadorDePrueba(cola colaExamenesBase, r *relojFalso, enviar func(context.Context, string, time.Time) (string, bool, error)) *trabajadorExamenes {
	return &trabajadorExamenes{cola: cola, zona: zonaColombia(), ahora: r.ahora, esperar: r.esperar, enviar: enviar,
		concurrencia: 1, lote: 10, cadaBarrido: time.Hour}
}

func TestColaEncolaSoloConSiYCancelaPendiente(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	c := &ControladorRRHH{colaExamenes: cola}
	ctx := context.Background()
	c.sincronizarColaExamenes(ctx, "a", "no")
	if cola.estado("a").Estado != "sin_cola" {
		t.Fatal("con 'no' no se encola")
	}
	c.sincronizarColaExamenes(ctx, "a", "si")
	c.sincronizarColaExamenes(ctx, "a", "si") // idempotente
	if len(cola.filas) != 1 || cola.estado("a").Estado != "pendiente" {
		t.Fatalf("filas=%v", cola.filas)
	}
	c.sincronizarColaExamenes(ctx, "a", "no")
	if cola.estado("a").Estado != "sin_cola" {
		t.Fatal("debio cancelar el pendiente")
	}
	cola.filas["b"] = &almacen.EstadoColaExamenes{Estado: "enviado"}
	c.sincronizarColaExamenes(ctx, "b", "no")
	c.sincronizarColaExamenes(ctx, "b", "si")
	if cola.estado("b").Estado != "enviado" {
		t.Fatal("un enviado no se toca")
	}
}

func TestColaGuardarEstudioNoFallaSiLaColaFalla(t *testing.T) {
	cola := nuevaCola(time.Now)
	cola.err = errors.New("caida")
	est := &estudioFalso{adm: "si"}
	c := &ControladorRRHH{colaExamenes: cola, estudioSeguridad: est}
	c.sesionesVistas.guardar("tok", almacen.Usuario{ID: "u", Rol: almacen.RolSIES24})
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"admisible":"si","conclusiones":"x"}`))
	req.SetPathValue("id", idCola)
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "tok"})
	w := httptest.NewRecorder()
	c.ManejarGuardarEstudioSeguridad(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("código %d: %s", w.Code, w.Body.String())
	}
}

type estudioFalso struct{ adm string }

func (e estudioFalso) EstudioSeguridadDe(context.Context, string) (almacen.EstudioSeguridad, error) {
	return almacen.EstudioSeguridad{Admisible: e.adm}, nil
}
func (estudioFalso) GuardarEstudioSeguridad(_ context.Context, _, id, adm, conc string) (almacen.EstudioSeguridad, error) {
	return almacen.EstudioSeguridad{PostulacionID: id, Admisible: adm, Conclusiones: conc}, nil
}

func TestColaReintentosConEsperaExponencialYFallido(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	_ = cola.EncolarExamenes(context.Background(), "a")
	llamadas := 0
	w := trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) {
		llamadas++
		return "", false, &notificaciones.ErrRespuestaWhatsApp{Codigo: 503}
	})
	var esperas []time.Duration
	for i := 0; i < 8 && cola.estado("a").Estado != "fallido"; i++ {
		w.paso(context.Background())
		if e := cola.estado("a"); e.Estado == "pendiente" {
			esperas = append(esperas, cola.prox["a"].Sub(r.ahora()))
			r.avanzar(cola.prox["a"].Sub(r.ahora()) + time.Second)
		}
	}
	e := cola.estado("a")
	if e.Estado != "fallido" || e.Intentos != 5 || llamadas != 5 || e.Error != "meta_5xx" {
		t.Fatalf("estado=%+v llamadas=%d", e, llamadas)
	}
	quiere := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}
	for i, q := range quiere {
		if i >= len(esperas) || esperas[i] < q-2*time.Second || esperas[i] > q {
			t.Fatalf("esperas=%v, se esperaba %v", esperas, quiere)
		}
	}
}

func TestColaErrorPermanenteNoReintenta(t *testing.T) {
	for _, err := range []error{notificaciones.ErrTelefonoInvalido, &notificaciones.ErrRespuestaWhatsApp{Codigo: 400}, errSinCelular} {
		r := relojMediodia()
		cola := nuevaCola(r.ahora)
		_ = cola.EncolarExamenes(context.Background(), "a")
		w := trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) { return "", false, err })
		w.paso(context.Background())
		if e := cola.estado("a"); e.Estado != "fallido" || e.Intentos != 1 {
			t.Fatalf("%v: %+v", err, e)
		}
	}
	for _, c := range []int{429, 500, 401} {
		if esPermanenteExamenes(&notificaciones.ErrRespuestaWhatsApp{Codigo: c}) {
			t.Fatalf("%d debe reintentarse", c)
		}
	}
}

func TestColaFueraDeVentanaEspera(t *testing.T) {
	r := &relojFalso{t: time.Date(2026, 11, 25, 22, 0, 0, 0, zonaColombia())}
	cola := nuevaCola(r.ahora)
	_ = cola.EncolarExamenes(context.Background(), "a")
	llamadas := 0
	w := trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) { llamadas++; return "f", true, nil })
	if d := w.paso(context.Background()); d <= 0 || llamadas != 0 || cola.estado("a").Estado != "pendiente" {
		t.Fatalf("d=%v llamadas=%d", d, llamadas)
	}
	r.avanzar(9 * time.Hour) // 07:00
	w.paso(context.Background())
	if llamadas != 1 || cola.estado("a").Estado != "enviado" {
		t.Fatalf("llamadas=%d %+v", llamadas, cola.estado("a"))
	}
}

func TestColaVariosWorkersNoDuplican(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	for i := 0; i < 60; i++ {
		_ = cola.EncolarExamenes(context.Background(), string(rune('A'+i/26))+string(rune('a'+i%26)))
	}
	var mu sync.Mutex
	vistos := map[string]int{}
	enviar := func(_ context.Context, id string, _ time.Time) (string, bool, error) {
		mu.Lock()
		vistos[id]++
		mu.Unlock()
		return "f", true, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		w := trabajadorDePrueba(cola, r, enviar)
		w.concurrencia = 2
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				w.paso(context.Background())
			}
		}()
	}
	wg.Wait()
	if len(vistos) != 60 {
		t.Fatalf("enviados %d de 60", len(vistos))
	}
	for id, n := range vistos {
		if n != 1 {
			t.Fatalf("%s enviado %d veces", id, n)
		}
	}
}

func TestColaRitmoEntreMensajes(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	for _, id := range []string{"a", "b", "c"} {
		_ = cola.EncolarExamenes(context.Background(), id)
	}
	w := trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) { return "f", true, nil })
	w.ritmo = time.Second
	w.paso(context.Background())
	var total time.Duration
	for _, e := range r.esperas {
		total += e
	}
	if total < 2*time.Second { // 3 mensajes: dos esperas de >= 1 s
		t.Fatalf("esperas=%v", r.esperas)
	}
}

func TestColaApagadoLimpio(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	ctx, cancelar := context.WithCancel(context.Background())
	w := trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) { return "f", true, nil })
	w.esperar = func(ctx context.Context, d time.Duration) bool { cancelar(); return false }
	hecho := make(chan struct{})
	go func() { w.ejecutar(ctx); close(hecho) }()
	select {
	case <-hecho:
	case <-time.After(2 * time.Second):
		t.Fatal("el worker no se detuvo")
	}
}

func TestColaTablaAusenteDegrada(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	cola.err = almacen.ErrColaExamenesPendiente
	w := trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) { t.Fatal("no debe enviar"); return "", false, nil })
	if d := w.paso(context.Background()); d < time.Minute {
		t.Fatalf("debe esperar, d=%v", d)
	}
	c := &ControladorRRHH{colaExamenes: cola}
	c.sincronizarColaExamenes(context.Background(), "a", "si") // no entra en pánico ni falla
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", idCola)
	rec := httptest.NewRecorder()
	c.ManejarEstadoNotificacionExamenes(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"sin_cola"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestColaPanicoSeRegistraComoFallo(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	_ = cola.EncolarExamenes(context.Background(), "a")
	w := trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) { panic("boom") })
	w.paso(context.Background())
	if e := cola.estado("a"); e.Estado != "pendiente" || e.Intentos != 1 {
		t.Fatalf("%+v", e)
	}
}

// ---- destino: pruebas vs persona real ----

type waFalso struct {
	mu     sync.Mutex
	envios []notificaciones.Mensaje
}

func (w *waFalso) Enviar(_ context.Context, m notificaciones.Mensaje) error {
	w.mu.Lock()
	w.envios = append(w.envios, m)
	w.mu.Unlock()
	return nil
}

type trabajosExamenFalsos struct{ trabajosBase }

func (trabajosExamenFalsos) CandidatoPorPostulacion(context.Context, string) (modelos.OfertaLaboral, *modelos.Candidato, error) {
	return modelos.OfertaLaboral{}, &modelos.Candidato{Nombre: "Ana Pérez"}, nil
}

type contactosFalsos struct{ tel string }

func (c contactosFalsos) ContactoDe(context.Context, string) (almacen.Contacto, error) {
	return almacen.Contacto{Telefono: c.tel}, nil
}

func controladorDestino(persona bool, tel string, wa *waFalso) *ControladorRRHH {
	return &ControladorRRHH{cfg: &configuracion.Configuracion{NotificacionExamenesAPersona: persona},
		trabajos: trabajosExamenFalsos{}, contactos: contactosFalsos{tel}, whatsapp: wa, estudioSeguridad: estudioFalso{adm: "si"}}
}

func TestColaDestinoPruebaPorDefecto(t *testing.T) {
	wa := &waFalso{}
	c := controladorDestino(false, "3001112233", wa)
	fecha, prueba, err := c.enviarExamenesCola(context.Background(), idCola, time.Date(2026, 11, 27, 10, 0, 0, 0, zonaColombia())) // viernes
	if err != nil || !prueba || wa.envios[0].Destino != destinoPruebaExamenes || fecha == "" {
		t.Fatalf("fecha=%q prueba=%v err=%v envios=%+v", fecha, prueba, err, wa.envios)
	}
	if wa.envios[0].Variables["nombre_candidato"] != "Ana Pérez" || wa.envios[0].Plantilla != plantillaExamenesMedicos {
		t.Fatalf("%+v", wa.envios[0])
	}
	if want := almacen.TextoFecha("2026-11-30"); fecha != want { // siguiente día hábil tras viernes: lunes
		t.Fatalf("fecha %q, se esperaba %q", fecha, want)
	}
}

func TestColaDestinoRealYSinCelular(t *testing.T) {
	wa := &waFalso{}
	c := controladorDestino(true, "300 111 2233", wa)
	if _, prueba, err := c.enviarExamenesCola(context.Background(), idCola, time.Now()); err != nil || prueba || wa.envios[0].Destino != "573001112233" {
		t.Fatalf("prueba=%v err=%v envios=%+v", prueba, err, wa.envios)
	}
	wa2 := &waFalso{}
	c = controladorDestino(true, "", wa2)
	_, _, err := c.enviarExamenesCola(context.Background(), idCola, time.Now())
	if !esPermanenteExamenes(err) || len(wa2.envios) != 0 {
		t.Fatalf("sin celular debe ser permanente y no enviar: err=%v envios=%d", err, len(wa2.envios))
	}
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	_ = cola.EncolarExamenes(context.Background(), idCola)
	trabajadorDePrueba(cola, r, c.enviarExamenesCola).paso(context.Background())
	if e := cola.estado(idCola); e.Estado != "fallido" || e.Error != "sin_celular" {
		t.Fatalf("%+v", e)
	}
}

func TestColaEnvioManualNoSeAnotaEnLaCola(t *testing.T) {
	wa := &waFalso{}
	c := controladorDestino(false, "", wa)
	c.cfg.WhatsAppURL = "http://x"
	cola := nuevaCola(time.Now)
	c.colaExamenes = cola
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.SetPathValue("id", idCola)
	rec := httptest.NewRecorder()
	c.ManejarNotificarExamenes(rec, req)
	if rec.Code != 200 || wa.envios[0].Destino != destinoPruebaExamenes || cola.estado(idCola).Estado != "sin_cola" {
		t.Fatalf("%d %s %+v", rec.Code, rec.Body.String(), cola.estado(idCola))
	}
	// la cola automática sí puede enviar después al celular real
	_ = cola.EncolarExamenes(context.Background(), idCola)
	rec = httptest.NewRecorder()
	c.ManejarEstadoNotificacionExamenes(rec, req)
	var j map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &j); err != nil || j["estado"] != "pendiente" {
		t.Fatalf("%s %v", rec.Body.String(), err)
	}
	for _, k := range []string{"estado", "intentos", "enviado_en", "fecha", "error", "modo_prueba"} {
		if _, ok := j[k]; !ok {
			t.Fatalf("falta %q en %s", k, rec.Body.String())
		}
	}
}

func TestColaWorkerLentoNoPisaFilaReclamadaPorOtro(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	_ = cola.EncolarExamenes(context.Background(), "a")
	w := trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) {
		cola.mu.Lock() // mientras este worker envía, la fila pasó a otro reclamo
		cola.rec["a"] = "otro"
		cola.mu.Unlock()
		return "f", true, nil
	})
	w.paso(context.Background())
	if e := cola.estado("a"); e.Estado != "enviando" {
		t.Fatalf("un worker con reclamo vencido no debe cerrar la fila: %+v", e)
	}
}

func TestColaEstudioYaNoAdmisibleCancelaSinEnviar(t *testing.T) {
	wa := &waFalso{}
	c := controladorDestino(false, "", wa)
	c.estudioSeguridad = estudioFalso{adm: "no"}
	_, _, err := c.enviarExamenesCola(context.Background(), idCola, time.Now())
	if !esPermanenteExamenes(err) || categoriaExamenes(err) != "cancelado" || len(wa.envios) != 0 {
		t.Fatalf("err=%v envios=%d", err, len(wa.envios))
	}
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	_ = cola.EncolarExamenes(context.Background(), idCola)
	trabajadorDePrueba(cola, r, c.enviarExamenesCola).paso(context.Background())
	if e := cola.estado(idCola); e.Estado != "fallido" || e.Error != "cancelado" {
		t.Fatalf("%+v", e)
	}
}

func TestColaErrorGuardadoEsCategoriaSinDatos(t *testing.T) {
	casos := map[string]error{
		"telefono_invalido": notificaciones.ErrTelefonoInvalido,
		"meta_4xx":          &notificaciones.ErrRespuestaWhatsApp{Codigo: 400},
		"meta_5xx":          &notificaciones.ErrRespuestaWhatsApp{Codigo: 503},
		"red":               context.DeadlineExceeded,
		"sin_celular":       errSinCelular,
		"cancelado":         errCancelado,
		"interno":           errors.New("fallo con 573001112233"),
	}
	for quiere, err := range casos {
		if got := categoriaExamenes(err); got != quiere {
			t.Fatalf("%v: %q, se esperaba %q", err, got, quiere)
		}
	}
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	_ = cola.EncolarExamenes(context.Background(), "a")
	trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) {
		return "", false, errors.New("fallo con 573001112233")
	}).paso(context.Background())
	if e := cola.estado("a"); e.Error != "interno" {
		t.Fatalf("%+v", e)
	}
}

func TestColaReintentoManualDaUnSoloIntento(t *testing.T) {
	r := relojMediodia()
	cola := nuevaCola(r.ahora)
	cola.filas[idCola] = &almacen.EstadoColaExamenes{Estado: "fallido", Intentos: 5}
	c := &ControladorRRHH{colaExamenes: cola, estudioSeguridad: estudioFalso{adm: "si"}}
	c.sesionesVistas.guardar("rrhh", almacen.Usuario{ID: "u", Rol: almacen.RolRRHH})
	llamar := func() int {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.SetPathValue("id", idCola)
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "rrhh"})
		rec := httptest.NewRecorder()
		c.ManejarReintentarNotificacionExamenes(rec, req)
		return rec.Code
	}
	if a := llamar(); a != 200 || cola.estado(idCola).Intentos != almacen.MaxIntentosExamenes-1 {
		t.Fatalf("%d %+v", a, cola.estado(idCola))
	}
	trabajadorDePrueba(cola, r, func(context.Context, string, time.Time) (string, bool, error) {
		return "", false, &notificaciones.ErrRespuestaWhatsApp{Codigo: 500}
	}).paso(context.Background())
	if e := cola.estado(idCola); e.Estado != "fallido" {
		t.Fatalf("un solo intento nuevo: %+v", e)
	}
	// con el estudio ya en 'no' no se reintenta
	c.estudioSeguridad = estudioFalso{adm: "no"}
	cola.filas[idCola] = &almacen.EstadoColaExamenes{Estado: "fallido", Intentos: 5}
	if a := llamar(); a != 409 || cola.estado(idCola).Estado != "fallido" {
		t.Fatalf("%d %+v", a, cola.estado(idCola))
	}
}

func TestColaLoteDeReclamoEs5(t *testing.T) {
	if w := nuevoTrabajadorExamenes(&ControladorRRHH{}); w.lote != 5 {
		t.Fatalf("lote %d", w.lote)
	}
}

func TestColaReintentarSoloRRHHYFallido(t *testing.T) {
	cola := nuevaCola(time.Now)
	cola.filas[idCola] = &almacen.EstadoColaExamenes{Estado: "fallido", Intentos: 5}
	c := &ControladorRRHH{colaExamenes: cola}
	c.sesionesVistas.guardar("rrhh", almacen.Usuario{ID: "u", Rol: almacen.RolRRHH})
	c.sesionesVistas.guardar("pesv", almacen.Usuario{ID: "v", Rol: almacen.RolPESV})
	llamar := func(tok string) int {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.SetPathValue("id", idCola)
		if tok != "" {
			req.AddCookie(&http.Cookie{Name: cookieSesion, Value: tok})
		}
		rec := httptest.NewRecorder()
		c.ManejarReintentarNotificacionExamenes(rec, req)
		return rec.Code
	}
	if a, b := llamar(""), llamar("pesv"); a != 401 || b != 403 || cola.estado(idCola).Estado != "fallido" {
		t.Fatalf("%d %d", a, b)
	}
	if a := llamar("rrhh"); a != 200 || cola.estado(idCola).Estado != "pendiente" {
		t.Fatalf("%d %+v", a, cola.estado(idCola))
	}
	if a := llamar("rrhh"); a != 409 {
		t.Fatalf("segundo reintento %d", a)
	}
}
