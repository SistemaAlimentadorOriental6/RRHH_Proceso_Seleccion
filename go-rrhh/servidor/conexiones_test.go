package servidor

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConexionesEstadosSinSecretos(t *testing.T) {
	cfg, _ := montarDescargas(t)
	cfg.UsuarioComputrabajo, cfg.ClaveComputrabajo = "usuario-secreto", "clave-secreta"
	cfg.CorreoHost, cfg.CorreoUsuario, cfg.CorreoClave = "host-secreto", "buzon-secreto", "clave-correo"
	cfg.ComputrabajoDesactivado = true
	ctrl := NuevoControladorRRHH(cfg, NuevoRepositorioDisco(cfg.DirectorioDescargas), "")
	t.Cleanup(ctrl.Detener)

	rr := pedir((&ServidorWeb{controlador: ctrl}).rutas(), "GET", "/api/conexiones", nil)
	var lista []EstadoConexion
	if err := json.Unmarshal(rr.Body.Bytes(), &lista); err != nil || len(lista) != 3 {
		t.Fatalf("respuesta: %d %s", rr.Code, rr.Body.String())
	}
	for i, esperado := range []string{"activo", "desactivado", "sin_configurar"} {
		if lista[i].Estado != esperado {
			t.Errorf("%s: %s, se esperaba %s", lista[i].ID, lista[i].Estado, esperado)
		}
	}
	for _, secreto := range []string{"secret", "clave-"} {
		if strings.Contains(rr.Body.String(), secreto) {
			t.Errorf("se filtró %q: %s", secreto, rr.Body.String())
		}
	}
}
