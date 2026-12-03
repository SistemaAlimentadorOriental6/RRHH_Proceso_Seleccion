package modelos

import (
	"encoding/json"
	"time"
)

// ResumenKpis agrupa los conteos consistentes de postulaciones dentro de una vacante o grupo.
// Invariante: Postulados == Aptos + Semilleros + Pendientes + NoAptos.
type ResumenKpis struct {
	Postulados     int `json:"postulados"`
	PersonasUnicas int `json:"personas_unicas,omitempty"`
	Aptos          int `json:"aptos"`
	ReclutadosP1   int `json:"reclutados_p1"`
	Semilleros     int `json:"semilleros"`
	Pendientes     int `json:"pendientes"`
	EnPausa        int `json:"en_pausa"`
	NoAptos        int `json:"no_aptos"`
}

// VacanteCatalogo representa una vacante persistida en MySQL junto con su último conteo del portal y KPIs.
type VacanteCatalogo struct {
	ID                     string       `json:"id"`
	IDClave                string       `json:"id_clave"`
	Slug                   string       `json:"slug"`
	Titulo                 string       `json:"titulo"`
	Origen                 string       `json:"origen"` // computrabajo | correo | carpeta
	URLCandidatos          string       `json:"url_candidatos"`
	ActivaPortal           bool         `json:"activa_portal"`
	Excluida               bool         `json:"excluida"`
	Procesada              bool         `json:"procesada"`
	TotalInscritosPortal   *int         `json:"total_inscritos_portal"`
	EstadoConteo           string       `json:"estado_conteo"`
	ErrorConteo            *string      `json:"error_conteo"`
	UltimaSincronizacionEn *time.Time   `json:"ultima_sincronizacion_en"`
	Resumen                *ResumenKpis `json:"resumen"`
	CuentaIndice           int          `json:"-"`
}

// GrupoVacantesCatalogo agrupa vacantes relacionadas en backend (ej. grupo-operador-conductor).
type GrupoVacantesCatalogo struct {
	Slug                 string      `json:"slug"`
	Titulo               string      `json:"titulo"`
	IDsMiembros          []string    `json:"ids_miembros"`
	TotalVacantes        int         `json:"total_vacantes"`
	TotalInscritosPortal *int        `json:"total_inscritos_portal"`
	ConteosCompletos     bool        `json:"conteos_completos"`
	Resumen              ResumenKpis `json:"resumen"`
}

// EstadoSincronizacion describe el estado actual o último de la sincronización contra Computrabajo.
// Los campos desde Modo describen las ventanas programadas; solo Computrabajo está sujeto a ellas.
type EstadoSincronizacion struct {
	EnCurso    bool       `json:"en_curso"`
	IniciadaEn *time.Time `json:"iniciada_en,omitempty"`
	UltimaEn   *time.Time `json:"ultima_en"`
	Error      *string    `json:"error"`

	Modo             string     `json:"modo,omitempty"` // "programado"
	EnVentana        bool       `json:"en_ventana"`
	VentanaActual    *string    `json:"ventana_actual,omitempty"`
	ProximaVentanaEn *time.Time `json:"proxima_ventana_en,omitempty"`
	Horarios         []string   `json:"horarios,omitempty"`
	DiasHabiles      []string   `json:"dias_habiles,omitempty"`
	ZonaHoraria      string     `json:"zona_horaria,omitempty"`
	// PermiteManual es siempre false en modo estricto: no hay disparo manual de Computrabajo.
	PermiteManual bool `json:"permite_manual"`
}

// CatalogoVacantesRespuesta es la carga consolidada que devuelve GET /api/v2/vacantes.
type CatalogoVacantesRespuesta struct {
	Vacantes       []VacanteCatalogo       `json:"vacantes"`
	Grupos         []GrupoVacantesCatalogo `json:"grupos"`
	Sincronizacion EstadoSincronizacion    `json:"sincronizacion"`
}

// PostulacionRelacionada resume otra postulación de la misma persona dentro de un grupo.
type PostulacionRelacionada struct {
	PostulacionID string `json:"postulacion_id"`
	OfertaID      string `json:"oferta_id"`
	OfertaTitulo  string `json:"oferta_titulo"`
	Origen        string `json:"origen"`
	Clasificacion string `json:"clasificacion,omitempty"`
	EstadoProceso string `json:"estado_proceso,omitempty"`
}

// ConsultaCandidatos define los filtros y paginación para lecturas de candidatos en MySQL.
type ConsultaCandidatos struct {
	Filtro            string
	DeduplicarPersona bool
	Busqueda          string
	Orden             string // reciente | indice | nombre | mayor_score | menor_score
	Limite            int
	Offset            int
	IncluirCV         bool
	Visto             string // "" | todos | no_vistos | vistos (según las marcas de UsuarioID)
	UsuarioID         string // quien consulta; "" = sin marcas
	Comunicado        string // "" | todos | comunicados | sin_comunicar (¿ya se envió la citación a entrevista?)
}

// AlcanceCatalogo describe la vacante o grupo consultado.
type AlcanceCatalogo struct {
	Tipo   string `json:"tipo"` // vacante | grupo
	ID     string `json:"id"`
	Titulo string `json:"titulo"`
}

// PaginacionRespuesta informa los metadatos de página al cliente.
type PaginacionRespuesta struct {
	Total  int  `json:"total"`
	Limite int  `json:"limite"`
	Offset int  `json:"offset"`
	HayMas bool `json:"hay_mas"`
}

// PaginaCandidatosRespuesta es la respuesta paginada de /api/v2/vacantes/{id}/candidatos y /api/v2/grupos/{slug}/candidatos.
type PaginaCandidatosRespuesta struct {
	Alcance    AlcanceCatalogo     `json:"alcance"`
	Paginacion PaginacionRespuesta `json:"paginacion"`
	KPIs       ResumenKpis         `json:"kpis"`
	Items      []Candidato         `json:"items"`
}

// TrabajoAnalisis representa un trabajo de tipo analisis_vacante persistido en la tabla trabajos.
type TrabajoAnalisis struct {
	ID                  string     `json:"id"`
	Tipo                string     `json:"tipo"`
	OfertaID            string     `json:"oferta_id"`
	OfertaUUID          string     `json:"-"`
	Titulo              string     `json:"titulo"`
	Estado              string     `json:"estado"`
	Cancelar            bool       `json:"cancelar,omitempty"`
	Intentos            int        `json:"intentos,omitempty"`
	OpcionesJSON        string     `json:"-"`
	ClaveIdempotencia   string     `json:"clave_idempotencia,omitempty"`
	ResumenJSON         string     `json:"-"`
	ProgresoResumenJSON string     `json:"-"`
	Error               string     `json:"error,omitempty"`
	SolicitadoPor       string     `json:"solicitado_por,omitempty"`
	CreadoEn            time.Time  `json:"creado_en"`
	IniciadoEn          *time.Time `json:"iniciado_en,omitempty"`
	ActualizadoEn       time.Time  `json:"actualizado_en"`
	TerminadoEn         *time.Time `json:"terminado_en,omitempty"`
	TotalEventos        int        `json:"eventos"`
	URLStream           string     `json:"url_eventos"`
}

// EventoTrabajo representa un evento persistido en eventos_trabajo para reproducción SSE.
type EventoTrabajo struct {
	ID        int64           `json:"id"`
	TrabajoID string          `json:"trabajo_id"`
	Tipo      string          `json:"tipo"`
	Datos     json.RawMessage `json:"datos"`
	CreadoEn  time.Time       `json:"creado_en"`
}

// ValidacionVigente contiene el resultado de una fuente ya consultada previamente para la misma persona.
type ValidacionVigente struct {
	ValidacionID        string    `json:"validacion_id"`
	PostulacionOrigenID string    `json:"postulacion_origen_id"`
	OfertaOrigenID      string    `json:"oferta_origen_id"`
	FuenteCodigo        string    `json:"fuente_codigo"`
	Resultado           string    `json:"resultado"`
	CodigoEstado        string    `json:"codigo_estado"`
	Detalle             string    `json:"detalle"`
	DatosJSON           string    `json:"datos_json"`
	ConsultadoEn        time.Time `json:"consultado_en"`
}
