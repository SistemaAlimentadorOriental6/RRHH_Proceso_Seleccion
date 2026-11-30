package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"go-rrhh/agentes"
	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// Apagado: con credenciales y una lista vieja del portal guardada, nada debe abrir Computrabajo y el correo sigue.
func TestComputrabajoDesactivadoSoloCorreo(t *testing.T) {
	cfg, _ := montarDescargas(t)
	cfg.UsuarioComputrabajo, cfg.ClaveComputrabajo = "u", "p"
	cfg.CorreoHost, cfg.CorreoUsuario, cfg.CorreoClave = "mail.ejemplo.com", "hv@ejemplo.com", "x"
	cfg.ComputrabajoDesactivado = true
	hojas := []modelos.HojaVidaCorreo{{UID: 1, MessageID: "<a>", InteresConductor: "si"}}
	if err := utilidades.EscribirJSONAtomico(filepath.Join(cfg.DirectorioDescargas, "correo", "hojas_de_vida.json"), hojas, false); err != nil {
		t.Fatal(err)
	}
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "")
	t.Cleanup(ctrl.Detener)
	ctrl.fabricaOfertas = func(int) FuenteOfertas { t.Error("no debe abrir Computrabajo"); return &ofertasFalsas{} }
	ctrl.guardarOfertasEnCache([]ofertaConConteo{{OfertaLaboral: modelos.OfertaLaboral{ID: "ABCDEF0123456789ABCDEF0123456789", Titulo: "Conductor viejo"}}})
	h := (&ServidorWeb{controlador: ctrl}).rutas()

	rr := pedir(h, "GET", "/api/computrabajo/vacantes", nil)
	var vacantes []VacanteComputrabajo
	if err := json.Unmarshal(rr.Body.Bytes(), &vacantes); err != nil || len(vacantes) != 1 || vacantes[0].ID != agentes.IDOfertaCorreo {
		t.Fatalf("solo debía salir el correo: %d %s", rr.Code, rr.Body.String())
	}
	lista, err := ctrl.consultarVacantesComputrabajo(context.Background(), true)
	if err != nil || len(lista) != 1 || lista[0].ID != agentes.IDOfertaCorreo {
		t.Fatalf("la consulta debía devolver solo el correo: %+v %v", lista, err)
	}
	if rr := pedir(h, "GET", "/api/computrabajo/vacantes/ABCDEF0123456789ABCDEF0123456789/analizar", nil); !strings.Contains(rr.Body.String(), "desactivada") {
		t.Errorf("analizar una vacante del portal: %d %s", rr.Code, rr.Body.String())
	}
	if _, err := ctrl.FuenteDeOferta(context.Background(), 0); !errors.Is(err, ErrComputrabajoDesactivado) {
		t.Errorf("FuenteDeOferta: %v", err)
	}
	if _, err := ctrl.servicioAnalisis.resolverOfertaAnalisis(context.Background(), "ABCDEF0123456789ABCDEF0123456789", false); !errors.Is(err, ErrComputrabajoDesactivado) {
		t.Errorf("v2 vacante del portal: %v", err)
	}
	if _, err := ctrl.servicioAnalisis.resolverOfertaAnalisis(context.Background(), agentes.IDOfertaCorreo, false); err != nil {
		t.Errorf("v2 correo: %v", err)
	}
	if _, _, err := ctrl.servicioSincronizacion.Iniciar(true); err != nil {
		t.Errorf("sincronizar no debe fallar: %v", err)
	}
	ctrl.refrescos.Wait()
}
