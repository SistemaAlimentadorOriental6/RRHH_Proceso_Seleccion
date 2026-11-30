package servidor

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go-rrhh/almacen"
)

func TestLoteSIES24HTTPAutorizacion(t *testing.T) {
	casos := []struct {
		nombre, rol string
		cookie      bool
		quiere      int
	}{
		{"sin sesion", "", false, http.StatusUnauthorized},
		{"rol distinto", almacen.RolPESV, true, http.StatusForbidden},
		{"rrhh", almacen.RolRRHH, true, http.StatusOK},
	}
	manejadores := map[string]func(*ControladorRRHH) http.HandlerFunc{
		http.MethodGet:  func(c *ControladorRRHH) http.HandlerFunc { return c.ManejarLoteSIES24Estado },
		http.MethodPost: func(c *ControladorRRHH) http.HandlerFunc { return c.ManejarLoteSIES24Enviar },
	}
	for metodo, h := range manejadores {
		for _, tc := range casos {
			t.Run(metodo+" "+tc.nombre, func(t *testing.T) {
				b := &baseLoteFalsa{registro: map[string]string{}, personas: []almacen.PersonaValidacion{personaLote("1", "Ana", true)}}
				c := controladorLote(b, &correoLoteFalso{})
				c.sesionesVistas.guardar("tok", almacen.Usuario{ID: "u", Rol: tc.rol})
				req := httptest.NewRequest(metodo, "/api/validacion-personal/sies24-lote", nil)
				if tc.cookie {
					req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "tok"})
				}
				w := httptest.NewRecorder()
				h(c)(w, req)
				if w.Code != tc.quiere {
					t.Fatalf("código %d, se esperaba %d: %s", w.Code, tc.quiere, w.Body.String())
				}
			})
		}
	}
}
