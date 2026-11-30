package almacen

import (
	"errors"
	"testing"
)

func envioConduccionValido() EnvioPruebaConduccion {
	return EnvioPruebaConduccion{
		PostulacionID:       "0190f6a2-0000-7000-8000-000000000001",
		Nombres:             "Ana Pérez",
		FechaPrueba:         "2026-11-11",
		Telefono:            "+57 300 123 4567",
		Cedula:              "1035126774",
		Edad:                34,
		CategoriaLicencia:   "C2",
		VencimientoLicencia: "2028-05-10",
		AnosExperiencia:     6,
		Empresas:            "Transportes del Valle",
		Vehiculos:           "Chevrolet 2018 buseta",
	}
}

func TestValidarEnvioPruebaConduccion(t *testing.T) {
	casos := []struct {
		nombre   string
		cambiar  func(*EnvioPruebaConduccion)
		esValido bool
	}{
		{"formato completo", func(e *EnvioPruebaConduccion) {}, true},
		{"nombre muy corto", func(e *EnvioPruebaConduccion) { e.Nombres = "Al" }, false},
		{"cédula con letras", func(e *EnvioPruebaConduccion) { e.Cedula = "10A5126" }, false},
		{"teléfono inválido", func(e *EnvioPruebaConduccion) { e.Telefono = "abc" }, false},
		{"fecha de prueba inválida", func(e *EnvioPruebaConduccion) { e.FechaPrueba = "11/11/2026" }, false},
		{"menor de edad", func(e *EnvioPruebaConduccion) { e.Edad = 17 }, false},
		{"licencia inexistente", func(e *EnvioPruebaConduccion) { e.CategoriaLicencia = "Z9" }, false},
		{"vencimiento vacío", func(e *EnvioPruebaConduccion) { e.VencimientoLicencia = "" }, false},
		{"más de 60 años de experiencia", func(e *EnvioPruebaConduccion) { e.AnosExperiencia = 61 }, false},
		{"sin empresas", func(e *EnvioPruebaConduccion) { e.Empresas = " " }, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := envioConduccionValido()
			c.cambiar(&e)
			err := validarEnvioPruebaConduccion(e)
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
