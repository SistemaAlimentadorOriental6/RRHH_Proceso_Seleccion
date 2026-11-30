package almacenamiento

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

func TestEsObjetoNoEncontrado(t *testing.T) {
	casos := map[string]struct {
		err    error
		quiere bool
	}{
		"NoSuchKey":      {&s3types.NoSuchKey{}, true},
		"API NoSuchKey":  {&smithy.GenericAPIError{Code: "NoSuchKey"}, true},
		"API NotFound":   {&smithy.GenericAPIError{Code: "NotFound"}, true},
		"HTTP 404":       {&smithyhttp.ResponseError{Response: &smithyhttp.Response{Response: &http.Response{StatusCode: http.StatusNotFound}}}, true},
		"AccessDenied":   {&smithy.GenericAPIError{Code: "AccessDenied"}, false},
		"error genérico": {errors.New("red caída"), false},
	}
	for nombre, c := range casos {
		if got := esObjetoNoEncontrado(c.err); got != c.quiere {
			t.Errorf("%s: got %v, quería %v", nombre, got, c.quiere)
		}
	}
}

func TestURLObjeto(t *testing.T) {
	s := &S3{bucket: "mi-bucket-rrhh", region: "us-east-1"}
	got := s.URLObjeto("1035126774/procesos-completados/consentimiento-informado/FT-RH-04-consentimiento-informado.pdf")
	quiere := "https://mi-bucket-rrhh.s3.us-east-1.amazonaws.com/1035126774/procesos-completados/consentimiento-informado/FT-RH-04-consentimiento-informado.pdf"
	if got != quiere {
		t.Fatalf("URLObjeto = %q, quería %q", got, quiere)
	}
}

func TestClaveCandidato(t *testing.T) {
	largo := strings.Repeat("a", 200)
	casos := []struct{ ced, cat, nom, quiere string }{
		{"1.035.126-774", CategoriaHojasDeVida, "cv.pdf", "1035126774/hojas-de-vida/cv.pdf"},
		{"123", CategoriaPerfil, "../../etc/passwd", "123/perfil/passwd"},
		{"123", CategoriaCapturas, `C:\tmp\foto 1.png`, "123/capturas/foto_1.png"},
		{"123", CategoriaCapturas, "..", "123/capturas/_"},
		{"123", CategoriaCapturas, "", "123/capturas/_"},
		{"123", CategoriaCapturas, "ñandú.txt", "123/capturas/_and_.txt"},
		{"123", CategoriaCapturas, largo, "123/capturas/" + largo[:120]},
		{"", CategoriaPerfil, "x.pdf", ""},
		{"abc", CategoriaPerfil, "x.pdf", ""},
	}
	for _, c := range casos {
		if got := ClaveCandidato(c.ced, c.cat, c.nom); got != c.quiere {
			t.Errorf("ClaveCandidato(%q,%q,%q) = %q, quería %q", c.ced, c.cat, c.nom, got, c.quiere)
		}
	}
}

func TestContentTypePorExtension(t *testing.T) {
	for ruta, quiere := range map[string]string{
		"a.PDF": "application/pdf", "a.jpeg": "image/jpeg", "a.png": "image/png",
		"a.json": "application/json", "a.xyz": "application/octet-stream", "a": "application/octet-stream",
	} {
		if got := contentTypePorExtension(ruta); got != quiere {
			t.Errorf("%s: got %q, quería %q", ruta, got, quiere)
		}
	}
}
