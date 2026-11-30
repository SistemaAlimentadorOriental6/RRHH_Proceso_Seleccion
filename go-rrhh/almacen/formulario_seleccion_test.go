package almacen

import (
	"errors"
	"testing"
)

func formularioValido() map[string]string {
	return map[string]string{
		"numero_identificacion": "1035126774", "departamento_expedicion": "05", "ciudad_expedicion": "05001",
		"fecha_expedicion": "2010-03-01", "fecha_nacimiento": "1990-05-17", "departamento_nacimiento": "05",
		"ciudad_nacimiento": "05001", "rh": "O+", "primer_apellido": "PEREZ", "primer_nombre": "ANA",
		"nombres_completos": "PEREZ GOMEZ ANA", "estado_civil": "Soltero(a)", "genero": "Femenino",
		"orientacion": "Heterosexual", "victima_conflicto": "No", "grupo_etnico": "No", "discapacidad": "No",
		"cargo": "OPERADOR", "celular": "3001234567", "correo": "ana@mail.com", "direccion": "Calle 1 # 2-3",
		"barrio": "Centro", "estrato": "3", "departamento_residencia": "05", "ciudad_residencia": "05001",
		"formacion": "Bachillerato", "estudia": "No", "transporte": "Moto", "licencia": "Sí", "tipo_licencia": "C2",
		"comparendos": "No", "cuanto_debe": "No aplica", "acuerdo_pago": "No aplica", "con_quien_vive": "Madre",
		"tiene_hijos": "No", "como_se_entero": "Redes sociales", "eps": "SURA", "fondo_pension": "PROTECCION",
		"enfermedad": "No", "medicamento": "No", "cirugia": "No", "talla_camisa": "M", "talla_pantalon": "32",
		"talla_botas": "40", "familiares_sao6": "No",
	}
}

func TestValidarFormularioSeleccion(t *testing.T) {
	casos := []struct {
		nombre   string
		cambiar  func(map[string]string)
		esValido bool
	}{
		{"formulario completo", func(r map[string]string) {}, true},
		{"falta un obligatorio", func(r map[string]string) { delete(r, "correo") }, false},
		{"licencia sí sin tipo", func(r map[string]string) { r["tipo_licencia"] = "" }, false},
		{"licencia no no exige tipo", func(r map[string]string) { r["licencia"] = "No"; r["tipo_licencia"] = "" }, true},
		{"menor de 16 años", func(r map[string]string) { r["fecha_nacimiento"] = "2015-01-01" }, false},
		{"cédula con letras", func(r map[string]string) { r["numero_identificacion"] = "10A5126" }, false},
		{"booleano inválido", func(r map[string]string) { r["estudia"] = "Tal vez" }, false},
		{"opción fuera de lista", func(r map[string]string) { r["genero"] = "Otro" }, false},
		{"estrato 7", func(r map[string]string) { r["estrato"] = "7" }, false},
		{"hijos sí sin cantidad", func(r map[string]string) { r["tiene_hijos"] = "Sí" }, false},
		{"recomendado sin nombre", func(r map[string]string) { r["como_se_entero"] = "Recomendado por alguien" }, false},
		{"correo inválido", func(r map[string]string) { r["correo"] = "ana@mail" }, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			r := formularioValido()
			c.cambiar(r)
			_, err := validarFormularioSeleccion(r)
			var invalida ErrPruebaInvalida
			if c.esValido && err != nil {
				t.Fatalf("se esperaba válido, llegó %v", err)
			}
			if !c.esValido && !errors.As(err, &invalida) {
				t.Fatalf("se esperaba ErrPruebaInvalida, llegó %v", err)
			}
		})
	}
}

func TestConstruirInsercionDejaNullLoQueNoAplica(t *testing.T) {
	r := formularioValido()
	r["licencia"] = "No"
	r["tipo_licencia"] = "C3"
	r["discapacidad_tipo"] = "Física"
	ins := construirInsercion(r, 34)
	valores := map[string]any{}
	for i, c := range ins.columnas {
		valores[c] = ins.valores[i]
	}
	if valores["tipo_licencia"] != nil {
		t.Errorf("tipo_licencia debe ser NULL si no tiene licencia, llegó %v", valores["tipo_licencia"])
	}
	if valores["discapacidad_tipo"] != nil {
		t.Errorf("discapacidad_tipo debe ser NULL si no presenta discapacidad, llegó %v", valores["discapacidad_tipo"])
	}
	if valores["licencia"] != 0 {
		t.Errorf("licencia debe guardarse como 0 para No, llegó %v", valores["licencia"])
	}
}
