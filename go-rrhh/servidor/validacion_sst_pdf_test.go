package servidor

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"go-rrhh/almacen"
	"go-rrhh/modelos"
)

type nubeSST struct {
	mu                sync.Mutex
	subidas, borradas []string
}

func (n *nubeSST) SubirPDF(_ context.Context, clave, _ string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.subidas = append(n.subidas, clave)
	return nil
}
func (n *nubeSST) Borrar(_ context.Context, clave string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.borradas = append(n.borradas, clave)
	return nil
}
func (n *nubeSST) Abrir(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("%PDF-1.4 guardado")), nil
}

// trabajosConCedula solo responde la cédula, que da la carpeta del PDF en S3.
type trabajosConCedula struct{ trabajosBase }

func (trabajosConCedula) CandidatoPorPostulacion(context.Context, string) (modelos.OfertaLaboral, *modelos.Candidato, error) {
	return modelos.OfertaLaboral{}, &modelos.Candidato{Cedula: "1.035.126.774"}, nil
}

func conSoporteSST(c *ControladorRRHH) *nubeSST {
	nube := &nubeSST{}
	c.nube = nube
	if c.trabajos == nil {
		c.trabajos = trabajosConCedula{}
	}
	return nube
}

// formularioSST arma el multipart del PUT; con pdf == nil no adjunta archivo.
func formularioSST(campos map[string]string, pdf []byte) (io.Reader, string) {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for k, v := range campos {
		_ = m.WriteField(k, v)
	}
	if pdf != nil {
		parte, _ := m.CreateFormFile("archivo", "soporte.pdf")
		_, _ = parte.Write(pdf)
	}
	_ = m.Close()
	return &b, m.FormDataContentType()
}

// cuerpoPeticion pasa a multipart (con un PDF válido) un cuerpo JSON de las pruebas de SST; lo demás va igual.
func cuerpoPeticion(cuerpo string) (io.Reader, string) {
	var campos map[string]string
	if json.Unmarshal([]byte(cuerpo), &campos) != nil || campos["aceptado"] == "" && !strings.Contains(cuerpo, "aceptado") {
		return strings.NewReader(cuerpo), "application/json"
	}
	return formularioSST(campos, []byte("%PDF-1.4 prueba"))
}

func TestValidacionSSTExigePDF(t *testing.T) {
	c, _, sst, _, _ := escenarioUnaVez()
	nube := conSoporteSST(c)
	enviar := func(pdf []byte) (int, string) {
		cuerpo, tipo := formularioSST(map[string]string{"aceptado": "si", "observaciones": "ok"}, pdf)
		req := httptest.NewRequest(http.MethodPut, "/", cuerpo)
		req.Header.Set("Content-Type", tipo)
		req.SetPathValue("id", idCola)
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: almacen.RolSST})
		rec := httptest.NewRecorder()
		c.ManejarGuardarValidacionSST(rec, req)
		return rec.Code, rec.Body.String()
	}
	grande := append([]byte("%PDF-1.4 "), make([]byte, maxBytesPDFSST)...)
	for nombre, caso := range map[string]struct {
		pdf    []byte
		codigo int
	}{
		"sin archivo":     {nil, http.StatusBadRequest},
		"no es PDF":       {[]byte("hola mundo"), http.StatusUnsupportedMediaType},
		"de más de 30 MB": {grande, http.StatusRequestEntityTooLarge},
	} {
		if code, body := enviar(caso.pdf); code != caso.codigo {
			t.Errorf("%s: %d %s", nombre, code, body)
		}
	}
	if len(sst.dato) != 0 || len(nube.subidas) != 0 {
		t.Fatalf("un rechazo no debe guardar ni subir: %v %v", sst.dato, nube.subidas)
	}

	if code, body := enviar([]byte("%PDF-1.4 soporte")); code != http.StatusOK {
		t.Fatalf("PDF válido: %d %s", code, body)
	}
	patron := regexp.MustCompile(`^1035126774/validacion-sst/validacion-sst-[0-9a-f-]{36}\.pdf$`)
	if len(nube.subidas) != 1 || !patron.MatchString(nube.subidas[0]) {
		t.Fatalf("clave en S3: %v", nube.subidas)
	}
	if code, _ := enviar([]byte("%PDF-1.4 otro")); code != http.StatusConflict || len(nube.subidas) != 1 || len(nube.borradas) != 0 {
		t.Fatalf("el segundo intento no debe subir ni borrar: %d %v %v", code, nube.subidas, nube.borradas)
	}
}

func TestPermisoPDFValidacionSST(t *testing.T) {
	ruta := "/api/postulaciones/abc/validacion-sst/pdf"
	if !rutaDeArea(almacen.RolSST, http.MethodGet, ruta) {
		t.Error("SST debe poder leer el PDF")
	}
	for _, caso := range [][2]string{{almacen.RolSST, http.MethodPut}, {almacen.RolSIES24, http.MethodGet}, {almacen.RolPESV, http.MethodGet}} {
		if rutaDeArea(caso[0], caso[1], ruta) {
			t.Errorf("%s %s no debe tener acceso", caso[0], caso[1])
		}
	}
}
