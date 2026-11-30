package servidor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"io"
	"strings"
	"testing"
)

func TestGuardarPDF(t *testing.T) {
	dir := t.TempDir()
	casos := map[string]struct {
		contenido string
		quiere    error
	}{
		"pdf válido":       {"%PDF-1.7 contenido", nil},
		"no es pdf":        {"MZ ejecutable", errNoEsPDF},
		"vacío":            {"", errNoEsPDF},
		"supera los 40 MB": {"%PDF-" + strings.Repeat("a", maxBytesDocumento), errDocumentoGrande},
		"justo en el tope": {"%PDF-" + strings.Repeat("a", maxBytesDocumento-5), nil},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			destino := filepath.Join(dir, strings.ReplaceAll(nombre, " ", "_")+".pdf")
			n, err := guardarPDF(destino, strings.NewReader(c.contenido))
			if !errors.Is(err, c.quiere) {
				t.Fatalf("error = %v, quería %v", err, c.quiere)
			}
			if c.quiere == nil {
				if n != int64(len(c.contenido)) {
					t.Fatalf("bytes = %d, quería %d", n, len(c.contenido))
				}
				if _, err := os.Stat(destino); err != nil {
					t.Fatalf("no quedó el archivo: %v", err)
				}
			}
		})
	}
}

func TestNombreArchivoSinRuta(t *testing.T) {
	for entrada, quiere := range map[string]string{
		`..\..\secreto.pdf`: "secreto.pdf",
		"../x/cedula.pdf":   "cedula.pdf",
		"":                  "documento.pdf",
	} {
		if got := nombreArchivo(entrada); got != quiere {
			t.Errorf("nombreArchivo(%q) = %q, quería %q", entrada, got, quiere)
		}
	}
}

func TestRutaPublicaDocumentos(t *testing.T) {
	if !rutaPublica(rutaDocumentosCandidato + "abc") {
		t.Fatal("la carga de documentos debe ser pública")
	}
}

func TestClaveDocumento(t *testing.T) {
	id := "01a1c7b4-0be5-7e2b-b61a-b320bafc9e05"
	if got, quiere := claveDocumento("1035126774", "cedula", false, id, "mi cédula.pdf"), "1035126774/documentos-personales/cedula.pdf"; got != quiere {
		t.Errorf("un solo archivo: %q, quería %q", got, quiere)
	}
	if got, quiere := claveDocumento("1035126774", "certificados_laborales", true, id, "../Cert Empresa (1).pdf"), "1035126774/documentos-personales/certificados_laborales_01a1c7b4_Cert_Empresa_1_.pdf"; got != quiere {
		t.Errorf("varios archivos: %q, quería %q", got, quiere)
	}
}

type nubeFalsa struct{ subidas chan struct{} }

func (n nubeFalsa) SubirPDF(context.Context, string, string) error {
	n.subidas <- struct{}{}
	return nil
}
func (nubeFalsa) Borrar(context.Context, string) error { return nil }
func (nubeFalsa) Abrir(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}

func TestSubirConCupoSinTurnoDevuelveOcupado(t *testing.T) {
	for i := 0; i < cap(cupoS3); i++ {
		cupoS3 <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(cupoS3); i++ {
			<-cupoS3
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := subirConCupo(ctx, nubeFalsa{make(chan struct{}, 1)}, "k", "r"); !errors.Is(err, context.Canceled) {
		t.Fatalf("con el cupo lleno y el contexto cancelado esperaba Canceled, llegó %v", err)
	}
}

func TestSubirConCupoLiberaElTurno(t *testing.T) {
	n := nubeFalsa{make(chan struct{}, 1)}
	if err := subirConCupo(context.Background(), n, "k", "r"); err != nil {
		t.Fatal(err)
	}
	if len(cupoS3) != 0 {
		t.Fatal("el turno no se liberó")
	}
}
