package modelos

import "time"

// Estados de una corrida programada de Computrabajo. Solo EstadoCorridaEnCurso es no terminal.
const (
	EstadoCorridaEnCurso              = "en_curso"
	EstadoCorridaCompletada           = "completada"
	EstadoCorridaCompletadaConErrores = "completada_con_errores"
	EstadoCorridaOmitidaSolapamiento  = "omitida_solapamiento"
	EstadoCorridaDetenidaAlertaPortal = "detenida_alerta_portal"
	EstadoCorridaCancelada            = "cancelada"
	EstadoCorridaError                = "error"
)

// OrigenCorridaProgramada es el único origen admitido en modo estricto (no hay corridas manuales).
const OrigenCorridaProgramada = "programada"

// EstadoCorridaTerminal dice si el estado cierra una corrida (cualquiera de los conocidos salvo en_curso).
func EstadoCorridaTerminal(estado string) bool {
	switch estado {
	case EstadoCorridaCompletada, EstadoCorridaCompletadaConErrores, EstadoCorridaOmitidaSolapamiento,
		EstadoCorridaDetenidaAlertaPortal, EstadoCorridaCancelada, EstadoCorridaError:
		return true
	}
	return false
}

// ResumenCorridaProgramada son los contadores de una corrida; se guarda como JSON y se actualiza mientras avanza.
type ResumenCorridaProgramada struct {
	VacantesSincronizadas  int `json:"vacantes_sincronizadas"`
	VacantesAnalizadas     int `json:"vacantes_analizadas"`
	NuevosCandidatos       int `json:"nuevos_candidatos"`
	PendientesReintentados int `json:"pendientes_reintentados"`
	Errores                int `json:"errores"`
}

// CorridaProgramada es la ejecución de una ventana de Computrabajo (una fila por ventana).
type CorridaProgramada struct {
	ID string `json:"id"`
	// ClaveVentana identifica la ventana (única): impide ejecutar dos veces la misma.
	ClaveVentana      string                   `json:"clave_ventana"`
	Origen            string                   `json:"origen"`
	HoraProgramadaUTC time.Time                `json:"hora_programada_utc"`
	Estado            string                   `json:"estado"`
	IniciadaEn        time.Time                `json:"iniciada_en"`
	TerminadaEn       *time.Time               `json:"terminada_en,omitempty"`
	ActualizadoEn     time.Time                `json:"actualizado_en"`
	Resumen           ResumenCorridaProgramada `json:"resumen"`
	Error             string                   `json:"error,omitempty"`
}
