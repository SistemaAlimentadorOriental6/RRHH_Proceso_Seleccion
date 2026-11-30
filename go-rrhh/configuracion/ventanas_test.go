package configuracion

import (
	"slices"
	"testing"
	"time"
)

func TestVentanasComputrabajoPorDefecto(t *testing.T) {
	for _, v := range []string{"RRHH_VENTANAS_COMPUTRABAJO", "RRHH_VENTANAS_DIAS", "RRHH_ZONA_HORARIA", "RRHH_CT_TIMEOUT_CORRIDA_MIN"} {
		t.Setenv(v, "")
	}
	v := ventanasComputrabajo()
	if !slices.Equal(v.Horarios, []string{"08:00", "12:00", "17:00"}) {
		t.Errorf("horarios por defecto: %v", v.Horarios)
	}
	if !slices.Equal(v.Dias, []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}) {
		t.Errorf("días por defecto: %v", v.Dias)
	}
	if v.ZonaHoraria != "America/Bogota" || v.TimeoutCorrida != 210*time.Minute {
		t.Errorf("zona=%q timeout=%v", v.ZonaHoraria, v.TimeoutCorrida)
	}
}

func TestHorariosVentanas(t *testing.T) {
	for valor, esperado := range map[string][]string{
		"":                     {"08:00", "12:00", "17:00"},
		" 17:00 , 8:00,08:00 ": {"08:00", "17:00"},          // normaliza, ordena y quita repetidos
		"08:00,25:00":          {"08:00", "12:00", "17:00"}, // un error de escritura no abre horas nuevas
		"mañana":               {"08:00", "12:00", "17:00"},
	} {
		if got := horariosVentanas(valor); !slices.Equal(got, esperado) {
			t.Errorf("horariosVentanas(%q) = %v", valor, got)
		}
	}
}

func TestDiasVentanas(t *testing.T) {
	habiles := []time.Weekday{1, 2, 3, 4, 5}
	for valor, esperado := range map[string][]time.Weekday{
		"":      habiles,
		"5,1,1": {1, 5},
		"1,7":   habiles,
		"lunes": habiles,
	} {
		if got := diasVentanas(valor); !slices.Equal(got, esperado) {
			t.Errorf("diasVentanas(%q) = %v", valor, got)
		}
	}
}

func TestTimeoutCorridaSiempreMenorACuatroHoras(t *testing.T) {
	for valor, esperado := range map[string]time.Duration{"239": 239 * time.Minute, "240": 210 * time.Minute, "0": 210 * time.Minute, "x": 210 * time.Minute} {
		t.Setenv("RRHH_CT_TIMEOUT_CORRIDA_MIN", valor)
		if got := ventanasComputrabajo().TimeoutCorrida; got != esperado {
			t.Errorf("RRHH_CT_TIMEOUT_CORRIDA_MIN=%q da %v", valor, got)
		}
	}
}

func TestRitmoComputrabajo(t *testing.T) {
	for _, v := range []string{"RRHH_CT_PAUSA_PAGINA_MIN_MS", "RRHH_CT_PAUSA_PAGINA_MAX_MS", "RRHH_CT_PAUSA_FICHA_MIN_MS", "RRHH_CT_PAUSA_FICHA_MAX_MS",
		"RRHH_CT_PAUSA_VACANTE_MIN_MS", "RRHH_CT_PAUSA_VACANTE_MAX_MS", "RRHH_CT_PAUSA_CARGA_MIN_MS", "RRHH_CT_PAUSA_CARGA_MAX_MS",
		"RRHH_CT_UMBRAL_CONOCIDOS", "RRHH_CT_CATEGORIAS_CF"} {
		t.Setenv(v, "")
	}
	ms := time.Millisecond
	r := ritmoComputrabajo()
	if r.PausaPagina != (RangoPausa{2000 * ms, 4500 * ms}) || r.PausaFicha != (RangoPausa{3000 * ms, 6500 * ms}) ||
		r.PausaVacante != (RangoPausa{6000 * ms, 12000 * ms}) || r.PausaCarga != (RangoPausa{900 * ms, 2200 * ms}) ||
		r.UmbralConocidos != 15 || r.CategoriasCF != nil {
		t.Fatalf("ritmo por defecto inesperado: %+v", r)
	}

	t.Setenv("RRHH_CT_PAUSA_CARGA_MIN_MS", "1500")
	t.Setenv("RRHH_CT_PAUSA_CARGA_MAX_MS", "3000")
	if got := ritmoComputrabajo().PausaCarga; got != (RangoPausa{1500 * ms, 3000 * ms}) {
		t.Errorf("RRHH_CT_PAUSA_CARGA: %+v", got)
	}

	t.Setenv("RRHH_CT_PAUSA_FICHA_MIN_MS", "9000") // por encima del máximo por defecto
	t.Setenv("RRHH_CT_UMBRAL_CONOCIDOS", "30")
	t.Setenv("RRHH_CT_CATEGORIAS_CF", " 1, 7 ,,12 ")
	r = ritmoComputrabajo()
	if r.PausaFicha != (RangoPausa{9000 * ms, 9000 * ms}) {
		t.Errorf("el máximo nunca queda por debajo del mínimo: %+v", r.PausaFicha)
	}
	if r.UmbralConocidos != 30 || !slices.Equal(r.CategoriasCF, []string{"1", "7", "12"}) {
		t.Errorf("umbral=%d categorías=%v", r.UmbralConocidos, r.CategoriasCF)
	}
}
