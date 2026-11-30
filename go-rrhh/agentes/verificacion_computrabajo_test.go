package agentes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestVerificacionAsistidaComputrabajo(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/Company/Offers", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("listo") {
			fmt.Fprint(w, "<h1>Mis ofertas</h1><p>No hay ofertas</p>")
			return
		}
		http.Redirect(w, r, "/Login", http.StatusFound)
	})
	mux.HandleFunc("/Login", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<!doctype html><form action="/verificar"><input id="UserName"><input type="password" name="Password"><button type="submit">Ingresar</button></form>`)
	})
	mux.HandleFunc("/verificar", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<p>Ayúdenos a confirmar que es usuario verificado y no un robot.</p>")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	t.Setenv("RRHH_CHROME_VISIBLE", "false")
	cfg := perfilChromePrueba(t)
	cfg.URLOfertas = srv.URL + "/Company/Offers"
	cfg.URLLogin = srv.URL + "/Login"
	cfg.UsuarioComputrabajo, cfg.ClaveComputrabajo = "prueba", "prueba"
	a := agenteConChrome(t, cfg)
	defer a.Cerrar()

	// Un portal local reproduce la navegación posterior a la aceptación del operador.
	t.Setenv("RRHH_CHROME_VISIBLE", "true")
	ctx, cancelar := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancelar()
	resultado := make(chan error, 1)
	go func() { resultado <- a.AsegurarAutenticacion(ctx) }()
	tab, cerrar := context.WithTimeout(a.sesion(), 8*time.Second)
	defer cerrar()
	if err := chromedp.Run(tab, chromedp.WaitVisible("p", chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-resultado:
		t.Fatalf("terminó mientras seguía el reto: %v", err)
	case <-time.After(time.Second):
	}
	if err := chromedp.Run(tab, chromedp.Navigate(cfg.URLOfertas+"?listo")); err != nil {
		t.Fatal(err)
	}
	if err := <-resultado; err != nil {
		t.Fatal(err)
	}
	if a.verificadaEn.IsZero() {
		t.Fatal("faltó registrar la sesión verificada")
	}

	t.Setenv("RRHH_CHROME_VISIBLE", "false")
	a.invalidarVerificacion()
	if err := a.AsegurarAutenticacion(ctx); !errors.Is(err, ErrDesafioVerificacion) {
		t.Fatalf("sin ventana se esperaba el error de verificación: %v", err)
	}
}
