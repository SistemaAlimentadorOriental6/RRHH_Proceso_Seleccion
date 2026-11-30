package agentes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// fichaFalsa imita la ficha: el <li> con icono "Identificación" y el valor en span.w100.
func fichaFalsa(cedula string) string {
	return `<!doctype html><html><body><ul><li><span class="icon" title="Identificación"></span><span class="w100">` +
		cedula + `</span></li></ul><section>` + strings.Repeat("Experiencia laboral del candidato. ", 20) + `</section></body></html>`
}

func idPestana(ctx context.Context) string {
	if c := chromedp.FromContext(ctx); c != nil && c.Target != nil {
		return string(c.Target.TargetID)
	}
	return ""
}

// La pestaña de fichas se reutiliza entre candidatos, cada uno lee su propia ficha, y una ficha
// fallida o cancelada la descarta para que la siguiente abra otra.
func TestCargarFichaReutilizaLaPestanaYLaDescartaAnteFallos(t *testing.T) {
	servidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			_, _ = w.Write([]byte(fichaFalsa("1.020.486.502")))
		case "/b":
			_, _ = w.Write([]byte(fichaFalsa("1037111222")))
		case "/lenta":
			time.Sleep(3 * time.Second)
			_, _ = w.Write([]byte(fichaFalsa("1")))
		default: // conexión cortada sin respuesta: la navegación falla
			if con, _, err := w.(http.Hijacker).Hijack(); err == nil {
				_ = con.Close()
			}
		}
	}))
	defer servidor.Close()

	ses := chromeParaPruebas(t)
	if err := chromedp.Run(ses); err != nil {
		t.Fatal(err)
	}
	a := &AgenteComputrabajo{cortacircuitos: NuevoCortacircuitosComputrabajo(), sesionCtx: context.WithoutCancel(ses)} // sin el plazo de 60 s de la prueba
	a.ConConfiguracionRitmo(ConfiguracionRitmoComputrabajo{})

	leer := func(ctx context.Context, ruta string) (*fichaCandidato, error) {
		return a.cargarFicha(ctx, servidor.URL+ruta, t.TempDir(), "p")
	}
	f, err := leer(context.Background(), "/a")
	if err != nil || f.Datos.Doc != "1020486502" {
		t.Fatalf("ficha a: %+v, %v", f, err)
	}
	primera := idPestana(a.tabFicha)
	f, err = leer(context.Background(), "/b")
	if err != nil || f.Datos.Doc != "1037111222" {
		t.Fatalf("ficha b: %+v, %v", f, err)
	}
	if idPestana(a.tabFicha) != primera || a.tabFicha.Err() != nil {
		t.Fatal("la segunda ficha debía reutilizar la pestaña")
	}

	// Una navegación fallida descarta la pestaña y la siguiente ficha abre otra que sí funciona.
	if _, err := leer(context.Background(), "/caida"); err == nil {
		t.Fatal("la ficha caída debía fallar")
	}
	if a.tabFicha.Err() == nil {
		t.Fatal("tras un fallo la pestaña debía descartarse")
	}
	if f, err := leer(context.Background(), "/a"); err != nil || f.Datos.Doc != "1020486502" || idPestana(a.tabFicha) == primera {
		t.Fatalf("tras descartar debía abrirse otra pestaña: %v", err)
	}

	// Cancelar al llamador a mitad de la carga cierra la pestaña.
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if _, err := leer(ctx, "/lenta"); err == nil {
		t.Fatal("la ficha cancelada debía fallar")
	}
	if a.tabFicha.Err() == nil {
		t.Fatal("tras la cancelación la pestaña debía descartarse")
	}

	// Con la pestaña reutilizable ocupada, la ficha usa una propia y no la toca.
	if _, err := leer(context.Background(), "/a"); err != nil {
		t.Fatal(err)
	}
	reservada := idPestana(a.tabFicha)
	a.muFicha.Lock()
	f, err = leer(context.Background(), "/b")
	a.muFicha.Unlock()
	if err != nil || f.Datos.Doc != "1037111222" || idPestana(a.tabFicha) != reservada || a.tabFicha.Err() != nil {
		t.Fatalf("con la pestaña ocupada debía usar otra: %v", err)
	}
}

// Los valores por defecto de opcionesChromeNativas no pisan los que pasa el llamador (ADRES, SIMIT, SIMA).
func TestOpcionesChromeExtraGananALosPorDefecto(t *testing.T) {
	medir := func(extra ...chromedp.ExecAllocatorOption) (ancho int, idioma string) {
		chromeParaPruebas(t) // solo para saltar si no hay Chrome
		alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opcionesChromeNativas(true, extra...)...)
		defer cancelAlloc()
		ctx, cancel := chromedp.NewContext(alloc)
		defer cancel()
		ctx, cancelPlazo := context.WithTimeout(ctx, 30*time.Second)
		defer cancelPlazo()
		if err := chromedp.Run(ctx, chromedp.Evaluate(`window.outerWidth`, &ancho), chromedp.Evaluate(`navigator.language`, &idioma)); err != nil {
			t.Fatal(err)
		}
		return ancho, idioma
	}
	// Chrome en Windows no trae interfaz es-CO y la mapea a es-419: basta con que sea español.
	if ancho, idioma := medir(); ancho != 1366 || !strings.HasPrefix(idioma, "es") {
		t.Errorf("por defecto: ancho %d, idioma %q", ancho, idioma)
	}
	if ancho, _ := medir(chromedp.Flag("window-size", "800,600")); ancho != 800 {
		t.Errorf("window-size del llamador debía ganar: ancho %d", ancho)
	}
}
