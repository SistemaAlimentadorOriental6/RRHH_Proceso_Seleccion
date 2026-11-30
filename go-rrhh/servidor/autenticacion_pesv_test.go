package servidor

import (
	"testing"

	"go-rrhh/almacen"
)

func TestRutaDeArea(t *testing.T) {
	casos := []struct {
		rol, metodo, ruta string
		permitida    bool
	}{
		{almacen.RolPESV, "GET", "/api/pruebas-conduccion", true},
		{almacen.RolPESV, "POST", "/api/pruebas-conduccion", true},
		{almacen.RolPESV, "GET", "/api/citaciones/asistencia/dia", true},
		{almacen.RolPESV, "GET", "/api/validacion-personal/semanas/2026-11-16", true},
		{almacen.RolPESV, "GET", "/api/validacion-personal/conteos", true},
		{almacen.RolPESV, "GET", "/api/agenda-citaciones", true},
		{almacen.RolPESV, "GET", "/api/formulario-seleccion/resultados", false},
		{almacen.RolSST, "GET", "/api/citaciones/asistencia/dia", false},
		{almacen.RolSIES24, "GET", "/api/citaciones/asistencia/dia", false},
		{almacen.RolSST, "GET", "/api/agenda-citaciones", true},
		{almacen.RolSIES24, "GET", "/api/agenda-citaciones", true},
		{almacen.RolSST, "GET", "/api/formulario-seleccion/resultados", false},
		{almacen.RolSIES24, "GET", "/api/formulario-seleccion/resultados", false},
		{almacen.RolFisioterapeuta, "GET", "/api/citaciones/asistencia/dia", false},
		{almacen.RolPESV, "PUT", "/api/agenda-citaciones/2026-11-16", false},
		{almacen.RolPESV, "GET", "/api/postulaciones/abc/validacion", true},
		{almacen.RolPESV, "GET", "/api/postulaciones/abc/validacion/conocimiento", true},
		{almacen.RolPESV, "GET", "/api/postulaciones/abc/validacion/tecnica", true},
		{almacen.RolPESV, "GET", "/api/postulaciones/abc/validacion/entrevista", false},
		{almacen.RolPESV, "GET", "/api/postulaciones/abc/validacion/consentimiento", false},
		{almacen.RolPESV, "GET", "/api/postulaciones/abc/validacion/tecnica/x", false},
		{almacen.RolPESV, "GET", "/api/postulaciones/abc/valoracion/tecnica", true},
		{almacen.RolPESV, "PUT", "/api/postulaciones/abc/valoracion/conocimiento", true},
		{almacen.RolPESV, "PUT", "/api/postulaciones/abc/valoracion/psicosensometrica", false},
		{almacen.RolPESV, "DELETE", "/api/postulaciones/abc/valoracion/tecnica", false},
		{almacen.RolPESV, "PUT", "/api/postulaciones/abc/fisioterapeuta", false},
		{almacen.RolPESV, "GET", "/api/postulaciones/abc/fisioterapeuta", false},
		{almacen.RolPESV, "POST", "/api/validacion-personal/conteos", false},
		{almacen.RolPESV, "DELETE", "/api/pruebas-conduccion", false},
		{almacen.RolPESV, "GET", "/api/candidatos", false},
		{almacen.RolPESV, "GET", "/api/parametros-aceptacion", false},
		{almacen.RolPESV, "GET", "/api/postulaciones/validacion", false},
		{almacen.RolFisioterapeuta, "GET", "/api/postulaciones/abc/validacion", true},
		{almacen.RolFisioterapeuta, "GET", "/api/postulaciones/abc/validacion/fisioterapeuta", true},
		{almacen.RolFisioterapeuta, "GET", "/api/postulaciones/abc/validacion/tecnica", false},
		{almacen.RolFisioterapeuta, "PUT", "/api/postulaciones/abc/fisioterapeuta", true},
		{almacen.RolFisioterapeuta, "POST", "/api/pruebas-conduccion", false},
		{almacen.RolFisioterapeuta, "PUT", "/api/postulaciones/abc/valoracion/tecnica", false},
		{almacen.RolPESV, "PUT", "/api/postulaciones/abc/fisioterapeuta", false},
		{almacen.RolSIES24, "GET", "/api/postulaciones/abc/validacion", true},
		{almacen.RolSIES24, "GET", "/api/postulaciones/abc/estudio-seguridad", true},
		{almacen.RolSIES24, "PUT", "/api/postulaciones/abc/estudio-seguridad", true},
		{almacen.RolSIES24, "GET", "/api/postulaciones/abc/validacion/tecnica", false},
		{almacen.RolSIES24, "PUT", "/api/postulaciones/abc/fisioterapeuta", false},
		{almacen.RolSIES24, "GET", "/api/postulaciones/abc/validacion-sst", false},
		{almacen.RolFisioterapeuta, "PUT", "/api/postulaciones/abc/estudio-seguridad", false},
		{almacen.RolSST, "GET", "/api/postulaciones/abc/validacion", true},
		{almacen.RolSST, "GET", "/api/postulaciones/abc/validacion-sst", true},
		{almacen.RolSST, "PUT", "/api/postulaciones/abc/validacion-sst", true},
		{almacen.RolSST, "PUT", "/api/postulaciones/abc/estudio-seguridad", false},
		{almacen.RolSST, "GET", "/api/postulaciones/abc/validacion/tecnica", false},
		{almacen.RolSIES24, "PUT", "/api/postulaciones/abc/validacion-sst", false},
	}
	for _, c := range casos {
		if got := rutaDeArea(c.rol, c.metodo, c.ruta); got != c.permitida {
			t.Errorf("%s %s: permitida=%v, se esperaba %v", c.metodo, c.ruta, got, c.permitida)
		}
	}
}
