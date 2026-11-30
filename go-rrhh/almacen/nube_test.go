package almacen

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nubeFalsa es un bucket en memoria; falla si error != nil.
type nubeFalsa struct {
	objetos map[string][]byte
	error   error
}

func (n *nubeFalsa) SubirArchivo(_ context.Context, clave, ruta string) error {
	if n.error != nil {
		return n.error
	}
	b, err := os.ReadFile(ruta)
	if err != nil {
		return err
	}
	if n.objetos == nil {
		n.objetos = map[string][]byte{}
	}
	n.objetos[clave] = b
	return nil
}

func (n *nubeFalsa) DescargarA(_ context.Context, clave, ruta string) error {
	b, ok := n.objetos[clave]
	if !ok {
		return errors.New("no existe")
	}
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	return os.WriteFile(ruta, b, 0o644)
}

func almacenConNube(t *testing.T, nube NubeArchivos, borrar bool, claves *[]string) (*Almacen, string) {
	t.Helper()
	a, _ := nuevoAlmacenStub(t,
		func(q string, args []driver.NamedValue) (consultaStub, error) {
			if strings.Contains(q, "SELECT clave_almacen") {
				return consultaStub{cols: []string{"clave_almacen"}, rows: [][]driver.Value{{"123/capturas/adres.jpg"}}}, nil
			}
			return consultaStub{}, nil
		},
		func(q string, args []driver.NamedValue) (int64, int64, error) {
			if strings.Contains(q, "SET clave_almacen") && claves != nil {
				*claves = append(*claves, args[0].Value.(string))
			}
			return 0, 1, nil
		})
	dir := t.TempDir()
	a.descargas = dir
	a.UsarNube(nube, borrar)
	return a, dir
}

func escribir(t *testing.T, ruta, contenido string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ruta, []byte(contenido), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSubirArchivosClaveYBorrado(t *testing.T) {
	nube := &nubeFalsa{}
	var claves []string
	a, dir := almacenConNube(t, nube, true, &claves)
	escribir(t, filepath.Join(dir, "o", "adres.jpg"), "img")
	escribir(t, filepath.Join(dir, "o", "cv.pdf"), "pdf")
	fuera := filepath.Join(t.TempDir(), "foto.jpg")
	escribir(t, fuera, "foto")

	a.subirArchivos(context.Background(), "1.035.126-774", []byte("p"), []archivo{
		{tipo: "captura", etapa: sql.NullString{String: "adres", Valid: true}, ruta: "o/adres.jpg"},
		{tipo: "cv_pdf", ruta: "o/cv.pdf"},
		{tipo: "foto", ruta: fuera},
	})

	for _, k := range []string{"1035126774/capturas/70_adres.jpg", "1035126774/hojas-de-vida/70_cv_pdf.pdf", "1035126774/perfil/70_foto.jpg"} {
		if _, ok := nube.objetos[k]; !ok {
			t.Errorf("falta la clave %s: %v", k, nube.objetos)
		}
	}
	if len(claves) != 3 {
		t.Errorf("debía anotar 3 claves, anotó %v", claves)
	}
	if _, err := os.Stat(filepath.Join(dir, "o", "adres.jpg")); !os.IsNotExist(err) {
		t.Error("el local dentro de descargas debía borrarse tras subir")
	}
	if _, err := os.Stat(fuera); err != nil {
		t.Error("un archivo fuera de descargas no se debe borrar")
	}
}

func TestSubirArchivosFalloConservaLocal(t *testing.T) {
	a, dir := almacenConNube(t, &nubeFalsa{error: errors.New("s3 caído")}, true, nil)
	ruta := filepath.Join(dir, "o", "cv.pdf")
	escribir(t, ruta, "pdf")
	a.subirArchivos(context.Background(), "123", []byte("p"), []archivo{{tipo: "cv_pdf", ruta: "o/cv.pdf"}})
	if _, err := os.Stat(ruta); err != nil {
		t.Fatal("si S3 falla el local debe conservarse")
	}
}

func TestSubirArchivosRutaCompartidaSubeAmbasYBorraAlFinal(t *testing.T) {
	nube := &nubeFalsa{}
	a, dir := almacenConNube(t, nube, true, nil)
	ruta := filepath.Join(dir, "o", "cv.pdf")
	escribir(t, ruta, "pdf")
	a.subirArchivos(context.Background(), "123", []byte("p"), []archivo{
		{tipo: "cv_pdf", ruta: "o/cv.pdf"}, {tipo: "cv_original", ruta: "o/cv.pdf"},
	})
	if len(nube.objetos) != 2 {
		t.Fatalf("debían subirse las dos filas del mismo archivo: %v", nube.objetos)
	}
	if _, err := os.Stat(ruta); !os.IsNotExist(err) {
		t.Error("el local debía borrarse al final")
	}
}

func TestSubirArchivosCedulaNoNumericaNoSube(t *testing.T) {
	nube := &nubeFalsa{}
	a, dir := almacenConNube(t, nube, true, nil)
	escribir(t, filepath.Join(dir, "o", "cv.pdf"), "pdf")
	a.subirArchivos(context.Background(), "AB123", []byte("p"), []archivo{{tipo: "cv_pdf", ruta: "o/cv.pdf"}})
	if len(nube.objetos) != 0 {
		t.Fatal("una cédula con letras chocaría con otra: no se sube")
	}
}

func TestSubirArchivosSinCedulaNoSube(t *testing.T) {
	nube := &nubeFalsa{}
	a, dir := almacenConNube(t, nube, true, nil)
	ruta := filepath.Join(dir, "o", "cv.pdf")
	escribir(t, ruta, "pdf")
	a.subirArchivos(context.Background(), "", []byte("p"), []archivo{{tipo: "cv_pdf", ruta: "o/cv.pdf"}})
	if len(nube.objetos) != 0 {
		t.Fatal("sin cédula no se sube")
	}
	if _, err := os.Stat(ruta); err != nil {
		t.Fatal("sin cédula el local se conserva")
	}
}

func TestMaterializarBajaArchivoFaltante(t *testing.T) {
	nube := &nubeFalsa{objetos: map[string][]byte{"123/capturas/adres.jpg": []byte("img")}}
	a, dir := almacenConNube(t, nube, false, nil)
	ruta := filepath.Join(dir, "o", "adres.jpg")
	if err := a.Materializar(context.Background(), ruta); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ruta); string(b) != "img" {
		t.Fatalf("no se bajó el archivo: %q", b)
	}
	// Fuera de descargas nunca se escribe.
	if err := a.Materializar(context.Background(), filepath.Join(t.TempDir(), "x.jpg")); err == nil {
		t.Fatal("debía rechazar una ruta fuera de descargas")
	}
}
