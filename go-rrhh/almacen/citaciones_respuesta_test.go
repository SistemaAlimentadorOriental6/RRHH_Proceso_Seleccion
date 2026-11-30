package almacen

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"
	"time"
)

// enColombiaPrueba: 2 de noviembre de 2026 a las 10:00 en Colombia; se ofrece desde el 3.
var enColombiaPrueba = time.Date(2026, 11, 2, 10, 0, 0, 0, time.FixedZone("-05", -5*3600))

// baseRespuesta: citación guardada con fecha/hora y estado; agenda habilitada en dias (hora de llegada 09:00).
func baseRespuesta(estado, fecha, hora string, opciones any, dias ...string) *baseGuionada {
	b := baseCitable()
	b.dias = dias
	b.respondida = []driver.Value{make([]byte, 16), make([]byte, 16), fecha, hora, estado, opciones, int64(0)}
	return b
}

func responder(t *testing.T, b *baseGuionada, r RespuestaCitacion) ResultadoCitacion {
	t.Helper()
	if r.CitacionID == "" && r.Telefono == "" {
		r.CitacionID = idPrueba
	}
	res, err := almacenGuionado(t, b).ResponderCitacion(context.Background(), r, enColombiaPrueba)
	if err != nil {
		t.Fatalf("ResponderCitacion: %v", err)
	}
	return res
}

// actualizacion devuelve los argumentos del UPDATE de la citación (sin el historial).
func actualizacion(t *testing.T, b *baseGuionada) []driver.Value {
	t.Helper()
	for i, q := range b.escrituras {
		if strings.Contains(q, "UPDATE citaciones") {
			return b.argumentos[i]
		}
	}
	t.Fatalf("no actualizó la citación: %v", b.escrituras)
	return nil
}

func TestConfirmarHoraCambiadaOfreceOtras(t *testing.T) {
	b := baseRespuesta(CitInvitada, "2026-11-04", "08:00", nil, "2026-11-04", "2026-11-05", "2026-11-06")
	res := responder(t, b, RespuestaCitacion{Accion: "si"})
	if res.Resultado != CitEsperandoOpcion || len(res.Citacion.Opciones) != 2 {
		t.Fatalf("res = %+v", res)
	}
}

func TestConfirmarFechaNoVigenteOfreceOtras(t *testing.T) {
	for _, c := range []struct{ nombre, fecha string }{
		{"ya pasó", "2026-10-30"},
		{"deshabilitada", "2026-11-06"},
		{"es hoy y ya pasó la hora de llegada", "2026-11-02"},
	} {
		b := baseRespuesta(CitInvitada, c.fecha, "09:00", nil, "2026-11-02", "2026-11-03", "2026-11-04")
		res := responder(t, b, RespuestaCitacion{Accion: "si"})
		if res.Resultado != CitEsperandoOpcion || len(res.Citacion.Opciones) != 2 ||
			res.Citacion.Opciones[0].Fecha != "2026-11-03" || res.Citacion.Opciones[1].Fecha != "2026-11-04" {
			t.Errorf("%s: no debía confirmar la fecha vieja: %+v", c.nombre, res)
		}
		if args := actualizacion(t, b); args[1] != CitEsperandoOpcion {
			t.Errorf("%s: guardó %v", c.nombre, args)
		}
	}
}

func TestSinFechasParaReagendarQuedaSinDisponibilidad(t *testing.T) {
	for _, r := range []RespuestaCitacion{{Accion: "reagendar"}, {Accion: "si"}} {
		b := baseRespuesta(CitInvitada, "2026-10-30", "09:00", nil, "2026-11-03") // una sola fecha futura
		res := responder(t, b, r)
		if res.Resultado != CitSinDisponibilidad || len(res.Citacion.Opciones) != 0 {
			t.Errorf("%s: %+v", r.Accion, res)
		}
	}
}

func TestOpcionElegidaSeRevalida(t *testing.T) {
	opciones := `[{"fecha":"2026-11-03","hora":"07:00"},{"fecha":"2026-11-04","hora":"07:00"}]`

	// Hora cambiada: no se confirma una hora que la persona no aceptó.
	b := baseRespuesta(CitEsperandoOpcion, "2026-10-30", "08:00", opciones, "2026-11-03", "2026-11-04")
	res := responder(t, b, RespuestaCitacion{Telefono: destinoPrueba, Accion: "opcion", Opcion: 2})
	if res.Resultado != CitEsperandoOpcion || len(res.Citacion.Opciones) != 2 {
		t.Errorf("opción vigente: %+v", res)
	}

	// Se deshabilitó después de ofrecerla: se ofrecen las fechas que hay ahora.
	b = baseRespuesta(CitEsperandoOpcion, "2026-10-30", "08:00", opciones, "2026-11-04", "2026-11-05")
	res = responder(t, b, RespuestaCitacion{Telefono: destinoPrueba, Accion: "opcion", Opcion: 1})
	if res.Resultado != CitEsperandoOpcion || res.Citacion.Opciones[0].Fecha != "2026-11-04" || res.Citacion.Opciones[1].Fecha != "2026-11-05" {
		t.Errorf("opción deshabilitada: %+v", res)
	}
}

func TestBusquedaPorTelefonoIncluyeInvitada(t *testing.T) {
	b := baseRespuesta(CitInvitada, "2026-11-04", "09:00", nil, "2026-11-04")
	res := responder(t, b, RespuestaCitacion{Telefono: destinoPrueba, Accion: "opcion", Opcion: 0})
	if res.Resultado != ResTextoNoValido {
		t.Errorf("texto con la invitación abierta: %+v", res)
	}
	var consulta string
	for _, q := range b.consultas {
		if strings.Contains(q, "destino_hmac") {
			consulta = q
		}
	}
	if !strings.Contains(consulta, "'invitada'") || !strings.Contains(consulta, "'esperando_opcion'") {
		t.Errorf("la búsqueda por teléfono no incluye la invitada: %s", consulta)
	}
}

func TestSoloQuienSigueElegiblePuedeConfirmar(t *testing.T) {
	for _, r := range []RespuestaCitacion{{Accion: "si"}, {Accion: "reagendar"}} {
		b := baseRespuesta(CitInvitada, "2026-11-04", "09:00", nil, "2026-11-04", "2026-11-05", "2026-11-06")
		b.clasificacion = "descartado"
		res := responder(t, b, r)
		if res.Resultado != ResNoElegible || res.Citacion.Estado != CitCerrada {
			t.Errorf("%s: %+v", r.Accion, res)
		}
	}
	// Rechazar no necesita seguir preseleccionada.
	b := baseRespuesta(CitInvitada, "2026-11-04", "09:00", nil, "2026-11-04")
	b.conIA = false
	if res := responder(t, b, RespuestaCitacion{Accion: "no"}); res.Resultado != CitRechazada {
		t.Errorf("no: %+v", res)
	}
}

func TestRespuestaRepetidaNoEscribe(t *testing.T) {
	for _, estado := range []string{CitConfirmada, CitCerrada, CitSinDisponibilidad, CitEsperandoOpcion} {
		b := baseRespuesta(estado, "2026-11-04", "09:00", nil, "2026-11-04", "2026-11-05")
		if res := responder(t, b, RespuestaCitacion{Accion: "si"}); res.Resultado != ResRepetida || len(b.escrituras) != 0 {
			t.Errorf("%s: %+v escrituras=%v", estado, res, b.escrituras)
		}
	}
}
