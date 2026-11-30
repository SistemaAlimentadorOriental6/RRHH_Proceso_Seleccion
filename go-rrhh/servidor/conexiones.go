package servidor

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// EstadoConexion es lo que muestra el encabezado de cada plataforma. Solo textos fijos: nunca usuarios,
// claves, servidores ni errores técnicos (esos quedan en el log).
type EstadoConexion struct {
	ID      string     `json:"id"`
	Nombre  string     `json:"nombre"`
	Estado  string     `json:"estado"` // activo | desactivado | sin_configurar | error
	Detalle string     `json:"detalle"`
	LeidoEn *time.Time `json:"leido_en,omitempty"`
}

// ManejarConexiones sirve GET /api/conexiones. No consulta servicios externos: del correo reporta la última
// lectura real del buzón; de Computrabajo, la última sincronización programada y la próxima ventana; de la
// IA solo la configuración.
func (c *ControladorRRHH) ManejarConexiones(w http.ResponseWriter, r *http.Request) {
	correo := EstadoConexion{ID: "correo", Nombre: "Correo", Estado: "sin_configurar", Detalle: "Falta configurar el buzón de hojas de vida"}
	if c.cfg.CorreoActivo() {
		correo.Estado, correo.Detalle = "activo", "Buzón configurado; aún no se ha leído"
		if en, err := c.agenteCorreo().UltimaLectura(); !en.IsZero() {
			correo.LeidoEn, correo.Detalle = &en, "La última lectura del buzón funcionó"
			if err != nil {
				correo.Estado, correo.Detalle = "error", "Falló la última lectura del buzón; revise el log del servidor"
			}
		}
	}

	portal := EstadoConexion{ID: "computrabajo", Nombre: "Computrabajo", Estado: "activo", Detalle: c.detalleHorarioComputrabajo()}
	if c.servicioSincronizacion != nil {
		portal.LeidoEn = c.servicioSincronizacion.Estado().UltimaEn
	}
	switch {
	case c.cfg.ComputrabajoDesactivado:
		portal.Estado, portal.Detalle = "desactivado", "Búsqueda desactivada: solo se buscan candidatos en el correo"
	case !c.cfg.ValidarCredenciales():
		portal.Estado, portal.Detalle = "sin_configurar", "Faltan las credenciales de Computrabajo"
	}

	ia := EstadoConexion{ID: "ia", Nombre: "IA", Estado: "activo", Detalle: "Configurada; no se comprueba que responda"}
	if !c.agenteIA.Disponible() {
		ia.Estado, ia.Detalle = "sin_configurar", "Falta configurar la IA: no se califican hojas de vida"
	}

	w.Header().Set("Cache-Control", "no-store")
	ResponderJSON(w, http.StatusOK, []EstadoConexion{correo, portal, ia})
}

// detalleHorarioComputrabajo describe el horario programado: "Sincronización programada L-V 08:00, 12:00 y
// 17:00 · Próxima: ...". Solo textos fijos y la hora local de la ventana.
func (c *ControladorRRHH) detalleHorarioComputrabajo() string {
	cal := calendarioDesdeConfiguracion(c.cfg)
	horas := cal.Horarios()
	lista := strings.Join(horas, ", ")
	if n := len(horas); n > 1 {
		lista = strings.Join(horas[:n-1], ", ") + " y " + horas[n-1]
	}
	dias := "L-V"
	if nombres := cal.DiasHabilesNombres(); strings.Join(nombres, ",") != "lunes,martes,miercoles,jueves,viernes" {
		dias = strings.Join(nombres, ", ")
	}
	proxima := cal.ProximaVentana(c.ahora()).InicioLocal
	return fmt.Sprintf("Sincronización programada %s %s · Próxima: %s %s", dias, lista,
		nombresDias[proxima.Weekday()], proxima.Format("02/01 15:04"))
}
