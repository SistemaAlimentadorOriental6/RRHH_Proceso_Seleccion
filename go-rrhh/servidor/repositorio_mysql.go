package servidor

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go-rrhh/agentes"
	"go-rrhh/almacen"
	"go-rrhh/modelos"
	"go-rrhh/orquestador"
)

const (
	plazoLecturaBase = 30 * time.Second
	// vigenciaOfertasBase se mantiene en 0 tras eliminar la caché ciega de 3 s en lectura MySQL.
	vigenciaOfertasBase time.Duration = 0
)

// LectorBase es lo que la API lee de la base de datos (lo implementa almacen.Almacen).
type LectorBase interface {
	OfertasProcesadas(ctx context.Context) ([]almacen.OfertaProcesada, error)
	CandidatosDeOferta(ctx context.Context, idComputrabajo string) ([]modelos.Candidato, error)
}

// Base es la base de datos completa del servidor: guarda lo que se analiza, lo devuelve y atiende el
// flujo de datos faltantes (pausas, solicitudes con token y reanudaciones).
type Base interface {
	orquestador.Persistencia
	orquestador.Pausas
	LectorBase
	solicitudesPublicas
	enviosBase
	trabajosBase
	historialBase
}

// RepositorioMySQL sirve las vacantes, candidatos, trabajos y ranking directamente desde MySQL
// sin caché ciega de 3 s, delegando en disco únicamente las lecturas heredadas sin soporte BD.
type RepositorioMySQL struct {
	*RepositorioDisco
	base      LectorBase
	descargas string
}

// lectorSinTexto lo implementa almacen.Almacen: lee a los candidatos sin el texto de cada perfil.
type lectorSinTexto interface {
	CandidatosDeOfertaSinTexto(ctx context.Context, idComputrabajo string) ([]modelos.Candidato, error)
}

// NuevoRepositorioMySQL crea el repositorio respaldado por MySQL.
func NuevoRepositorioMySQL(disco *RepositorioDisco, base LectorBase, descargas string) *RepositorioMySQL {
	return &RepositorioMySQL{RepositorioDisco: disco, base: base, descargas: descargas}
}

type ofertaLeida struct {
	ResumenOferta
	clave, slugBase string
}

func distinguirRepetidas(ofertas []ofertaLeida) {
	slugs, ids := map[string]int{}, map[string]int{}
	for _, o := range ofertas {
		slugs[o.Slug]++
		ids[strings.ToLower(o.ID)]++
	}
	for i := range ofertas {
		o := &ofertas[i]
		o.slugBase = o.Slug
		sufijo := fmt.Sprintf("%x", sha256.Sum256([]byte(o.clave)))[:6]
		if slugs[o.Slug] > 1 {
			o.Slug += "-" + sufijo
		}
		if ids[strings.ToLower(o.ID)] > 1 {
			o.ID += "_" + sufijo
		}
	}
}

// ofertas consulta directamente MySQL en cada invocación para evitar lecturas obsoletas.
func (r *RepositorioMySQL) ofertas() ([]ofertaLeida, error) {
	return r.leerOfertas()
}

func (r *RepositorioMySQL) leerOfertas() ([]ofertaLeida, error) {
	ctx, cancel := context.WithTimeout(context.Background(), plazoLecturaBase)
	defer cancel()
	lista, err := r.base.OfertasProcesadas(ctx)
	if err != nil {
		return nil, fmt.Errorf("error leyendo las vacantes de la base de datos: %w", err)
	}
	tieneRanking, err := r.tieneRankingContextual(ctx)
	if err != nil {
		return nil, fmt.Errorf("error verificando el ranking de IA en la base de datos: %w", err)
	}

	salida := make([]ofertaLeida, 0, len(lista))
	for _, o := range lista {
		id := agentes.LimpiarNombre(o.Titulo)
		salida = append(salida, ofertaLeida{
			clave: o.IDComputrabajo,
			ResumenOferta: ResumenOferta{
				ID:              id,
				IDComputrabajo:  o.IDComputrabajo,
				Slug:            o.Slug,
				Titulo:          o.Titulo,
				Carpeta:         filepath.Join(r.descargas, id),
				TotalCandidatos: o.Total,
				TotalAptos:      o.Aptos,
				TotalNoAptos:    o.Total - o.Aptos,
				TotalPendientes: o.Pendientes,
				TotalSemilleros: o.Semilleros,
				TieneRankingIA:  tieneRanking,
				ActualizadoEn:   o.ActualizadoEn,
			},
		})
	}
	distinguirRepetidas(salida)
	sort.Slice(salida, func(i, j int) bool {
		if salida[i].Titulo != salida[j].Titulo {
			return salida[i].Titulo < salida[j].Titulo
		}
		return salida[i].clave < salida[j].clave
	})
	return salida, nil
}

func (r *RepositorioMySQL) tieneRankingContextual(ctx context.Context) (bool, error) {
	if rdb, ok := r.base.(RepositorioRankingDB); ok {
		return rdb.TieneRankingIAEnBase(ctx)
	}
	return r.RepositorioDisco.TieneRankingIA()
}

// TieneRankingIA consulta en evaluaciones_ia cuando la base implementa RepositorioRankingDB.
func (r *RepositorioMySQL) TieneRankingIA() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), plazoLecturaBase)
	defer cancel()
	return r.tieneRankingContextual(ctx)
}

// ListarOfertas lista las vacantes con candidatos vigentes en la base.
func (r *RepositorioMySQL) ListarOfertas() ([]ResumenOferta, error) {
	ofertas, err := r.ofertas()
	if err != nil {
		return nil, err
	}
	salida := make([]ResumenOferta, len(ofertas))
	for i, o := range ofertas {
		salida[i] = o.ResumenOferta
	}
	return salida, nil
}

// ResolverOferta localiza una vacante por slug, por id o por su id de Computrabajo.
func (r *RepositorioMySQL) ResolverOferta(slugOID string) (*ResumenOferta, error) {
	ofertas, err := r.ofertas()
	if err != nil {
		return nil, err
	}
	var elegida *ResumenOferta
	for i := range ofertas {
		o := &ofertas[i]
		if o.ID == slugOID || o.Slug == slugOID || o.clave == slugOID {
			return &o.ResumenOferta, nil
		}
		if o.slugBase == slugOID && (elegida == nil || o.ActualizadoEn.After(elegida.ActualizadoEn)) {
			elegida = &o.ResumenOferta
		}
	}
	if elegida == nil {
		return nil, fmt.Errorf("%w: vacante %q", ErrNoEncontrado, slugOID)
	}
	return elegida, nil
}

// ObtenerCandidatosOferta devuelve los candidatos de una vacante con filtro opcional (todos, aptos, no_aptos).
func (r *RepositorioMySQL) ObtenerCandidatosOferta(idOferta string, filtro string) ([]modelos.Candidato, error) {
	return r.candidatosOferta(idOferta, filtro, true)
}

// ObtenerCandidatosOfertaSinTexto es ObtenerCandidatosOferta sin el texto del perfil (para las pantallas).
func (r *RepositorioMySQL) ObtenerCandidatosOfertaSinTexto(idOferta string, filtro string) ([]modelos.Candidato, error) {
	return r.candidatosOferta(idOferta, filtro, false)
}

func (r *RepositorioMySQL) resolverClaveOferta(idOferta string) (*ofertaLeida, error) {
	ofertas, err := r.ofertas()
	if err != nil {
		return nil, err
	}
	for i := range ofertas {
		if ofertas[i].ID == idOferta || ofertas[i].clave == idOferta || ofertas[i].Slug == idOferta {
			return &ofertas[i], nil
		}
	}
	return nil, fmt.Errorf("%w: no hay candidatos guardados para la oferta %q", ErrNoEncontrado, idOferta)
}

func (r *RepositorioMySQL) candidatosOferta(idOferta string, filtro string, conTexto bool) ([]modelos.Candidato, error) {
	var soloAptos, soloNoAptos bool
	switch filtro {
	case "", "todos":
	case "aptos":
		soloAptos = true
	case "no_aptos":
		soloNoAptos = true
	default:
		return nil, ErrFiltroInvalid
	}

	elegida, err := r.resolverClaveOferta(idOferta)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), plazoLecturaBase)
	defer cancel()
	leer := r.base.CandidatosDeOferta
	if l, ok := r.base.(lectorSinTexto); ok && !conTexto {
		leer = l.CandidatosDeOfertaSinTexto
	}
	todos, err := leer(ctx, elegida.clave)
	if err != nil {
		return nil, fmt.Errorf("error leyendo los candidatos de %q de la base de datos: %w", idOferta, err)
	}
	if todos == nil {
		todos = []modelos.Candidato{}
	}
	if !soloAptos && !soloNoAptos {
		return todos, nil
	}
	filtrados := make([]modelos.Candidato, 0, len(todos))
	for _, c := range todos {
		if (soloAptos && c.EsApto) || (soloNoAptos && !c.EsApto && c.Omision == nil) {
			filtrados = append(filtrados, c)
		}
	}
	return filtrados, nil
}

// ObtenerRankingIA consulta el ranking global desde MySQL (evaluaciones_ia) cuando está disponible.
func (r *RepositorioMySQL) ObtenerRankingIA() ([]modelos.CandidatoCalificadoIA, error) {
	if rdb, ok := r.base.(RepositorioRankingDB); ok {
		ctx, cancel := context.WithTimeout(context.Background(), plazoLecturaBase)
		defer cancel()
		return rdb.RankingIADesdeBase(ctx, "")
	}
	return r.RepositorioDisco.ObtenerRankingIA()
}

// ObtenerRankingOferta devuelve el ranking de la oferta consultando evaluaciones_ia cuando la BD lo soporta.
func (r *RepositorioMySQL) ObtenerRankingOferta(idOferta string) ([]modelos.CandidatoCalificadoIA, error) {
	if rdb, ok := r.base.(RepositorioRankingDB); ok {
		elegida, err := r.resolverClaveOferta(idOferta)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), plazoLecturaBase)
		defer cancel()
		return rdb.RankingIADesdeBase(ctx, elegida.clave)
	}
	candidatos, err := r.candidatosOferta(idOferta, "aptos", false)
	if err != nil {
		return nil, err
	}
	global, err := r.ObtenerRankingIA()
	if err != nil {
		return nil, err
	}
	return rankingDeAptos(candidatos, global), nil
}

// --- Exposición de operaciones v2 de *almacen.Almacen sobre RepositorioMySQL ---

// CatalogoVacantes expone el catálogo persistido con sus KPIs desde MySQL.
func (r *RepositorioMySQL) CatalogoVacantes(ctx context.Context, incluirExcluidas bool, origen string) ([]modelos.VacanteCatalogo, error) {
	db, ok := r.base.(CatalogoVacantesDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.CatalogoVacantes(ctx, incluirExcluidas, origen)
}

// ResumenGrupo expone los KPIs consolidados de un grupo de vacantes desde MySQL.
func (r *RepositorioMySQL) ResumenGrupo(ctx context.Context, slugGrupo, tituloGrupo string, idsMiembros []string) (modelos.GrupoVacantesCatalogo, error) {
	db, ok := r.base.(CatalogoVacantesDB)
	if !ok {
		return modelos.GrupoVacantesCatalogo{}, ErrBaseNoDisponible
	}
	return db.ResumenGrupo(ctx, slugGrupo, tituloGrupo, idsMiembros)
}

// CandidatosDeAlcancePaginados lee una página de candidatos de una vacante o grupo desde MySQL.
func (r *RepositorioMySQL) CandidatosDeAlcancePaginados(ctx context.Context, idsOfertas []string, alcance modelos.AlcanceCatalogo, consulta modelos.ConsultaCandidatos) (modelos.PaginaCandidatosRespuesta, error) {
	db, ok := r.base.(LectorCandidatosAlcanceDB)
	if !ok {
		return modelos.PaginaCandidatosRespuesta{}, ErrBaseNoDisponible
	}
	return db.CandidatosDeAlcancePaginados(ctx, idsOfertas, alcance, consulta)
}

// CandidatosTransversalesPaginados lista postulaciones transversales paginadas desde MySQL.
func (r *RepositorioMySQL) CandidatosTransversalesPaginados(ctx context.Context, consulta modelos.ConsultaCandidatos) (modelos.PaginaCandidatosRespuesta, error) {
	db, ok := r.base.(LectorCandidatosAlcanceDB)
	if !ok {
		return modelos.PaginaCandidatosRespuesta{}, ErrBaseNoDisponible
	}
	return db.CandidatosTransversalesPaginados(ctx, consulta)
}

// PostulacionPorIdentificador consulta un candidato por postulacion_id, identidad_estable o slug_unico.
func (r *RepositorioMySQL) PostulacionPorIdentificador(ctx context.Context, identificador string, incluirCV bool) (*modelos.Candidato, error) {
	db, ok := r.base.(LectorCandidatosAlcanceDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.PostulacionPorIdentificador(ctx, identificador, incluirCV)
}

// SincronizarCatalogoOfertas persiste ofertas y estado de sincronización en MySQL.
func (r *RepositorioMySQL) SincronizarCatalogoOfertas(ctx context.Context, ofertas []modelos.VacanteCatalogo, marcarAusentesInactivas bool) error {
	db, ok := r.base.(SincronizadorCatalogoDB)
	if !ok {
		return ErrBaseNoDisponible
	}
	return db.SincronizarCatalogoOfertas(ctx, ofertas, marcarAusentesInactivas)
}

// ActualizarConteoOferta actualiza el conteo del portal y su estado para una vacante.
func (r *RepositorioMySQL) ActualizarConteoOferta(ctx context.Context, idOferta string, total *int, estadoConteo, errorConteo string) error {
	db, ok := r.base.(SincronizadorCatalogoDB)
	if !ok {
		return ErrBaseNoDisponible
	}
	return db.ActualizarConteoOferta(ctx, idOferta, total, estadoConteo, errorConteo)
}

// ValidacionesVigentesDePersona obtiene validaciones vigentes de otra postulación de la misma cédula.
func (r *RepositorioMySQL) ValidacionesVigentesDePersona(ctx context.Context, cedula, excluirOfertaID string) ([]modelos.ValidacionVigente, error) {
	db, ok := r.base.(LectorPendientesReintentoDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.ValidacionesVigentesDePersona(ctx, cedula, excluirOfertaID)
}

// ConfirmarAusenciasYMarcarVigentes persiste ausencias consecutivas tras un listado completo.
func (r *RepositorioMySQL) ConfirmarAusenciasYMarcarVigentes(ctx context.Context, oferta modelos.OfertaLaboral, urlsVistas []string) ([]string, error) {
	db, ok := r.base.(LectorPendientesReintentoDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.ConfirmarAusenciasYMarcarVigentes(ctx, oferta, urlsVistas)
}

// RegistrarReintentoTecnico actualiza el backoff o marca datos_revision en una postulación.
func (r *RepositorioMySQL) RegistrarReintentoTecnico(ctx context.Context, postulacionID, tipoError, mensaje string, ahora time.Time) error {
	db, ok := r.base.(LectorPendientesReintentoDB)
	if !ok {
		return ErrBaseNoDisponible
	}
	return db.RegistrarReintentoTecnico(ctx, postulacionID, tipoError, mensaje, ahora)
}

// PostulacionesParaReintento lista las postulaciones con fallo transitorio cuyo backoff ya venció.
func (r *RepositorioMySQL) PostulacionesParaReintento(ctx context.Context, idComputrabajo string, ahora time.Time) ([]modelos.Candidato, error) {
	db, ok := r.base.(LectorPendientesReintentoDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.PostulacionesParaReintento(ctx, idComputrabajo, ahora)
}

// RecuperarTrabajosAnalisisInterrumpidos limpia trabajos de análisis que quedaron en curso tras un reinicio.
func (r *RepositorioMySQL) RecuperarTrabajosAnalisisInterrumpidos(ctx context.Context) (int, error) {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return 0, ErrBaseNoDisponible
	}
	return db.RecuperarTrabajosAnalisisInterrumpidos(ctx)
}

// CrearORecuperarTrabajoAnalisis crea o recupera de manera idempotente un job de análisis en MySQL.
func (r *RepositorioMySQL) CrearORecuperarTrabajoAnalisis(ctx context.Context, oferta modelos.OfertaLaboral, opcionesJSON, claveIdempotencia, solicitadoPor string) (modelos.TrabajoAnalisis, bool, *modelos.TrabajoAnalisis, error) {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return modelos.TrabajoAnalisis{}, false, nil, ErrBaseNoDisponible
	}
	return db.CrearORecuperarTrabajoAnalisis(ctx, oferta, opcionesJSON, claveIdempotencia, solicitadoPor)
}

// ActualizarProgresoTrabajoAnalisis guarda el progreso parcial de un job en MySQL.
func (r *RepositorioMySQL) ActualizarProgresoTrabajoAnalisis(ctx context.Context, trabajoID, progresoJSON string) error {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return ErrBaseNoDisponible
	}
	return db.ActualizarProgresoTrabajoAnalisis(ctx, trabajoID, progresoJSON)
}

// ActualizarEstadoTrabajoAnalisis actualiza el estado final y resumen de un job en MySQL.
func (r *RepositorioMySQL) ActualizarEstadoTrabajoAnalisis(ctx context.Context, trabajoID, estado, resumenJSON, errMsg string) error {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return ErrBaseNoDisponible
	}
	return db.ActualizarEstadoTrabajoAnalisis(ctx, trabajoID, estado, resumenJSON, errMsg)
}

// ListarTrabajosAnalisis lista trabajos de análisis persistidos en MySQL.
func (r *RepositorioMySQL) ListarTrabajosAnalisis(ctx context.Context, estado string, limite int) ([]modelos.TrabajoAnalisis, error) {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.ListarTrabajosAnalisis(ctx, estado, limite)
}

// ObtenerTrabajoAnalisis consulta un trabajo de análisis por su UUID en MySQL.
func (r *RepositorioMySQL) ObtenerTrabajoAnalisis(ctx context.Context, trabajoID string) (*modelos.TrabajoAnalisis, error) {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.ObtenerTrabajoAnalisis(ctx, trabajoID)
}

// SolicitarCancelacionTrabajo solicita la cancelación cooperativa de un job en MySQL.
func (r *RepositorioMySQL) SolicitarCancelacionTrabajo(ctx context.Context, trabajoID string) (bool, bool, error) {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return false, false, ErrBaseNoDisponible
	}
	return db.SolicitarCancelacionTrabajo(ctx, trabajoID)
}

// RegistrarEventoTrabajo persiste un evento SSE en MySQL y retorna su id incremental.
func (r *RepositorioMySQL) RegistrarEventoTrabajo(ctx context.Context, trabajoID, tipo, datosJSON string) (int64, error) {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return 0, ErrBaseNoDisponible
	}
	return db.RegistrarEventoTrabajo(ctx, trabajoID, tipo, datosJSON)
}

// EventosTrabajoDesde lee eventos SSE posteriores a desdeID desde MySQL.
func (r *RepositorioMySQL) EventosTrabajoDesde(ctx context.Context, trabajoID string, desdeID int64, limite int) ([]modelos.EventoTrabajo, error) {
	db, ok := r.base.(AlmacenTrabajosAnalisisDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.EventosTrabajoDesde(ctx, trabajoID, desdeID, limite)
}

// TieneRankingIAEnBase informa si existe al menos una evaluación de IA vigente en MySQL.
func (r *RepositorioMySQL) TieneRankingIAEnBase(ctx context.Context) (bool, error) {
	db, ok := r.base.(RepositorioRankingDB)
	if !ok {
		return false, ErrBaseNoDisponible
	}
	return db.TieneRankingIAEnBase(ctx)
}

// RankingIADesdeBase construye el ranking de candidatos aptos desde evaluaciones_ia en MySQL.
func (r *RepositorioMySQL) RankingIADesdeBase(ctx context.Context, idComputrabajoOpcional string) ([]modelos.CandidatoCalificadoIA, error) {
	db, ok := r.base.(RepositorioRankingDB)
	if !ok {
		return nil, ErrBaseNoDisponible
	}
	return db.RankingIADesdeBase(ctx, idComputrabajoOpcional)
}
