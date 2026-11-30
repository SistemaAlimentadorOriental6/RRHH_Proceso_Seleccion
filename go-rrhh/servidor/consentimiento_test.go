package servidor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/almacenamiento"
)

type consentimientosFalsos struct {
	mu          sync.Mutex
	porCedula   map[string]*almacen.ConsentimientoInformado
	porID       map[string]*almacen.ConsentimientoInformado
	urlGuardada string
	errSave     error
	guardados   int
}

func (f *consentimientosFalsos) GuardarConsentimiento(_ context.Context, _ string, e almacen.EnvioConsentimiento, urlPDF string) (almacen.ConsentimientoInformado, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.errSave != nil {
		return almacen.ConsentimientoInformado{}, f.errSave
	}
	f.guardados++
	f.urlGuardada = urlPDF
	c := almacen.ConsentimientoInformado{
		ID:            "01950000-0000-7000-8000-000000000001",
		Lugar:         almacen.LugarConsentimiento,
		Fecha:         e.Fecha,
		Nombre:        e.Nombre,
		Cedula:        e.Cedula,
		Proposito:     e.Proposito,
		PropositoOtro: e.PropositoOtro,
		URLPDF:        urlPDF,
		FirmadoEn:     time.Now().UTC(),
	}
	if f.porCedula == nil {
		f.porCedula = map[string]*almacen.ConsentimientoInformado{}
	}
	if f.porID == nil {
		f.porID = map[string]*almacen.ConsentimientoInformado{}
	}
	f.porCedula[e.Cedula] = &c
	f.porID[c.ID] = &c
	return c, nil
}

func (f *consentimientosFalsos) ConsentimientoDe(_ context.Context, cedula string) (*almacen.ConsentimientoInformado, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.porCedula[cedula], nil
}

func (f *consentimientosFalsos) ConsentimientoPorID(_ context.Context, id string) (*almacen.ConsentimientoInformado, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.porID[id], nil
}

func (f *consentimientosFalsos) ListarConsentimientos(context.Context, almacen.FiltroPersonas) ([]almacen.ConsentimientoInformado, error) {
	return nil, nil
}

type generadorPDFFalso struct {
	pdf      []byte
	err      error
	bloquear chan struct{}
	llamadas atomic.Int32
}

func (g *generadorPDFFalso) GenerarPDF(_ context.Context, _ almacen.ConsentimientoInformado) ([]byte, error) {
	g.llamadas.Add(1)
	if g.bloquear != nil {
		<-g.bloquear
	}
	if g.err != nil {
		return nil, g.err
	}
	return g.pdf, nil
}

type nubePDFFalsa struct {
	mu       sync.Mutex
	objetos  map[string][]byte
	borrados []string
	errSubir error
	errAbrir error
}

func (n *nubePDFFalsa) SubirPDF(context.Context, string, string) error { return nil }

func (n *nubePDFFalsa) SubirPDFBytes(_ context.Context, clave string, contenido []byte) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.errSubir != nil {
		return n.errSubir
	}
	if n.objetos == nil {
		n.objetos = map[string][]byte{}
	}
	n.objetos[clave] = append([]byte(nil), contenido...)
	return nil
}

func (n *nubePDFFalsa) Abrir(_ context.Context, clave string) (io.ReadCloser, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.errAbrir != nil {
		return nil, n.errAbrir
	}
	b, ok := n.objetos[clave]
	if !ok {
		return nil, almacenamiento.ErrObjetoNoEncontrado
	}
	return io.NopCloser(bytes.NewReader(append([]byte(nil), b...))), nil
}

func (n *nubePDFFalsa) Borrar(_ context.Context, clave string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.borrados = append(n.borrados, clave)
	delete(n.objetos, clave)
	return nil
}

func (n *nubePDFFalsa) URLObjeto(clave string) string {
	return "https://bucket-rrhh.s3.us-east-1.amazonaws.com/" + strings.TrimPrefix(clave, "/")
}

func (n *nubePDFFalsa) contenido(clave string) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return string(n.objetos[clave])
}

func envioConsentimientoValido() almacen.EnvioConsentimiento {
	firma := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nfirma"))
	return almacen.EnvioConsentimiento{
		Fecha:     "2026-11-23",
		Nombre:    "Daniel Ochoa",
		Cedula:    "1035126774",
		Proposito: "ingreso",
		Acepta:    true,
		Firma:     firma,
	}
}

func TestClavePDFConsentimiento(t *testing.T) {
	got := clavePDFConsentimiento("1035126774")
	quiere := "1035126774/procesos-completados/consentimiento-informado/FT-RH-04-consentimiento-informado.pdf"
	if got != quiere {
		t.Fatalf("clave = %q, quería %q", got, quiere)
	}
	if extraida := claveDesdeURL("https://bucket-rrhh.s3.us-east-1.amazonaws.com/" + quiere); extraida != quiere {
		t.Fatalf("claveDesdeURL = %q, quería %q", extraida, quiere)
	}
}

func TestServicioConsentimientoRespondeInmediatoYGeneraEnSegundoPlano(t *testing.T) {
	base := &consentimientosFalsos{}
	liberar := make(chan struct{})
	gen := &generadorPDFFalso{pdf: []byte("%PDF-1.7 segundo plano"), bloquear: liberar}
	nube := &nubePDFFalsa{}
	var wg sync.WaitGroup
	svc := NuevoServicioConsentimiento(base, gen, nube, &wg)

	// Debe responder de inmediato aunque la generación del PDF siga bloqueada en segundo plano.
	guardado, err := svc.RegistrarYGuardarPDF(context.Background(), "usuario-1", envioConsentimientoValido())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	claveEsperada := "1035126774/procesos-completados/consentimiento-informado/FT-RH-04-consentimiento-informado.pdf"
	urlEsperada := "https://bucket-rrhh.s3.us-east-1.amazonaws.com/" + claveEsperada
	if base.urlGuardada != urlEsperada || guardado.URLPDF != urlEsperada || guardado.Firma != "" {
		t.Fatalf("en BD debía quedar la URL de S3 y sin PNG: urlBD=%q urlResp=%q firma=%q", base.urlGuardada, guardado.URLPDF, guardado.Firma)
	}

	// Si alguien pide el PDF mientras todavía se genera en segundo plano, espera y recibe el PDF de S3.
	resultadoPDF := make(chan string, 1)
	go func() {
		_, lector, err := svc.ObtenerPDF(context.Background(), guardado.ID)
		if err != nil {
			resultadoPDF <- "ERR:" + err.Error()
			return
		}
		b, _ := io.ReadAll(lector)
		_ = lector.Close()
		resultadoPDF <- string(b)
	}()

	close(liberar)
	wg.Wait()

	if got := <-resultadoPDF; got != "%PDF-1.7 segundo plano" {
		t.Fatalf("ObtenerPDF devolvió %q, quería el PDF recién subido a S3", got)
	}
	if nube.contenido(claveEsperada) != "%PDF-1.7 segundo plano" {
		t.Fatalf("no quedó el PDF en S3 bajo %q", claveEsperada)
	}
	if gen.llamadas.Load() != 1 || base.guardados != 1 {
		t.Fatalf("llamadas gen=%d guardados=%d, quería 1 y 1", gen.llamadas.Load(), base.guardados)
	}

	// Segundo envío con la misma cédula es idempotente: no vuelve a generar ni a subir.
	repetido, err := svc.RegistrarYGuardarPDF(context.Background(), "usuario-1", envioConsentimientoValido())
	if err != nil {
		t.Fatalf("error en reenvío idempotente: %v", err)
	}
	if repetido.ID != guardado.ID || gen.llamadas.Load() != 1 || base.guardados != 1 {
		t.Fatalf("el reenvío no fue idempotente: gen=%d guardados=%d", gen.llamadas.Load(), base.guardados)
	}
}

func TestServicioConsentimientoSinS3NoGuardaLocalNiEnBase(t *testing.T) {
	base := &consentimientosFalsos{}
	gen := &generadorPDFFalso{pdf: []byte("%PDF-1.7")}
	svc := NuevoServicioConsentimiento(base, gen, nil, nil)

	_, err := svc.RegistrarYGuardarPDF(context.Background(), "usuario-1", envioConsentimientoValido())
	if !errors.Is(err, ErrAlmacenS3NoConfigurado) {
		t.Fatalf("esperaba ErrAlmacenS3NoConfigurado, llegó %v", err)
	}
	if gen.llamadas.Load() != 0 || base.guardados != 0 {
		t.Fatalf("no debía generar ni guardar sin S3: gen=%d guardados=%d", gen.llamadas.Load(), base.guardados)
	}
}

func TestServicioConsentimientoErrorEnBaseNoLanzaSegundoPlano(t *testing.T) {
	base := &consentimientosFalsos{errSave: errors.New("fallo mysql")}
	gen := &generadorPDFFalso{pdf: []byte("%PDF-1.7")}
	nube := &nubePDFFalsa{}
	var wg sync.WaitGroup
	svc := NuevoServicioConsentimiento(base, gen, nube, &wg)

	_, err := svc.RegistrarYGuardarPDF(context.Background(), "usuario-1", envioConsentimientoValido())
	if err == nil {
		t.Fatal("esperaba error por fallo de base de datos")
	}
	wg.Wait()
	if gen.llamadas.Load() != 0 || len(nube.objetos) != 0 {
		t.Fatalf("no debía generar ni subir a S3 si falló la base: gen=%d objetos=%v", gen.llamadas.Load(), nube.objetos)
	}
}

func TestObtenerPDFLeePorURLDeS3YRespaldaHeredados(t *testing.T) {
	clave := clavePDFConsentimiento("1035126774")
	urlS3 := "https://bucket-rrhh.s3.us-east-1.amazonaws.com/" + clave
	con := &almacen.ConsentimientoInformado{
		ID: "id-1", Lugar: almacen.LugarConsentimiento, Fecha: "2026-11-23",
		Nombre: "Daniel Ochoa", Cedula: "1035126774", Proposito: "ingreso", URLPDF: urlS3,
	}
	base := &consentimientosFalsos{porID: map[string]*almacen.ConsentimientoInformado{"id-1": con}}
	gen := &generadorPDFFalso{pdf: []byte("%PDF-generado")}
	nube := &nubePDFFalsa{objetos: map[string][]byte{clave: []byte("%PDF-desde-s3")}}
	svc := NuevoServicioConsentimiento(base, gen, nube, nil)

	_, lector, err := svc.ObtenerPDF(context.Background(), "id-1")
	if err != nil {
		t.Fatalf("error leyendo desde S3: %v", err)
	}
	contenido, _ := io.ReadAll(lector)
	_ = lector.Close()
	if string(contenido) != "%PDF-desde-s3" || gen.llamadas.Load() != 0 {
		t.Fatalf("debía servir directo desde S3 sin generar: %q, gen=%d", string(contenido), gen.llamadas.Load())
	}

	// Registro sin firma PNG y sin objeto en S3 debe devolver ErrNoEncontrado (no genera un PDF sin firma).
	delete(nube.objetos, clave)
	if _, _, err := svc.ObtenerPDF(context.Background(), "id-1"); !errors.Is(err, ErrNoEncontrado) {
		t.Fatalf("esperaba ErrNoEncontrado si falta en S3 y no hay PNG heredado, llegó %v", err)
	}

	// Registro heredado con firma PNG en base: se genera y se respalda en S3.
	con.URLPDF = ""
	con.Firma = envioConsentimientoValido().Firma
	_, lector2, err := svc.ObtenerPDF(context.Background(), "id-1")
	if err != nil {
		t.Fatalf("error en respaldo heredado: %v", err)
	}
	contenido2, _ := io.ReadAll(lector2)
	_ = lector2.Close()
	if string(contenido2) != "%PDF-generado" || gen.llamadas.Load() != 1 || nube.contenido(clave) != "%PDF-generado" {
		t.Fatalf("debía generar y subir a S3: contenido=%q gen=%d s3=%q", string(contenido2), gen.llamadas.Load(), nube.contenido(clave))
	}
}

func TestManejarConsentimientoHTTPGuardaURLDeS3EnSegundoPlano(t *testing.T) {
	base := &consentimientosFalsos{}
	gen := &generadorPDFFalso{pdf: []byte("%PDF-1.7 http")}
	nube := &nubePDFFalsa{}
	ctrl := &ControladorRRHH{
		consentimientos:            base,
		nube:                       nube,
		generadorPDFConsentimiento: gen,
	}
	ctrl.sesionesVistas.guardar("tok-prueba", almacen.Usuario{
		ID:     "u-1",
		Nombre: "Daniel Ochoa",
		Cedula: "1035126774",
		Rol:    almacen.RolCandidato,
	})

	cuerpo, _ := json.Marshal(envioConsentimientoValido())
	req := httptest.NewRequest(http.MethodPost, rutaConsentimiento, bytes.NewReader(cuerpo))
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "tok-prueba"})
	rec := httptest.NewRecorder()

	ctrl.ManejarConsentimiento(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("código HTTP = %d, cuerpo = %s", rec.Code, rec.Body.String())
	}
	ctrl.refrescos.Wait()

	clave := "1035126774/procesos-completados/consentimiento-informado/FT-RH-04-consentimiento-informado.pdf"
	urlEsperada := "https://bucket-rrhh.s3.us-east-1.amazonaws.com/" + clave
	if nube.contenido(clave) != "%PDF-1.7 http" {
		t.Fatalf("no se guardó el PDF en S3 en segundo plano: %v", nube.objetos)
	}
	if base.urlGuardada != urlEsperada {
		t.Fatalf("url guardada en BD = %q, quería %q", base.urlGuardada, urlEsperada)
	}
}
