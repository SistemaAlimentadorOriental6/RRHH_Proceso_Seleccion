package orquestador

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

type escritorConContacto struct {
	correo, celular string
	llamadas        int
	alGuardar       func() // simula lo que hace el guardado real (p. ej. subir a S3 y borrar el local)
}

func (e *escritorConContacto) GuardarCandidato(_ context.Context, _ modelos.OfertaLaboral, c *modelos.Candidato) error {
	c.PostulacionID = "0123456789abcdef0123456789abcdef"
	if e.alGuardar != nil {
		e.alGuardar()
	}
	return nil
}

func (e *escritorConContacto) GuardarContactoCV(_ context.Context, _, correo, celular string) error {
	e.llamadas++
	e.correo, e.celular = correo, celular
	return nil
}

func TestGuardarEnBaseGuardaElCelularPropioDeLaHojaDeVida(t *testing.T) {
	e := &escritorConContacto{}
	c := &modelos.Candidato{Cedula: "1035126774", TextoPerfil: "CC 1035126774\nTel fijo 604 444 1234\nCel 311 234 5678 juan@x.com\nReferencias\nAna 300 111 2233"}
	if err := guardarEnBase(e, modelos.OfertaLaboral{ID: "1"}, c); err != nil {
		t.Fatal(err)
	}
	if e.llamadas != 1 || e.celular != "3112345678" || e.correo != "juan@x.com" {
		t.Errorf("contacto guardado: %+v", e)
	}
}

func TestGuardarEnBaseSinCelularAtribuibleNoGuardaNada(t *testing.T) {
	e := &escritorConContacto{}
	c := &modelos.Candidato{TextoPerfil: "EXPERIENCIA LABORAL\nTransportes ABC\nJefe inmediato: Pedro\nTeléfono: 300 111 2233\nCorreo: pedro@abc.com"}
	if err := guardarEnBase(e, modelos.OfertaLaboral{ID: "1"}, c); err != nil {
		t.Fatal(err)
	}
	if e.llamadas != 0 {
		t.Errorf("no debía guardar el contacto del jefe: %+v", e)
	}
}

// El contacto se lee del archivo antes de guardar: el guardado puede subirlo a S3 y borrar la copia local, y
// leerlo después lo volvería a bajar. Un archivo que ya no está en disco tampoco se baja.
func TestGuardarEnBaseNoRematerializaDeS3(t *testing.T) {
	var bajados []string
	utilidades.MaterializadorArchivos = func(r string) { bajados = append(bajados, r) }
	t.Cleanup(func() { utilidades.MaterializadorArchivos = nil })

	dir := t.TempDir()
	docx := filepath.Join(dir, "cv.docx")
	f, err := os.Create(docx)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		`<w:p><w:r><w:t>Celular 311 234 5678</w:t></w:r></w:p></w:body></w:document>`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	e := &escritorConContacto{alGuardar: func() { _ = os.Remove(docx) }}
	c := &modelos.Candidato{RutaCVOriginal: docx, RutaPDF: filepath.Join(dir, "ya-subido.pdf")}
	if err := guardarEnBase(e, modelos.OfertaLaboral{ID: "1"}, c); err != nil {
		t.Fatal(err)
	}
	if e.celular != "3112345678" {
		t.Errorf("celular del archivo: %+v", e)
	}
	if len(bajados) != 0 {
		t.Errorf("no debía bajar de S3: %v", bajados)
	}
}
