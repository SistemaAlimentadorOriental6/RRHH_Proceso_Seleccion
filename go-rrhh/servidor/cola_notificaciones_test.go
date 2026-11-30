package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
	"go-rrhh/notificaciones"
)

var _ colaNotificacionesBase = (*almacen.Almacen)(nil) // si el almacén deja de cumplirla, la cadena no se activaría

// colaNotifFalsa imita la tabla: el reclamo es atómico bajo el mutex, igual que el UPDATE real.
type colaNotifFalsa struct {
	mu    sync.Mutex
	filas map[string]*filaNotif // clave id|tipo
	ahora func() time.Time
	n     int
	err   error // se devuelve en todas las operaciones (tabla ausente)
}

type filaNotif struct {
	almacen.EstadoNotificacion
	prox    time.Time
	creado  time.Time
	reclamo string
}

func nuevaColaNotif(ahora func() time.Time) *colaNotifFalsa {
	return &colaNotifFalsa{filas: map[string]*filaNotif{}, ahora: ahora}
}

func clave(id, tipo string) string { return id + "|" + tipo }

func (f *colaNotifFalsa) EncolarNotificacion(_ context.Context, id, tipo string, desde time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	// sincronizarColaNotificaciones fecha con el reloj real: se traduce al falso para no depender de la hora del día.
	if d := time.Until(desde); d.Abs() <= 2*time.Minute {
		desde = f.ahora().Add(d.Round(time.Second))
	}
	if r := f.filas[clave(id, tipo)]; r == nil {
		f.filas[clave(id, tipo)] = &filaNotif{EstadoNotificacion: almacen.EstadoNotificacion{Estado: "pendiente"}, prox: desde, creado: f.ahora()}
	} else if r.Estado == "fallido" && r.Error == "cancelado" {
		*r = filaNotif{EstadoNotificacion: almacen.EstadoNotificacion{Estado: "pendiente"}, prox: desde}
	}
	return nil
}
func (f *colaNotifFalsa) CancelarNotificacionesPendientes(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	for _, t := range almacen.TiposNotificacion {
		if r := f.filas[clave(id, t)]; r != nil && r.Estado == "pendiente" {
			delete(f.filas, clave(id, t))
		}
	}
	return nil
}
func (f *colaNotifFalsa) EncolarNotificacionesFaltantes(context.Context, time.Time) (int, error) {
	return 0, f.err
}
func (f *colaNotifFalsa) ReclamarNotificaciones(_ context.Context, limite int) ([]almacen.TrabajoNotificacion, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	var res []almacen.TrabajoNotificacion
	for k, r := range f.filas {
		if len(res) < limite && r.Estado == "pendiente" && !r.prox.After(f.ahora()) {
			f.n++
			r.Estado, r.reclamo = "enviando", "m"+string(rune('0'+f.n%10))+k
			id, tipo, _ := strings.Cut(k, "|")
			res = append(res, almacen.TrabajoNotificacion{PostulacionID: id, Tipo: tipo, Intentos: r.Intentos, CreadoEn: r.creado, Reclamo: r.reclamo})
		}
	}
	return res, nil
}

// propia: solo quien tiene la marca del reclamo puede cerrar la fila.
func (f *colaNotifFalsa) propia(t almacen.TrabajoNotificacion) *filaNotif {
	if r := f.filas[clave(t.PostulacionID, t.Tipo)]; r != nil && r.Estado == "enviando" && r.reclamo == t.Reclamo {
		return r
	}
	return nil
}
func (f *colaNotifFalsa) ConfirmarNotificacion(_ context.Context, t almacen.TrabajoNotificacion, fecha, hora string, prueba bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.propia(t); r != nil {
		now := f.ahora()
		r.EstadoNotificacion = almacen.EstadoNotificacion{Estado: "enviado", Intentos: t.Intentos, Fecha: fecha, Hora: hora, ModoPrueba: prueba, EnviadoEn: &now}
	}
	return nil
}
func (f *colaNotifFalsa) ReprogramarNotificacion(_ context.Context, t almacen.TrabajoNotificacion, intentos int, prox time.Time, motivo string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.propia(t); r != nil {
		r.EstadoNotificacion = almacen.EstadoNotificacion{Estado: "pendiente", Intentos: intentos, Error: motivo}
		r.prox = prox
	}
	return nil
}
func (f *colaNotifFalsa) FallarNotificacion(_ context.Context, t almacen.TrabajoNotificacion, intentos int, motivo string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.propia(t); r != nil {
		r.EstadoNotificacion = almacen.EstadoNotificacion{Estado: "fallido", Intentos: intentos, Error: motivo}
	}
	return nil
}
func (f *colaNotifFalsa) EstadosNotificaciones(_ context.Context, id string) (map[string]almacen.EstadoNotificacion, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	res := map[string]almacen.EstadoNotificacion{}
	for _, t := range almacen.TiposNotificacion {
		res[t] = almacen.EstadoNotificacion{Estado: "sin_cola"}
		if r := f.filas[clave(id, t)]; r != nil {
			res[t] = r.EstadoNotificacion
		}
	}
	return res, nil
}
func (f *colaNotifFalsa) ReintentarNotificacion(_ context.Context, id, tipo string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.filas[clave(id, tipo)]; r != nil && r.Estado == "fallido" {
		r.EstadoNotificacion = almacen.EstadoNotificacion{Estado: "pendiente", Intentos: almacen.MaxIntentosNotificaciones - 1}
		r.prox = f.ahora()
		return true, nil
	}
	return false, nil
}
func (f *colaNotifFalsa) estado(id, tipo string) almacen.EstadoNotificacion {
	e, _ := f.EstadosNotificaciones(context.Background(), id)
	return e[tipo]
}
func (f *colaNotifFalsa) proximo(id, tipo string) time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.filas[clave(id, tipo)].prox
}

type sstFalso struct {
	mu        sync.Mutex
	acp       string
	guardadas map[string]bool // escritura única, como la base: la segunda da ErrYaRegistrado
}

func (s *sstFalso) fijar(a string) { s.mu.Lock(); s.acp = a; s.mu.Unlock() }
func (s *sstFalso) ValidacionSSTDe(context.Context, string) (almacen.ValidacionSST, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return almacen.ValidacionSST{Aceptado: s.acp}, nil
}
func (s *sstFalso) GuardarValidacionSST(_ context.Context, _, id, acp, obs, _ string) (almacen.ValidacionSST, error) {
	s.mu.Lock()
	if s.guardadas[id] {
		s.mu.Unlock()
		return almacen.ValidacionSST{}, almacen.ErrYaRegistrado
	}
	if s.guardadas == nil {
		s.guardadas = map[string]bool{}
	}
	s.guardadas[id] = true
	s.mu.Unlock()
	s.fijar(acp)
	return almacen.ValidacionSST{PostulacionID: id, Aceptado: acp, Observaciones: obs}, nil
}

type agendaFalsa struct {
	agendaBase
	dia    almacen.DiaAgenda
	err    error
	desdes []string
}

func (a *agendaFalsa) SiguienteDiaContrato(_ context.Context, desde string) (almacen.DiaAgenda, error) {
	a.desdes = append(a.desdes, desde)
	return a.dia, a.err
}

type citadosFalsos struct {
	citadosContratoBase
	reg []string
}

func (c *citadosFalsos) RegistrarCitacionContrato(_ context.Context, id, fecha, hora string) error {
	c.reg = append(c.reg, id+" "+fecha+" "+hora)
	return nil
}

type escenarioNotif struct {
	c      *ControladorRRHH
	cola   *colaNotifFalsa
	wa     *waFalso
	sst    *sstFalso
	agenda *agendaFalsa
	cit    *citadosFalsos
	r      *relojFalso
	w      *trabajadorCola
}

func montarNotif(persona bool, tel string) *escenarioNotif {
	r := relojMediodia() // miércoles 25-nov-2026 10:00 Colombia
	e := &escenarioNotif{r: r, cola: nuevaColaNotif(r.ahora), wa: &waFalso{}, sst: &sstFalso{acp: "si"}, cit: &citadosFalsos{},
		agenda: &agendaFalsa{dia: almacen.DiaAgenda{Fecha: "2026-11-30", Habilitado: true, Hora: "14:30"}}}
	e.c = &ControladorRRHH{cfg: &configuracion.Configuracion{NotificacionExamenesAPersona: persona}, trabajos: trabajosExamenFalsos{},
		contactos: contactosFalsos{tel}, whatsapp: e.wa, colaNotif: e.cola, validacionSST: e.sst, agenda: e.agenda, citadosContrato: e.cit}
	e.w = &trabajadorCola{
		trabajadorExamenes: &trabajadorExamenes{zona: zonaColombia(), ahora: r.ahora, esperar: r.esperar, concurrencia: 1, lote: 10, cadaBarrido: time.Hour},
		cola:               e.cola,
		hayAgenda:          e.c.hayDiaAgenda,
		enviar:             map[string]func(context.Context, string, time.Time) (string, string, bool, error){almacen.NotifDocumentos: e.c.enviarDocumentosCola, almacen.NotifFirma: e.c.enviarFirmaCola},
	}
	return e
}

func TestNotifEncolaAlSiYCancelaConNo(t *testing.T) {
	e := montarNotif(false, "")
	ctx := context.Background()
	e.c.sincronizarColaNotificaciones(ctx, idCola, "si")
	if e.cola.estado(idCola, almacen.NotifDocumentos).Estado != "pendiente" || e.cola.estado(idCola, almacen.NotifFirma).Estado != "sin_cola" {
		t.Fatalf("%+v", e.cola.filas)
	}
	e.c.sincronizarColaNotificaciones(ctx, idCola, "no")
	if e.cola.estado(idCola, almacen.NotifDocumentos).Estado != "sin_cola" {
		t.Fatal("el 'no' debe cancelar lo pendiente")
	}
	// Lo ya enviado no se toca.
	e.cola.filas[clave(idCola, almacen.NotifDocumentos)] = &filaNotif{EstadoNotificacion: almacen.EstadoNotificacion{Estado: "enviado"}}
	e.c.sincronizarColaNotificaciones(ctx, idCola, "no")
	if e.cola.estado(idCola, almacen.NotifDocumentos).Estado != "enviado" {
		t.Fatal("no debe cancelar lo enviado")
	}
}

func TestNotifGuardarSSTEncolaYNoFallaSiLaColaFalla(t *testing.T) {
	e := montarNotif(false, "")
	e.c.sesionesVistas.guardar("tok", almacen.Usuario{ID: "u", Rol: almacen.RolSST})
	e.sst.fijar("") // aún sin registrar
	guardar := func(id, acp string) int {
		conSoporteSST(e.c)
		e.c.trabajos = trabajosConCedula{} // la cédula da la carpeta del PDF
		lector, tipo := cuerpoPeticion(`{"aceptado":"` + acp + `","observaciones":"x"}`)
		req := httptest.NewRequest(http.MethodPut, "/", lector)
		req.Header.Set("Content-Type", tipo)
		req.SetPathValue("id", id)
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "tok"})
		rec := httptest.NewRecorder()
		e.c.ManejarGuardarValidacionSST(rec, req)
		return rec.Code
	}
	if guardar(idCola, "si") != 200 || e.cola.estado(idCola, almacen.NotifDocumentos).Estado != "pendiente" {
		t.Fatalf("no encoló: %+v", e.cola.filas)
	}
	// Escritura única: el segundo guardado es 409 y no toca la cola (el cambio a 'no' ya no existe).
	if guardar(idCola, "no") != 409 || e.cola.estado(idCola, almacen.NotifDocumentos).Estado != "pendiente" {
		t.Fatal("el segundo guardado debe ser 409 sin tocar la cola")
	}
	e.cola.err = almacen.ErrColaNotificacionesPendiente // migración 038 sin aplicar
	e.sst.fijar("")
	if guardar("otra-persona", "si") != 200 {
		t.Fatal("el guardado SST no debe fallar sin la tabla")
	}
}

func TestNotifCadenaDocumentosLuegoFirmaYCalendario(t *testing.T) {
	e := montarNotif(false, "")
	ctx := context.Background()
	e.c.sincronizarColaNotificaciones(ctx, idCola, "si")
	e.w.paso(ctx)
	if got := e.cola.estado(idCola, almacen.NotifDocumentos); got.Estado != "enviado" || !got.ModoPrueba {
		t.Fatalf("documentos: %+v", got)
	}
	if len(e.wa.envios) != 1 || e.wa.envios[0].Plantilla != plantillaCargarDocumentos || e.wa.envios[0].SufijoBotonURL != "?usuario="+idCola ||
		e.wa.envios[0].Destino != destinoPruebaExamenes || e.wa.envios[0].ImagenEncabezado != imagenDocumentos {
		t.Fatalf("envíos: %+v", e.wa.envios)
	}
	envio := e.cola.estado(idCola, almacen.NotifDocumentos).EnviadoEn
	if e.cola.estado(idCola, almacen.NotifFirma).Estado != "pendiente" || e.cola.proximo(idCola, almacen.NotifFirma).Sub(*envio) < almacen.SeparacionFirma {
		t.Fatalf("la firma debe quedar pendiente >= 1 min después: %+v", e.cola.filas[clave(idCola, almacen.NotifFirma)])
	}
	e.w.paso(ctx) // aún no es su turno
	if len(e.wa.envios) != 1 {
		t.Fatal("la firma no debe salir antes de 1 minuto")
	}
	e.r.avanzar(almacen.SeparacionFirma)
	e.w.paso(ctx)
	if len(e.wa.envios) != 2 || e.wa.envios[1].Plantilla != plantillaFirmarContrato {
		t.Fatalf("envíos: %+v", e.wa.envios)
	}
	m := e.wa.envios[1].Variables
	if m["nombre_candidato"] != "Ana Pérez" || m["fecha_firmar_contrao"] != "Lunes 30 de Noviembre del 2026" || m["hora_firmar_contrato"] != "02:30PM" {
		t.Fatalf("variables: %+v", m)
	}
	if e.agenda.desdes[0] != "2026-11-26" { // siempre desde mañana
		t.Fatalf("desde %v", e.agenda.desdes)
	}
	if len(e.cit.reg) != 1 || e.cit.reg[0] != idCola+" 2026-11-30 14:30" {
		t.Fatalf("calendario: %v", e.cit.reg)
	}
	if got := e.cola.estado(idCola, almacen.NotifFirma); got.Estado != "enviado" || got.Fecha == "" || got.Hora != "02:30PM" {
		t.Fatalf("firma: %+v", got)
	}
}

func TestNotifDocumentosFallidoNoEncolaFirma(t *testing.T) {
	e := montarNotif(true, "") // destino real y sin celular: fallo permanente
	e.c.sincronizarColaNotificaciones(context.Background(), idCola, "si")
	e.w.paso(context.Background())
	if got := e.cola.estado(idCola, almacen.NotifDocumentos); got.Estado != "fallido" || got.Error != "sin_celular" {
		t.Fatalf("%+v", got)
	}
	if e.cola.estado(idCola, almacen.NotifFirma).Estado != "sin_cola" || len(e.wa.envios) != 0 {
		t.Fatal("no debe encolarse ni enviarse la firma")
	}
}

func TestNotifSSTEnNoAntesDeEnviarCancelaSinEnviar(t *testing.T) {
	e := montarNotif(false, "")
	e.c.sincronizarColaNotificaciones(context.Background(), idCola, "si")
	e.sst.fijar("no") // cambió mientras esperaba el turno
	e.w.paso(context.Background())
	if got := e.cola.estado(idCola, almacen.NotifDocumentos); got.Estado != "fallido" || got.Error != "cancelado" || len(e.wa.envios) != 0 {
		t.Fatalf("%+v envíos=%d", got, len(e.wa.envios))
	}
	// Si la validación vuelve a 'si', se reactiva.
	e.sst.fijar("si")
	e.c.sincronizarColaNotificaciones(context.Background(), idCola, "si")
	if e.cola.estado(idCola, almacen.NotifDocumentos).Estado != "pendiente" {
		t.Fatal("debe reactivarse la cancelada")
	}
}

func TestNotifFirmaSinDocumentosEnviadosNoSale(t *testing.T) {
	e := montarNotif(false, "")
	_ = e.cola.EncolarNotificacion(context.Background(), idCola, almacen.NotifFirma, e.r.ahora())
	e.w.paso(context.Background())
	if got := e.cola.estado(idCola, almacen.NotifFirma); got.Estado != "fallido" || got.Error != "cancelado" || len(e.wa.envios) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestNotifSinDiaDeAgendaReprogramaSinGastarIntento(t *testing.T) {
	e := montarNotif(false, "")
	ctx := context.Background()
	e.agenda.err = almacen.ErrSinDiaContrato
	e.c.sincronizarColaNotificaciones(ctx, idCola, "si")
	e.w.paso(ctx)
	e.r.avanzar(almacen.SeparacionFirma)
	for i := 0; i < 5; i++ { // varias rondas dentro de la ventana: jamás queda fallida ni gasta intentos
		e.w.paso(ctx)
		if got := e.cola.estado(idCola, almacen.NotifFirma); got.Estado != "pendiente" || got.Intentos != 0 || got.Error != "sin_dia_agenda" {
			t.Fatalf("ronda %d: %+v", i, got)
		}
		e.r.avanzar(esperaSinDiaAgenda)
	}
	if len(e.wa.envios) != 1 || len(e.cit.reg) != 0 {
		t.Fatalf("solo debe haber salido documentos: %d envíos, calendario %v", len(e.wa.envios), e.cit.reg)
	}
	// Se habilita un día: sale y la fecha se calcula en ese momento.
	e.agenda.err = nil
	e.w.paso(ctx)
	if got := e.cola.estado(idCola, almacen.NotifFirma); got.Estado != "enviado" || len(e.cit.reg) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestNotifVariosWorkersNoDuplican(t *testing.T) {
	e := montarNotif(false, "")
	for i := 0; i < 40; i++ {
		_ = e.cola.EncolarNotificacion(context.Background(), string(rune('A'+i/26))+string(rune('a'+i%26)), almacen.NotifDocumentos, e.r.ahora())
	}
	var mu sync.Mutex
	vistos := map[string]int{}
	enviar := func(_ context.Context, id string, _ time.Time) (string, string, bool, error) {
		mu.Lock()
		vistos[id]++
		mu.Unlock()
		return "", "", true, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		w := *e.w
		w.trabajadorExamenes = &trabajadorExamenes{zona: zonaColombia(), ahora: e.r.ahora, esperar: e.r.esperar, concurrencia: 2, lote: 10, cadaBarrido: time.Hour}
		w.enviar = map[string]func(context.Context, string, time.Time) (string, string, bool, error){almacen.NotifDocumentos: enviar, almacen.NotifFirma: enviar}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				w.paso(context.Background())
			}
		}()
	}
	wg.Wait()
	if len(vistos) != 40 {
		t.Fatalf("enviados %d de 40", len(vistos))
	}
	for id, n := range vistos {
		if n != 1 {
			t.Fatalf("%s enviado %d veces", id, n)
		}
	}
}

func TestNotifDestinoRealYSinCelular(t *testing.T) {
	e := montarNotif(true, "300 111 2233")
	e.c.sincronizarColaNotificaciones(context.Background(), idCola, "si")
	e.w.paso(context.Background())
	e.r.avanzar(almacen.SeparacionFirma)
	e.w.paso(context.Background())
	if len(e.wa.envios) != 2 || e.wa.envios[0].Destino != "573001112233" || e.wa.envios[1].Destino != "573001112233" || e.cola.estado(idCola, almacen.NotifFirma).ModoPrueba {
		t.Fatalf("%+v", e.wa.envios)
	}
	// Firma sin celular: fallo permanente y nunca cae al número de pruebas.
	e2 := montarNotif(true, "")
	e2.cola.filas[clave(idCola, almacen.NotifDocumentos)] = &filaNotif{EstadoNotificacion: almacen.EstadoNotificacion{Estado: "enviado"}}
	_ = e2.cola.EncolarNotificacion(context.Background(), idCola, almacen.NotifFirma, e2.r.ahora())
	e2.w.paso(context.Background())
	if got := e2.cola.estado(idCola, almacen.NotifFirma); got.Estado != "fallido" || got.Error != "sin_celular" || len(e2.wa.envios) != 0 || len(e2.cit.reg) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestNotifErrorGuardadoEsCategoriaSinDatos(t *testing.T) {
	e := montarNotif(false, "")
	e.c.whatsapp = &waError{err: errors.New("fallo con 573001112233")}
	e.w.enviar[almacen.NotifDocumentos] = e.c.enviarDocumentosCola
	e.c.sincronizarColaNotificaciones(context.Background(), idCola, "si")
	e.w.paso(context.Background())
	if got := e.cola.estado(idCola, almacen.NotifDocumentos); got.Estado != "pendiente" || got.Intentos != 1 || got.Error != "interno" || strings.Contains(got.Error, "5730") {
		t.Fatalf("%+v", got)
	}
}

type waError struct{ err error }

func (w *waError) Enviar(context.Context, notificaciones.Mensaje) error { return w.err }

func TestNotifTablaAusenteDegrada(t *testing.T) {
	e := montarNotif(false, "")
	e.cola.err = almacen.ErrColaNotificacionesPendiente
	if d := e.w.paso(context.Background()); d < time.Minute {
		t.Fatalf("debe esperar, d=%v", d)
	}
	e.c.sincronizarColaNotificaciones(context.Background(), "a", "si") // no entra en pánico
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", idCola)
	rec := httptest.NewRecorder()
	e.c.ManejarEstadoNotificacionesCola(rec, req)
	if rec.Code != 200 || strings.Count(rec.Body.String(), `"sin_cola"`) != 2 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestNotifEnviosManualesNoSeAnotanEnLaCola(t *testing.T) {
	e := montarNotif(false, "")
	for _, h := range []func(http.ResponseWriter, *http.Request){e.c.ManejarSolicitarDocumentos, e.c.ManejarNotificarFirmaContrato} {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.SetPathValue("id", idCola)
		e.c.cfg.WhatsAppURL = "http://wa"
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	if len(e.cola.filas) != 0 || len(e.wa.envios) != 2 {
		t.Fatalf("filas=%d envíos=%d", len(e.cola.filas), len(e.wa.envios))
	}
}

func TestNotifHTTPEstadoContrato(t *testing.T) {
	e := montarNotif(false, "")
	e.c.sincronizarColaNotificaciones(context.Background(), idCola, "si")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetPathValue("id", "no-es-uuid")
	rec := httptest.NewRecorder()
	e.c.ManejarEstadoNotificacionesCola(rec, req)
	if rec.Code != 400 {
		t.Fatalf("id inválido: %d", rec.Code)
	}
	req.SetPathValue("id", idCola)
	rec = httptest.NewRecorder()
	e.c.ManejarEstadoNotificacionesCola(rec, req)
	var got map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	for _, tipo := range []string{"solicitar_documentos", "firma_contrato"} {
		for _, k := range []string{"estado", "intentos", "enviado_en", "fecha", "hora", "error", "modo_prueba"} {
			if _, ok := got[tipo][k]; !ok {
				t.Fatalf("falta %s.%s en %s", tipo, k, rec.Body.String())
			}
		}
	}
	if got["solicitar_documentos"]["estado"] != "pendiente" || got["firma_contrato"]["estado"] != "sin_cola" || got["firma_contrato"]["enviado_en"] != nil {
		t.Fatalf("%s", rec.Body.String())
	}
}

func TestNotifHTTPReintentar(t *testing.T) {
	e := montarNotif(false, "")
	e.c.sesionesVistas.guardar("rrhh", almacen.Usuario{ID: "u", Rol: almacen.RolRRHH})
	e.c.sesionesVistas.guardar("pesv", almacen.Usuario{ID: "v", Rol: almacen.RolPESV})
	llamar := func(tok, tipo string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.SetPathValue("id", idCola)
		req.SetPathValue("tipo", tipo)
		if tok != "" {
			req.AddCookie(&http.Cookie{Name: cookieSesion, Value: tok})
		}
		rec := httptest.NewRecorder()
		e.c.ManejarReintentarNotificacionCola(rec, req)
		return rec.Code, rec.Body.String()
	}
	e.cola.filas[clave(idCola, almacen.NotifDocumentos)] = &filaNotif{EstadoNotificacion: almacen.EstadoNotificacion{Estado: "fallido", Intentos: 5, Error: "red"}}
	d := almacen.NotifDocumentos
	if a, _ := llamar("", d); a != 401 {
		t.Fatalf("sin sesión %d", a)
	}
	if a, _ := llamar("pesv", d); a != 403 {
		t.Fatalf("PESV %d", a)
	}
	if a, _ := llamar("rrhh", "otro"); a != 400 {
		t.Fatalf("tipo inválido %d", a)
	}
	e.sst.fijar("no")
	if a, _ := llamar("rrhh", d); a != 409 || e.cola.estado(idCola, d).Estado != "fallido" {
		t.Fatalf("SST en no debe dar 409: %d", a)
	}
	e.sst.fijar("si")
	if a, _ := llamar("rrhh", almacen.NotifFirma); a != 409 { // documentos aún no enviado
		t.Fatalf("firma sin documentos enviados %d", a)
	}
	a, cuerpo := llamar("rrhh", d)
	if a != 200 || e.cola.estado(idCola, d).Estado != "pendiente" || e.cola.estado(idCola, d).Intentos != almacen.MaxIntentosNotificaciones-1 ||
		!strings.Contains(cuerpo, `"solicitar_documentos"`) || !strings.Contains(cuerpo, `"firma_contrato"`) {
		t.Fatalf("%d %s", a, cuerpo)
	}
	if a, _ := llamar("rrhh", d); a != 409 { // ya no está fallido
		t.Fatalf("segundo reintento %d", a)
	}
}

func TestNotifMigracion038(t *testing.T) {
	b, err := os.ReadFile("../almacen/migraciones/038_cola_notificaciones.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"PRIMARY KEY (postulacion_id, tipo)", "tipo IN ('solicitar_documentos', 'firma_contrato')", "ON DELETE CASCADE",
		"CREATE INDEX IF NOT EXISTS ix_validaciones_sst_aceptado ON validaciones_sst (aceptado, actualizado_en)"} {
		if !strings.Contains(string(b), s) {
			t.Fatalf("falta %q", s)
		}
	}
}

func TestNotifSinDiaTopeDe7DiasQuedaFallida(t *testing.T) {
	e := montarNotif(false, "")
	ctx := context.Background()
	e.agenda.err = almacen.ErrSinDiaContrato
	e.c.sincronizarColaNotificaciones(ctx, idCola, "si")
	e.w.paso(ctx)
	e.r.avanzar(almacen.SeparacionFirma)
	e.w.paso(ctx)
	if got := e.cola.estado(idCola, almacen.NotifFirma); got.Estado != "pendiente" || got.Error != "sin_dia_agenda" {
		t.Fatalf("antes del tope: %+v", got)
	}
	e.r.avanzar(maxEsperaSinDiaAgenda)
	e.w.paso(ctx)
	if got := e.cola.estado(idCola, almacen.NotifFirma); got.Estado != "fallido" || got.Error != "sin_dia_agenda" || got.Intentos != 0 {
		t.Fatalf("tras 7 días: %+v", got)
	}
}

func TestNotifSinDiaNoGastaElTurnoDeRitmo(t *testing.T) {
	e := montarNotif(false, "")
	ctx := context.Background()
	e.agenda.err = almacen.ErrSinDiaContrato
	e.w.ritmo = time.Hour // si espaciara, el reloj falso registraría una espera
	e.c.sincronizarColaNotificaciones(ctx, idCola, "si")
	e.w.paso(ctx)
	e.r.avanzar(almacen.SeparacionFirma)
	antes := len(e.r.esperas)
	e.w.paso(ctx)
	if len(e.r.esperas) != antes || e.cola.estado(idCola, almacen.NotifFirma).Error != "sin_dia_agenda" {
		t.Fatalf("esperas %d -> %d", antes, len(e.r.esperas))
	}
}

func TestNotifSSTSiReencolaFirmaCanceladaSiDocumentosYaSalieron(t *testing.T) {
	e := montarNotif(false, "")
	ctx := context.Background()
	e.cola.filas[clave(idCola, almacen.NotifDocumentos)] = &filaNotif{EstadoNotificacion: almacen.EstadoNotificacion{Estado: "enviado"}}
	e.cola.filas[clave(idCola, almacen.NotifFirma)] = &filaNotif{EstadoNotificacion: almacen.EstadoNotificacion{Estado: "fallido", Error: "cancelado"}}
	e.c.sincronizarColaNotificaciones(ctx, idCola, "si")
	if got := e.cola.estado(idCola, almacen.NotifFirma); got.Estado != "pendiente" {
		t.Fatalf("la firma cancelada debe revivir: %+v", got)
	}
	// Sin documentos enviados no se adelanta la firma.
	e2 := montarNotif(false, "")
	e2.c.sincronizarColaNotificaciones(ctx, idCola, "si")
	if e2.cola.estado(idCola, almacen.NotifFirma).Estado != "sin_cola" {
		t.Fatal("la firma nunca antes de documentos enviados")
	}
}

type colaBarridoRota struct {
	*colaNotifFalsa
	llamadas int
}

func (c *colaBarridoRota) EncolarNotificacionesFaltantes(context.Context, time.Time) (int, error) {
	c.llamadas++
	return 0, errors.New("Error 1146: Table 'x.citaciones_contrato' doesn't exist")
}

func TestNotifBarridoRotoNoApagaElEnvio(t *testing.T) {
	e := montarNotif(false, "")
	rota := &colaBarridoRota{colaNotifFalsa: e.cola}
	e.w.cola = rota
	e.w.cadaBarrido = time.Minute
	e.c.sincronizarColaNotificaciones(context.Background(), idCola, "si")
	d := e.w.paso(context.Background())
	if rota.llamadas != 1 || e.cola.estado(idCola, almacen.NotifDocumentos).Estado != "enviado" || d > time.Minute {
		t.Fatalf("llamadas=%d estado=%+v d=%v", rota.llamadas, e.cola.estado(idCola, almacen.NotifDocumentos), d)
	}
	e.r.avanzar(2 * time.Minute)
	e.w.paso(context.Background()) // sigue sin apagar la cola y el aviso ya se dio una vez
	if !e.w.avisadoBarrido {
		t.Fatal("debe haberse avisado una sola vez")
	}
}

func TestNotifRitmoCompartidoConExamenes(t *testing.T) {
	c := &ControladorRRHH{colaNotif: nuevaColaNotif(time.Now)}
	if c.trabajadorRitmo() != c.trabajadorRitmo() || nuevoTrabajadorCola(c).trabajadorExamenes != c.trabajadorRitmo() {
		t.Fatal("las dos colas deben compartir la misma instancia (muRitmo)")
	}
}
