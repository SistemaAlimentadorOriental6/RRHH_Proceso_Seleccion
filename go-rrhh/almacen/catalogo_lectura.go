package almacen

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
	"unicode"

	"go-rrhh/modelos"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// ErrOfertaNoEncontrada indica que la vacante consultada no existe en la tabla ofertas.
var ErrOfertaNoEncontrada = errors.New("oferta no encontrada")

const (
	sqlEsEnPausa   = `po.etapa_actual IN ('esperando_datos','sin_contacto','datos_recibidos','solicitud_vencida','identidad_en_revision')`
	sqlEsPendiente = `(po.verificacion_pendiente = 1 OR ` + sqlEsEnPausa + `)`
	// Las omitidas no son no aptas: la persona se mira en su postulación original.
	sqlNoOmitida = `po.etapa_actual <> '` + etapaOmitida + `'`
)

// SincronizarCatalogoOfertas persiste en la tabla ofertas el catálogo detectado en Computrabajo y/o correo.
func (a *Almacen) SincronizarCatalogoOfertas(ctx context.Context, ofertas []modelos.VacanteCatalogo, marcarAusentesInactivas bool) error {
	ahora := time.Now().UTC()
	clavesActivas := make([]string, 0, len(ofertas))

	err := a.enTx(ctx, func(tx *sql.Tx) error {
		for _, o := range ofertas {
			slug := strings.TrimSpace(o.Slug)
			if slug == "" && a.slug != nil {
				slug = a.slug(o.Titulo)
			}
			slug = texto(slug, 255).String
			idExt := strings.TrimSpace(o.ID)
			idCT := ClaveOferta(idExt, slug)
			if strings.TrimSpace(o.IDClave) != "" {
				idCT = ClaveOferta(o.IDClave, slug)
			}
			origen := strings.TrimSpace(o.Origen)
			if origen == "" {
				origen = origenDeOferta(idCT)
			}
			estadoConteo := strings.TrimSpace(o.EstadoConteo)
			if estadoConteo == "" {
				if o.TotalInscritosPortal != nil {
					estadoConteo = "ok"
				} else if o.ErrorConteo != nil && *o.ErrorConteo != "" {
					estadoConteo = "error"
				} else {
					estadoConteo = "pendiente"
				}
			}
			var totalPortal sql.NullInt64
			if o.TotalInscritosPortal != nil {
				totalPortal = sql.NullInt64{Int64: int64(*o.TotalInscritosPortal), Valid: true}
			}
			var errConteo sql.NullString
			if o.ErrorConteo != nil {
				errConteo = texto(*o.ErrorConteo, 255)
			}
			sincEn := ahora
			if o.UltimaSincronizacionEn != nil && !o.UltimaSincronizacionEn.IsZero() {
				sincEn = o.UltimaSincronizacionEn.UTC()
			}
			if origen == "computrabajo" {
				clavesActivas = append(clavesActivas, idCT)
			}

			var existenteID []byte
			errQ := tx.QueryRowContext(ctx, `SELECT id FROM ofertas WHERE id_computrabajo = ?`, idCT).Scan(&existenteID)
			switch {
			case errQ == nil:
				if _, errExec := tx.ExecContext(ctx,
					`UPDATE ofertas
					    SET id_externo = COALESCE(NULLIF(?, ''), id_externo),
					        titulo = ?,
					        slug = ?,
					        origen = ?,
					        url_candidatos = COALESCE(NULLIF(?, ''), url_candidatos),
					        cuenta_indice = ?,
					        excluida = ?,
					        activa_portal = 1,
					        total_inscritos_portal = COALESCE(?, total_inscritos_portal),
					        estado_conteo = IF(? = 'pendiente' AND estado_conteo = 'ok', estado_conteo, ?),
					        error_conteo = ?,
					        ultima_sincronizacion_en = ?,
					        actualizado_en = ?
					  WHERE id = ?`,
					texto(idExt, 128), texto(o.Titulo, 255).String, slug, origen,
					texto(o.URLCandidatos, 500), o.CuentaIndice, o.Excluida,
					totalPortal, estadoConteo, estadoConteo, errConteo, sincEn, ahora, existenteID); errExec != nil {
					return errExec
				}
			case errors.Is(errQ, sql.ErrNoRows):
				nuevoOferta, errID := nuevoID()
				if errID != nil {
					return errID
				}
				if _, errExec := tx.ExecContext(ctx,
					`INSERT INTO ofertas
					   (id, id_computrabajo, id_externo, titulo, slug, origen, url_candidatos, cuenta_indice,
					    excluida, activa_portal, total_inscritos_portal, estado_conteo, error_conteo,
					    ultima_sincronizacion_en, creado_en, actualizado_en)
					 VALUES (?,?,?,?,?,?,?,?,?,1,?,?,?,?,?,?)`,
					nuevoOferta, idCT, texto(idExt, 128), texto(o.Titulo, 255).String, slug, origen,
					texto(o.URLCandidatos, 500), o.CuentaIndice, o.Excluida,
					totalPortal, estadoConteo, errConteo, sincEn, ahora, ahora); errExec != nil {
					return errExec
				}
			default:
				return errQ
			}
		}

		if marcarAusentesInactivas {
			if len(clavesActivas) == 0 {
				if err := exec(ctx, tx, `UPDATE ofertas SET activa_portal = 0, actualizado_en = ? WHERE origen = 'computrabajo'`, ahora); err != nil {
					return err
				}
			} else {
				args := []any{ahora}
				for _, k := range clavesActivas {
					args = append(args, k)
				}
				if err := exec(ctx, tx,
					`UPDATE ofertas SET activa_portal = 0, actualizado_en = ?
					  WHERE origen = 'computrabajo' AND id_computrabajo NOT IN (`+marcas(len(clavesActivas))+`)`, args...); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.ofertas = map[string][]byte{}
	a.mu.Unlock()
	return nil
}

// ActualizarConteoOferta actualiza el conteo del portal y su estado para una sola vacante.
func (a *Almacen) ActualizarConteoOferta(ctx context.Context, idOferta string, total *int, estadoConteo, errorConteo string) error {
	clave := ClaveOferta(idOferta, "")
	var totalCol sql.NullInt64
	if total != nil {
		totalCol = sql.NullInt64{Int64: int64(*total), Valid: true}
	}
	if strings.TrimSpace(estadoConteo) == "" {
		if total != nil {
			estadoConteo = "ok"
		} else {
			estadoConteo = "error"
		}
	}
	ahora := time.Now().UTC()
	_, err := a.db.ExecContext(ctx,
		`UPDATE ofertas
		    SET total_inscritos_portal = COALESCE(?, total_inscritos_portal),
		        estado_conteo = ?,
		        error_conteo = ?,
		        ultima_sincronizacion_en = ?,
		        actualizado_en = ?
		  WHERE id_computrabajo IN (?, ?)`,
		totalCol, estadoConteo, texto(errorConteo, 255), ahora, ahora, idOferta, clave)
	return err
}

// CatalogoVacantes lee el catálogo completo de vacantes y sus KPIs directamente desde MySQL.
func (a *Almacen) CatalogoVacantes(ctx context.Context, incluirExcluidas bool, origen string) ([]modelos.VacanteCatalogo, error) {
	cond := `1 = 1`
	var args []any
	if !incluirExcluidas {
		cond += ` AND o.excluida = 0`
	}
	if o := strings.TrimSpace(strings.ToLower(origen)); o != "" && o != "todos" {
		cond += ` AND o.origen = ?`
		args = append(args, o)
	}

	filas, err := a.db.QueryContext(ctx,
		`SELECT o.id_computrabajo, COALESCE(NULLIF(o.id_externo, ''), o.id_computrabajo),
		        o.titulo, o.slug, o.origen, COALESCE(o.url_candidatos, ''),
		        o.cuenta_indice, o.excluida, o.activa_portal,
		        o.total_inscritos_portal, o.estado_conteo, o.error_conteo, o.ultima_sincronizacion_en,
		        COUNT(po.id) AS postulados,
		        COUNT(DISTINCT po.persona_id) AS personas_unicas,
		        COALESCE(SUM(po.dictamen = 'apto'), 0) AS aptos,
		        COALESCE(SUM(po.dictamen <> 'apto' AND `+sqlEsPendiente+`), 0) AS pendientes,
		        COALESCE(SUM(po.dictamen <> 'apto' AND `+sqlEsEnPausa+`), 0) AS en_pausa,
		        COALESCE(SUM(po.dictamen <> 'apto' AND NOT `+sqlEsPendiente+` AND po.clasificacion = 'semillero'), 0) AS semilleros,
		        COALESCE(SUM(po.dictamen <> 'apto' AND NOT `+sqlEsPendiente+` AND `+sqlNoOmitida+` AND (po.clasificacion IS NULL OR po.clasificacion <> 'semillero')), 0) AS no_aptos
		   FROM ofertas o
		   LEFT JOIN postulaciones po ON po.oferta_id = o.id AND po.activa = 1
		  WHERE `+cond+`
		  GROUP BY o.id, o.id_computrabajo, o.id_externo, o.titulo, o.slug, o.origen, o.url_candidatos,
		           o.cuenta_indice, o.excluida, o.activa_portal, o.total_inscritos_portal,
		           o.estado_conteo, o.error_conteo, o.ultima_sincronizacion_en
		  ORDER BY o.origen = 'correo', o.titulo, o.id_computrabajo`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []modelos.VacanteCatalogo
	slugCuenta := map[string]int{}
	for filas.Next() {
		var v modelos.VacanteCatalogo
		var idExt string
		var totalPortal sql.NullInt64
		var errConteo sql.NullString
		var sincEn sql.NullTime
		var kpi modelos.ResumenKpis
		if err := filas.Scan(
			&v.IDClave, &idExt, &v.Titulo, &v.Slug, &v.Origen, &v.URLCandidatos,
			&v.CuentaIndice, &v.Excluida, &v.ActivaPortal,
			&totalPortal, &v.EstadoConteo, &errConteo, &sincEn,
			&kpi.Postulados, &kpi.PersonasUnicas, &kpi.Aptos, &kpi.Pendientes, &kpi.EnPausa, &kpi.Semilleros, &kpi.NoAptos,
		); err != nil {
			return nil, err
		}
		v.ID = idExt
		if v.ID == "" {
			v.ID = v.IDClave
		}
		kpi.ReclutadosP1 = kpi.Aptos
		v.Procesada = kpi.Postulados > 0
		if totalPortal.Valid {
			n := int(totalPortal.Int64)
			v.TotalInscritosPortal = &n
		}
		if errConteo.Valid && errConteo.String != "" {
			s := errConteo.String
			v.ErrorConteo = &s
		}
		if sincEn.Valid {
			t := sincEn.Time
			v.UltimaSincronizacionEn = &t
		}
		resumenCopia := kpi
		v.Resumen = &resumenCopia
		slugCuenta[v.Slug]++
		salida = append(salida, v)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}

	for i := range salida {
		if slugCuenta[salida[i].Slug] > 1 {
			sufijo := fmt.Sprintf("%x", sha256.Sum256([]byte(salida[i].IDClave)))[:6]
			salida[i].Slug += "-" + sufijo
		}
	}
	return salida, nil
}

// ResumenGrupo calcula KPIs consolidados (incluyendo personas_unicas) y conteos del grupo en MySQL.
func (a *Almacen) ResumenGrupo(ctx context.Context, slugGrupo, tituloGrupo string, idsMiembros []string) (modelos.GrupoVacantesCatalogo, error) {
	grupo := modelos.GrupoVacantesCatalogo{
		Slug:        slugGrupo,
		Titulo:      tituloGrupo,
		IDsMiembros: append([]string(nil), idsMiembros...),
	}
	if len(idsMiembros) == 0 {
		return grupo, nil
	}
	ofertasIDs, sumaPortal, completos, encontrados, err := a.resolverOfertasDeAlcance(ctx, idsMiembros)
	if err != nil {
		return grupo, err
	}
	grupo.TotalVacantes = encontrados
	grupo.TotalInscritosPortal = sumaPortal
	grupo.ConteosCompletos = completos
	if len(ofertasIDs) == 0 {
		return grupo, nil
	}
	kpis, err := a.kpisDeOfertasIDs(ctx, ofertasIDs)
	if err != nil {
		return grupo, err
	}
	grupo.Resumen = kpis
	return grupo, nil
}

func (a *Almacen) resolverOfertasDeAlcance(ctx context.Context, ids []string) (binarios [][]byte, sumaPortal *int, completos bool, total int, err error) {
	if len(ids) == 0 {
		return nil, nil, false, 0, nil
	}
	buscados := make([]string, 0, len(ids)*2)
	vistos := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		for _, k := range []string{id, ClaveOferta(id, "")} {
			if k != "" && !vistos[k] {
				vistos[k] = true
				buscados = append(buscados, k)
			}
		}
	}
	if len(buscados) == 0 {
		return nil, nil, false, 0, nil
	}
	args := make([]any, len(buscados))
	for i, b := range buscados {
		args[i] = b
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT id, total_inscritos_portal FROM ofertas WHERE id_computrabajo IN (`+marcas(len(args))+`)`, args...)
	if err != nil {
		return nil, nil, false, 0, err
	}
	defer filas.Close()

	conConteo := 0
	acumPortal := 0
	for filas.Next() {
		var id []byte
		var tot sql.NullInt64
		if err := filas.Scan(&id, &tot); err != nil {
			return nil, nil, false, 0, err
		}
		binarios = append(binarios, id)
		total++
		if tot.Valid {
			conConteo++
			acumPortal += int(tot.Int64)
		}
	}
	if err := filas.Err(); err != nil {
		return nil, nil, false, 0, err
	}
	if conConteo > 0 {
		sumaPortal = &acumPortal
	}
	completos = total > 0 && conConteo == total
	return binarios, sumaPortal, completos, total, nil
}

func (a *Almacen) kpisDeOfertasIDs(ctx context.Context, ofertasIDs [][]byte) (modelos.ResumenKpis, error) {
	var cond string
	var args []any
	if len(ofertasIDs) > 0 {
		cond = `po.oferta_id IN (` + marcas(len(ofertasIDs)) + `) AND po.activa = 1`
		for _, id := range ofertasIDs {
			args = append(args, id)
		}
	} else {
		cond = `po.activa = 1`
	}
	var k modelos.ResumenKpis
	err := a.db.QueryRowContext(ctx,
		`SELECT COUNT(*),
		        COUNT(DISTINCT po.persona_id),
		        COALESCE(SUM(po.dictamen = 'apto'), 0),
		        COALESCE(SUM(po.dictamen <> 'apto' AND `+sqlEsPendiente+`), 0),
		        COALESCE(SUM(po.dictamen <> 'apto' AND `+sqlEsEnPausa+`), 0),
		        COALESCE(SUM(po.dictamen <> 'apto' AND NOT `+sqlEsPendiente+` AND po.clasificacion = 'semillero'), 0),
		        COALESCE(SUM(po.dictamen <> 'apto' AND NOT `+sqlEsPendiente+` AND `+sqlNoOmitida+` AND (po.clasificacion IS NULL OR po.clasificacion <> 'semillero')), 0)
		   FROM postulaciones po
		  WHERE `+cond, args...).Scan(
		&k.Postulados, &k.PersonasUnicas, &k.Aptos, &k.Pendientes, &k.EnPausa, &k.Semilleros, &k.NoAptos,
	)
	k.ReclutadosP1 = k.Aptos
	return k, err
}

// CandidatosDeAlcancePaginados lee de MySQL una página de candidatos de una vacante o grupo,
// soportando deduplicación por persona_id, filtros de estado, búsqueda y orden por score IA.
func (a *Almacen) CandidatosDeAlcancePaginados(
	ctx context.Context,
	idsOfertas []string,
	alcance modelos.AlcanceCatalogo,
	consulta modelos.ConsultaCandidatos,
) (modelos.PaginaCandidatosRespuesta, error) {
	ofertasIDs, _, _, encontrados, err := a.resolverOfertasDeAlcance(ctx, idsOfertas)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	if alcance.Tipo == "vacante" && encontrados == 0 {
		return modelos.PaginaCandidatosRespuesta{}, fmt.Errorf("%w: %s", ErrOfertaNoEncontrada, alcance.ID)
	}
	if len(idsOfertas) > 0 && encontrados == 0 {
		return modelos.PaginaCandidatosRespuesta{
			Alcance:    alcance,
			Paginacion: modelos.PaginacionRespuesta{Limite: limiteNormalizado(consulta.Limite), Offset: max(consulta.Offset, 0)},
			Items:      []modelos.Candidato{},
		}, nil
	}

	kpis, err := a.kpisDeOfertasIDs(ctx, ofertasIDs)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	return a.paginarPostulacionesAlcance(ctx, ofertasIDs, alcance, kpis, consulta)
}

// CandidatosTransversalesPaginados lista postulaciones activas transversales (todas las vacantes)
// filtradas y paginadas desde MySQL para vistas de descartados, semilleros o pendientes.
func (a *Almacen) CandidatosTransversalesPaginados(ctx context.Context, consulta modelos.ConsultaCandidatos) (modelos.PaginaCandidatosRespuesta, error) {
	kpis, err := a.kpisDeOfertasIDs(ctx, nil)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	alcance := modelos.AlcanceCatalogo{Tipo: "transversal", ID: "todas", Titulo: "Todas las vacantes"}
	return a.paginarPostulacionesAlcance(ctx, nil, alcance, kpis, consulta)
}

type cabeceraPostulacion struct {
	postulacionID []byte
	personaID     []byte
	ofertaID      string
	ofertaTitulo  string
	origen        string
	dictamen      string
	etapaActual   string
	verifPend     bool
	clasificacion string
	actualizadoEn time.Time
	analizadoEn   *time.Time
	indice        int
	nombre        string
	cedulaCifrada []byte
	scoreIA       int // -1 si no tiene evaluación IA
	relacionadas  []modelos.PostulacionRelacionada
}

func (c cabeceraPostulacion) categoria() string {
	if c.dictamen == "apto" {
		return "aptos"
	}
	if c.verifPend || modelos.EnPausa(c.etapaActual) {
		return "pendientes"
	}
	if c.clasificacion == modelos.ClasificacionSemillero {
		return "semilleros"
	}
	if c.etapaActual == etapaOmitida {
		return "omitidos"
	}
	return "no_aptos"
}

func (c cabeceraPostulacion) prioridadGrupo() int {
	switch {
	case c.etapaActual == etapaOmitida:
		return 0 // en un grupo la persona se muestra con su postulación original
	case c.dictamen == "apto":
		return 5
	case modelos.EnPausa(c.etapaActual):
		return 4
	case c.verifPend:
		return 3
	case c.clasificacion == modelos.ClasificacionSemillero:
		return 2
	default:
		return 1
	}
}

func limiteNormalizado(limite int) int {
	if limite <= 0 {
		return 50
	}
	if limite > 200 {
		return 200
	}
	return limite
}

func (a *Almacen) paginarPostulacionesAlcance(
	ctx context.Context,
	ofertasIDs [][]byte,
	alcance modelos.AlcanceCatalogo,
	kpis modelos.ResumenKpis,
	consulta modelos.ConsultaCandidatos,
) (modelos.PaginaCandidatosRespuesta, error) {
	limite := limiteNormalizado(consulta.Limite)
	offset := max(consulta.Offset, 0)
	cond := `po.activa = 1`
	var args []any
	if len(ofertasIDs) > 0 {
		cond += ` AND po.oferta_id IN (` + marcas(len(ofertasIDs)) + `)`
		for _, id := range ofertasIDs {
			args = append(args, id)
		}
	}

	filas, err := a.db.QueryContext(ctx,
		`SELECT po.id, po.persona_id, o.id_computrabajo, o.titulo, o.origen,
		        po.dictamen, po.etapa_actual, po.verificacion_pendiente, COALESCE(po.clasificacion, ''),
		        po.actualizado_en, COALESCE(pf.indice, 0), COALESCE(pf.nombre, ''), pe.cedula_cifrada,
		        COALESCE((SELECT ia.score_total FROM evaluaciones_ia ia WHERE ia.postulacion_id = po.id AND ia.vigente = 1 LIMIT 1), -1),
		        (SELECT MAX(ev.evaluado_en) FROM evaluaciones_idoneidad ev WHERE ev.postulacion_id = po.id)
		   FROM postulaciones po
		   JOIN ofertas o   ON o.id = po.oferta_id
		   JOIN personas pe ON pe.id = po.persona_id
		   LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
		  WHERE `+cond, args...)
	if err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	defer filas.Close()

	var todas []cabeceraPostulacion
	for filas.Next() {
		var c cabeceraPostulacion
		if err := filas.Scan(
			&c.postulacionID, &c.personaID, &c.ofertaID, &c.ofertaTitulo, &c.origen,
			&c.dictamen, &c.etapaActual, &c.verifPend, &c.clasificacion,
			&c.actualizadoEn, &c.indice, &c.nombre, &c.cedulaCifrada, &c.scoreIA, &c.analizadoEn,
		); err != nil {
			return modelos.PaginaCandidatosRespuesta{}, err
		}
		todas = append(todas, c)
	}
	if err := filas.Err(); err != nil {
		return modelos.PaginaCandidatosRespuesta{}, err
	}
	filas.Close()

	if consulta.DeduplicarPersona && len(todas) > 1 {
		todas = deduplicarCabecerasPorPersona(todas)
	}

	// Sin la tabla (migración 045 pendiente) el listado sigue funcionando, solo sin marcas.
	var vistas map[string]bool
	if consulta.UsuarioID != "" {
		v, err := a.personasVistas(ctx, consulta.UsuarioID)
		if err != nil {
			log.Printf("[!] No se pudieron leer las marcas de «visto»: %v", err)
		}
		vistas = v
	}

	citaciones, err := a.citacionesPorPostulacion(ctx)
	if err != nil {
		log.Printf("[!] No se pudo leer el estado de las citaciones: %v", err)
	}
	citacionDe := func(c cabeceraPostulacion) *modelos.ResumenCitacion {
		return citacionDePersona(citaciones, c)
	}

	busqueda := normalizarTextoBusqueda(consulta.Busqueda)
	filtro := strings.TrimSpace(strings.ToLower(consulta.Filtro))
	filtradas := make([]cabeceraPostulacion, 0, len(todas))
	for _, c := range todas {
		if ci := citacionDe(c); (consulta.Comunicado == "comunicados" && (ci == nil || !ci.Comunicada)) ||
			(consulta.Comunicado == "sin_comunicar" && ci != nil && ci.Comunicada) {
			continue
		}
		if (consulta.Visto == "no_vistos" && vistas[string(c.personaID)]) ||
			(consulta.Visto == "vistos" && !vistas[string(c.personaID)]) {
			continue
		}
		if !cumpleFiltroCandidatos(c, filtro) {
			continue
		}
		if busqueda != "" && !a.coincideBusquedaCabecera(c, busqueda) {
			continue
		}
		filtradas = append(filtradas, c)
	}

	ordenarCabeceras(filtradas, consulta.Orden)
	total := len(filtradas)
	if offset > total {
		offset = total
	}
	fin := min(offset+limite, total)
	pagina := filtradas[offset:fin]

	items := []modelos.Candidato{}
	if len(pagina) > 0 {
		idsPagina := make([][]byte, len(pagina))
		relacionadasPorID := make(map[string][]modelos.PostulacionRelacionada, len(pagina))
		argsPag := make([]any, len(pagina))
		for i, p := range pagina {
			idsPagina[i] = p.postulacionID
			argsPag[i] = p.postulacionID
			if len(p.relacionadas) > 0 {
				relacionadasPorID[idTexto(p.postulacionID)] = p.relacionadas
			}
		}
		reconstruidos, err := a.candidatosDonde(ctx, consulta.IncluirCV, `po.id IN (`+marcas(len(argsPag))+`)`, argsPag...)
		if err != nil {
			return modelos.PaginaCandidatosRespuesta{}, err
		}
		porID := make(map[string]modelos.Candidato, len(reconstruidos))
		for _, c := range reconstruidos {
			if rel := relacionadasPorID[c.PostulacionID]; len(rel) > 0 {
				c.PostulacionesRelacionadas = rel
			}
			porID[c.PostulacionID] = c
		}
		items = make([]modelos.Candidato, 0, len(pagina))
		for _, p := range pagina {
			if c, ok := porID[idTexto(p.postulacionID)]; ok {
				c.AnalizadoEn = p.analizadoEn
				c.Visto = vistas[string(p.personaID)]
				c.Citacion = citacionDe(p)
				items = append(items, c)
			}
		}
	}

	return modelos.PaginaCandidatosRespuesta{
		Alcance: alcance,
		Paginacion: modelos.PaginacionRespuesta{
			Total:  total,
			Limite: limite,
			Offset: offset,
			HayMas: fin < total,
		},
		KPIs:  kpis,
		Items: items,
	}, nil
}

func deduplicarCabecerasPorPersona(lista []cabeceraPostulacion) []cabeceraPostulacion {
	grupos := map[string][]cabeceraPostulacion{}
	var orden []string
	for _, c := range lista {
		k := string(c.personaID)
		if _, ok := grupos[k]; !ok {
			orden = append(orden, k)
		}
		grupos[k] = append(grupos[k], c)
	}
	salida := make([]cabeceraPostulacion, 0, len(orden))
	for _, k := range orden {
		miembros := grupos[k]
		sort.SliceStable(miembros, func(i, j int) bool {
			pi, pj := miembros[i].prioridadGrupo(), miembros[j].prioridadGrupo()
			if pi != pj {
				return pi > pj
			}
			if miembros[i].scoreIA != miembros[j].scoreIA {
				return miembros[i].scoreIA > miembros[j].scoreIA
			}
			return miembros[i].actualizadoEn.After(miembros[j].actualizadoEn)
		})
		principal := miembros[0]
		for _, m := range miembros[1:] {
			if m.analizadoEn != nil && (principal.analizadoEn == nil || m.analizadoEn.After(*principal.analizadoEn)) {
				principal.analizadoEn = m.analizadoEn
			}
		}
		if len(miembros) > 1 {
			principal.relacionadas = make([]modelos.PostulacionRelacionada, 0, len(miembros))
			for _, m := range miembros {
				var estado string
				if modelos.EnPausa(m.etapaActual) {
					estado = m.etapaActual
				}
				principal.relacionadas = append(principal.relacionadas, modelos.PostulacionRelacionada{
					PostulacionID: idTexto(m.postulacionID),
					OfertaID:      m.ofertaID,
					OfertaTitulo:  m.ofertaTitulo,
					Origen:        m.origen,
					Clasificacion: m.clasificacion,
					EstadoProceso: estado,
				})
			}
		}
		salida = append(salida, principal)
	}
	return salida
}

func cumpleFiltroCandidatos(c cabeceraPostulacion, filtro string) bool {
	switch filtro {
	case "", "todos":
		return true
	case "reclutamiento":
		cat := c.categoria()
		return cat == "aptos" || cat == "pendientes"
	case "aptos", "semilleros", "pendientes", "no_aptos":
		return c.categoria() == filtro
	default:
		return true
	}
}

func (a *Almacen) coincideBusquedaCabecera(c cabeceraPostulacion, busquedaNorm string) bool {
	if strings.Contains(normalizarTextoBusqueda(c.nombre), busquedaNorm) {
		return true
	}
	if a.claves != nil && len(c.cedulaCifrada) > 0 {
		if ced, err := a.claves.Descifrar(c.cedulaCifrada); err == nil {
			if strings.Contains(strings.ToLower(ced), busquedaNorm) {
				return true
			}
		}
	}
	return false
}

func normalizarTextoBusqueda(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	limpio, _, _ := transform.String(t, strings.TrimSpace(s))
	return strings.ToLower(limpio)
}

func ordenarCabeceras(lista []cabeceraPostulacion, orden string) {
	switch strings.ToLower(strings.TrimSpace(orden)) {
	case "ultimo_analisis":
		sort.SliceStable(lista, func(i, j int) bool {
			a, b := lista[i].analizadoEn, lista[j].analizadoEn
			if a == nil && b != nil {
				return false
			}
			if a != nil && b == nil {
				return true
			}
			if a != nil && !a.Equal(*b) {
				return a.After(*b)
			}
			return string(lista[i].postulacionID) < string(lista[j].postulacionID)
		})
	case "indice":
		sort.SliceStable(lista, func(i, j int) bool {
			if lista[i].indice != lista[j].indice {
				return lista[i].indice < lista[j].indice
			}
			return lista[i].actualizadoEn.After(lista[j].actualizadoEn)
		})
	case "nombre":
		sort.SliceStable(lista, func(i, j int) bool {
			return strings.ToLower(lista[i].nombre) < strings.ToLower(lista[j].nombre)
		})
	case "mayor_score":
		sort.SliceStable(lista, func(i, j int) bool {
			if (lista[i].scoreIA >= 0) != (lista[j].scoreIA >= 0) {
				return lista[i].scoreIA >= 0
			}
			if lista[i].scoreIA != lista[j].scoreIA {
				return lista[i].scoreIA > lista[j].scoreIA
			}
			return lista[i].actualizadoEn.After(lista[j].actualizadoEn)
		})
	case "menor_score":
		sort.SliceStable(lista, func(i, j int) bool {
			if (lista[i].scoreIA >= 0) != (lista[j].scoreIA >= 0) {
				return lista[i].scoreIA >= 0
			}
			if lista[i].scoreIA != lista[j].scoreIA {
				return lista[i].scoreIA < lista[j].scoreIA
			}
			return lista[i].actualizadoEn.After(lista[j].actualizadoEn)
		})
	default: // "reciente" o "defecto"
		sort.SliceStable(lista, func(i, j int) bool {
			if !lista[i].actualizadoEn.Equal(lista[j].actualizadoEn) {
				return lista[i].actualizadoEn.After(lista[j].actualizadoEn)
			}
			return lista[i].indice < lista[j].indice
		})
	}
}

// PostulacionPorIdentificador carga un candidato directamente por postulacion_id (UUID),
// identidad_estable ("post:<uuid>") o slug_unico ("<8hex>-<slug>").
func (a *Almacen) PostulacionPorIdentificador(ctx context.Context, identificador string, incluirCV bool) (*modelos.Candidato, error) {
	idStr := strings.TrimSpace(identificador)
	idStr = strings.TrimPrefix(idStr, "post:")
	if idStr == "" {
		return nil, sql.ErrNoRows
	}

	var cond string
	var arg any
	if bin, err := idBytes(idStr); err == nil {
		cond = `po.id = ?`
		arg = bin
	} else if len(idStr) >= 8 && esHex(idStr[:8]) {
		cond = `LOWER(HEX(po.id)) LIKE ?`
		arg = strings.ToLower(idStr[:8]) + "%"
	} else {
		cond = `pf.slug_persona = ?`
		arg = idStr
	}

	lista, err := a.candidatosDonde(ctx, incluirCV, cond, arg)
	if err != nil {
		return nil, err
	}
	if len(lista) == 0 {
		return nil, sql.ErrNoRows
	}
	elegido := lista[0]
	if len(lista) > 1 {
		for _, cand := range lista {
			if cand.SlugUnico == identificador {
				elegido = cand
				break
			}
		}
	}

	if elegido.PersonaID != "" {
		if pBin, err := idBytes(elegido.PersonaID); err == nil {
			rel, errRel := a.relacionadasDePersona(ctx, pBin)
			if errRel == nil && len(rel) > 1 {
				elegido.PostulacionesRelacionadas = rel
			}
		}
	}
	return &elegido, nil
}

func (a *Almacen) relacionadasDePersona(ctx context.Context, personaID []byte) ([]modelos.PostulacionRelacionada, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT po.id, o.id_computrabajo, o.titulo, o.origen, COALESCE(po.clasificacion, ''), po.etapa_actual
		   FROM postulaciones po
		   JOIN ofertas o ON o.id = po.oferta_id
		  WHERE po.persona_id = ? AND po.activa = 1
		  ORDER BY po.actualizado_en DESC`, personaID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var salida []modelos.PostulacionRelacionada
	for filas.Next() {
		var id []byte
		var r modelos.PostulacionRelacionada
		var etapa string
		if err := filas.Scan(&id, &r.OfertaID, &r.OfertaTitulo, &r.Origen, &r.Clasificacion, &etapa); err != nil {
			return nil, err
		}
		r.PostulacionID = idTexto(id)
		if modelos.EnPausa(etapa) {
			r.EstadoProceso = etapa
		}
		salida = append(salida, r)
	}
	return salida, filas.Err()
}

func esHex(s string) bool {
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return len(s) > 0
}
