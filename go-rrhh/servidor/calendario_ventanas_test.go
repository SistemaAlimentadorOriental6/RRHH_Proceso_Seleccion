package servidor

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"go-rrhh/modelos"
)

var (
	horariosPrueba = []string{"08:00", "12:00", "17:00"}
	habilesPrueba  = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}
)

const duracionPrueba = 210 * time.Minute

func calendarioDePrueba(t *testing.T) *CalendarioVentanas {
	t.Helper()
	c, err := NuevoCalendarioVentanas(horariosPrueba, habilesPrueba, "America/Bogota", duracionPrueba)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// col arma una hora de Colombia de noviembre de 2026 (el 23 es lunes; el 28 y 29, sábado y domingo).
func col(dia, hora, minuto int) time.Time {
	return time.Date(2026, 11, dia, hora, minuto, 0, 0, zonaColombia())
}

func TestCalendarioDiasHabilesHoraPorHora(t *testing.T) {
	c := calendarioDePrueba(t)
	if col(23, 0, 0).Weekday() != time.Monday {
		t.Fatal("el 23 de noviembre de 2026 debe ser lunes")
	}
	for dia := 23; dia <= 27; dia++ { // lunes a viernes
		siguienteHabil := dia + 1
		if dia == 27 {
			siguienteHabil = 30 // del viernes se pasa al lunes
		}
		for _, caso := range []struct {
			hora, minuto int
			enCurso      string // etiqueta de la ventana en curso; "" si no hay
			disparo      bool   // con tolerancia de 1 minuto
			proxima      time.Time
		}{
			{7, 59, "", false, col(dia, 8, 0)},
			{8, 0, "08:00", true, col(dia, 12, 0)},
			{11, 29, "08:00", false, col(dia, 12, 0)},
			{11, 30, "", false, col(dia, 12, 0)}, // vencieron las 3h30m de la ventana de las 08:00
			{12, 0, "12:00", true, col(dia, 17, 0)},
			{17, 0, "17:00", true, col(siguienteHabil, 8, 0)},
			{17, 1, "17:00", true, col(siguienteHabil, 8, 0)},
			{17, 2, "17:00", false, col(siguienteHabil, 8, 0)},
			{20, 30, "", false, col(siguienteHabil, 8, 0)},
		} {
			ahora := col(dia, caso.hora, caso.minuto)
			v, ok := c.VentanaEnCurso(ahora)
			if ok != (caso.enCurso != "") || (ok && v.Etiqueta != caso.enCurso) {
				t.Errorf("%s: ventana en curso = %q (%v), esperaba %q", ahora, v.Etiqueta, ok, caso.enCurso)
			}
			if _, ok := c.VentanaParaDisparo(ahora, time.Minute); ok != caso.disparo {
				t.Errorf("%s: disparo = %v, esperaba %v", ahora, ok, caso.disparo)
			}
			if p := c.ProximaVentana(ahora); !p.InicioUTC.Equal(caso.proxima) {
				t.Errorf("%s: próxima = %s, esperaba %s", ahora, p.InicioLocal, caso.proxima)
			}
		}
	}
}

func TestCalendarioViernesTardeSaltaAlLunes(t *testing.T) {
	c := calendarioDePrueba(t)
	p := c.ProximaVentana(col(27, 17, 5))
	if p.Clave != "computrabajo:2026-11-30T08:00" || p.Etiqueta != "08:00" || p.InicioLocal.Weekday() != time.Monday ||
		!p.InicioUTC.Equal(time.Date(2026, 11, 30, 13, 0, 0, 0, time.UTC)) || p.DuracionMaxima != duracionPrueba {
		t.Fatalf("del viernes 17:05 se pasa al lunes 08:00: %+v", p)
	}
}

func TestCalendarioFinDeSemanaSinVentanas(t *testing.T) {
	c := calendarioDePrueba(t)
	lunes := col(30, 8, 0)
	for _, dia := range []int{28, 29} { // sábado y domingo
		for hora := 0; hora < 24; hora++ {
			for _, minuto := range []int{0, 1, 59} {
				ahora := col(dia, hora, minuto)
				if v, ok := c.VentanaEnCurso(ahora); ok {
					t.Fatalf("%s: no puede haber ventana en fin de semana: %+v", ahora, v)
				}
				if _, ok := c.VentanaParaDisparo(ahora, time.Hour); ok {
					t.Fatalf("%s: no se dispara nada en fin de semana", ahora)
				}
				if p := c.ProximaVentana(ahora); !p.InicioUTC.Equal(lunes) {
					t.Fatalf("%s: la próxima ventana es el lunes 08:00, no %s", ahora, p.InicioLocal)
				}
			}
		}
	}
}

func TestCalendarioColombiaFrenteAUTC(t *testing.T) {
	c := calendarioDePrueba(t)
	utc := func(dia, hora, minuto int) time.Time { return time.Date(2026, 11, dia, hora, minuto, 0, 0, time.UTC) }

	// Las 08:00 UTC del lunes son las 03:00 en Colombia: todavía no hay ventana.
	if _, ok := c.VentanaEnCurso(utc(23, 8, 0)); ok {
		t.Fatal("las 08:00 UTC no son las 08:00 de Colombia")
	}
	if v, ok := c.VentanaEnCurso(utc(23, 13, 0)); !ok || v.Etiqueta != "08:00" || v.Clave != "computrabajo:2026-11-23T08:00" {
		t.Fatalf("las 13:00 UTC son las 08:00 de Colombia: %+v %v", v, ok)
	}
	// Sábado 01:00 UTC todavía es viernes 20:00 en Colombia: sigue la ventana de las 17:00 (vence 20:30).
	if v, ok := c.VentanaEnCurso(utc(28, 1, 0)); !ok || v.Clave != "computrabajo:2026-11-27T17:00" {
		t.Fatalf("el día hábil se decide con la fecha de Colombia: %+v %v", v, ok)
	}
	if _, ok := c.VentanaEnCurso(utc(28, 1, 30)); ok {
		t.Fatal("a las 20:30 de Colombia la ventana de las 17:00 ya venció")
	}
	// Lunes 02:00 UTC es domingo 21:00 en Colombia.
	if _, ok := c.VentanaEnCurso(utc(30, 2, 0)); ok {
		t.Fatal("domingo en Colombia no tiene ventana aunque en UTC ya sea lunes")
	}

	// El mismo calendario en UTC corre a otras horas absolutas.
	enUTC, err := NuevoCalendarioVentanas(horariosPrueba, habilesPrueba, "UTC", duracionPrueba)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := enUTC.VentanaEnCurso(utc(23, 8, 0)); !ok || v.Etiqueta != "08:00" {
		t.Fatalf("en UTC la ventana empieza a las 08:00 UTC: %+v %v", v, ok)
	}
	// A las 13:00 UTC en Colombia corre la de las 08:00; en UTC, la de las 12:00.
	if v, ok := enUTC.VentanaEnCurso(utc(23, 13, 0)); !ok || v.Etiqueta != "12:00" {
		t.Fatalf("en UTC a las 13:00 corre la ventana de las 12:00 UTC: %+v %v", v, ok)
	}
	if enUTC.ZonaHoraria() != "UTC" || c.ZonaHoraria() != "America/Bogota" {
		t.Fatal("la zona horaria debe ser la configurada")
	}
}

func TestCalendarioDisparoRespetaTolerancia(t *testing.T) {
	c := calendarioDePrueba(t)
	if _, ok := c.VentanaParaDisparo(col(23, 8, 0).Add(31*time.Second), 30*time.Second); ok {
		t.Fatal("pasada la tolerancia no se dispara")
	}
	if v, ok := c.VentanaParaDisparo(col(23, 8, 0).Add(30*time.Second), 30*time.Second); !ok || v.Etiqueta != "08:00" {
		t.Fatal("dentro de la tolerancia se dispara")
	}
	if _, ok := c.VentanaParaDisparo(col(23, 8, 0), -time.Minute); !ok {
		t.Fatal("una tolerancia negativa equivale a cero: el instante exacto sí dispara")
	}
	// Un reinicio a media ventana no la relanza.
	if _, ok := c.VentanaParaDisparo(col(23, 10, 0), 5*time.Minute); ok {
		t.Fatal("a media ventana no se dispara")
	}
}

func TestCalendarioDatosDescriptivos(t *testing.T) {
	c, err := NuevoCalendarioVentanas([]string{"17:00", " 8:00", "12:00", "08:00"},
		[]time.Weekday{time.Friday, time.Monday, time.Wednesday, time.Tuesday, time.Thursday, time.Monday}, "America/Bogota", duracionPrueba)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Horarios(), horariosPrueba) {
		t.Fatalf("horarios ordenados y sin repetidos: %v", c.Horarios())
	}
	if !slices.Equal(c.DiasHabilesNombres(), []string{"lunes", "martes", "miercoles", "jueves", "viernes"}) {
		t.Fatalf("días: %v", c.DiasHabilesNombres())
	}
	c.Horarios()[0] = "00:00" // lo devuelto es una copia: el calendario es inmutable
	if c.Horarios()[0] != "08:00" {
		t.Fatal("modificar lo devuelto no debe cambiar el calendario")
	}

	todos, err := NuevoCalendarioVentanas([]string{"09:00"}, []time.Weekday{time.Sunday, time.Saturday}, "America/Bogota", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(todos.DiasHabilesNombres(), []string{"sabado", "domingo"}) {
		t.Fatalf("la semana se lista de lunes a domingo: %v", todos.DiasHabilesNombres())
	}
	if p := todos.ProximaVentana(col(23, 10, 0)); !p.InicioUTC.Equal(col(28, 9, 0)) {
		t.Fatalf("con solo fin de semana, del lunes se pasa al sábado: %s", p.InicioLocal)
	}
}

func TestCalendarioRechazaConfiguracionInvalida(t *testing.T) {
	for nombre, caso := range map[string]struct {
		horarios []string
		dias     []time.Weekday
		zona     string
		duracion time.Duration
	}{
		"horario mal escrito":       {[]string{"08:00", "25:00"}, habilesPrueba, "America/Bogota", duracionPrueba},
		"sin horarios":              {nil, habilesPrueba, "America/Bogota", duracionPrueba},
		"sin días":                  {horariosPrueba, nil, "America/Bogota", duracionPrueba},
		"día fuera de rango":        {horariosPrueba, []time.Weekday{7}, "America/Bogota", duracionPrueba},
		"zona desconocida":          {horariosPrueba, habilesPrueba, "America/Macondo", duracionPrueba},
		"zona vacía":                {horariosPrueba, habilesPrueba, " ", duracionPrueba},
		"duración cero":             {horariosPrueba, habilesPrueba, "America/Bogota", 0},
		"duración que solapa (4 h)": {horariosPrueba, habilesPrueba, "America/Bogota", 4 * time.Hour},
	} {
		if _, err := NuevoCalendarioVentanas(caso.horarios, caso.dias, caso.zona, caso.duracion); err == nil {
			t.Errorf("%s: debía rechazarse", nombre)
		}
	}
	if _, err := NuevoCalendarioVentanas(horariosPrueba, habilesPrueba, "America/Bogota", 4*time.Hour-time.Minute); err != nil {
		t.Errorf("3h59m no solapa con la ventana siguiente: %v", err)
	}
}

func TestPoliticaAccesoComputrabajoEstricta(t *testing.T) {
	var politica PoliticaAccesoPortal = NuevaPoliticaAccesoComputrabajoEstricta(calendarioDePrueba(t))

	// La ejecución programada entra solo dentro de una ventana.
	for _, ahora := range []time.Time{col(23, 8, 0), col(24, 12, 0), col(27, 17, 1), col(25, 10, 0)} {
		if err := politica.PuedeAccederComputrabajo(ahora, true); err != nil {
			t.Errorf("%s: la ejecución programada debe entrar en ventana: %v", ahora, err)
		}
	}
	for _, ahora := range []time.Time{col(23, 7, 59), col(23, 11, 30), col(27, 20, 30), col(28, 8, 0), col(29, 12, 0)} {
		if err := politica.PuedeAccederComputrabajo(ahora, true); err == nil {
			t.Errorf("%s: fuera de ventana ni la ejecución programada entra", ahora)
		}
	}
	// No hay escape manual: ni dentro de una ventana ni fuera.
	for _, ahora := range []time.Time{col(23, 8, 0), col(23, 9, 30), col(23, 7, 59), col(27, 17, 5), col(28, 8, 0), col(29, 17, 0)} {
		if err := politica.PuedeAccederComputrabajo(ahora, false); err == nil {
			t.Errorf("%s: el acceso manual a Computrabajo siempre se bloquea", ahora)
		}
	}

	err := politica.PuedeAccederComputrabajo(col(27, 17, 5), false)
	var fuera *ErrFueraDeVentanaComputrabajo
	if !errors.As(err, &fuera) {
		t.Fatalf("el rechazo debe ser *ErrFueraDeVentanaComputrabajo: %T", err)
	}
	if !fuera.ProximaVentanaEn.Equal(col(30, 8, 0)) || fuera.ProximaVentanaEn.Location() != time.UTC ||
		!slices.Equal(fuera.Horarios, horariosPrueba) || fuera.ZonaHoraria != "America/Bogota" ||
		!slices.Equal(fuera.DiasHabiles, []string{"lunes", "martes", "miercoles", "jueves", "viernes"}) {
		t.Fatalf("el error debe traer la próxima ventana y el calendario: %+v", fuera)
	}
	if fuera.Error() == "" {
		t.Fatal("el error debe explicarse")
	}
}

func TestPoliticaAccesoComputrabajoConManual(t *testing.T) {
	var politica PoliticaAccesoPortal = NuevaPoliticaAccesoComputrabajoConManual(calendarioDePrueba(t))

	// Disparo manual del usuario permitido a cualquier hora (incluso sábado o fuera de ventana).
	for _, ahora := range []time.Time{col(23, 7, 59), col(23, 8, 0), col(27, 17, 5), col(28, 10, 0)} {
		if err := politica.PuedeAccederComputrabajo(ahora, false); err != nil {
			t.Errorf("%s: el disparo manual debía permitirse: %v", ahora, err)
		}
	}
	// La ejecución automática sigue restringida a las ventanas L-V 08:00/12:00/17:00.
	if err := politica.PuedeAccederComputrabajo(col(23, 8, 0), true); err != nil {
		t.Errorf("ejecución programada en ventana debía permitirse: %v", err)
	}
	if err := politica.PuedeAccederComputrabajo(col(28, 8, 0), true); err == nil {
		t.Error("sábado 08:00 no debe correr ejecución programada")
	}
	estado := politica.EnriquecerEstadoSincronizacion(modelos.EstadoSincronizacion{}, col(28, 10, 0))
	if !estado.PermiteManual || estado.Modo != "programado" || estado.EnVentana {
		t.Fatalf("estado inesperado: %+v", estado)
	}
}

func TestPoliticaAccesoCorreoYValidadoresSiempre(t *testing.T) {
	politica := NuevaPoliticaAccesoComputrabajoEstricta(calendarioDePrueba(t))
	// No depende del reloj: fines de semana y madrugadas incluidos.
	if !politica.PuedeAccederCorreoYValidadores() {
		t.Fatal("el correo y los validadores externos operan 24/7")
	}
}

func TestPoliticaAccesoEnriqueceEstadoSincronizacion(t *testing.T) {
	politica := NuevaPoliticaAccesoComputrabajoEstricta(calendarioDePrueba(t))
	ultima := col(23, 8, 40).UTC()
	msg := "fallo previo"
	base := modelos.EstadoSincronizacion{EnCurso: true, IniciadaEn: &ultima, UltimaEn: &ultima, Error: &msg, PermiteManual: true}

	e := politica.EnriquecerEstadoSincronizacion(base, col(23, 9, 0))
	if !e.EnCurso || e.IniciadaEn != base.IniciadaEn || e.UltimaEn != base.UltimaEn || e.Error != base.Error {
		t.Fatalf("no debe tocar los campos existentes: %+v", e)
	}
	if e.Modo != "programado" || !e.EnVentana || e.VentanaActual == nil || *e.VentanaActual != "08:00" ||
		e.ProximaVentanaEn == nil || !e.ProximaVentanaEn.Equal(col(23, 12, 0)) || e.ZonaHoraria != "America/Bogota" ||
		!slices.Equal(e.Horarios, horariosPrueba) || len(e.DiasHabiles) != 5 {
		t.Fatalf("estado en ventana inesperado: %+v", e)
	}
	if e.PermiteManual {
		t.Fatal("el modo estricto nunca permite el disparo manual")
	}

	fuera := politica.EnriquecerEstadoSincronizacion(e, col(28, 10, 0)) // sábado
	if fuera.EnVentana || fuera.VentanaActual != nil || !fuera.ProximaVentanaEn.Equal(col(30, 8, 0)) {
		t.Fatalf("estado fuera de ventana inesperado: %+v", fuera)
	}

	// El JSON conserva las claves anteriores y agrega las nuevas.
	b, err := json.Marshal(fuera)
	if err != nil {
		t.Fatal(err)
	}
	var claves map[string]json.RawMessage
	if err := json.Unmarshal(b, &claves); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"en_curso", "iniciada_en", "ultima_en", "error", "modo", "en_ventana", "proxima_ventana_en",
		"horarios", "dias_habiles", "zona_horaria", "permite_manual"} {
		if _, ok := claves[k]; !ok {
			t.Errorf("falta la clave %q en el JSON: %s", k, b)
		}
	}
	if string(claves["permite_manual"]) != "false" || string(claves["en_ventana"]) != "false" {
		t.Errorf("fuera de ventana: %s", b)
	}
	if _, ok := claves["ventana_actual"]; ok {
		t.Errorf("sin ventana en curso no se envía ventana_actual: %s", b)
	}
}
