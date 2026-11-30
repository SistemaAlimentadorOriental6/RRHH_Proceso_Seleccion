package servidor

import (
	"testing"
	"time"
)

// El mutex de Go no es reentrante: si esto se bloquea, GET /api/v2/vacantes queda cargando para siempre.
func TestMarcarCorridaProgramadaNoBloqueaElEstado(t *testing.T) {
	s := NuevoServicioSincronizacion(nil, nil, nil, nil, nil)
	listo := make(chan bool)
	go func() {
		s.MarcarCorridaProgramada(true, "")
		listo <- s.Estado().EnCurso
	}()
	select {
	case enCurso := <-listo:
		if !enCurso {
			t.Fatal("la corrida programada debía quedar en curso")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock en MarcarCorridaProgramada")
	}
}
