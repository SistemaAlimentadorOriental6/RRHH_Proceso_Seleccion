package agentes

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

func TestCookiesParaURLFiltraPorDominioYRuta(t *testing.T) {
	cookies := []*network.Cookie{
		{Name: "dominio", Value: "1", Domain: ".computrabajo.com", Path: "/"},
		{Name: "host", Value: "2", Domain: "empresa.co.computrabajo.com", Path: "/"},
		{Name: "otroHost", Value: "3", Domain: "candidato.co.computrabajo.com", Path: "/"},
		{Name: "ajeno", Value: "4", Domain: ".google.com", Path: "/"},
		{Name: "imitador", Value: "5", Domain: ".computrabajo.com.evil.com", Path: "/"},
		{Name: "ruta", Value: "6", Domain: ".computrabajo.com", Path: "/Company"},
		{Name: "rutaAjena", Value: "7", Domain: ".computrabajo.com", Path: "/Comp"},
		{Name: "segura", Value: "8", Domain: ".computrabajo.com", Path: "/", Secure: true},
		{Name: "control", Value: "a\x01b", Domain: ".computrabajo.com", Path: "/"},
	}
	nombres := func(u string) []string {
		destino, _ := url.Parse(u)
		var res []string
		for _, ck := range cookiesParaURL(cookies, destino) {
			res = append(res, ck.Name+"="+ck.Value)
		}
		sort.Strings(res)
		return res
	}

	got := strings.Join(nombres("https://empresa.co.computrabajo.com/Company/CvDownloader?id=1"), ",")
	if got != "control=ab,dominio=1,host=2,ruta=6,segura=8" {
		t.Fatalf("cookies https: %s", got)
	}
	got = strings.Join(nombres("http://empresa.co.computrabajo.com/Other/x"), ",")
	if got != "control=ab,dominio=1,host=2" {
		t.Fatalf("cookies http sin Secure ni ruta /Company: %s", got)
	}
	if got := nombres("https://almacen.ejemplo.com/cv.pdf"); len(got) != 0 {
		t.Fatalf("un destino ajeno no debe recibir cookies: %v", got)
	}
	if got := nombres("https://computrabajo.com.evil.com/cv.pdf"); len(got) != 0 {
		t.Fatalf("un dominio imitador no debe recibir cookies: %v", got)
	}
}

// agenteHTTPPrueba arma un agente sin Chrome cuyo cliente HTTP resuelve cualquier host al servidor
// de prueba, para ejercitar la descarga con URLs reales de computrabajo.com.
func agenteHTTPPrueba(t *testing.T, manejador http.HandlerFunc) (*AgenteComputrabajo, *CortacircuitosComputrabajo) {
	t.Helper()
	srv := httptest.NewServer(manejador)
	t.Cleanup(srv.Close)
	direccion := srv.Listener.Addr().String()
	cliente := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, red, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, red, direccion)
		},
	}}
	cc := NuevoCortacircuitosComputrabajo()
	a := &AgenteComputrabajo{http: cliente, cortacircuitos: cc}
	a.ConConfiguracionRitmo(ConfiguracionRitmoComputrabajo{})
	return a, cc
}

func TestDescargaHTTPEnviaSoloCookiesDelDominio(t *testing.T) {
	var cookieRecibida, uaRecibido string
	a, _ := agenteHTTPPrueba(t, func(w http.ResponseWriter, r *http.Request) {
		cookieRecibida, uaRecibido = r.Header.Get("Cookie"), r.UserAgent()
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.4 contenido de prueba"))
	})
	cookies := []*network.Cookie{
		{Name: "sesion", Value: "ok", Domain: ".computrabajo.com", Path: "/"},
		{Name: "rastreo", Value: "no", Domain: ".tracker.com", Path: "/"},
	}
	ruta, err := a.descargarArchivoOriginal(context.Background(), "http://empresa.co.computrabajo.com/Company/CvDownloader?id=1",
		cookies, "UA-real-del-navegador", t.TempDir(), "persona")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ruta); err != nil || !strings.HasSuffix(ruta, ".pdf") {
		t.Fatalf("CV no guardado: %s %v", ruta, err)
	}
	if cookieRecibida != "sesion=ok" {
		t.Fatalf("cookies enviadas: %q", cookieRecibida)
	}
	if uaRecibido != "UA-real-del-navegador" {
		t.Fatalf("UA enviado: %q", uaRecibido)
	}
}

func TestDescargaHTTP429AbreCortacircuitosSinReintentar(t *testing.T) {
	for _, codigo := range []int{http.StatusTooManyRequests, http.StatusForbidden} {
		var peticiones atomic.Int32
		a, cc := agenteHTTPPrueba(t, func(w http.ResponseWriter, r *http.Request) {
			peticiones.Add(1)
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(codigo)
		})
		destino := "http://empresa.co.computrabajo.com/Company/CvDownloader?id=1"
		_, err := a.descargarArchivoOriginal(context.Background(), destino, nil, "", t.TempDir(), "persona")
		if !errors.Is(err, ErrPortalRestringido) || !cc.Abierto() {
			t.Fatalf("HTTP %d: esperaba ErrPortalRestringido, fue %v", codigo, err)
		}
		if peticiones.Load() != 1 {
			t.Fatalf("HTTP %d: no debía reintentar, hubo %d peticiones", codigo, peticiones.Load())
		}
		if cc.ReintentarDespues().IsZero() {
			t.Fatalf("HTTP %d: Retry-After no quedó registrado", codigo)
		}
		// Con el cortacircuitos abierto ya no sale ninguna petición más.
		if _, err := a.descargarArchivoOriginal(context.Background(), destino, nil, "", t.TempDir(), "persona"); !errors.Is(err, ErrCortacircuitosAbierto) || peticiones.Load() != 1 {
			t.Fatalf("HTTP %d: con el cortacircuitos abierto no debía navegar: %v (%d)", codigo, err, peticiones.Load())
		}
	}
}

func TestCargarFichaNoNavegaConCortacircuitosAbierto(t *testing.T) {
	cc := NuevoCortacircuitosComputrabajo()
	_ = cc.EvaluarPagina(EstadoPagina{URL: "https://empresa.co.computrabajo.com/Account/Used"})
	// Sin Chrome ni configuración: si intentara abrir una pestaña, la prueba entraría en pánico.
	a := &AgenteComputrabajo{cortacircuitos: cc}
	a.ConConfiguracionRitmo(ConfiguracionRitmoPorDefecto())
	if _, err := a.cargarFicha(context.Background(), "https://empresa.co.computrabajo.com/x", t.TempDir(), "p"); !errors.Is(err, ErrCuentaEnUso) {
		t.Fatalf("esperaba ErrCuentaEnUso, fue %v", err)
	}
	if err := a.ExtraerDetalleCandidato(context.Background(), &modelos.Candidato{URLDetalle: "https://empresa.co.computrabajo.com/x"}, t.TempDir()); !errors.Is(err, ErrCortacircuitosAbierto) {
		t.Fatalf("ExtraerDetalleCandidato debía fallar de inmediato: %v", err)
	}
}

func TestCargarFichaRespetaCancelacionDuranteLaPausa(t *testing.T) {
	a := &AgenteComputrabajo{cortacircuitos: NuevoCortacircuitosComputrabajo()}
	a.ConConfiguracionRitmo(ConfiguracionRitmoComputrabajo{PausaEntreFichas: RangoPausa{Min: time.Hour, Max: time.Hour}})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := a.cargarFicha(ctx, "https://empresa.co.computrabajo.com/x", t.TempDir(), "p"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("esperaba DeadlineExceeded, fue %v", err)
	}
}

func listadoPrueba(ids ...string) []candidatoListado {
	var res []candidatoListado
	for _, id := range ids {
		res = append(res, candidatoListado{Nombre: id, URLDetalle: "https://empresa.co.computrabajo.com/Company/MatchDetail?oi=O&ims=" + id})
	}
	return res
}

func TestParadaTempranaIncremental(t *testing.T) {
	conocidas := map[string]struct{}{}
	for _, c := range listadoPrueba("c", "d", "f", "g") {
		conocidas[utilidades.ClaveFicha(c.URLDetalle)] = struct{}{}
	}
	var entregados []string
	ac := nuevoAcumuladorListado(0, func(c *modelos.Candidato) { entregados = append(entregados, c.Nombre) },
		opcionesRecorrido{conocidas: conocidas, umbralParar: 2})

	// "c" conocido, "e" nuevo reinicia la racha; "f","g" seguidos detienen; "h" ya no se ve.
	ac.agregar(listadoPrueba("a", "b", "c", "e", "f"))
	if ac.parado {
		t.Fatal("aún no había 2 conocidos seguidos")
	}
	ac.agregar(listadoPrueba("g", "h"))
	if !ac.parado || !ac.lleno() {
		t.Fatal("debía detenerse tras 2 conocidos seguidos")
	}
	if got := strings.Join(entregados, ""); got != "abcefg" {
		t.Fatalf("entregados: %s", got)
	}
	if res := ac.resultado(); len(res) != 6 || res[5].Indice != 6 {
		t.Fatalf("resultado inesperado: %d", len(res))
	}

	// Sin claves conocidas (o umbral 0) recorre todo, como ObtenerCandidatosStream.
	sin := nuevoAcumuladorListado(0, nil, opcionesRecorrido{umbralParar: 2})
	sin.agregar(listadoPrueba("c", "d", "f", "g"))
	if sin.parado || len(sin.resultado()) != 4 {
		t.Fatal("sin conocidas no debía haber parada temprana")
	}
	cero := nuevoAcumuladorListado(0, nil, opcionesRecorrido{conocidas: conocidas})
	cero.agregar(listadoPrueba("c", "d", "f", "g"))
	if cero.parado {
		t.Fatal("umbral 0 desactiva la parada temprana")
	}
}

func TestAcumuladorDeduplicaYRespetaLimite(t *testing.T) {
	var n int
	ac := nuevoAcumuladorListado(2, func(*modelos.Candidato) { n++ }, opcionesRecorrido{})
	ac.agregar(listadoPrueba("a", "a", "b", "c"))
	if n != 2 || !ac.lleno() {
		t.Fatalf("debía entregar 2 sin repetir, entregó %d", n)
	}
}

func TestPaginasPorVisitarFiltraCategorias(t *testing.T) {
	base := "https://empresa.co.computrabajo.com/Company/Offers/Match?oi=O"
	visitadas := map[string]bool{normalizarURLPagina(base + "&p=2"): true}
	otras := []string{base + "&cf=RECIBIDOS", base + "&cf=DESCARTADOS", base + "&p=2", base + "&p=3"}
	desde := func(cfg ConfiguracionRitmoComputrabajo, inicial string) func(string) bool {
		return func(p string) bool { return cfg.categoriaPermitida(inicial, p) }
	}

	// Por defecto solo la carpeta de la URL inicial: Descartados se omite y se avisa.
	got, omitidas := paginasPorVisitar(otras, visitadas, desde(ConfiguracionRitmoComputrabajo{}, base+"&cf=RECIBIDOS"))
	if strings.Join(got, " ") != base+"&cf=RECIBIDOS "+base+"&p=3" || !omitidas {
		t.Fatalf("páginas: %v omitidas=%v", got, omitidas)
	}
	if got, omitidas := paginasPorVisitar(otras, visitadas, nil); len(got) != 3 || omitidas {
		t.Fatalf("sin filtro debía seguir 3 páginas sin omitir: %v %v", got, omitidas)
	}
	todas := ConfiguracionRitmoComputrabajo{CategoriasPermitidas: []string{"todas"}}
	if got, omitidas := paginasPorVisitar(otras, visitadas, desde(todas, base+"&cf=RECIBIDOS")); len(got) != 3 || omitidas {
		t.Fatalf("\"todas\" debía seguir 3 páginas sin omitir: %v %v", got, omitidas)
	}
}

func TestConLimitadorNoSeSustituyeAlConfigurarRitmo(t *testing.T) {
	propio := NuevoLimitadorRitmoConJitter(ConfiguracionRitmoComputrabajo{})
	a := (&AgenteComputrabajo{}).ConLimitadorRitmo(propio).ConConfiguracionRitmo(ConfiguracionRitmoPorDefecto())
	if a.limitador != propio {
		t.Fatal("el limitador inyectado no debía reemplazarse")
	}
	cc := NuevoCortacircuitosComputrabajo()
	if a.ConCortacircuitos(cc).Cortacircuitos() != cc || a.ConCortacircuitos(nil).Cortacircuitos() != cc {
		t.Fatal("ConCortacircuitos debía inyectar e ignorar nil")
	}
}
