package agentes

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestLimitadorJitterDeterminista(t *testing.T) {
	var esperas []time.Duration
	esperar := func(_ context.Context, d time.Duration) error { esperas = append(esperas, d); return nil }
	valores := []float64{0.5, 0, 0.999}
	i := 0
	aleatorio := func() float64 { v := valores[i%len(valores)]; i++; return v }

	l := NuevoLimitadorRitmoConDependencias(ConfiguracionRitmoPorDefecto(), esperar, aleatorio)
	for _, tipo := range []TipoPausa{PausaPagina, PausaFicha, PausaVacante} {
		if err := l.Esperar(context.Background(), tipo); err != nil {
			t.Fatal(err)
		}
	}
	// página: 2s + 0.5*2.5s; ficha: mínimo; vacante: casi el máximo (nunca lo supera).
	if esperas[0] != 3250*time.Millisecond || esperas[1] != 3*time.Second {
		t.Fatalf("esperas inesperadas: %v", esperas)
	}
	if esperas[2] < 11900*time.Millisecond || esperas[2] >= 12*time.Second {
		t.Fatalf("pausa entre vacantes fuera de rango: %v", esperas[2])
	}
}

func TestLimitadorRangoInvertidoYCero(t *testing.T) {
	llamadas := 0
	esperar := func(context.Context, time.Duration) error { llamadas++; return nil }
	cfg := ConfiguracionRitmoComputrabajo{PausaEntrePaginas: RangoPausa{Min: 5 * time.Second, Max: time.Second}}
	l := NuevoLimitadorRitmoConDependencias(cfg, esperar, func() float64 { return 0.9 })
	if d := l.Duracion(PausaPagina); d != 5*time.Second {
		t.Fatalf("con Max<Min debía usar Min, fue %v", d)
	}
	if err := l.Esperar(context.Background(), PausaFicha); err != nil || llamadas != 0 {
		t.Fatalf("una pausa cero no debía dormir: err=%v llamadas=%d", err, llamadas)
	}
}

func TestLimitadorPausaCargaMasUsaSuRango(t *testing.T) {
	l := NuevoLimitadorRitmoConDependencias(ConfiguracionRitmoPorDefecto(), nil, func() float64 { return 0.5 })
	// 900 ms + 0.5*1300 ms
	if d := l.Duracion(PausaCargaMas); d != 1550*time.Millisecond {
		t.Fatalf("pausa entre cargas por defecto: %v", d)
	}
	cfg := ConfiguracionRitmoComputrabajo{PausaEntreCargas: RangoPausa{Min: 7 * time.Second, Max: 7 * time.Second}}
	l = NuevoLimitadorRitmoConDependencias(cfg, nil, nil)
	if d := l.Duracion(PausaCargaMas); d != 7*time.Second || l.Duracion(PausaPagina) != 0 {
		t.Fatalf("PausaCargaMas debía usar solo PausaEntreCargas: %v", d)
	}
}

func TestLimitadorRespetaCancelacion(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	llamado := false
	l := NuevoLimitadorRitmoConDependencias(ConfiguracionRitmoPorDefecto(), func(context.Context, time.Duration) error { llamado = true; return nil }, nil)
	if err := l.Esperar(ctx, PausaPagina); !errors.Is(err, context.Canceled) || llamado {
		t.Fatalf("contexto cancelado: err=%v llamado=%v", err, llamado)
	}

	// Con la espera real, cancelar a mitad de una pausa larga corta de inmediato.
	cfg := ConfiguracionRitmoComputrabajo{PausaEntreVacantes: RangoPausa{Min: time.Hour, Max: time.Hour}}
	real := NuevoLimitadorRitmoConJitter(cfg)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel2()
	inicio := time.Now()
	if err := real.Esperar(ctx2, PausaVacante); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("esperaba DeadlineExceeded, fue %v", err)
	}
	if time.Since(inicio) > 2*time.Second {
		t.Fatal("la espera no respetó la cancelación")
	}
}

func relojFijo() (func() time.Time, time.Time) {
	t0 := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	return func() time.Time { return t0 }, t0
}

func TestCortacircuitosCuentaEnUsoBloqueaTodo(t *testing.T) {
	c := NuevoCortacircuitosComputrabajo()
	err := c.EvaluarPagina(EstadoPagina{URL: "https://empresa.co.computrabajo.com/Account/Used?x=1"})
	if !errors.Is(err, ErrCuentaEnUso) || !errors.Is(err, ErrCortacircuitosAbierto) {
		t.Fatalf("esperaba ErrCuentaEnUso + abierto, fue %v", err)
	}
	if !c.Abierto() || !errors.Is(c.Motivo(), ErrCuentaEnUso) {
		t.Fatalf("estado: abierto=%v motivo=%v", c.Abierto(), c.Motivo())
	}
	// Abierto, nada vuelve a pasar: ni páginas sanas ni respuestas 200.
	if err := c.Permitir(); !errors.Is(err, ErrCortacircuitosAbierto) {
		t.Fatalf("Permitir debía fallar: %v", err)
	}
	if err := c.EvaluarPagina(EstadoPagina{URL: "https://empresa.co.computrabajo.com/Company/Offers"}); !errors.Is(err, ErrCuentaEnUso) {
		t.Fatalf("una página sana no cierra el cortacircuitos: %v", err)
	}
	if err := c.EvaluarRespuestaHTTP(200, nil); !errors.Is(err, ErrCortacircuitosAbierto) {
		t.Fatalf("respuesta 200 con cortacircuitos abierto: %v", err)
	}
	c.Reiniciar()
	if c.Abierto() || c.Permitir() != nil {
		t.Fatal("Reiniciar debía cerrar el cortacircuitos")
	}
}

func TestCortacircuitosHTTP429Y403(t *testing.T) {
	ahora, t0 := relojFijo()
	casos := []struct {
		nombre     string
		codigo     int
		retryAfter string
		esperado   time.Time
	}{
		{"429 con segundos", http.StatusTooManyRequests, "120", t0.Add(120 * time.Second)},
		{"429 con fecha", http.StatusTooManyRequests, "Thu, 26 Nov 2026 12:00:00 GMT", time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)},
		{"403 sin Retry-After", http.StatusForbidden, "", time.Time{}},
		{"429 con valor basura", http.StatusTooManyRequests, "pronto", time.Time{}},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			c := NuevoCortacircuitosComputrabajoConReloj(ahora)
			h := http.Header{}
			if tc.retryAfter != "" {
				h.Set("Retry-After", tc.retryAfter)
			}
			err := c.EvaluarRespuestaHTTP(tc.codigo, h)
			if !errors.Is(err, ErrPortalRestringido) || !errors.Is(err, ErrCortacircuitosAbierto) {
				t.Fatalf("esperaba ErrPortalRestringido, fue %v", err)
			}
			if !c.ReintentarDespues().Equal(tc.esperado) {
				t.Fatalf("ReintentarDespues = %v, esperado %v", c.ReintentarDespues(), tc.esperado)
			}
		})
	}

	c := NuevoCortacircuitosComputrabajo()
	for _, codigo := range []int{200, 302, 404, 500} {
		if err := c.EvaluarRespuestaHTTP(codigo, nil); err != nil || c.Abierto() {
			t.Fatalf("HTTP %d no debía abrir: %v", codigo, err)
		}
	}
}

func TestCortacircuitosDesafioVerificacion(t *testing.T) {
	paginas := []EstadoPagina{
		{URL: "https://empresa.co.computrabajo.com/Company/Offers", ElementosDesafio: []string{"#challenge-form"}},
		{URL: "https://empresa.co.computrabajo.com/Company/Offers", Titulo: "Just a moment..."},
		{URL: "https://empresa.co.computrabajo.com/cdn-cgi/challenge-platform/h/b"},
		{URL: "https://empresa.co.computrabajo.com/Login", ElementosDesafio: []string{"iframe[src*=\"hcaptcha.com\"]"}},
	}
	for _, p := range paginas {
		c := NuevoCortacircuitosComputrabajo()
		if err := c.EvaluarPagina(p); !errors.Is(err, ErrDesafioVerificacion) || !c.Abierto() {
			t.Fatalf("%+v: esperaba ErrDesafioVerificacion, fue %v", p, err)
		}
	}
	c := NuevoCortacircuitosComputrabajo()
	sana := EstadoPagina{URL: "https://empresa.co.computrabajo.com/Company/Offers/Match?oi=1", Titulo: "Candidatos - Computrabajo"}
	if err := c.EvaluarPagina(sana); err != nil || c.Abierto() {
		t.Fatalf("una página normal no debía abrir: %v", err)
	}
}

func TestCortacircuitosLoginRepetido(t *testing.T) {
	c := NuevoCortacircuitosComputrabajo()
	login := EstadoPagina{URL: "https://empresa.co.computrabajo.com/Login?ReturnUrl=%2fCompany"}

	// Varias pestañas expulsadas a la vez son un solo episodio: solo sesión expirada.
	for i := 0; i < 5; i++ {
		if err := c.EvaluarPagina(login); !errors.Is(err, ErrSesionExpirada) || c.Abierto() {
			t.Fatalf("episodio 1, pestaña %d: %v abierto=%v", i, err, c.Abierto())
		}
	}
	c.RegistrarAutenticacion()
	if err := c.EvaluarPagina(login); !errors.Is(err, ErrSesionExpirada) || c.Abierto() {
		t.Fatalf("episodio 2: %v", err)
	}
	c.RegistrarAutenticacion()
	err := c.EvaluarPagina(login)
	if !errors.Is(err, ErrPortalRestringido) || !errors.Is(err, ErrSesionExpirada) || !c.Abierto() {
		t.Fatalf("el tercer episodio seguido debía abrir: %v", err)
	}

	// Una página válida entre expulsiones reinicia la cuenta.
	c2 := NuevoCortacircuitosComputrabajo()
	for i := 0; i < 5; i++ {
		_ = c2.EvaluarPagina(login)
		c2.RegistrarAutenticacion()
		if err := c2.EvaluarPagina(EstadoPagina{URL: "https://empresa.co.computrabajo.com/Company/Offers"}); err != nil {
			t.Fatal(err)
		}
	}
	if c2.Abierto() {
		t.Fatal("expulsiones separadas por páginas válidas no debían abrir")
	}
}

func TestCategoriaPermitida(t *testing.T) {
	const base = "https://empresa.co.computrabajo.com/Company/Offers/Match?oi=1"
	recibidos := base + "&cf=469814F59E4D6F04"
	casos := []struct {
		nombre     string
		categorias []string
		inicial    string
		pagina     string
		esperado   bool
	}{
		{"lista: incluida", []string{" ABC "}, recibidos, base + "&cf=abc", true},
		{"lista: excluida", []string{" ABC "}, recibidos, base + "&cf=XYZ", false},
		{"lista: no sigue la inicial", []string{"ABC"}, recibidos, recibidos + "&p=2", false},
		{"lista: sin cf", []string{"ABC"}, recibidos, base + "&p=2", true},
		{"defecto: misma carpeta", nil, recibidos, recibidos + "&p=2", true},
		{"defecto: otra carpeta", nil, recibidos, base + "&cf=DESCARTADOS", false},
		{"defecto: sin cf", nil, recibidos, base + "&p=2", true},
		{"defecto: inicial sin cf no salta a carpetas", nil, base, base + "&cf=XYZ", false},
		{"defecto: inicial sin cf pagina sin cf", nil, base, base + "&p=2", true},
		{"todas", []string{" Todas "}, recibidos, base + "&cf=XYZ", true},
	}
	for _, c := range casos {
		cfg := ConfiguracionRitmoComputrabajo{CategoriasPermitidas: c.categorias}
		if got := cfg.categoriaPermitida(c.inicial, c.pagina); got != c.esperado {
			t.Errorf("%s: %v, esperado %v", c.nombre, got, c.esperado)
		}
	}
}

// Tras un captcha la cuenta enfría: el reinicio no la reabre hasta cumplir el margen; la cuenta en uso no enfría.
func TestCortacircuitosEnfriamientoTrasVerificacion(t *testing.T) {
	t0 := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	ahora := t0
	c := NuevoCortacircuitosComputrabajoConReloj(func() time.Time { return ahora })
	_ = c.EvaluarPagina(EstadoPagina{URL: "https://empresa.co.computrabajo.com/captcha"})

	ahora = t0.Add(10 * time.Minute)
	if hasta := c.ReiniciarSiEnfriado(30 * time.Minute); !hasta.Equal(t0.Add(30*time.Minute)) || !c.Abierto() {
		t.Fatalf("a los 10 min debía seguir enfriando hasta las 10:30: hasta=%v abierto=%v", hasta, c.Abierto())
	}
	ahora = t0.Add(30 * time.Minute)
	if hasta := c.ReiniciarSiEnfriado(30 * time.Minute); !hasta.IsZero() || c.Abierto() {
		t.Fatalf("cumplido el enfriamiento debía cerrarse: hasta=%v abierto=%v", hasta, c.Abierto())
	}

	// Retry-After más largo que el enfriamiento manda.
	_ = c.EvaluarRespuestaHTTP(http.StatusTooManyRequests, http.Header{"Retry-After": {"3600"}})
	if hasta := c.EnfriamientoHasta(30 * time.Minute); !hasta.Equal(ahora.Add(time.Hour)) {
		t.Fatalf("Retry-After de 1 h: hasta=%v", hasta)
	}

	enUso := NuevoCortacircuitosComputrabajoConReloj(func() time.Time { return ahora })
	_ = enUso.EvaluarPagina(EstadoPagina{URL: "https://empresa.co.computrabajo.com/Account/Used"})
	if hasta := enUso.ReiniciarSiEnfriado(30 * time.Minute); !hasta.IsZero() || enUso.Abierto() {
		t.Fatalf("la cuenta en uso no enfría: hasta=%v abierto=%v", hasta, enUso.Abierto())
	}
}
