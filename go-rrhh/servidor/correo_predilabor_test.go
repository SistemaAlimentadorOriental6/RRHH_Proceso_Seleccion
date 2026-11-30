package servidor

import (
	"context"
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

type estudioPredilaborFalso struct {
	estudioSeguridadBase
	errGuardar error
}

func (e estudioPredilaborFalso) GuardarEstudioSeguridad(_ context.Context, _, _, admisible, _ string) (almacen.EstudioSeguridad, error) {
	return almacen.EstudioSeguridad{Admisible: admisible}, e.errGuardar
}

// colaCorreoFalsa guarda una sola fila y anota cómo se cerró.
type colaCorreoFalsa struct {
	colaCorreoBase
	encolados, enviadosAMano []string
	pendientes               []almacen.TrabajoCorreo
	cierre, motivo           string
	intentos                 int
	proximo                  time.Time
}

func (c *colaCorreoFalsa) EncolarCorreo(_ context.Context, id string) error {
	c.encolados = append(c.encolados, id)
	return nil
}
func (c *colaCorreoFalsa) EncolarCorreosFaltantes(context.Context) (int, error) { return 0, nil }
func (c *colaCorreoFalsa) ReclamarCorreos(context.Context, int) ([]almacen.TrabajoCorreo, error) {
	t := c.pendientes
	c.pendientes = nil
	return t, nil
}
func (c *colaCorreoFalsa) ConfirmarCorreo(context.Context, almacen.TrabajoCorreo) error {
	c.cierre = "enviado"
	return nil
}
func (c *colaCorreoFalsa) ReprogramarCorreo(_ context.Context, _ almacen.TrabajoCorreo, n int, p time.Time, motivo string) error {
	c.cierre, c.intentos, c.proximo, c.motivo = "pendiente", n, p, motivo
	return nil
}
func (c *colaCorreoFalsa) FallarCorreo(_ context.Context, _ almacen.TrabajoCorreo, n int, motivo string) error {
	c.cierre, c.intentos, c.motivo = "fallido", n, motivo
	return nil
}
func (c *colaCorreoFalsa) MarcarCorreoEnviado(_ context.Context, id string) error {
	c.enviadosAMano = append(c.enviadosAMano, id)
	return nil
}

// psicoPDFFalso: el PDF viene de S3 (clave) o del informe de SIMA guardado en la base.
type psicoPDFFalso struct {
	psicosensometricaBase
	clave   string
	informe []byte
}

func (p psicoPDFFalso) ClavePDFPsicosensometrica(context.Context, string) (string, error) {
	return p.clave, nil
}
func (p psicoPDFFalso) InformePsicosensometrica(context.Context, string) ([]byte, error) {
	return p.informe, nil
}

type correoCapturado struct {
	err      error
	enviados []notificaciones.Mensaje
}

func (c *correoCapturado) Enviar(_ context.Context, m notificaciones.Mensaje) error {
	if c.err != nil {
		return c.err
	}
	c.enviados = append(c.enviados, m)
	return nil
}

func controladorCorreo(psico psicoPDFFalso, correo *correoCapturado, cola *colaCorreoFalsa) *ControladorRRHH {
	return &ControladorRRHH{
		base: context.Background(), correoExamenes: correo, sesiones: sesionesFalsas{}, colaCorreo: cola,
		psicosensometrica: psico, nube: &nubeSST{},
		validacion: validacionFalsa{personas: []almacen.PersonaValidacion{
			{PersonaAsistencia: almacen.PersonaAsistencia{PostulacionID: idCitacion, Nombre: "Ana Pérez", Cedula: "123"}},
		}},
		cfg: &configuracion.Configuracion{ExamenesHost: "smtp", ExamenesDestinatario: "predilabor@x.co"},
	}
}

func TestEstudioAdmisibleEncolaCorreoPredilabor(t *testing.T) {
	for _, caso := range []struct {
		nombre, admisible string
		errGuardar        error
		encolados         int
	}{
		{nombre: "admisible", admisible: "si", encolados: 1},
		{nombre: "no admisible", admisible: "no"},
		{nombre: "ya registrado", admisible: "si", errGuardar: almacen.ErrYaRegistrado},
	} {
		cola, correo := &colaCorreoFalsa{}, &correoCapturado{}
		c := controladorCorreo(psicoPDFFalso{}, correo, cola)
		c.estudioSeguridad = estudioPredilaborFalso{errGuardar: caso.errGuardar}
		c.sesionesVistas.guardar("sies", almacen.Usuario{ID: "u", Rol: almacen.RolSIES24})
		req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"admisible":"`+caso.admisible+`"}`))
		req.SetPathValue("id", idCitacion)
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "sies"})
		c.ManejarGuardarEstudioSeguridad(httptest.NewRecorder(), req)
		if len(cola.encolados) != caso.encolados || len(correo.enviados) != 0 {
			t.Errorf("%s: encolados=%v envíos directos=%d", caso.nombre, cola.encolados, len(correo.enviados))
		}
	}
}

func TestColaCorreoPredilabor(t *testing.T) {
	ahora := time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC) // de madrugada: no tiene horario
	pdf := []byte("%PDF-1.4 informe de SIMA")
	for _, caso := range []struct {
		nombre         string
		psico          psicoPDFFalso
		errCorreo      error
		trabajo        almacen.TrabajoCorreo
		cierre, motivo string
		intentos       int
		espera         time.Duration
		envios         int
	}{
		{nombre: "informe de SIMA", psico: psicoPDFFalso{informe: pdf}, cierre: "enviado", envios: 1},
		{nombre: "PDF cargado en S3", psico: psicoPDFFalso{clave: "123/psicosensometrica/informe.pdf"}, cierre: "enviado", envios: 1},
		{nombre: "sin PDF espera sin gastar intentos", trabajo: almacen.TrabajoCorreo{Intentos: 2},
			cierre: "pendiente", motivo: "esperando_pdf", intentos: 2, espera: time.Hour},
		{nombre: "7 días sin PDF", trabajo: almacen.TrabajoCorreo{CreadoEn: ahora.Add(-8 * 24 * time.Hour)}, cierre: "fallido", motivo: "sin_pdf"},
		{nombre: "PDF de más de 15 MB", psico: psicoPDFFalso{informe: make([]byte, maxBytesAdjuntosCorreo+1)},
			cierre: "fallido", motivo: "pdf_grande", intentos: 1},
		{nombre: "falla el correo", psico: psicoPDFFalso{informe: pdf}, errCorreo: errors.New("smtp caído"), trabajo: almacen.TrabajoCorreo{Intentos: 1},
			cierre: "pendiente", motivo: "interno", intentos: 2, espera: 5 * time.Minute},
		{nombre: "quinto fallo", psico: psicoPDFFalso{informe: pdf}, errCorreo: context.DeadlineExceeded, trabajo: almacen.TrabajoCorreo{Intentos: 4},
			cierre: "fallido", motivo: "red", intentos: 5},
	} {
		caso.trabajo.PostulacionID = idCitacion
		if caso.trabajo.CreadoEn.IsZero() {
			caso.trabajo.CreadoEn = ahora
		}
		cola, correo := &colaCorreoFalsa{pendientes: []almacen.TrabajoCorreo{caso.trabajo}}, &correoCapturado{err: caso.errCorreo}
		c := controladorCorreo(caso.psico, correo, cola)
		w := &trabajadorCorreo{cola: cola, ahora: func() time.Time { return ahora }, enviar: c.enviarCorreoCola, cadaBarrido: time.Hour}
		w.paso(context.Background())

		if cola.cierre != caso.cierre || cola.motivo != caso.motivo || cola.intentos != caso.intentos || len(correo.enviados) != caso.envios {
			t.Errorf("%s: cierre=%q motivo=%q intentos=%d envíos=%d", caso.nombre, cola.cierre, cola.motivo, cola.intentos, len(correo.enviados))
		}
		if caso.espera != 0 && cola.proximo.Sub(ahora) != caso.espera {
			t.Errorf("%s: espera %v", caso.nombre, cola.proximo.Sub(ahora))
		}
		if caso.envios == 1 && len(correo.enviados) == 1 {
			m := correo.enviados[0]
			if m.Destino != "predilabor@x.co" || !strings.Contains(m.Cuerpo, "123\tAna Pérez\tOPERADOR") ||
				len(m.Adjuntos) != 1 || m.Adjuntos[0].Nombre != "prueba-psicosensometrica-123.pdf" || len(m.Adjuntos[0].Datos) == 0 {
				t.Errorf("%s: mensaje %+v", caso.nombre, m)
			}
		}
	}
}

func TestSolicitudAtencionManualAdjuntaPDF(t *testing.T) {
	enviar := func(psico psicoPDFFalso) (int, string, *correoCapturado, *colaCorreoFalsa) {
		cola, correo := &colaCorreoFalsa{}, &correoCapturado{}
		c := controladorCorreo(psico, correo, cola)
		c.sesionesVistas.guardar("rrhh", almacen.Usuario{ID: "u", Rol: almacen.RolRRHH})
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"personas":["`+idCitacion+`"]}`))
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "rrhh"})
		rec := httptest.NewRecorder()
		c.ManejarSolicitudAtencion(rec, req)
		return rec.Code, rec.Body.String(), correo, cola
	}
	if code, body, correo, cola := enviar(psicoPDFFalso{informe: []byte("%PDF-1.4 x")}); code != 200 ||
		len(correo.enviados) != 1 || len(correo.enviados[0].Adjuntos) != 1 || len(cola.enviadosAMano) != 1 {
		t.Fatalf("con PDF: %d %s", code, body)
	}
	if code, body, correo, cola := enviar(psicoPDFFalso{}); code != http.StatusConflict ||
		!strings.Contains(body, "Ana Pérez") || len(correo.enviados) != 0 || len(cola.enviadosAMano) != 0 {
		t.Fatalf("sin PDF: %d %s", code, body)
	}
	if code, body, correo, _ := enviar(psicoPDFFalso{informe: make([]byte, maxBytesAdjuntosCorreo+1)}); code != http.StatusRequestEntityTooLarge || len(correo.enviados) != 0 {
		t.Fatalf("muy grande: %d %s", code, body)
	}
}
