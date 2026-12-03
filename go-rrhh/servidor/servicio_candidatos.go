package servidor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"go-rrhh/almacen"
	"go-rrhh/modelos"
)

// ServicioCandidatos provee consultas paginadas, transversales y directas de candidatos desde MySQL
// sin depender del navegador de Computrabajo (semComputrabajo).
type ServicioCandidatos struct {
	lector   LectorCandidatosAlcanceDB
	vacantes CatalogoVacantesDB
	grupos   ProveedorGrupos
}

// NuevoServicioCandidatos crea el servicio de consulta de candidatos.
func NuevoServicioCandidatos(
	lector LectorCandidatosAlcanceDB,
	vacantes CatalogoVacantesDB,
	grupos ProveedorGrupos,
) *ServicioCandidatos {
	if grupos == nil {
		grupos = ProveedorGruposOperadorConductor{}
	}
	return &ServicioCandidatos{
		lector:   lector,
		vacantes: vacantes,
		grupos:   grupos,
	}
}

func normalizarConsultaCandidatos(c modelos.ConsultaCandidatos) (modelos.ConsultaCandidatos, error) {
	c.Filtro = strings.ToLower(strings.TrimSpace(c.Filtro))
	switch c.Filtro {
	case "", "todos", "reclutamiento", "aptos", "semilleros", "pendientes", "no_aptos":
	default:
		return c, fmt.Errorf("%w: filtro inválido %q", ErrParametro, c.Filtro)
	}

	c.Visto = strings.ToLower(strings.TrimSpace(c.Visto))
	switch c.Visto {
	case "", "todos", "no_vistos", "vistos":
	default:
		return c, fmt.Errorf("%w: visto inválido %q", ErrParametro, c.Visto)
	}

	c.Comunicado = strings.ToLower(strings.TrimSpace(c.Comunicado))
	switch c.Comunicado {
	case "", "todos", "comunicados", "sin_comunicar":
	default:
		return c, fmt.Errorf("%w: comunicado inválido %q", ErrParametro, c.Comunicado)
	}

	c.Orden = strings.ToLower(strings.TrimSpace(c.Orden))
	switch c.Orden {
	case "", "defecto", "reciente":
		c.Orden = "reciente"
	case "ultimo_analisis", "indice", "nombre", "mayor_score", "menor_score":
	default:
		return c, fmt.Errorf("%w: orden inválido %q", ErrParametro, c.Orden)
	}

	if c.Limite == 0 {
		c.Limite = 50
	} else if c.Limite < 0 {
		return c, fmt.Errorf("%w: limite debe ser mayor a 0", ErrParametro)
	} else if c.Limite > 200 {
		c.Limite = 200
	}

	if c.Offset < 0 {
		return c, fmt.Errorf("%w: offset debe ser >= 0", ErrParametro)
	}
	return c, nil
}

// ListarPorGrupo consulta los candidatos paginados de un grupo lógico (deduplicados por defecto).
func (s *ServicioCandidatos) ListarPorGrupo(ctx context.Context, slugGrupo string, consulta modelos.ConsultaCandidatos) (modelos.PaginaCandidatosRespuesta, error) {
	if s.lector == nil || s.vacantes == nil {
		return modelos.PaginaCandidatosRespuesta{}, ErrBaseNoDisponible
	}
	norm, err := normalizarConsultaCandidatos(consulta)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}

	catalogo, err := s.vacantes.CatalogoVacantes(ctx, false, "todos")
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	def, ok := s.grupos.ResolverGrupo(slugGrupo, catalogo)
	if !ok {
		return modelos.PaginaCandidatosRespuesta{}, fmt.Errorf("%w: grupo %q", ErrNoEncontrado, slugGrupo)
	}

	resp, err := s.lector.CandidatosDeAlcancePaginados(ctx, def.IDsMiembros, modelos.AlcanceCatalogo{
		Tipo:   "grupo",
		ID:     def.Slug,
		Titulo: def.Titulo,
	}, norm)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	if resp.Items == nil {
		resp.Items = []modelos.Candidato{}
	}
	return resp, nil
}

// ListarPorVacante consulta los candidatos paginados de una vacante por su id o slug.
func (s *ServicioCandidatos) ListarPorVacante(ctx context.Context, idOSlug string, consulta modelos.ConsultaCandidatos) (modelos.PaginaCandidatosRespuesta, error) {
	if s.lector == nil {
		return modelos.PaginaCandidatosRespuesta{}, ErrBaseNoDisponible
	}
	idLimpio := strings.TrimSpace(idOSlug)
	if idLimpio == "" {
		return modelos.PaginaCandidatosRespuesta{}, fmt.Errorf("%w: identificador de vacante requerido", ErrParametro)
	}
	norm, err := normalizarConsultaCandidatos(consulta)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}

	idClave := idLimpio
	idAlcance := idLimpio
	tituloAlcance := ""
	if s.vacantes != nil {
		catalogo, err := s.vacantes.CatalogoVacantes(ctx, true, "todos")
		if err != nil {
			return modelos.PaginaCandidatosRespuesta{}, err
		}
		for _, v := range catalogo {
			if v.ID == idLimpio || v.IDClave == idLimpio || v.Slug == idLimpio {
				idClave = v.IDClave
				if v.ID != "" {
					idAlcance = v.ID
				}
				tituloAlcance = v.Titulo
				break
			}
		}
	}

	resp, err := s.lector.CandidatosDeAlcancePaginados(ctx, []string{idClave}, modelos.AlcanceCatalogo{
		Tipo:   "vacante",
		ID:     idAlcance,
		Titulo: tituloAlcance,
	}, norm)
	if err != nil {
		if errors.Is(err, almacen.ErrOfertaNoEncontrada) {
			return modelos.PaginaCandidatosRespuesta{}, fmt.Errorf("%w: vacante %q", ErrNoEncontrado, idLimpio)
		}
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	if resp.Items == nil {
		resp.Items = []modelos.Candidato{}
	}
	return resp, nil
}

// ListarTransversales consulta postulaciones activas de todas las vacantes con paginación y filtros.
func (s *ServicioCandidatos) ListarTransversales(ctx context.Context, consulta modelos.ConsultaCandidatos) (modelos.PaginaCandidatosRespuesta, error) {
	if s.lector == nil {
		return modelos.PaginaCandidatosRespuesta{}, ErrBaseNoDisponible
	}
	norm, err := normalizarConsultaCandidatos(consulta)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	resp, err := s.lector.CandidatosTransversalesPaginados(ctx, norm)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	if resp.Items == nil {
		resp.Items = []modelos.Candidato{}
	}
	return resp, nil
}

// ObtenerPorIdentificador carga directamente una postulación por UUID, identidad_estable o slug_unico.
func (s *ServicioCandidatos) ObtenerPorIdentificador(ctx context.Context, identificador string, incluirCV bool) (*modelos.Candidato, error) {
	if s.lector == nil {
		return nil, ErrBaseNoDisponible
	}
	idLimpio := strings.TrimSpace(identificador)
	if idLimpio == "" {
		return nil, fmt.Errorf("%w: identificador de postulación requerido", ErrParametro)
	}
	cand, err := s.lector.PostulacionPorIdentificador(ctx, idLimpio, incluirCV)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, almacen.ErrOfertaNoEncontrada) {
			return nil, fmt.Errorf("%w: postulación %q", ErrNoEncontrado, idLimpio)
		}
		return nil, err
	}
	if cand == nil {
		return nil, fmt.Errorf("%w: postulación %q", ErrNoEncontrado, idLimpio)
	}
	return cand, nil
}
