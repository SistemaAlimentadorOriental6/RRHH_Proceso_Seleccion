package servidor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
)

type psicoPDFFalsa struct {
	psicosensometricaBase
	errDatos error
	cedula   string
	guardada string // clave registrada
}

func (f *psicoPDFFalsa) DatosParaPDFPsicosensometrica(context.Context, string) (string, string, error) {
	return f.cedula, "2026-12-02", f.errDatos
}

func (f *psicoPDFFalsa) GuardarPDFPsicosensometrica(_ context.Context, _, _, _, clave string) (almacen.PruebaPsicosensometrica, error) {
	f.guardada = clave
	return almacen.PruebaPsicosensometrica{Estado: almacen.PsicoCompletado, PDFCargado: true}, nil
}

func (f *psicoPDFFalsa) ClavePDFPsicosensometrica(context.Context, string) (string, error) {
	return f.guardada, nil
}

type nubePsico struct {
	clave    string
	errSubir error
}

func (n *nubePsico) SubirPDF(_ context.Context, clave, _ string) error {
	n.clave = clave
	return n.errSubir
}
func (n *nubePsico) Borrar(context.Context, string) error { return nil }
func (n *nubePsico) Abrir(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("%PDF-1.4 guardado")), nil
}

func pedirPDFPsico(c *ControladorRRHH, token, contenido string) *httptest.ResponseRecorder {
	var cuerpo bytes.Buffer
	m := multipart.NewWriter(&cuerpo)
	parte, _ := m.CreateFormFile("archivo", "resultado.pdf")
	_, _ = parte.Write([]byte(contenido))
	_ = m.Close()
	req := httptest.NewRequest(http.MethodPost, "/", &cuerpo)
	req.Header.Set("Content-Type", m.FormDataContentType())
	req.SetPathValue("id", idCitacion)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token})
	}
	rec := httptest.NewRecorder()
	c.ManejarCargarPDFPsicosensometrica(rec, req)
	return rec
}

func TestCargarPDFPsicosensometrica(t *testing.T) {
	const pdf = "%PDF-1.4 resultado"
	for _, caso := range []struct {
		nombre, token, contenido, cedula string
		errDatos, errSubir               error
		sinNube                          bool
		codigo                           int
	}{
		{nombre: "carga correcta", token: "rrhh", contenido: pdf, cedula: "1.035.126.774", codigo: http.StatusOK},
		{nombre: "sin sesión", contenido: pdf, cedula: "1", codigo: http.StatusUnauthorized},
		{nombre: "cuenta de área", token: "pesv", contenido: pdf, cedula: "1", codigo: http.StatusForbidden},
		{nombre: "no es PDF", token: "rrhh", contenido: "hola mundo", cedula: "1", codigo: http.StatusUnsupportedMediaType},
		{nombre: "ya registrada en SIMA", token: "rrhh", contenido: pdf, cedula: "1", errDatos: almacen.ErrPsicoRegistradaSima, codigo: http.StatusConflict},
		{nombre: "sin cita confirmada", token: "rrhh", contenido: pdf, cedula: "1", errDatos: almacen.ErrPostulacionNoEncontrada, codigo: http.StatusNotFound},
		{nombre: "sin cédula", token: "rrhh", contenido: pdf, codigo: http.StatusConflict},
		{nombre: "sin S3", token: "rrhh", contenido: pdf, cedula: "1", sinNube: true, codigo: http.StatusServiceUnavailable},
		{nombre: "falla S3", token: "rrhh", contenido: pdf, cedula: "1", errSubir: errors.New("caído"), codigo: http.StatusBadGateway},
	} {
		base := &psicoPDFFalsa{cedula: caso.cedula, errDatos: caso.errDatos}
		nube := &nubePsico{errSubir: caso.errSubir}
		c := &ControladorRRHH{psicosensometrica: base, cfg: &configuracion.Configuracion{}, nube: nube}
		if caso.sinNube {
			c.nube = nil
		}
		c.sesionesVistas.guardar("rrhh", almacen.Usuario{ID: "u", Rol: almacen.RolRRHH})
		c.sesionesVistas.guardar("pesv", almacen.Usuario{ID: "v", Rol: almacen.RolPESV})
		c.sesiones = sesionesFalsas{}

		rec := pedirPDFPsico(c, caso.token, caso.contenido)
		if rec.Code != caso.codigo {
			t.Errorf("%s: %d %s", caso.nombre, rec.Code, rec.Body)
			continue
		}
		if caso.codigo != http.StatusOK {
			if base.guardada != "" {
				t.Errorf("%s: no debía registrar la prueba (%s)", caso.nombre, base.guardada)
			}
			continue
		}
		const clave = "1035126774/psicosensometrica/informe.pdf"
		if nube.clave != clave || base.guardada != clave {
			t.Errorf("%s: subida=%q registrada=%q", caso.nombre, nube.clave, base.guardada)
		}
	}
}

func TestVerPDFPsicosensometrica(t *testing.T) {
	base := &psicoPDFFalsa{}
	c := &ControladorRRHH{psicosensometrica: base, nube: &nubePsico{}}
	ver := func() *httptest.ResponseRecorder {
		return pedirCitacion(c.ManejarPDFPsicosensometrica, "GET")
	}
	if rec := ver(); rec.Code != http.StatusNotFound {
		t.Errorf("sin PDF: %d", rec.Code)
	}
	base.guardada = "1/psicosensometrica/informe.pdf"
	if rec := ver(); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" || rec.Body.String() != "%PDF-1.4 guardado" {
		t.Errorf("con PDF: %d %q", rec.Code, rec.Body)
	}
}
