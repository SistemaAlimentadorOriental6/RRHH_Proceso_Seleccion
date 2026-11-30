package servidor

import (
	"testing"

	"go-rrhh/almacen"
)

func TestMiParteListaPorRol(t *testing.T) {
	persona := func(estados map[string]string) almacen.PersonaValidacion {
		p := almacen.PersonaValidacion{Etapas: map[string]almacen.EtapaValidacion{}}
		for _, e := range []string{"consentimiento", "entrevista", "fisioterapeuta", "psicosensometrica", "conocimiento", "tecnica"} {
			p.Etapas[e] = almacen.EtapaValidacion{Estado: almacen.EtapaCompleto}
		}
		for e, estado := range estados {
			p.Etapas[e] = almacen.EtapaValidacion{Estado: estado}
		}
		return p
	}
	todo := almacen.AvanceAreas{SIES24: true, SST: true, DictamenesPrueba: 2}
	for nombre, caso := range map[string]struct {
		rol     string
		persona almacen.PersonaValidacion
		avance  almacen.AvanceAreas
		lista   bool
	}{
		"fisio con dictamen no apto":   {almacen.RolFisioterapeuta, persona(map[string]string{"fisioterapeuta": almacen.EtapaReprobado}), almacen.AvanceAreas{}, true},
		"fisio sin dictamen":           {almacen.RolFisioterapeuta, persona(map[string]string{"fisioterapeuta": almacen.EtapaPendiente}), todo, false},
		"sies24 respondió":             {almacen.RolSIES24, persona(nil), almacen.AvanceAreas{SIES24: true}, true},
		"sies24 pendiente":             {almacen.RolSIES24, persona(nil), almacen.AvanceAreas{SST: true}, false},
		"sst respondió":                {almacen.RolSST, persona(nil), almacen.AvanceAreas{SST: true}, true},
		"sst pendiente":                {almacen.RolSST, persona(nil), almacen.AvanceAreas{SIES24: true}, false},
		"pesv completo":                {almacen.RolPESV, persona(map[string]string{"tecnica": almacen.EtapaReprobado}), almacen.AvanceAreas{DictamenesPrueba: 2}, true},
		"pesv falta un dictamen":       {almacen.RolPESV, persona(nil), almacen.AvanceAreas{DictamenesPrueba: 1}, false},
		"pesv falta un resultado":      {almacen.RolPESV, persona(map[string]string{"tecnica": almacen.EtapaPendiente}), todo, false},
		"rrhh todo terminado":          {almacen.RolRRHH, persona(nil), todo, true},
		"rrhh falta sst":               {almacen.RolRRHH, persona(nil), almacen.AvanceAreas{SIES24: true}, false},
		"rrhh con una etapa pendiente": {almacen.RolRRHH, persona(map[string]string{"entrevista": almacen.EtapaPendiente}), todo, false},
	} {
		if got := miParteLista(caso.rol, caso.persona, caso.avance); got != caso.lista {
			t.Errorf("%s: %v", nombre, got)
		}
	}
}
