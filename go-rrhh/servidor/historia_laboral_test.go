package servidor

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
)

var noviembre = time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

func copiar(t *testing.T, base, tipo, contenido string, ahora time.Time) bool {
	t.Helper()
	nuevo, err := copiarAHistoria(base, "1035126774", "Daniel Ochoa Castrillon", tipo, strings.NewReader(contenido), ahora)
	if err != nil {
		t.Fatal(err)
	}
	return nuevo
}

func TestCopiarAHistoriaEstructuraYVersiones(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "2026", "11. Noviembre", "1035126774 Daniel Ochoa Castrillon", "1. Selección", "1035126774")

	if !copiar(t, base, "licencia", "%PDF-a", noviembre) {
		t.Fatal("la primera copia debía escribirse")
	}
	if copiar(t, base, "licencia", "%PDF-a", noviembre) {
		t.Fatal("un archivo idéntico no se duplica")
	}
	if !copiar(t, base, "licencia", "%PDF-b", noviembre) {
		t.Fatal("uno distinto es una versión nueva")
	}
	if copiar(t, base, "licencia", "%PDF-b", noviembre) {
		t.Fatal("tampoco se duplica una versión ya guardada")
	}
	for nombre, quiere := range map[string]string{
		"1035126774 Licencia de conducción.pdf":   "%PDF-a",
		"1035126774 Licencia de conducción 2.pdf": "%PDF-b",
	} {
		if b, err := os.ReadFile(filepath.Join(dir, nombre)); err != nil || string(b) != quiere {
			t.Fatalf("%s = %q, %v", nombre, b, err)
		}
	}
	if lista, _ := os.ReadDir(dir); len(lista) != 2 {
		t.Fatalf("esperaba 2 archivos, hay %d", len(lista))
	}
}

func TestCopiarAHistoriaReutilizaLaCarpetaDeLaPersona(t *testing.T) {
	base := t.TempDir()
	previa := filepath.Join(base, "2026", "11. Noviembre", "1035126774 Ochoa Daniel")
	if err := os.MkdirAll(previa, 0o755); err != nil {
		t.Fatal(err)
	}
	copiar(t, base, "eps", "%PDF-a", time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC))
	if _, err := os.Stat(filepath.Join(previa, "1. Selección", "1035126774", "1035126774 Certificado de afiliación a la EPS.pdf")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "2027")); !os.IsNotExist(err) {
		t.Fatal("no debía crear otra carpeta de la persona")
	}
}

func TestCopiarAHistoriaNombreInvalidoYRutaCaida(t *testing.T) {
	base := t.TempDir()
	if _, err := copiarAHistoria(base, "123", " Ana ../..\\ <Ruiz>?. ", "cedula", strings.NewReader("%PDF-a"), noviembre); err != nil {
		t.Fatal(err)
	}
	lista, _ := os.ReadDir(filepath.Join(base, "2026", "11. Noviembre"))
	if len(lista) != 1 || lista[0].Name() != "123 Ana .. .. Ruiz" {
		t.Fatalf("carpeta saneada: %v", lista)
	}
	caida := filepath.Join(base, "no-existe")
	if _, err := copiarAHistoria(caida, "123", "Ana", "cedula", strings.NewReader("x"), noviembre); err == nil {
		t.Fatal("sin la ruta base debe fallar")
	}
	if _, err := os.Stat(caida); !os.IsNotExist(err) {
		t.Fatal("la ruta base nunca se crea")
	}
	if _, err := copiarAHistoria(base, "", "Ana", "cedula", strings.NewReader("x"), noviembre); err == nil {
		t.Fatal("sin cédula debe fallar")
	}
}

func TestCadaTipoDeDocumentoTieneTitulo(t *testing.T) {
	for tipo := range tiposDocumento {
		if titulosHistoria[tipo] == "" {
			t.Errorf("falta el título de %q", tipo)
		}
	}
}

type documentosHistoria struct {
	documentosBase
	lista []almacen.DocumentoCandidato
}

func (d documentosHistoria) PostulacionExiste(context.Context, string) (bool, error) {
	return true, nil
}
func (d documentosHistoria) DocumentosCandidato(context.Context, string) ([]almacen.DocumentoCandidato, error) {
	return d.lista, nil
}

func TestManejarCopiarHistoria(t *testing.T) {
	base := t.TempDir()
	c := &ControladorRRHH{
		cfg:        &configuracion.Configuracion{CarpetaHistoriaLaboral: base, DirectorioDescargas: t.TempDir()},
		trabajos:   trabajosConCedula{},
		nube:       &nubeSST{},
		documentos: documentosHistoria{lista: []almacen.DocumentoCandidato{{ID: "a", Tipo: "hoja_vida", ClaveAlmacen: "k"}}},
	}
	pedir := func() (int, string) {
		r := httptest.NewRequest(http.MethodPost, "/x", nil)
		r.SetPathValue("id", "01a201cc-8bbd-7adb-817e-c46540214aba")
		w := httptest.NewRecorder()
		c.ManejarCopiarHistoriaLaboral(w, r)
		b, _ := io.ReadAll(w.Body)
		return w.Code, strings.TrimSpace(string(b))
	}
	for _, quiere := range []string{`{"copiados":1,"existentes":0,"fallidos":0}`, `{"copiados":0,"existentes":1,"fallidos":0}`} {
		if codigo, cuerpo := pedir(); codigo != 200 || cuerpo != quiere {
			t.Fatalf("%d %s, quería %s", codigo, cuerpo, quiere)
		}
	}
	c.cfg.CarpetaHistoriaLaboral = ""
	if codigo, _ := pedir(); codigo != http.StatusServiceUnavailable {
		t.Fatalf("sin configurar: %d", codigo)
	}
}

func (d documentosHistoria) GuardarDocumentoCandidato(context.Context, almacen.DocumentoCandidato, bool) ([]almacen.DocumentoCandidato, error) {
	return nil, nil
}

// Con S3 el PDF pasa por un temporal: la copia debe leerlo antes de que se borre.
func TestSubirDocumentoCopiaAHistoria(t *testing.T) {
	base := t.TempDir()
	c := &ControladorRRHH{
		cfg:      &configuracion.Configuracion{CarpetaHistoriaLaboral: base, DirectorioDescargas: t.TempDir()},
		trabajos: trabajosConCedula{}, nube: &nubeSST{}, documentos: documentosHistoria{},
	}
	var cuerpo bytes.Buffer
	m := multipart.NewWriter(&cuerpo)
	parte, _ := m.CreateFormFile("archivo", "x.pdf")
	_, _ = parte.Write([]byte("%PDF-1.4 hoja"))
	_ = m.Close()
	r := httptest.NewRequest(http.MethodPost, "/x?tipo=hoja_vida", &cuerpo)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.SetPathValue("id", "01a201cc-8bbd-7adb-817e-c46540214aba")
	w := httptest.NewRecorder()
	c.ManejarSubirDocumento(w, r)
	c.copiasHistoria.Wait()
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	copias, _ := filepath.Glob(filepath.Join(base, "*", "*", "1035126774*", "1. Selección", "1035126774", "1035126774 Hoja de vida.pdf"))
	if len(copias) != 1 {
		t.Fatalf("no quedó la copia: %v", copias)
	}
}
