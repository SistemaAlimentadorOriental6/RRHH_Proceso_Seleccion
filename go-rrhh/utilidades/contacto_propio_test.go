package utilidades

import "testing"

func TestExtraerContactoPropio(t *testing.T) {
	casos := []struct {
		nombre string
		docs   []string
		cedula string
		quiero ContactoCV
	}{
		{"correo y celular", []string{"Tel: +57 311 234 5678 Mail: Juan.Perez@Gmail.com"}, "", ContactoCV{"juan.perez@gmail.com", "3112345678"}},
		{"un fijo no es celular", []string{"Tel 604 444 1234"}, "", ContactoCV{}},
		{"celular de la sección de referencias", []string{"Juan Pérez\nReferencias personales\nAna Gil 300 111 2233\nExperiencia\nConductor"}, "", ContactoCV{}},
		{"referencia antes del propio", []string{"Ref: Ana Gil 300 111 2233\nCel 311 234 5678"}, "", ContactoCV{"", "3112345678"}},
		{"correo de la referencia en el renglón siguiente", []string{"Ref: Ana Gil 300 111 2233\nCorreo: ana@x.com\nCel 311 234 5678"}, "", ContactoCV{"", "3112345678"}},
		{"teléfono de un familiar", []string{"Madre: Luz 3001112233"}, "", ContactoCV{}},
		{"jefe en la misma línea", []string{"Jefe inmediato Pedro cel 3001112233\nMi celular: 3209998877"}, "", ContactoCV{"", "3209998877"}},
		{"refrigeración no es referencia", []string{"Conductor refrigerados 3112345678"}, "", ContactoCV{"", "3112345678"}},
		{"jefe bajo EXPERIENCIA LABORAL en líneas separadas",
			[]string{"Juan Pérez\nCel 311 234 5678\nEXPERIENCIA LABORAL\nTransportes ABC\nJefe inmediato: Pedro Gómez\nTeléfono: 300 111 2233\nCorreo: pedro@abc.com\nESTUDIOS\nBachiller"},
			"", ContactoCV{"", "3112345678"}},
		{"jefe en líneas separadas sin título de experiencia",
			[]string{"Cel 311 234 5678\nJefe inmediato: Pedro Gómez\nTeléfono: 300 111 2233"}, "", ContactoCV{"", "3112345678"}},
		{"sin celular propio, solo el del jefe", []string{"EXPERIENCIA\nJefe: Pedro\n3001112233"}, "", ContactoCV{}},
		{"rango de fechas no es celular", []string{"Conductor 3/2018 - 3/2020\nAuxiliar 01/03/2015 - 2017\n2019 - 2021"}, "", ContactoCV{}},
		{"fecha junto al celular", []string{"Nacido 3/05/1990 Cel 311 234 5678"}, "", ContactoCV{"", "3112345678"}},
		{"cédula desconocida no es celular", []string{"C.C. 3091095116\nCelular 311 234 5678"}, "", ContactoCV{"", "3112345678"}},
		{"correo del jefe no es el de la persona",
			[]string{"Juan\nEXPERIENCIA\nJefe: Pedro pedro@empresa.com\nESTUDIOS\nBachiller\njuan@x.com"}, "", ContactoCV{"juan@x.com", ""}},
		{"correo de una referencia", []string{"Referencia: Ana ana@x.com"}, "", ContactoCV{}},
		{"dos celulares sueltos en renglones distintos: sin atribuir", []string{"Ana 300 111 2233\nLuis 320 999 8877"}, "", ContactoCV{}},
		{"dos celulares, uno rotulado", []string{"Ana 300 111 2233\nCelular: 320 999 8877"}, "", ContactoCV{"", "3209998877"}},
		{"dos propios en el mismo renglón", []string{"Cel: 311 234 5678 / 320 999 8877"}, "", ContactoCV{"", "3112345678"}},
		{"el mismo celular en varios documentos", []string{"Teléfono: 3112345678", "Juan\nCel 311 234 5678"}, "", ContactoCV{"", "3112345678"}},
		// Las referencias del primer documento no se comen el contacto del segundo.
		{"referencias en un documento no borran el siguiente",
			[]string{"Perfil\nReferencias\nAna 300 111 2233", "Juan Pérez\nCel 311 234 5678\njuan@x.com"}, "", ContactoCV{"juan@x.com", "3112345678"}},
		{"experiencia en un documento no borra el siguiente",
			[]string{"Experiencia\nJefe Pedro\nTel 300 111 2233", "Cel 311 234 5678"}, "", ContactoCV{"", "3112345678"}},
	}
	for _, c := range casos {
		if got := ExtraerContactoPropio(c.docs, c.cedula); got != c.quiero {
			t.Errorf("%s: got %+v, quiero %+v", c.nombre, got, c.quiero)
		}
	}
}
