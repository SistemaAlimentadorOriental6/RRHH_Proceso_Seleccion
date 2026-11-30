package servidor

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"go-rrhh/modelos"
)

const (
	// SlugGrupoOperadorConductor identifica el grupo consolidado de vacantes operativas y correo.
	SlugGrupoOperadorConductor = "grupo-operador-conductor"
	// TituloGrupoOperadorConductor es el título visible del grupo en el catálogo v2.
	TituloGrupoOperadorConductor = "Operador / Conductor"
)

var reOperadorConductor = regexp.MustCompile(`(?i)\b(operador|conductor)`)

// ProveedorGruposOperadorConductor agrupa las vacantes operativas de conducción y el buzón de correo.
type ProveedorGruposOperadorConductor struct{}

// GruposParaCatalogo construye los grupos lógicos cuando existen al menos dos vacantes elegibles.
func (ProveedorGruposOperadorConductor) GruposParaCatalogo(vacantes []modelos.VacanteCatalogo) []DefinicionGrupo {
	miembros := filtrarMiembrosOperadorConductor(vacantes)
	if len(miembros) < 2 {
		return nil
	}
	return []DefinicionGrupo{armarDefinicionGrupo(miembros)}
}

// ResolverGrupo localiza un grupo declarado en backend por su slug.
func (ProveedorGruposOperadorConductor) ResolverGrupo(slug string, vacantes []modelos.VacanteCatalogo) (DefinicionGrupo, bool) {
	if strings.TrimSpace(slug) != SlugGrupoOperadorConductor {
		return DefinicionGrupo{}, false
	}
	miembros := filtrarMiembrosOperadorConductor(vacantes)
	if len(miembros) == 0 {
		return DefinicionGrupo{}, false
	}
	return armarDefinicionGrupo(miembros), true
}

func filtrarMiembrosOperadorConductor(vacantes []modelos.VacanteCatalogo) []modelos.VacanteCatalogo {
	miembros := make([]modelos.VacanteCatalogo, 0, len(vacantes))
	for _, v := range vacantes {
		if v.Excluida {
			continue
		}
		if !v.ActivaPortal && !v.Procesada {
			continue
		}
		if v.Origen == "correo" || reOperadorConductor.MatchString(v.Titulo) {
			miembros = append(miembros, v)
		}
	}
	return miembros
}

func armarDefinicionGrupo(miembros []modelos.VacanteCatalogo) DefinicionGrupo {
	ids := make([]string, 0, len(miembros))
	for _, m := range miembros {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			id = m.IDClave
		}
		ids = append(ids, id)
	}
	return DefinicionGrupo{
		Slug:        SlugGrupoOperadorConductor,
		Titulo:      TituloGrupoOperadorConductor,
		IDsMiembros: ids,
		Miembros:    miembros,
	}
}

// ServicioVacantes implementa la consulta de solo lectura MySQL para el catálogo y grupos v2.
type ServicioVacantes struct {
	db         CatalogoVacantesDB
	grupos     ProveedorGrupos
	estadoSinc func() modelos.EstadoSincronizacion
	jobActivo  func() *JobAnalisisV2
}

// NuevoServicioVacantes crea el servicio de catálogo con dependencias segregadas.
func NuevoServicioVacantes(
	db CatalogoVacantesDB,
	grupos ProveedorGrupos,
	estadoSinc func() modelos.EstadoSincronizacion,
	jobActivo func() *JobAnalisisV2,
) *ServicioVacantes {
	if grupos == nil {
		grupos = ProveedorGruposOperadorConductor{}
	}
	return &ServicioVacantes{
		db:         db,
		grupos:     grupos,
		estadoSinc: estadoSinc,
		jobActivo:  jobActivo,
	}
}

// ObtenerCatalogo consulta MySQL sin tocar el navegador de Computrabajo ni exigir credenciales de Computrabajo.
func (s *ServicioVacantes) ObtenerCatalogo(ctx context.Context, incluirExcluidas bool, origen string) (modelos.CatalogoVacantesRespuesta, error) {
	if s.db == nil {
		return modelos.CatalogoVacantesRespuesta{}, ErrBaseNoDisponible
	}
	origNorm := strings.ToLower(strings.TrimSpace(origen))
	switch origNorm {
	case "", "todos", "computrabajo", "correo", "carpeta":
	default:
		return modelos.CatalogoVacantesRespuesta{}, fmt.Errorf("%w: origen inválido %q", ErrParametro, origen)
	}

	vacantes, err := s.db.CatalogoVacantes(ctx, incluirExcluidas, origNorm)
	if err != nil {
		return modelos.CatalogoVacantesRespuesta{}, err
	}
	if vacantes == nil {
		vacantes = []modelos.VacanteCatalogo{}
	}

	baseGrupos := vacantes
	if (origNorm != "" && origNorm != "todos") || incluirExcluidas {
		baseGrupos, err = s.db.CatalogoVacantes(ctx, false, "todos")
		if err != nil {
			return modelos.CatalogoVacantesRespuesta{}, err
		}
	}

	defs := s.grupos.GruposParaCatalogo(baseGrupos)
	grupos := make([]modelos.GrupoVacantesCatalogo, 0, len(defs))
	for _, def := range defs {
		resumen, err := s.db.ResumenGrupo(ctx, def.Slug, def.Titulo, def.IDsMiembros)
		if err != nil {
			return modelos.CatalogoVacantesRespuesta{}, err
		}
		grupos = append(grupos, resumen)
	}

	var sinc modelos.EstadoSincronizacion
	if s.estadoSinc != nil {
		sinc = s.estadoSinc()
	}

	return modelos.CatalogoVacantesRespuesta{
		Vacantes:       vacantes,
		Grupos:         grupos,
		Sincronizacion: sinc,
	}, nil
}

// ResolverGrupo resuelve la definición actual del grupo y sus miembros desde MySQL.
func (s *ServicioVacantes) ResolverGrupo(ctx context.Context, slug string) (DefinicionGrupo, error) {
	if s.db == nil {
		return DefinicionGrupo{}, ErrBaseNoDisponible
	}
	vacantes, err := s.db.CatalogoVacantes(ctx, false, "todos")
	if err != nil {
		return DefinicionGrupo{}, err
	}
	def, ok := s.grupos.ResolverGrupo(slug, vacantes)
	if !ok {
		return DefinicionGrupo{}, fmt.Errorf("%w: grupo %q", ErrNoEncontrado, slug)
	}
	return def, nil
}

// ObtenerResumenGrupo devuelve los KPIs consolidados del grupo y el job activo si existe.
func (s *ServicioVacantes) ObtenerResumenGrupo(ctx context.Context, slug string) (RespuestaResumenGrupoV2, error) {
	def, err := s.ResolverGrupo(ctx, slug)
	if err != nil {
		return RespuestaResumenGrupoV2{}, err
	}
	resumen, err := s.db.ResumenGrupo(ctx, def.Slug, def.Titulo, def.IDsMiembros)
	if err != nil {
		return RespuestaResumenGrupoV2{}, err
	}
	var activo *JobAnalisisV2
	if s.jobActivo != nil {
		activo = s.jobActivo()
	}
	return RespuestaResumenGrupoV2{
		Grupo:     resumen,
		JobActivo: activo,
	}, nil
}
