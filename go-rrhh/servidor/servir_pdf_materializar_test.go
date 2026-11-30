package servidor

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"go-rrhh/configuracion"
	"go-rrhh/utilidades"
)

func getPDF(c *ControladorRRHH, ruta string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	c.ManejarServirPDF(rec, httptest.NewRequest(http.MethodGet, "/pdf?ruta="+url.QueryEscape(ruta), nil))
	return rec
}

func TestServirPDFFueraDeDescargasEs403(t *testing.T) {
	base := t.TempDir()
	fuera := filepath.Join(t.TempDir(), "x.pdf")
	os.WriteFile(fuera, []byte("%PDF"), 0o644)
	c := &ControladorRRHH{cfg: &configuracion.Configuracion{DirectorioDescargas: base}}
	for _, r := range []string{fuera, "../x.pdf", filepath.Join("..", "..", "x.pdf")} {
		if rec := getPDF(c, r); rec.Code != http.StatusForbidden {
			t.Errorf("ruta %q: código %d, quería 403", r, rec.Code)
		}
	}
}

func TestServirPDFMaterializaArchivoFaltante(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir()) // evita nombres cortos 8.3 de Windows
	ruta := filepath.Join(base, "123", "hojas-de-vida", "cv.pdf")
	llamadas := 0
	// S3 falso: al faltar el archivo local lo "descarga" escribiéndolo en disco.
	utilidades.MaterializadorArchivos = func(r string) {
		llamadas++
		os.MkdirAll(filepath.Dir(r), 0o755)
		os.WriteFile(r, []byte("%PDF-falso"), 0o644)
	}
	t.Cleanup(func() { utilidades.MaterializadorArchivos = nil })
	c := &ControladorRRHH{cfg: &configuracion.Configuracion{DirectorioDescargas: base}}
	rec := getPDF(c, ruta)
	if rec.Code != http.StatusOK || rec.Body.String() != "%PDF-falso" || llamadas != 1 {
		t.Fatalf("código=%d cuerpo=%q llamadas=%d", rec.Code, rec.Body.String(), llamadas)
	}
	// Sin materializador y archivo ausente: 404.
	utilidades.MaterializadorArchivos = nil
	if rec := getPDF(c, filepath.Join(base, "no.pdf")); rec.Code != http.StatusNotFound {
		t.Errorf("faltante sin S3: %d, quería 404", rec.Code)
	}
}
