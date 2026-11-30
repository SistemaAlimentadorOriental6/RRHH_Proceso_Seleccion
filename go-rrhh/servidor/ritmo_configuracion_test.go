package servidor

import (
	"testing"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/configuracion"
)

func TestRitmoDesdeConfiguracionTraducePausaCarga(t *testing.T) {
	ritmo := ritmoDesdeConfiguracion(configuracion.RitmoComputrabajo{
		PausaCarga: configuracion.RangoPausa{Min: time.Second, Max: 3 * time.Second},
	})
	if ritmo.PausaEntreCargas != (agentes.RangoPausa{Min: time.Second, Max: 3 * time.Second}) {
		t.Fatalf("PausaEntreCargas = %+v", ritmo.PausaEntreCargas)
	}
	// Sin valor configurado se conserva el rango por defecto del agente.
	if got := ritmoDesdeConfiguracion(configuracion.RitmoComputrabajo{}).PausaEntreCargas; got != agentes.ConfiguracionRitmoPorDefecto().PausaEntreCargas {
		t.Fatalf("por defecto = %+v", got)
	}
}
