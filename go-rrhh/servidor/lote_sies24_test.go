package servidor

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/configuracion"
	"go-rrhh/notificaciones"
)

type baseLoteFalsa struct {
	mu        sync.Mutex
	personas  []almacen.PersonaValidacion
	registro  map[string]string // id -> estado
	ultimoAut *time.Time
}

func (b *baseLoteFalsa) ValidacionRango(context.Context, string, string) ([]almacen.PersonaValidacion, error) {
	return b.personas, nil
}
func (b *baseLoteFalsa) EnviosSIES24Registrados(context.Context) (map[string]bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := map[string]bool{}
	for id := range b.registro {
		m[id] = true
	}
	return m, nil
}
func (b *baseLoteFalsa) ReclamarEnviosSIES24(_ context.Context, ids []string, _ string) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var r []string
	for _, id := range ids {
		if _, ya := b.registro[id]; !ya {
			b.registro[id] = "enviando"
			r = append(r, id)
		}
	}
	return r, nil
}
func (b *baseLoteFalsa) ConfirmarEnviosSIES24(_ context.Context, ids []string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, id := range ids {
		b.registro[id] = "enviado"
	}
	return nil
}
func (b *baseLoteFalsa) LiberarEnviosSIES24(_ context.Context, ids []string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, id := range ids {
		delete(b.registro, id)
	}
	return nil
}
func (b *baseLoteFalsa) UltimoEnvioSIES24(context.Context, bool) (*time.Time, error) {
	return b.ultimoAut, nil
}

type correoLoteFalso struct {
	mu      sync.Mutex
	envios  []notificaciones.Mensaje
	falla   atomic.Bool
	demorar time.Duration
}

func (c *correoLoteFalso) Enviar(_ context.Context, m notificaciones.Mensaje) error {
	time.Sleep(c.demorar)
	if c.falla.Load() {
		return errors.New("smtp caido")
	}
	c.mu.Lock()
	c.envios = append(c.envios, m)
	c.mu.Unlock()
	return nil
}

func personaLote(id, nombre string, aprobada bool) almacen.PersonaValidacion {
	est := "completo"
	if !aprobada {
		est = "pendiente"
	}
	e := map[string]almacen.EtapaValidacion{}
	for _, k := range []string{"consentimiento", "entrevista", "fisioterapeuta", "psicosensometrica", "conocimiento", "tecnica"} {
		e[k] = almacen.EtapaValidacion{Estado: est}
	}
	return almacen.PersonaValidacion{PersonaAsistencia: almacen.PersonaAsistencia{PostulacionID: id, Nombre: nombre, Cedula: "100" + id}, Etapas: e}
}

func controladorLote(b *baseLoteFalsa, c *correoLoteFalso) *ControladorRRHH {
	return &ControladorRRHH{envioSIES24: b, correoExamenes: c,
		cfg: &configuracion.Configuracion{ExamenesHost: "smtp", SIES24Destinatario: "sies@x.co"}}
}

func TestLoteSoloAprobadosYNoReenvia(t *testing.T) {
	b := &baseLoteFalsa{registro: map[string]string{"3": "enviado"}, personas: []almacen.PersonaValidacion{
		personaLote("1", "Ana", true), personaLote("2", "Beto", false), personaLote("3", "Ya Enviado", true), personaLote("1", "Ana", true)}}
	mail := &correoLoteFalso{}
	c := controladorLote(b, mail)
	n, err := c.enviarLoteSIES24(context.Background(), "manual")
	if err != nil || n != 1 || len(mail.envios) != 1 {
		t.Fatalf("n=%d err=%v envios=%d", n, err, len(mail.envios))
	}
	if strings.Contains(mail.envios[0].Cuerpo, "Beto") || strings.Contains(mail.envios[0].Cuerpo, "Ya Enviado") {
		t.Fatalf("incluyo a quien no debia: %s", mail.envios[0].Cuerpo)
	}
	if n, _ = c.enviarLoteSIES24(context.Background(), "manual"); n != 0 || len(mail.envios) != 1 {
		t.Fatalf("sin pendientes no debe enviar: n=%d envios=%d", n, len(mail.envios))
	}
}

func TestLoteSMTPFallaLiberaYReintenta(t *testing.T) {
	b := &baseLoteFalsa{registro: map[string]string{}, personas: []almacen.PersonaValidacion{personaLote("1", "Ana", true)}}
	mail := &correoLoteFalso{}
	mail.falla.Store(true)
	c := controladorLote(b, mail)
	if _, err := c.enviarLoteSIES24(context.Background(), "automatico"); err == nil {
		t.Fatal("debia fallar")
	}
	if len(b.registro) != 0 {
		t.Fatalf("debio liberar: %v", b.registro)
	}
	mail.falla.Store(false)
	if n, err := c.enviarLoteSIES24(context.Background(), "automatico"); err != nil || n != 1 || b.registro["1"] != "enviado" {
		t.Fatalf("reintento: n=%d err=%v reg=%v", n, err, b.registro)
	}
}

func TestLoteConcurrenteNoDuplica(t *testing.T) {
	b := &baseLoteFalsa{registro: map[string]string{}, personas: []almacen.PersonaValidacion{personaLote("1", "Ana", true)}}
	mail := &correoLoteFalso{demorar: 20 * time.Millisecond}
	c := controladorLote(b, mail)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(origen string) {
			defer wg.Done()
			_, _ = c.enviarLoteSIES24(context.Background(), origen)
		}([]string{"manual", "automatico"}[i%2])
	}
	wg.Wait()
	if len(mail.envios) != 1 {
		t.Fatalf("correos enviados = %d, esperaba 1", len(mail.envios))
	}
}

func TestCuerpoLoteEscapaYFijaCargoEmpresa(t *testing.T) {
	texto, h := cuerpoLoteSIES24([]almacen.PersonaValidacion{personaLote("1", `<b>Ana</b> & "Co"`, true)})
	if strings.Contains(h, "<b>Ana") || !strings.Contains(h, "&lt;b&gt;Ana&lt;/b&gt;") {
		t.Fatalf("no escapo: %s", h)
	}
	for _, s := range []string{"OPERADOR", "SAO6", "CEDULA", "NOMBRE", "CARGO", "EMPRESA", "Atentamente solicitamos validación"} {
		if !strings.Contains(h, s) || !strings.Contains(texto, s) {
			t.Errorf("falta %q", s)
		}
	}
}

func planificadorPrueba(ahora *time.Time, enviar func(context.Context) (int, error)) (*planificadorSIES24, *[]time.Duration) {
	var esperas []time.Duration
	return &planificadorSIES24{
		zona:       time.FixedZone("-05", -5*3600),
		ahora:      func() time.Time { return *ahora },
		esperar:    func(_ context.Context, d time.Duration) bool { esperas = append(esperas, d); return true },
		enviar:     enviar,
		ultimoAuto: func(context.Context) (*time.Time, error) { return nil, nil },
		reintentos: reintentosSIES24,
	}, &esperas
}

func bogota(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, time.FixedZone("-05", -5*3600))
}

func TestPlanificadorHorasYFinDeSemana(t *testing.T) {
	llamadas := 0
	enviar := func(context.Context) (int, error) { llamadas++; return 1, nil }
	// 2026-11-23 es lunes
	ahora := bogota(2026, 11, 23, 16, 59)
	p, _ := planificadorPrueba(&ahora, enviar)
	if d := p.paso(context.Background()); llamadas != 0 || d != time.Minute {
		t.Fatalf("antes de las 17:00: llamadas=%d espera=%s", llamadas, d)
	}
	ahora = bogota(2026, 11, 23, 17, 0).UTC() // 22:00 UTC = 17:00 Bogota
	p.paso(context.Background())
	if llamadas != 1 {
		t.Fatalf("a las 17:00 debio enviar, llamadas=%d", llamadas)
	}
	ahora = bogota(2026, 11, 23, 18, 0)
	if p.paso(context.Background()); llamadas != 1 {
		t.Fatal("no repite el mismo dia")
	}
	for _, dia := range []int{28, 29} { // sabado y domingo
		ahora = bogota(2026, 11, dia, 18, 0)
		p2, _ := planificadorPrueba(&ahora, enviar)
		p2.paso(context.Background())
	}
	if llamadas != 1 {
		t.Fatalf("fin de semana no debe correr, llamadas=%d", llamadas)
	}
	ahora = bogota(2026, 11, 27, 16, 0)
	if h := p.hastaProximo(ahora); h != time.Hour {
		t.Fatalf("viernes 16:00 -> 17:00 = %s", h)
	}
	ahora = bogota(2026, 11, 27, 18, 0)
	if h := p.hastaProximo(ahora); h != 71*time.Hour {
		t.Fatalf("viernes 18:00 -> lunes 17:00 = %s", h)
	}
}

func TestPlanificadorReintentosYArranqueTarde(t *testing.T) {
	llamadas := 0
	enviar := func(context.Context) (int, error) {
		llamadas++
		if llamadas <= 2 {
			return 0, errors.New("smtp")
		}
		return 2, nil
	}
	ahora := bogota(2026, 11, 24, 19, 0) // martes, arranca tarde: envia de inmediato
	p, esperas := planificadorPrueba(&ahora, enviar)
	p.paso(context.Background())
	if llamadas != 3 || len(*esperas) != 2 || (*esperas)[0] != time.Minute || (*esperas)[1] != 5*time.Minute {
		t.Fatalf("llamadas=%d esperas=%v", llamadas, *esperas)
	}

	// siempre falla: 1 intento + 3 reintentos y luego 30 min
	n := 0
	p, esperas = planificadorPrueba(&ahora, func(context.Context) (int, error) { n++; return 0, errors.New("smtp") })
	if d := p.paso(context.Background()); n != 4 || d != 30*time.Minute || len(*esperas) != 3 {
		t.Fatalf("n=%d d=%s esperas=%v", n, d, *esperas)
	}

	// ya hubo envio automatico hoy: no repite al arrancar
	hoy := bogota(2026, 11, 24, 17, 5)
	n = 0
	p, _ = planificadorPrueba(&ahora, func(context.Context) (int, error) { n++; return 0, nil })
	p.ultimoAuto = func(context.Context) (*time.Time, error) { return &hoy, nil }
	p.paso(context.Background())
	if n != 0 {
		t.Fatal("no debio reenviar el lote de hoy")
	}
}

func TestPlanificadorMigracionPendienteNoEnvia(t *testing.T) {
	ahora := bogota(2026, 11, 24, 17, 0)
	n := 0
	p, esperas := planificadorPrueba(&ahora, func(context.Context) (int, error) { n++; return 0, almacen.ErrEnviosSIES24Pendiente })
	p.paso(context.Background())
	p.paso(context.Background())
	if n != 2 || len(*esperas) != 0 || !p.avisado {
		t.Fatalf("n=%d esperas=%v avisado=%v", n, *esperas, p.avisado)
	}
}
