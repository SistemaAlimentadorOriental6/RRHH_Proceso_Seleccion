package almacen

import (
	"context"
	"database/sql/driver"
	"testing"

	"github.com/google/uuid"
)

func TestAdmisiblesSIES24TroceaElIN(t *testing.T) {
	ids := make([]string, 2500)
	for i := range ids {
		ids[i] = uuid.NewString()
	}
	var tamanos []int
	a, _ := nuevoAlmacenStub(t, func(_ string, args []driver.NamedValue) (consultaStub, error) {
		tamanos = append(tamanos, len(args))
		// el primer id de cada bloque es admisible
		return consultaStub{cols: []string{"postulacion_id"}, rows: [][]driver.Value{{args[0].Value}}}, nil
	}, nil)
	got, err := a.AdmisiblesSIES24(context.Background(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(tamanos) != 3 || tamanos[0] != 1000 || tamanos[1] != 1000 || tamanos[2] != 500 {
		t.Errorf("bloques = %v, se esperaba [1000 1000 500]", tamanos)
	}
	if len(got) != 3 || !got[ids[0]] || !got[ids[1000]] || !got[ids[2000]] {
		t.Errorf("resultados sin unir: %v", got)
	}
}
