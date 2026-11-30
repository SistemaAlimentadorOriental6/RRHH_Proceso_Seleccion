package almacen

import (
	"database/sql"
	"testing"
	"time"
)

// Corre solo con RRHH_TEST_MYSQL_DSN (ver integracion_test.go).

func TestIntegracionGuardarContactoCVNoPisaNiGuardaFijos(t *testing.T) {
	a, ctx := almacenDePrueba(t)
	c := candidatoPausado("Luis Gómez", "https://x/Detail/luis")
	c.EstadoProceso = ""
	if err := a.GuardarCandidato(ctx, ofertaDePrueba, c); err != nil {
		t.Fatal(err)
	}
	id := c.PostulacionID

	// Un fijo guardado antes de filtrarlos no cuenta como celular.
	postulacion, _ := idBytes(id)
	if err := a.enTx(ctx, func(tx *sql.Tx) error {
		return a.guardarContacto(ctx, tx, postulacion, "telefono", "6044441234", time.Now().UTC())
	}); err != nil {
		t.Fatal(err)
	}
	if ct, err := a.ContactoDe(ctx, id); err != nil || ct.Telefono != "" {
		t.Errorf("un fijo no es celular: %+v %v", ct, err)
	}

	if err := a.GuardarContactoCV(ctx, id, "", "604 444 9999"); err != nil {
		t.Fatal(err)
	}
	if err := a.GuardarContactoCV(ctx, id, "Luis@Mail.com", "+57 311 234 5678"); err != nil {
		t.Fatal(err)
	}
	// Otro análisis lee un celular distinto: el que ya había se conserva.
	if err := a.GuardarContactoCV(ctx, id, "otro@mail.com", "3209998877"); err != nil {
		t.Fatal(err)
	}
	ct, err := a.ContactoDe(ctx, id)
	if err != nil || ct.Correo != "luis@mail.com" || ct.Telefono != "3112345678" {
		t.Errorf("contacto: %+v %v", ct, err)
	}
	if n := contar(t, a.db, `SELECT COUNT(*) FROM contactos_candidato`); n != 3 {
		t.Errorf("contactos = %d; quería 3 (fijo heredado, correo y celular)", n)
	}
}

// Dos análisis guardan a la vez el contacto de la misma postulación: solo uno de los celulares queda.
func TestIntegracionGuardarContactoCVConcurrente(t *testing.T) {
	a, ctx := almacenDePrueba(t)
	c := candidatoPausado("Ana Ruiz", "https://x/Detail/ana")
	c.EstadoProceso = ""
	if err := a.GuardarCandidato(ctx, ofertaDePrueba, c); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 2)
	for _, cel := range []string{"3112345678", "3209998877"} {
		go func(cel string) { errs <- a.GuardarContactoCV(ctx, c.PostulacionID, "", cel) }(cel)
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if n := contar(t, a.db, `SELECT COUNT(*) FROM contactos_candidato WHERE tipo = 'telefono'`); n != 1 {
		t.Errorf("celulares guardados = %d; quería 1", n)
	}
}
