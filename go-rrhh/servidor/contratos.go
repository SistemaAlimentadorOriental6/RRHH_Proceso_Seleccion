package servidor

import (
	"context"
	"errors"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

// Errores de dominio para traducción uniforme en la API v2.
var (
	ErrBaseNoDisponible           = errors.New("base de datos no disponible")
	ErrCredencialesNoConfiguradas = errors.New("credenciales de Computrabajo no configuradas")
	ErrComputrabajoDesactivado    = errors.New("búsqueda en Computrabajo desactivada")
	ErrConflictoJobActivo         = errors.New("ya hay un análisis en curso para otra vacante")
	ErrConflictoJobTerminado      = errors.New("el análisis ya terminó")
	ErrReglaNegocio               = errors.New("operación no permitida por reglas de negocio")
)

// ErrorConflictoJob adjunta el trabajo activo cuando se intenta iniciar otro análisis simultáneo.
type ErrorConflictoJob struct {
	JobActivo JobAnalisisV2
}

func (e ErrorConflictoJob) Error() string { return ErrConflictoJobActivo.Error() }
func (e ErrorConflictoJob) Unwrap() error { return ErrConflictoJobActivo }

// CatalogoVacantesDB lee el catálogo persistido de ofertas y sus resúmenes de grupo desde MySQL.
type CatalogoVacantesDB interface {
	CatalogoVacantes(ctx context.Context, incluirExcluidas bool, origen string) ([]modelos.VacanteCatalogo, error)
	ResumenGrupo(ctx context.Context, slugGrupo, tituloGrupo string, idsMiembros []string) (modelos.GrupoVacantesCatalogo, error)
}

// SincronizadorCatalogoDB persiste el catálogo y conteos obtenidos del portal en MySQL.
type SincronizadorCatalogoDB interface {
	SincronizarCatalogoOfertas(ctx context.Context, ofertas []modelos.VacanteCatalogo, marcarAusentesInactivas bool) error
	ActualizarConteoOferta(ctx context.Context, idOferta string, total *int, estadoConteo, errorConteo string) error
}

// LectorCandidatosAlcanceDB consulta candidatos paginados, transversales y por identificador único en MySQL.
type LectorCandidatosAlcanceDB interface {
	CandidatosDeAlcancePaginados(ctx context.Context, idsOfertas []string, alcance modelos.AlcanceCatalogo, consulta modelos.ConsultaCandidatos) (modelos.PaginaCandidatosRespuesta, error)
	CandidatosTransversalesPaginados(ctx context.Context, consulta modelos.ConsultaCandidatos) (modelos.PaginaCandidatosRespuesta, error)
	PostulacionPorIdentificador(ctx context.Context, identificador string, incluirCV bool) (*modelos.Candidato, error)
}

// MarcadorVistosDB guarda qué personas ya revisó cada usuario.
type MarcadorVistosDB interface {
	MarcarPersonaVista(ctx context.Context, usuario, personaID string, visto bool) error
}

// AlmacenTrabajosAnalisisDB persiste trabajos de análisis y sus eventos SSE en MySQL.
type AlmacenTrabajosAnalisisDB interface {
	RecuperarTrabajosAnalisisInterrumpidos(ctx context.Context) (int, error)
	CrearORecuperarTrabajoAnalisis(ctx context.Context, oferta modelos.OfertaLaboral, opcionesJSON, claveIdempotencia, solicitadoPor string) (trabajo modelos.TrabajoAnalisis, creado bool, conflictoOtro *modelos.TrabajoAnalisis, err error)
	ActualizarProgresoTrabajoAnalisis(ctx context.Context, trabajoID, progresoJSON string) error
	ActualizarEstadoTrabajoAnalisis(ctx context.Context, trabajoID, estado, resumenJSON, errMsg string) error
	ObtenerTrabajoAnalisis(ctx context.Context, trabajoID string) (*modelos.TrabajoAnalisis, error)
	ListarTrabajosAnalisis(ctx context.Context, estado string, limite int) ([]modelos.TrabajoAnalisis, error)
	SolicitarCancelacionTrabajo(ctx context.Context, trabajoID string) (encontrado bool, yaTerminado bool, err error)
	RegistrarEventoTrabajo(ctx context.Context, trabajoID, tipo, datosJSON string) (int64, error)
	EventosTrabajoDesde(ctx context.Context, trabajoID string, desdeID int64, limite int) ([]modelos.EventoTrabajo, error)
}

// LectorPendientesReintentoDB expone las operaciones de vigencia, reuso y backoff en MySQL.
type LectorPendientesReintentoDB interface {
	PostulacionesParaReintento(ctx context.Context, idComputrabajo string, ahora time.Time) ([]modelos.Candidato, error)
	CandidatosPrevios(ctx context.Context, oferta modelos.OfertaLaboral) (map[string]*modelos.Candidato, error)
	ValidacionesVigentesDePersona(ctx context.Context, cedula, excluirOfertaID string) ([]modelos.ValidacionVigente, error)
	ConfirmarAusenciasYMarcarVigentes(ctx context.Context, oferta modelos.OfertaLaboral, urlsVistas []string) ([]string, error)
	RegistrarReintentoTecnico(ctx context.Context, postulacionID, tipoError, mensaje string, ahora time.Time) error
}

// RepositorioRankingDB consulta el ranking de IA directamente desde evaluaciones_ia en MySQL.
type RepositorioRankingDB interface {
	TieneRankingIAEnBase(ctx context.Context) (bool, error)
	RankingIADesdeBase(ctx context.Context, idComputrabajoOpcional string) ([]modelos.CandidatoCalificadoIA, error)
}

// PuertaPortalComputrabajo encapsula el acceso serializado a Chrome/Computrabajo y al buzón de correo.
type PuertaPortalComputrabajo interface {
	CredencialesValidas() bool
	ComputrabajoDesactivado() bool
	LeerVacantesPortal(ctx context.Context, contar bool, alContar func(id string, total *int, estado, errMsg string)) ([]ofertaConConteo, error)
	LeerVacanteCorreo() *ofertaConConteo
	EstaExcluida(titulo string) bool
	AdquirirNavegador(ctx context.Context) error
	LiberarNavegador()
	FuenteDeOferta(ctx context.Context, cuenta int) (orquestador.FuenteCandidatos, error)
	DescartarNavegador()
	PrepararFuenteCorreo(ctx context.Context, emitir func(tipo string, datos any)) orquestador.FuenteCandidatos
}

// BusEventos abstrae la difusión de cambios en tiempo real hacia clientes SSE.
type BusEventos interface {
	Emitir(evento string, datos any)
	Publicar(tipo string)
}

// DefinicionGrupo describe un grupo lógico de vacantes y sus miembros ordenados.
type DefinicionGrupo struct {
	Slug        string
	Titulo      string
	IDsMiembros []string
	Miembros    []modelos.VacanteCatalogo
}

// ProveedorGrupos resuelve agrupaciones de vacantes declaradas en backend (OCP).
type ProveedorGrupos interface {
	GruposParaCatalogo(vacantes []modelos.VacanteCatalogo) []DefinicionGrupo
	ResolverGrupo(slug string, vacantes []modelos.VacanteCatalogo) (DefinicionGrupo, bool)
}

// DetalleErrorV2 sigue el formato uniforme de errores para /api/v2/*.
type DetalleErrorV2 struct {
	Codigo   string `json:"codigo"`
	Mensaje  string `json:"mensaje"`
	Detalles any    `json:"detalles,omitempty"`
}

// CuerpoErrorV2 envuelve el error uniforme v2.
type CuerpoErrorV2 struct {
	Error DetalleErrorV2 `json:"error"`
}

// RespuestaResumenGrupoV2 representa la respuesta de GET /api/v2/grupos/{slug}/resumen y /kpis.
type RespuestaResumenGrupoV2 struct {
	Grupo     modelos.GrupoVacantesCatalogo `json:"grupo"`
	JobActivo *JobAnalisisV2                `json:"job_activo,omitempty"`
}

// JobAnalisisV2 es la representación JSON de un trabajo de análisis para /api/v2/jobs*.
type JobAnalisisV2 struct {
	ID                string                       `json:"id"`
	Tipo              string                       `json:"tipo,omitempty"`
	OfertaID          string                       `json:"oferta_id"`
	Titulo            string                       `json:"titulo"`
	Estado            string                       `json:"estado"`
	Cancelar          bool                         `json:"cancelar,omitempty"`
	Intentos          int                          `json:"intentos,omitempty"`
	ClaveIdempotencia string                       `json:"clave_idempotencia,omitempty"`
	Resumen           *orquestador.ResumenAnalisis `json:"resumen,omitempty"`
	Error             string                       `json:"error,omitempty"`
	SolicitadoPor     string                       `json:"solicitado_por,omitempty"`
	CreadoEn          time.Time                    `json:"creado_en"`
	IniciadoEn        *time.Time                   `json:"iniciado_en,omitempty"`
	ActualizadoEn     time.Time                    `json:"actualizado_en"`
	TerminadoEn       *time.Time                   `json:"terminado_en,omitempty"`
	Eventos           int                          `json:"eventos"`
	URLStream         string                       `json:"url_eventos"`
}

// SolicitudIniciarAnalisisV2 contiene los parámetros opcionales para POST /api/v2/.../analisis.
type SolicitudIniciarAnalisisV2 struct {
	Forzar            bool   `json:"forzar"`
	Completo          bool   `json:"completo"`
	Limite            int    `json:"limite"`
	Concurrencia      int    `json:"concurrencia"`
	Antecedentes      *bool  `json:"antecedentes"`
	Sarlaft           *bool  `json:"sarlaft"`
	Ofac              *bool  `json:"ofac"`
	SoloFicha         string `json:"solo_ficha"`
	ClaveIdempotencia string `json:"clave_idempotencia"`
	// SoloLocal reanaliza con lo ya guardado (base y S3) sin abrir Computrabajo: se permite 24/7.
	SoloLocal bool `json:"solo_local"`
}

// RespuestaInicioAnalisisV2 responde POST /api/v2/vacantes/{id}/analisis.
type RespuestaInicioAnalisisV2 struct {
	Creado bool          `json:"creado"`
	Job    JobAnalisisV2 `json:"job"`
}

// RespuestaInicioAnalisisGrupoV2 responde POST /api/v2/grupos/{slug}/analisis.
type RespuestaInicioAnalisisGrupoV2 struct {
	Creado            bool          `json:"creado"`
	Grupo             string        `json:"grupo"`
	Job               JobAnalisisV2 `json:"job"`
	JobActual         JobAnalisisV2 `json:"job_actual"`
	PendientesOfertas []string      `json:"pendientes_ofertas"`
	// Avisos explica las vacantes omitidas (p. ej. cuenta en enfriamiento tras una verificación).
	Avisos []string `json:"avisos,omitempty"`
}
