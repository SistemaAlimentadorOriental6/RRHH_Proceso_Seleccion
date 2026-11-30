package utilidades

import (
	"strings"
	"testing"
)

const cvEjemplo = `EXPERIENCIA LABORAL
Empresa : ALIANZA MAI
Cargo : Operador
Jefe Inmediato : Andrés Gaviria
Tiempo laborado : 4 años 6 meses
Teléfono : 3116324868
Empresa : TEMSA
Cargo : Conductor
Jefe Inmediato : Esteban Cardona
Tiempo laborado : 5 meses
Teléfono : 3234542451
Empresa : SEDEXCO ( Noel)
Cargo : Auxiliar logístico
Jefe Inmediato : Wilson Arango
Tiempo laborado : 2 años
Teléfono : 6046040056`

func comprobarTrabajos(t *testing.T, texto string) {
	t.Helper()
	esperado := []TrabajoCV{
		{Empresa: "ALIANZA MAI", Cargo: "Operador", Duracion: "4 años 6 meses"},
		{Empresa: "TEMSA", Cargo: "Conductor", Duracion: "5 meses"},
		{Empresa: "SEDEXCO ( Noel)", Cargo: "Auxiliar logístico", Duracion: "2 años"},
	}
	got := TrabajosDeCV(texto)
	if len(got) != len(esperado) {
		t.Fatalf("trabajos = %+v", got)
	}
	for i := range esperado {
		if got[i] != esperado[i] {
			t.Errorf("trabajo %d = %+v, quería %+v", i, got[i], esperado[i])
		}
	}
}

func TestTrabajosDeCVEnLineas(t *testing.T) { comprobarTrabajos(t, cvEjemplo) }

// Los PDF a veces entregan todo en una sola línea.
func TestTrabajosDeCVEnUnaLinea(t *testing.T) {
	comprobarTrabajos(t, "Empresa : ALIANZA MAI Cargo : Operador Jefe Inmediato : Andrés Gaviria Tiempo laborado : 4 años 6 meses Teléfono : 3116324868 "+
		"Empresa : TEMSA Cargo : Conductor Jefe Inmediato : Esteban Cardona Tiempo laborado : 5 meses Teléfono : 3234542451 "+
		"Empresa : SEDEXCO ( Noel) Cargo : Auxiliar logístico Jefe Inmediato : Wilson Arango Tiempo laborado : 2 años Teléfono : 6046040056")
}

func TestAnalizarExperienciaCVDetectaConduccionSinPalabrasDeBus(t *testing.T) {
	s := AnalizarExperienciaCV(cvEjemplo)
	if s.ExperienciaPasajeros || s.ExperienciaPesada {
		t.Fatalf("no menciona buses ni pesados: %+v", s)
	}
	if !s.ExperienciaConduccion {
		t.Fatal("«Operador» y «Conductor» deberían contar como experiencia de conducción")
	}
	if AnalizarExperienciaCV("Empresa : Tienda\nCargo : Cajero\nTiempo laborado : 1 año").ExperienciaConduccion {
		t.Fatal("un cajero no conduce")
	}
}

// Perfil de Computrabajo impreso (fechas aparte, antes de los empleos) más una hoja de vida adjunta sin fechas y
// con referencias familiares: salen los 3 empleos del perfil con sus fechas, y las referencias no cuentan.
func TestTrabajosHojaDeVidaPerfilYReferencias(t *testing.T) {
	cv := "Experiencia Laboral\nempresa: Coopetransa\nCargo : Conductor\nJefe Inmediato: Liliana\n\n" +
		"empresa: Cootransmon\nCargo : Conductor\n\nReferencias Familiares y personales\n" +
		"Nombre : Sergio\nOcupación : Operador Maquinaria Pesada\nEmpresa : San Martin S.A.S\n"
	perfil := "Registrado el\n3 de febrero de 2023\nMarzo de 2023 - Julio\r\nde 2025\r\n( 2 años y 4 meses )\r\n" +
		"Junio de 2020 -\r\nSeptiembre de 2021\r\n( 1 año y 3 meses )\r\nAgosto de 2019 - Abril\r\nde 2020\r\n( 8 meses )\r\n" +
		"Experiencia Profesional\r\nConductor profesional\r\nCoopetransa · · Fabricación\r\nDescripción de funciones: urbano\r\n" +
		"Conductor profesional\r\nCootransmon · · Fabricación\r\nDescripción de funciones: urbano\r\n" +
		"Conductor profesional\r\nCoopetransa · · Fabricación\r\nDescripción de funciones: urbano\r\n" +
		"Enero de 2008 -\r\nDiciembre de 2013\r\n"
	for _, texto := range []string{QuitarReferencias(cv) + "\n" + perfil, perfil + "\n" + QuitarReferencias(cv)} {
		got := TrabajosHojaDeVida(texto)
		if len(got) != 3 || got[0].Empresa != "Coopetransa" || got[0].Inicio != "2023-03" || got[0].Fin != "2025-07" ||
			got[1].Inicio != "2020-06" || got[2].Duracion != "8 meses" {
			t.Fatalf("trabajos = %+v", got)
		}
	}
	if strings.Contains(QuitarReferencias(cv), "San Martin") {
		t.Error("las referencias no deben quedar en el texto")
	}
}
