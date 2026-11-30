package almacen

import (
	"context"
	"testing"

	"go-rrhh/modelos"
)

// Requiere RRHH_TEST_MYSQL_DSN (base vacía); sin ella se omite.
func TestIntegracionControlCedula(t *testing.T) {
	db := baseDePrueba(t)
	ctx := context.Background()
	k, err := nuevasClaves(claveA, claveB)
	if err != nil {
		t.Fatal(err)
	}
	a, err := nuevo(ctx, db, k, t.TempDir(), slugDePrueba, slugDePrueba)
	if err != nil {
		t.Fatal(err)
	}
	ofertaA := modelos.OfertaLaboral{ID: "OFA", Titulo: "Conductor A"}
	ofertaB := modelos.OfertaLaboral{ID: "OFB", Titulo: "Conductor B"}
	reservar := func(o modelos.OfertaLaboral, c *modelos.Candidato) *modelos.Omision {
		t.Helper()
		om, err := a.ReservarCedula(ctx, o, c)
		if err != nil {
			t.Fatal(err)
		}
		return om
	}

	original := candidatoCompleto(t)
	if om := reservar(ofertaA, original); om != nil {
		t.Fatalf("la primera vez puede validar: %+v", om)
	}
	segunda := &modelos.Candidato{Indice: 1, Nombre: original.Nombre, Cedula: original.Cedula, URLDetalle: "https://x/Detail/2"}
	if om := reservar(ofertaB, segunda); om == nil || om.Motivo != modelos.OmisionValidacionEnCurso {
		t.Fatalf("mientras la primera se consulta, la segunda espera fuera: %+v", om)
	}
	if err := a.GuardarCandidato(ctx, ofertaA, original); err != nil {
		t.Fatal(err)
	}

	om := reservar(ofertaB, segunda)
	if om == nil || om.Motivo != modelos.OmisionValidacionPrevia || om.PostulacionID != original.PostulacionID || om.Propia {
		t.Fatalf("otra vacante: %+v", om)
	}
	if propia := reservar(ofertaA, original); propia == nil || !propia.Propia {
		t.Fatalf("la original terminada tampoco repite: %+v", propia)
	}
	segunda.Omision = om
	if err := a.GuardarCandidato(ctx, ofertaB, segunda); err != nil {
		t.Fatal(err)
	}
	previos, err := a.CandidatosPrevios(ctx, ofertaB)
	if err != nil {
		t.Fatal(err)
	}
	if p := previos[segunda.URLDetalle]; p == nil || p.Omision == nil || p.EvaluacionIdoneidad != nil {
		t.Fatalf("la aparición queda registrada como omitida: %+v", p)
	}

	// Otra ficha en la MISMA vacante no pisa el dictamen de la original.
	repetida := &modelos.Candidato{Indice: 2, Nombre: original.Nombre, Cedula: original.Cedula, URLDetalle: "https://x/Detail/3"}
	repetida.Omision = reservar(ofertaA, repetida)
	if repetida.Omision == nil {
		t.Fatal("otra ficha de la misma vacante no se valida")
	}
	if err := a.GuardarCandidato(ctx, ofertaA, repetida); err != nil {
		t.Fatal(err)
	}
	if n := contar(t, db, `SELECT COUNT(*) FROM postulaciones WHERE dictamen = 'apto' AND omision IS NULL`); n != 1 {
		t.Fatalf("el dictamen original debe seguir intacto: %d", n)
	}

	// Historial anterior a reservas_cedula: la reserva nace a nombre de la original.
	if _, err := db.Exec(`DELETE FROM reservas_cedula`); err != nil {
		t.Fatal(err)
	}
	if om := reservar(ofertaB, segunda); om == nil || om.PostulacionID != original.PostulacionID {
		t.Fatalf("con historial previo: %+v", om)
	}
}
