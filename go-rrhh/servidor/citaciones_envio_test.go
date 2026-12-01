package servidor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
	"go-rrhh/modelos"
	"go-rrhh/notificaciones"
)

// controladorCitas arma un controlador con base y WhatsApp falsos: no envía nada real.
func controladorCitas(falsas *citacionesFalsas, notif *whatsappFalso) *ControladorRRHH {
	return &ControladorRRHH{base: context.Background(), citaciones: falsas, whatsapp: notif, cfg: &configuracion.Configuracion{
		CitacionDestinoPrueba: "573002473899", WhatsAppURL: "x",
	}}
}

func pedirCitacion(manejar http.HandlerFunc, metodo string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, "/", nil)
	req.SetPathValue("id", idCitacion)
	rr := httptest.NewRecorder()
	manejar(rr, req)
	return rr
}

func TestEnvioEnEsperaNoEnviaNiGastaIntentos(t *testing.T) {
	for _, bloqueo := range []error{almacen.ErrSinAgenda, almacen.ErrSinCelular, almacen.ErrNoPreseleccionada, almacen.ErrCitacionNoPendiente} {
		falsas, notif := &citacionesFalsas{errPreparar: bloqueo}, &whatsappFalso{}
		_, err := controladorCitas(falsas, notif).entregarInvitacion(context.Background(), almacen.Citacion{ID: idCitacion, PostulacionID: "p-1"})
		if !errors.Is(err, bloqueo) || len(notif.enviados) != 0 || len(falsas.marcas) != 0 {
			t.Errorf("%v: err=%v enviados=%v marcas=%v", bloqueo, err, notif.enviados, falsas.marcas)
		}
	}
}

func TestEnvioUsaLaFechaRevalidada(t *testing.T) {
	falsas := &citacionesFalsas{preparada: almacen.Citacion{ID: idCitacion, PostulacionID: "p-1", Fecha: "2026-11-20", Hora: "14:00"}}
	notif := &whatsappFalso{}
	vieja := almacen.Citacion{ID: idCitacion, PostulacionID: "p-1", Fecha: "2026-11-12", Hora: "10:00"}
	if _, err := controladorCitas(falsas, notif).entregarInvitacion(context.Background(), vieja); err != nil {
		t.Fatal(err)
	}
	if got := notif.enviados[0].Variables["fecha_asistencia"]; got != "20 de noviembre de 2026" {
		t.Errorf("envió la fecha vieja: %q", got)
	}
}

type trabajosCitaFalsos struct{ trabajosBase }

func (trabajosCitaFalsos) CandidatoPorPostulacion(context.Context, string) (modelos.OfertaLaboral, *modelos.Candidato, error) {
	return modelos.OfertaLaboral{}, &modelos.Candidato{Nombre: "Persona Real", Cedula: "1"}, nil
}

func TestSoloPruebaRigeIgualManualYReintento(t *testing.T) {
	falsas, notif := &citacionesFalsas{}, &whatsappFalso{}
	c := controladorCitas(falsas, notif)
	c.cfg.SolicitudSoloPrueba, c.trabajos = true, trabajosCitaFalsos{}
	c.cfg.CitacionDestinoPrueba = "" // sin número de prueba el mensaje le llegaría a la persona

	if rr := pedirCitacion(c.ManejarCitarPostulacion, "POST"); rr.Code != http.StatusConflict {
		t.Errorf("citación manual: %d %s", rr.Code, rr.Body)
	}
	if _, err := c.entregarInvitacion(context.Background(), almacen.Citacion{ID: idCitacion, PostulacionID: "p-1"}); err == nil {
		t.Error("un reintento tampoco debe salir")
	}
	if falsas.creadas != 0 || len(notif.enviados) != 0 {
		t.Errorf("creadas=%d enviados=%d", falsas.creadas, len(notif.enviados))
	}
}

// Con número de prueba no hay riesgo de escribirle a la persona: se puede citar a cualquiera.
func TestSoloPruebaConNumeroDePruebaPermiteEnviarAEseNumero(t *testing.T) {
	notif := &whatsappFalso{}
	c := controladorCitas(&citacionesFalsas{}, notif)
	c.cfg.SolicitudSoloPrueba, c.trabajos = true, trabajosCitaFalsos{}

	if rr := pedirCitacion(c.ManejarCitarPostulacion, "POST"); rr.Code != http.StatusOK {
		t.Fatalf("citación manual: %d %s", rr.Code, rr.Body)
	}
	if len(notif.enviados) != 1 || notif.enviados[0].Destino != "573002473899" {
		t.Errorf("enviados = %v", notif.enviados)
	}
}

func TestCitarAManoBloqueadaResponde409ConMotivo(t *testing.T) {
	for nombre, falsas := range map[string]*citacionesFalsas{
		"al crear":        {errCrear: almacen.ErrSinAgenda},
		"antes de enviar": {errPreparar: almacen.ErrSinAgenda},
	} {
		notif := &whatsappFalso{}
		rr := pedirCitacion(controladorCitas(falsas, notif).ManejarCitarPostulacion, "POST")
		if rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), `"motivoBloqueo":"`+almacen.ErrSinAgenda.Error()+`"`) || len(notif.enviados) != 0 {
			t.Errorf("%s: %d %s", nombre, rr.Code, rr.Body)
		}
	}
}

// El trabajador puede tomar la citación recién creada antes que la petición manual: no es un fallo.
func TestCitarAManoCuandoElTrabajadorYaLaTomo(t *testing.T) {
	notif := &whatsappFalso{}
	rr := pedirCitacion(controladorCitas(&citacionesFalsas{errPreparar: almacen.ErrCitacionNoPendiente}, notif).ManejarCitarPostulacion, "POST")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), almacen.CitPendienteEnvio) || len(notif.enviados) != 0 {
		t.Errorf("%d %s", rr.Code, rr.Body)
	}
}

func TestEstadoCitacionExponeElMotivoDeBloqueo(t *testing.T) {
	for _, c := range []struct {
		nombre    string
		guardada  *almacen.Citacion
		bloqueo   error
		codigo    int
		conMotivo bool
	}{
		{"sin citación y bloqueada", nil, almacen.ErrSinAgenda, http.StatusNotFound, true},
		{"sin citación ni bloqueo", nil, nil, http.StatusNotFound, false},
		{"error técnico al revisar: no se filtra", nil, errors.New("fallo interno"), http.StatusNotFound, false},
		{"pendiente y bloqueada", &almacen.Citacion{Estado: almacen.CitPendienteEnvio}, almacen.ErrSinAgenda, http.StatusOK, true},
		{"confirmada: no aplica", &almacen.Citacion{Estado: almacen.CitConfirmada}, almacen.ErrSinAgenda, http.StatusOK, false},
	} {
		falsas := &citacionesFalsas{guardada: c.guardada, bloqueo: c.bloqueo}
		rr := pedirCitacion(controladorCitas(falsas, &whatsappFalso{}).ManejarEstadoCitacion, "GET")
		if rr.Code != c.codigo || strings.Contains(rr.Body.String(), "motivoBloqueo") != c.conMotivo || strings.Contains(rr.Body.String(), "fallo interno") {
			t.Errorf("%s: %d %s", c.nombre, rr.Code, rr.Body)
		}
		if c.guardada == nil {
			req := httptest.NewRequest(http.MethodGet, "/?vista=estado", nil)
			req.SetPathValue("id", idCitacion)
			estado := httptest.NewRecorder()
			controladorCitas(falsas, &whatsappFalso{}).ManejarEstadoCitacion(estado, req)
			if estado.Code != http.StatusOK || !strings.Contains(estado.Body.String(), `"estado":"sin_citacion"`) ||
				strings.Contains(estado.Body.String(), "motivoBloqueo") != c.conMotivo {
				t.Errorf("vista de estado (%s): %d %s", c.nombre, estado.Code, estado.Body)
			}
		}
	}
}

// El destino de prueba sin indicativo se guarda como lo trae Meta: si no, la respuesta no ubica la citación.
func TestDestinoPruebaConIndicativo(t *testing.T) {
	c := controladorCitas(&citacionesFalsas{}, &whatsappFalso{})
	c.cfg.CitacionDestinoPrueba = "300 247 3899"
	if d, err := c.destinoCitacion(context.Background(), "p-1"); err != nil || d != "573002473899" {
		t.Errorf("destino = %q, %v", d, err)
	}
}

func TestAhoraEnColombia(t *testing.T) {
	if _, offset := ahoraColombia().Zone(); offset != -5*3600 {
		t.Errorf("offset = %d", offset)
	}
}

func TestCitarAManoClasificaElFallo(t *testing.T) {
	for _, c := range []struct {
		nombre   string
		falsas   *citacionesFalsas
		errWA    error
		codigo   int
		contiene string
	}{
		{"fallo de base al reservar: no es WhatsApp", &citacionesFalsas{errPreparar: errors.New("deadlock")}, nil, http.StatusInternalServerError, "preparar el envío"},
		{"falta la migración", &citacionesFalsas{errPreparar: almacen.ErrCitacionPendiente}, nil, http.StatusServiceUnavailable, "012"},
		{"WhatsApp falla", &citacionesFalsas{}, errors.New("Meta caída"), http.StatusBadGateway, "WhatsApp"},
		{"ya cambió: informa el estado guardado", &citacionesFalsas{errPreparar: almacen.ErrCitacionNoPendiente,
			guardada: &almacen.Citacion{ID: idCitacion, Estado: almacen.CitErrorEnvio}}, nil, http.StatusOK, almacen.CitErrorEnvio},
	} {
		notif := &whatsappFalso{err: c.errWA}
		rr := pedirCitacion(controladorCitas(c.falsas, notif).ManejarCitarPostulacion, "POST")
		if rr.Code != c.codigo || !strings.Contains(rr.Body.String(), c.contiene) || strings.Contains(rr.Body.String(), "deadlock") {
			t.Errorf("%s: %d %s", c.nombre, rr.Code, rr.Body)
		}
	}
}

// whatsappCtx anota si el contexto del envío ya venía cancelado.
type whatsappCtx struct{ cancelado bool }

func (w *whatsappCtx) Enviar(ctx context.Context, _ notificaciones.Mensaje) error {
	w.cancelado = ctx.Err() != nil
	return ctx.Err()
}

// Cancelar la petición después de reservar no corta el envío: lo marcaría fallido y el reintento lo duplicaría.
func TestEnvioReservadoNoSeCortaPorCancelacion(t *testing.T) {
	falsas, wa := &citacionesFalsas{}, &whatsappCtx{}
	c := controladorCitas(falsas, nil)
	c.whatsapp = wa
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.entregarInvitacion(ctx, almacen.Citacion{ID: idCitacion, PostulacionID: "p-1"}); err != nil || wa.cancelado {
		t.Errorf("err = %v, cancelado = %v", err, wa.cancelado)
	}
	if len(falsas.marcas) != 1 || falsas.marcas[0] != nil {
		t.Errorf("marcas = %v", falsas.marcas)
	}
}
