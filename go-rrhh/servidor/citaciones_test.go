package servidor

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
	"go-rrhh/notificaciones"
)

var (
	_ citacionesBase = (*almacen.Almacen)(nil) // si el almacén deja de cumplirlas, las citaciones responderían 503
	_ contactoBase   = (*almacen.Almacen)(nil)
	_ citacionesBase = (*citacionesFalsas)(nil)
)

const idCitacion = "0190f0a2-7c3e-7d4a-9b1e-2f6a8c9d0e11"

type citacionesFalsas struct {
	resultado almacen.ResultadoCitacion
	recibida  almacen.RespuestaCitacion
	marcas    []error

	errCrear, errPreparar, bloqueo error
	preparada                      almacen.Citacion
	guardada                       *almacen.Citacion
	creadas                        int
}

func (f *citacionesFalsas) CitacionesPorCrear(context.Context, string) ([]string, error) {
	return nil, nil
}

func (f *citacionesFalsas) CrearCitacion(_ context.Context, pid, _, _ string) (almacen.Citacion, error) {
	if f.errCrear != nil {
		return almacen.Citacion{}, f.errCrear
	}
	f.creadas++
	return almacen.Citacion{ID: idCitacion, PostulacionID: pid, Fecha: "2026-11-12", Hora: "10:00", Estado: almacen.CitPendienteEnvio}, nil
}

func (f *citacionesFalsas) PrepararEnvioCitacion(_ context.Context, id, _, _ string) (almacen.Citacion, error) {
	if f.errPreparar != nil {
		return almacen.Citacion{}, f.errPreparar
	}
	if f.preparada.ID != "" {
		return f.preparada, nil
	}
	return almacen.Citacion{ID: id, PostulacionID: "p-1", Fecha: "2026-11-12", Hora: "10:00", Estado: almacen.CitPendienteEnvio, Intentos: 1}, nil
}

func (f *citacionesFalsas) BloqueoCitacion(context.Context, string, string, string) error {
	return f.bloqueo
}

func (f *citacionesFalsas) CitacionDe(context.Context, string) (almacen.Citacion, error) {
	if f.guardada != nil {
		return *f.guardada, nil
	}
	return almacen.Citacion{}, almacen.ErrSinCitacion
}

func (f *citacionesFalsas) CitacionesPorEnviar(context.Context) ([]almacen.Citacion, error) {
	return nil, nil
}

func (f *citacionesFalsas) MarcarEnvioCitacion(_ context.Context, _ string, fallo error) error {
	f.marcas = append(f.marcas, fallo)
	return nil
}

func (f *citacionesFalsas) ResponderCitacion(_ context.Context, r almacen.RespuestaCitacion, _ time.Time) (almacen.ResultadoCitacion, error) {
	f.recibida = r
	return f.resultado, nil
}

func (f *citacionesFalsas) RegistrarMensaje(context.Context, string, string, string, string) error {
	return nil
}

func (f *citacionesFalsas) ConversacionDe(context.Context, string) ([]almacen.MensajeConversacion, error) {
	return nil, nil
}

// whatsappFalso guarda lo que se envía por WhatsApp en vez de llamar a Meta.
type whatsappFalso struct {
	enviados []notificaciones.Mensaje
	err      error
}

func (n *whatsappFalso) Enviar(_ context.Context, m notificaciones.Mensaje) error {
	n.enviados = append(n.enviados, m)
	return n.err
}

func firmar(cuerpo []byte, secreto string) string {
	m := hmac.New(sha256.New, []byte(secreto))
	m.Write(cuerpo)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func TestRespuestaDeMensaje(t *testing.T) {
	casos := []struct {
		nombre, tipo, payload, texto string
		quiero                       bool
		accion                       string
		opcion                       int
		citacion                     string
	}{
		{nombre: "boton si", tipo: "button", payload: "CIT:" + idCitacion + ":si", quiero: true, accion: "si", citacion: idCitacion},
		{nombre: "boton reagendar en mayúsculas", tipo: "interactive", payload: "CIT:" + idCitacion + ":REAGENDAR", quiero: true, accion: "reagendar", citacion: idCitacion},
		{nombre: "payload de otra plantilla", tipo: "button", payload: "OTRA:x", quiero: false},
		{nombre: "texto 2", tipo: "text", texto: " 2 ", quiero: true, accion: "opcion", opcion: 2},
		{nombre: "texto con punto", tipo: "text", texto: "1.", quiero: true, accion: "opcion", opcion: 1},
		{nombre: "texto que no es número", tipo: "text", texto: "mañana", quiero: true, accion: "opcion", opcion: 0},
		{nombre: "imagen", tipo: "image", quiero: false},
	}
	for _, c := range casos {
		r, ok := respuestaDeMensaje("573002473899", c.tipo, c.payload, c.texto)
		if ok != c.quiero {
			t.Errorf("%s: ok = %v, quiero %v", c.nombre, ok, c.quiero)
			continue
		}
		if !ok {
			continue
		}
		if r.Accion != c.accion || r.Opcion != c.opcion || r.CitacionID != c.citacion || r.Telefono != "573002473899" {
			t.Errorf("%s: %+v", c.nombre, r)
		}
	}
}

func TestFirmaWhatsAppValida(t *testing.T) {
	cuerpo := []byte(`{"entry":[]}`)
	if !firmaWhatsAppValida(cuerpo, firmar(cuerpo, "secreto"), "secreto") {
		t.Error("firma correcta rechazada")
	}
	if firmaWhatsAppValida(cuerpo, firmar(cuerpo, "otro"), "secreto") {
		t.Error("firma de otro secreto aceptada")
	}
	if firmaWhatsAppValida(cuerpo, strings.TrimPrefix(firmar(cuerpo, "secreto"), "sha256="), "secreto") {
		t.Error("firma sin prefijo aceptada")
	}
	if firmaWhatsAppValida(cuerpo, "", "secreto") {
		t.Error("firma vacía aceptada")
	}
}

func TestMensajeRespuesta(t *testing.T) {
	cita := almacen.Citacion{Fecha: "2026-11-12", Hora: "10:00"}
	conFechas := almacen.ResultadoCitacion{Resultado: almacen.CitEsperandoOpcion, Citacion: almacen.Citacion{Opciones: []almacen.OpcionCita{
		{Fecha: "2026-11-12", Hora: "08:00"}, {Fecha: "2026-11-13", Hora: "14:00"},
	}}}

	if m, ok := mensajeRespuesta(almacen.ResultadoCitacion{Resultado: almacen.CitConfirmada, Citacion: cita}, "57"); !ok ||
		m.Plantilla != plantillaConfirmada || m.Variables["fecha_asistencia"] != "12 de noviembre de 2026" || m.Variables["hora_asistencia"] != "10:00 a. m." {
		t.Errorf("confirmada: %+v", m)
	}
	if m, ok := mensajeRespuesta(almacen.ResultadoCitacion{Resultado: almacen.CitRechazada}, "57"); !ok || m.Plantilla != plantillaRechazada || m.Idioma != "en" {
		t.Errorf("rechazada debe ir en inglés: %+v", m)
	}
	if m, ok := mensajeRespuesta(conFechas, "57"); !ok || m.Plantilla != plantillaReagendamiento ||
		m.Variables["fechas_disponibles_1"] != "1. Jueves 12 de Nov a las 8:00 AM" || m.Variables["fechas_disponibles_2"] != "2. Viernes 13 de Nov a las 2:00 PM" {
		t.Errorf("esperando opción: %+v", m)
	}
	if m, ok := mensajeRespuesta(almacen.ResultadoCitacion{Resultado: almacen.CitSinDisponibilidad}, "57"); !ok || m.Cuerpo != textoSinDisponibilidad {
		t.Errorf("sin disponibilidad debe avisarle a la persona: %+v", m)
	}
	if m, ok := mensajeRespuesta(almacen.ResultadoCitacion{Resultado: almacen.ResNoElegible}, "57"); !ok || m.Cuerpo != textoNoElegible {
		t.Errorf("no elegible debe avisarle a la persona: %+v", m)
	}
	// Con una sola fecha se usa la misma plantilla, con la opción 1 y la segunda variable vacía.
	unaSola := almacen.ResultadoCitacion{Resultado: almacen.CitEsperandoOpcion, Citacion: almacen.Citacion{
		Opciones: []almacen.OpcionCita{{Fecha: "2026-11-12", Hora: "08:00"}},
	}}
	if m, ok := mensajeRespuesta(unaSola, "57"); !ok || m.Plantilla != plantillaReagendamiento || m.Variables["fechas_disponibles_1"] != "1. Jueves 12 de Nov a las 8:00 AM" || m.Variables["fechas_disponibles_2"] != "" {
		t.Errorf("con una sola fecha debe usar la plantilla con la opción 1: %+v", m)
	}
	if _, ok := mensajeRespuesta(almacen.ResultadoCitacion{Resultado: almacen.ResRepetida}, "57"); ok {
		t.Error("una respuesta repetida no debe enviar nada")
	}
}

func TestWebhookVerificaYProcesaRespuestas(t *testing.T) {
	falsas := &citacionesFalsas{resultado: almacen.ResultadoCitacion{Resultado: almacen.CitConfirmada, Citacion: almacen.Citacion{Fecha: "2026-11-12", Hora: "10:00"}}}
	notif := &whatsappFalso{}
	c := &ControladorRRHH{citaciones: falsas, whatsapp: notif, cfg: &configuracion.Configuracion{WhatsAppVerifyToken: "verif", WhatsAppAppSecret: "secreto"}}

	// Desafío de Meta: solo responde si el token coincide.
	rr := httptest.NewRecorder()
	c.ManejarWebhookWhatsApp(rr, httptest.NewRequest("GET", "/api/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=verif&hub.challenge=123", nil))
	if rr.Code != http.StatusOK || rr.Body.String() != "123" {
		t.Errorf("verificación válida: %d %q", rr.Code, rr.Body)
	}
	rr = httptest.NewRecorder()
	c.ManejarWebhookWhatsApp(rr, httptest.NewRequest("GET", "/api/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=mal&hub.challenge=123", nil))
	if rr.Code != http.StatusForbidden {
		t.Errorf("verificación con token equivocado: %d", rr.Code)
	}

	aviso := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"from":"573002473899","type":"button",
		"button":{"payload":"CIT:` + idCitacion + `:si"}}]}}]}]}`)
	pedir := func(firma string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/whatsapp/webhook", bytes.NewReader(aviso))
		req.Header.Set("X-Hub-Signature-256", firma)
		rr := httptest.NewRecorder()
		c.ManejarWebhookWhatsApp(rr, req)
		return rr
	}

	if rr := pedir("sha256=00"); rr.Code != http.StatusForbidden {
		t.Errorf("firma falsa: %d", rr.Code)
	}
	if falsas.recibida.CitacionID != "" {
		t.Fatal("un aviso con firma falsa no debe llegar a la citación")
	}
	if rr := pedir(firmar(aviso, "secreto")); rr.Code != http.StatusOK {
		t.Fatalf("aviso firmado: %d", rr.Code)
	}
	if falsas.recibida.CitacionID != idCitacion || falsas.recibida.Accion != "si" {
		t.Errorf("la respuesta no llegó a la citación: %+v", falsas.recibida)
	}
	if len(notif.enviados) != 1 || notif.enviados[0].Plantilla != plantillaConfirmada {
		t.Errorf("debía enviarse la confirmación: %+v", notif.enviados)
	}
}

func TestEntregarInvitacionConBotones(t *testing.T) {
	falsas := &citacionesFalsas{}
	notif := &whatsappFalso{}
	c := &ControladorRRHH{citaciones: falsas, whatsapp: notif, cfg: &configuracion.Configuracion{
		CitacionDestinoPrueba: "573002473899", CitacionSalario: "$2.100.000", WhatsAppURL: "x",
	}}
	cit := almacen.Citacion{ID: idCitacion, PostulacionID: "p-1", Fecha: "2026-11-12", Hora: "10:00"}

	if _, err := c.entregarInvitacion(context.Background(), cit); err != nil {
		t.Fatalf("entrega: %v", err)
	}
	m := notif.enviados[0]
	if m.Destino != "573002473899" || m.Plantilla != plantillaInvitacion || m.Idioma != "en" {
		t.Errorf("invitación mal armada: %+v", m)
	}
	if m.Variables["fecha_asistencia"] != "12 de noviembre de 2026" || m.Variables["hora_asistencia"] != "10:00 a. m." || m.Variables["salario_operador"] != "$2.100.000" {
		t.Errorf("variables: %+v", m.Variables)
	}
	if len(m.Botones) != 3 || m.Botones[2] != "CIT:"+idCitacion+":reagendar" {
		t.Errorf("botones: %v", m.Botones)
	}
	if len(falsas.marcas) != 1 || falsas.marcas[0] != nil {
		t.Errorf("debía marcarse como enviada: %v", falsas.marcas)
	}

	notif.err = errors.New("Meta no respondió")
	if _, err := c.entregarInvitacion(context.Background(), cit); err == nil {
		t.Error("un fallo de WhatsApp debía ser error")
	}
	if falsas.marcas[1] == nil {
		t.Error("el fallo debía quedar registrado en la citación")
	}
}
