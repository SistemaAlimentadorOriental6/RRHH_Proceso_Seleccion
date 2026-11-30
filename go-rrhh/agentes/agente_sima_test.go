package agentes

import "testing"

func TestDatosSimaDeFormulario(t *testing.T) {
	r := map[string]string{
		"primer_nombre": "Daniel", "segundo_nombre": "", "primer_apellido": "Ochoa", "segundo_apellido": "Castrillón",
		"genero": "Masculino", "formacion": "Profesional", "licencia": "Sí", "tipo_licencia": "C2",
		"fecha_nacimiento": "2006-06-28",
	}
	d, err := DatosSimaDeFormulario("1.035.126.774", r)
	if err != nil {
		t.Fatal(err)
	}
	quiere := DatosSima{Documento: "CC1035126774", Nombres: "Daniel", Apellidos: "Ochoa Castrillón", Sexo: "M",
		Escolaridad: "U", Licencia: "C2", FechaNacimiento: "28/06/2006"}
	if d != quiere {
		t.Fatalf("got %+v\nwant %+v", d, quiere)
	}

	r["licencia"] = "No"
	if d, _ := DatosSimaDeFormulario("1", r); d.Licencia != "NA" {
		t.Fatalf("sin licencia: got %q, want NA", d.Licencia)
	}
	r["licencia"], r["tipo_licencia"], r["tipo_licencia_otro"] = "Sí", "Otro", "b1"
	if d, _ := DatosSimaDeFormulario("1", r); d.Licencia != "B1" {
		t.Fatalf("licencia otro: got %q, want B1", d.Licencia)
	}

	for campo, valor := range map[string]string{"genero": "No binario", "formacion": "?", "fecha_nacimiento": "28/06/2006"} {
		malo := map[string]string{}
		for k, v := range r {
			malo[k] = v
		}
		malo[campo] = valor
		if _, err := DatosSimaDeFormulario("1", malo); err == nil {
			t.Errorf("%s=%q debería dar error", campo, valor)
		}
	}
}
