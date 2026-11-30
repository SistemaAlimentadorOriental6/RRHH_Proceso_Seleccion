package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// OfertaProcesada es una vacante con candidatos en la base.
type OfertaProcesada struct {
	IDComputrabajo string
	Titulo, Slug   string
	Total, Aptos   int
	Pendientes     int // no aptos con verificación pendiente
	Semilleros     int // no aptos clasificados como semillero
	ActualizadoEn  time.Time
}

// OfertasProcesadas lista las vacantes que tienen postulantes vigentes, con sus totales consistentes.
func (a *Almacen) OfertasProcesadas(ctx context.Context) ([]OfertaProcesada, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT o.id_computrabajo, o.titulo, o.slug, COALESCE(SUM(po.etapa_actual <> 'omitido_previa'), 0),
		        COALESCE(SUM(po.dictamen = 'apto'), 0),
		        COALESCE(SUM(po.dictamen <> 'apto' AND (
		          po.verificacion_pendiente = 1
		          OR po.etapa_actual IN ('esperando_datos','sin_contacto','datos_recibidos','solicitud_vencida','identidad_en_revision')
		        )), 0),
		        COALESCE(SUM(po.dictamen <> 'apto' AND NOT (
		          po.verificacion_pendiente = 1
		          OR po.etapa_actual IN ('esperando_datos','sin_contacto','datos_recibidos','solicitud_vencida','identidad_en_revision')
		        ) AND po.clasificacion = 'semillero'), 0),
		        MAX(po.actualizado_en)
		   FROM ofertas o JOIN postulaciones po ON po.oferta_id = o.id AND po.activa = 1
		  GROUP BY o.id, o.id_computrabajo, o.titulo, o.slug`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []OfertaProcesada
	for filas.Next() {
		var o OfertaProcesada
		var actualizado sql.NullTime
		if err := filas.Scan(&o.IDComputrabajo, &o.Titulo, &o.Slug, &o.Total, &o.Aptos, &o.Pendientes, &o.Semilleros, &actualizado); err != nil {
			return nil, err
		}
		o.ActualizadoEn = actualizado.Time
		salida = append(salida, o)
	}
	return salida, filas.Err()
}

// CandidatosDeOferta devuelve los candidatos vigentes de una vacante, reconstruidos con la misma
// forma que tenían en candidatos.json. Una vacante desconocida devuelve una lista vacía.
func (a *Almacen) CandidatosDeOferta(ctx context.Context, idComputrabajo string) ([]modelos.Candidato, error) {
	return a.candidatosVigentes(ctx, idComputrabajo, true)
}

// CandidatosDeOfertaSinTexto es CandidatosDeOferta sin leer del disco el texto de cada perfil: es lo
// que piden las pantallas (el texto pesa varios KB por persona y no se muestra en las listas).
func (a *Almacen) CandidatosDeOfertaSinTexto(ctx context.Context, idComputrabajo string) ([]modelos.Candidato, error) {
	return a.candidatosVigentes(ctx, idComputrabajo, false)
}

func (a *Almacen) candidatosVigentes(ctx context.Context, idComputrabajo string, conTexto bool) ([]modelos.Candidato, error) {
	var ofertaID []byte
	clave := ClaveOferta(idComputrabajo, "")
	err := a.db.QueryRowContext(ctx, `SELECT id FROM ofertas WHERE id_computrabajo IN (?, ?) LIMIT 1`, idComputrabajo, clave).Scan(&ofertaID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return a.candidatosDe(ctx, ofertaID, true, conTexto)
}

// CandidatosPrevios devuelve los candidatos ya analizados de la vacante (también los que dejaron
// de aparecer), indexados por todas sus fichas conocidas en perfiles y postulacion_fichas.
func (a *Almacen) CandidatosPrevios(ctx context.Context, oferta modelos.OfertaLaboral) (map[string]*modelos.Candidato, error) {
	ofertaID, err := a.asegurarOferta(ctx, oferta)
	if err != nil {
		return nil, err
	}
	lista, err := a.candidatosDe(ctx, ofertaID, false, true)
	if err != nil {
		return nil, err
	}
	porPostulacion := make(map[string]*modelos.Candidato, len(lista))
	previos := make(map[string]*modelos.Candidato, len(lista))
	for i := range lista {
		if lista[i].PostulacionID != "" {
			porPostulacion[lista[i].PostulacionID] = &lista[i]
		}
		if u := lista[i].URLDetalle; u != "" {
			previos[u] = &lista[i]
		}
	}
	if fichas, err := a.fichasDeOferta(ctx, ofertaID); err == nil {
		for _, f := range fichas {
			cand := porPostulacion[idTexto(f.postulacionID)]
			if cand == nil {
				continue
			}
			if f.urlDetalle != "" {
				previos[f.urlDetalle] = cand
			}
			if f.claveFicha != "" {
				previos[f.claveFicha] = cand
			}
		}
	}
	return previos, nil
}

// MarcarVigentes deja vigentes a los postulantes cuya ficha aparece en urls y retira de la vacante a
// los de retirados (su historial se conserva); a los demás no los toca.
func (a *Almacen) MarcarVigentes(ctx context.Context, oferta modelos.OfertaLaboral, urls, retirados []string) error {
	if len(urls) == 0 && len(retirados) == 0 {
		return nil
	}
	ofertaID, err := a.asegurarOferta(ctx, oferta)
	if err != nil {
		return err
	}
	resolverIDs := func(tx *sql.Tx, lista []string) ([][]byte, error) {
		if len(lista) == 0 {
			return nil, nil
		}
		vistos := map[string]bool{}
		var ids [][]byte
		for _, u := range lista {
			pID, _, ok, err := resolverPostulacionPorFichaTx(ctx, tx, ofertaID, u)
			if err != nil {
				return nil, err
			}
			if ok && !vistos[string(pID)] {
				vistos[string(pID)] = true
				ids = append(ids, pID)
			}
		}
		return ids, nil
	}
	marcarIDs := func(tx *sql.Tx, activa int, ids [][]byte) error {
		if len(ids) == 0 {
			return nil
		}
		args := []any{activa}
		for _, id := range ids {
			args = append(args, id)
		}
		return exec(ctx, tx, `UPDATE postulaciones SET activa = ?, ausencias_consecutivas = IF(? = 1, 0, ausencias_consecutivas) WHERE id IN (`+marcas(len(ids))+`)`, append([]any{activa, activa}, args[1:]...)...)
	}
	return a.enTx(ctx, func(tx *sql.Tx) error {
		idsVigentes, err := resolverIDs(tx, urls)
		if err != nil {
			return err
		}
		if err := marcarIDs(tx, 1, idsVigentes); err != nil {
			return err
		}
		for i, u := range urls {
			pID, _, ok, err := resolverPostulacionPorFichaTx(ctx, tx, ofertaID, u)
			if err != nil {
				return err
			}
			if ok {
				if err := exec(ctx, tx, `UPDATE perfiles SET indice = ? WHERE postulacion_id = ?`, i+1, pID); err != nil {
					return err
				}
			}
		}
		idsRetirados, err := resolverIDs(tx, retirados)
		if err != nil {
			return err
		}
		return marcarIDs(tx, 0, idsRetirados)
	})
}

// ConfirmarAusenciasYMarcarVigentes persiste en MySQL las ausencias consecutivas de postulaciones
// activas tras un listado completo de la vacante: reestablece a 0 las vistas, incrementa en 1 las
// ausentes y retira (activa = 0) únicamente a quienes alcanzan 2 ausencias consecutivas.
func (a *Almacen) ConfirmarAusenciasYMarcarVigentes(ctx context.Context, oferta modelos.OfertaLaboral, urlsVistas []string) ([]string, error) {
	ofertaID, err := a.asegurarOferta(ctx, oferta)
	if err != nil {
		return nil, err
	}
	vistasHash := make(map[string]bool, len(urlsVistas)*2)
	for _, u := range urlsVistas {
		if h := utilidades.HashClaveFicha(u); h != "" {
			vistasHash[h] = true
		}
		if h := utilidades.HashTextoNormalizado(u); h != "" {
			vistasHash[h] = true
		}
	}

	var retiradas []string
	err = a.enTx(ctx, func(tx *sql.Tx) error {
		retiradas = nil
		// 1. Resolver qué postulaciones activas fueron vistas usando postulacion_fichas y perfiles.
		type activaInfo struct {
			id       []byte
			url      string
			ausentes int
			vista    bool
		}
		filas, err := tx.QueryContext(ctx,
			`SELECT po.id, COALESCE(pf.url_detalle, ''), po.ausencias_consecutivas
			   FROM postulaciones po
			   LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
			  WHERE po.oferta_id = ? AND po.activa = 1`, ofertaID)
		if err != nil {
			return err
		}
		activas := map[string]*activaInfo{}
		var ordenIDs []string
		for filas.Next() {
			var id []byte
			var urlDet string
			var aus int
			if err := filas.Scan(&id, &urlDet, &aus); err != nil {
				filas.Close()
				return err
			}
			k := string(id)
			activas[k] = &activaInfo{id: id, url: urlDet, ausentes: aus, vista: vistasHash[utilidades.HashClaveFicha(urlDet)] || vistasHash[utilidades.HashTextoNormalizado(urlDet)]}
			ordenIDs = append(ordenIDs, k)
		}
		if err := filas.Err(); err != nil {
			filas.Close()
			return err
		}
		filas.Close()

		fRows, err := tx.QueryContext(ctx, `SELECT postulacion_id, clave_ficha_hash FROM postulacion_fichas WHERE oferta_id = ?`, ofertaID)
		if err != nil {
			return err
		}
		for fRows.Next() {
			var pID []byte
			var hash string
			if err := fRows.Scan(&pID, &hash); err != nil {
				fRows.Close()
				return err
			}
			if info, ok := activas[string(pID)]; ok && vistasHash[hash] {
				info.vista = true
			}
		}
		if err := fRows.Err(); err != nil {
			fRows.Close()
			return err
		}
		fRows.Close()

		for _, k := range ordenIDs {
			info := activas[k]
			if info.vista {
				if info.ausentes > 0 {
					if err := exec(ctx, tx, `UPDATE postulaciones SET ausencias_consecutivas = 0 WHERE id = ?`, info.id); err != nil {
						return err
					}
				}
				continue
			}
			nuevas := info.ausentes + 1
			if nuevas >= 2 {
				if err := exec(ctx, tx, `UPDATE postulaciones SET activa = 0, ausencias_consecutivas = ? WHERE id = ?`, nuevas, info.id); err != nil {
					return err
				}
				retiradas = append(retiradas, info.url)
			} else {
				if err := exec(ctx, tx, `UPDATE postulaciones SET ausencias_consecutivas = ? WHERE id = ?`, nuevas, info.id); err != nil {
					return err
				}
			}
		}

		// Reactivar y renumerar en orden las vistas que pudieran haber estado retiradas antes.
		for i, u := range urlsVistas {
			pID, _, ok, err := resolverPostulacionPorFichaTx(ctx, tx, ofertaID, u)
			if err != nil {
				return err
			}
			if ok {
				if err := exec(ctx, tx, `UPDATE postulaciones SET activa = 1, ausencias_consecutivas = 0 WHERE id = ?`, pID); err != nil {
					return err
				}
				if err := exec(ctx, tx, `UPDATE perfiles SET indice = ? WHERE postulacion_id = ?`, i+1, pID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return retiradas, err
}

// marcas devuelve n marcadores "?" separados por comas; con n = 0 devuelve NULL (nada coincide).
func marcas(n int) string {
	if n == 0 {
		return "NULL"
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// rutaAbsoluta devuelve la ruta que usaba el sistema: las guardadas relativas a descargas/ se
// completan con ese directorio y las que estaban fuera de él ya son absolutas.
func (a *Almacen) rutaAbsoluta(rel string) string {
	p := filepath.FromSlash(rel)
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(a.descargas, p)
}

type filaCandidato struct {
	postulacion, personaID, cedulaCifrada, evaluacionID []byte
	nacimientoCifrado                                   []byte // fecha declarada por el candidato, si la hay
	dictamen, etapa                                     string
	errorProceso, tipoErrorProceso, nombre, genero      sql.NullString
	slugPersona, ofertaIDCT, ofertaTitulo, ofertaOrigen sql.NullString
	urlDetalle, urlCV, urlFoto                          sql.NullString
	indice, edadFicha, reglaVersion, reintentosTecnicos sql.NullInt64
	proximoReintento                                    sql.NullTime
	evEsApto, cumpleGenero, cumpleEPS                   sql.NullBool
	cumpleRunt, cumpleSimit, descarte, verifPendiente   sql.NullBool
	evGenero, detalleEPS, detalleRunt, detalleSimit     sql.NullString
	clasificacion, semillero                            sql.NullString
	omision                                             sql.NullString
}

func construirSlugUnico(postulacionID, slugPersona string) string {
	corto := strings.ReplaceAll(postulacionID, "-", "")
	if len(corto) > 8 {
		corto = corto[:8]
	}
	slugPersona = strings.TrimSpace(slugPersona)
	switch {
	case corto != "" && slugPersona != "":
		return corto + "-" + slugPersona
	case corto != "":
		return corto
	default:
		return slugPersona
	}
}

// candidatosDe reconstruye a los candidatos de una vacante.
func (a *Almacen) candidatosDe(ctx context.Context, ofertaID []byte, soloVigentes, conTexto bool) ([]modelos.Candidato, error) {
	cond := "po.oferta_id = ?"
	if soloVigentes {
		cond += " AND po.activa = 1"
	}
	return a.candidatosDonde(ctx, conTexto, cond, ofertaID)
}

// candidatosDonde reconstruye a los candidatos de las postulaciones que cumplen cond (una
// condición sobre el alias po de postulaciones) con cuatro consultas, sin importar cuántos sean:
// postulaciones con su perfil y evaluación vigente, motivos de descarte, la última validación de
// cada fuente y los archivos. conTexto=false no lee del disco el texto de los perfiles.
func (a *Almacen) candidatosDonde(ctx context.Context, conTexto bool, cond string, args ...any) ([]modelos.Candidato, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT po.id, po.persona_id, po.dictamen, po.etapa_actual, po.error_proceso, po.tipo_error_proceso,
		        po.reintentos_tecnicos, po.proximo_reintento_en, pe.cedula_cifrada,
		        o.id_computrabajo, o.titulo, o.origen,
		        (SELECT dd.fecha_nacimiento_cifrada FROM datos_declarados dd
		          WHERE dd.postulacion_id = po.id ORDER BY dd.id DESC LIMIT 1),
		        pf.indice, pf.edad, pf.nombre, pf.slug_persona, pf.genero_inferido, pf.url_detalle, pf.url_cv, pf.url_foto,
		        ev.id, ev.es_apto, ev.genero, ev.cumple_genero, ev.cumple_eps, ev.cumple_runt, ev.cumple_simit,
		        ev.detalle_eps, ev.detalle_runt, ev.detalle_simit, ev.descarte_temprano, ev.verificacion_pendiente,
		        (SELECT r.version FROM reglas_idoneidad r WHERE r.id = ev.regla_version_id),
		        ev.clasificacion, ev.semillero, po.omision
		   FROM postulaciones po
		   JOIN personas pe ON pe.id = po.persona_id
		   JOIN ofertas o   ON o.id = po.oferta_id
		   LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
		   LEFT JOIN evaluaciones_idoneidad ev ON ev.postulacion_id = po.id AND ev.vigente = 1
		  WHERE `+cond+`
		  ORDER BY pf.indice, po.creado_en`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var candidatos []modelos.Candidato
	indice := map[string]int{}     // postulación -> posición en candidatos
	evaluacion := map[string]int{} // evaluación vigente -> posición en candidatos
	for filas.Next() {
		var f filaCandidato
		if err := filas.Scan(&f.postulacion, &f.personaID, &f.dictamen, &f.etapa, &f.errorProceso, &f.tipoErrorProceso,
			&f.reintentosTecnicos, &f.proximoReintento, &f.cedulaCifrada,
			&f.ofertaIDCT, &f.ofertaTitulo, &f.ofertaOrigen,
			&f.nacimientoCifrado,
			&f.indice, &f.edadFicha, &f.nombre, &f.slugPersona, &f.genero, &f.urlDetalle, &f.urlCV, &f.urlFoto,
			&f.evaluacionID, &f.evEsApto, &f.evGenero, &f.cumpleGenero, &f.cumpleEPS, &f.cumpleRunt, &f.cumpleSimit,
			&f.detalleEPS, &f.detalleRunt, &f.detalleSimit, &f.descarte, &f.verifPendiente, &f.reglaVersion, &f.clasificacion, &f.semillero, &f.omision); err != nil {
			return nil, err
		}
		c, err := a.armarCandidato(f)
		if err != nil {
			return nil, err
		}
		indice[string(f.postulacion)] = len(candidatos)
		if f.evaluacionID != nil {
			evaluacion[string(f.evaluacionID)] = len(candidatos)
		}
		candidatos = append(candidatos, c)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	filas.Close()
	if len(candidatos) == 0 {
		return candidatos, nil
	}
	indicesUnicos(candidatos)

	// Motivos de descarte de la evaluación vigente, en el orden en que se guardaron (UUID v7).
	motivos, err := a.db.QueryContext(ctx,
		`SELECT m.evaluacion_id, m.detalle
		   FROM postulacion_motivos m
		   JOIN evaluaciones_idoneidad ev ON ev.id = m.evaluacion_id AND ev.vigente = 1
		   JOIN postulaciones po ON po.id = ev.postulacion_id
		  WHERE `+cond+`
		  ORDER BY m.id`, args...)
	if err != nil {
		return nil, err
	}
	defer motivos.Close()
	for motivos.Next() {
		var evID []byte
		var detalle string
		if err := motivos.Scan(&evID, &detalle); err != nil {
			return nil, err
		}
		if i, ok := evaluacion[string(evID)]; ok && candidatos[i].EvaluacionIdoneidad != nil {
			ev := candidatos[i].EvaluacionIdoneidad
			ev.MotivosDescarte = append(ev.MotivosDescarte, detalle)
		}
	}
	if err := motivos.Err(); err != nil {
		return nil, err
	}
	motivos.Close()

	// Última validación de cada fuente (la de mayor id: los UUID v7 crecen con el tiempo).
	vals, err := a.db.QueryContext(ctx,
		`SELECT v.postulacion_id, v.fuente_codigo, v.datos
		   FROM validaciones v
		   JOIN (SELECT postulacion_id, fuente_codigo, MAX(id) AS ultima
		           FROM validaciones
		          WHERE postulacion_id IN (SELECT po.id FROM postulaciones po WHERE `+cond+`)
		          GROUP BY postulacion_id, fuente_codigo) u ON u.ultima = v.id`, args...)
	if err != nil {
		return nil, err
	}
	defer vals.Close()
	for vals.Next() {
		var postulacion []byte
		var fuente string
		var datos sql.NullString
		if err := vals.Scan(&postulacion, &fuente, &datos); err != nil {
			return nil, err
		}
		if i, ok := indice[string(postulacion)]; ok && datos.Valid {
			asignarResultado(&candidatos[i], fuente, datos.String)
		}
	}
	if err := vals.Err(); err != nil {
		return nil, err
	}
	vals.Close()

	if err := a.leerEvaluacionesIA(ctx, cond, indice, candidatos, args...); err != nil {
		return nil, err
	}

	archivos, err := a.db.QueryContext(ctx,
		`SELECT ar.postulacion_id, ar.tipo, ar.etapa, ar.ruta
		   FROM archivos ar JOIN postulaciones po ON po.id = ar.postulacion_id
		  WHERE `+cond, args...)
	if err != nil {
		return nil, err
	}
	defer archivos.Close()
	for archivos.Next() {
		var postulacion []byte
		var tipo, ruta string
		var etapa sql.NullString
		if err := archivos.Scan(&postulacion, &tipo, &etapa, &ruta); err != nil {
			return nil, err
		}
		if i, ok := indice[string(postulacion)]; ok && (conTexto || tipo != "texto_perfil") {
			a.asignarArchivo(&candidatos[i], tipo, etapa.String, ruta)
		}
	}
	return candidatos, archivos.Err()
}

// indicesUnicos da un número propio (al final) a quien comparte el suyo con otro de la lista, que llega
// ordenada por número y fecha: se queda con él el más antiguo. El número es la posición que tuvo en el
// listado de Computrabajo al analizarlo, y el listado se reordena cuando llegan postulados nuevos, así que
// en la base quedan números repetidos; la pantalla usa el número como clave y mostraba solo a uno de ellos.
func indicesUnicos(candidatos []modelos.Candidato) {
	usados := make(map[int]bool, len(candidatos))
	ultimo := 0
	for _, c := range candidatos {
		ultimo = max(ultimo, c.Indice)
	}
	for i := range candidatos {
		if usados[candidatos[i].Indice] {
			ultimo++
			candidatos[i].Indice = ultimo
		}
		usados[candidatos[i].Indice] = true
	}
}

// armarCandidato reconstruye los datos propios del candidato y su evaluación (sin motivos,
// validaciones ni archivos, que llegan en las consultas siguientes).
func (a *Almacen) armarCandidato(f filaCandidato) (modelos.Candidato, error) {
	cedula, err := a.claves.Descifrar(f.cedulaCifrada)
	if err != nil {
		return modelos.Candidato{}, fmt.Errorf("no se pudo descifrar la cédula (¿cambió RRHH_CLAVE_CIFRADO?): %w", err)
	}
	if cedula == "" {
		cedula = "No especificada" // lo mismo que mostraba el sistema cuando no se leyó la cédula
	}
	postID := idTexto(f.postulacion)
	slugUnico := construirSlugUnico(postID, f.slugPersona.String)
	if slugUnico == "" && f.nombre.String != "" && a.slugPersona != nil {
		slugUnico = construirSlugUnico(postID, a.slugPersona(f.nombre.String))
	}
	c := modelos.Candidato{
		Indice:             int(f.indice.Int64),
		Nombre:             f.nombre.String,
		Cedula:             cedula,
		URLDetalle:         f.urlDetalle.String,
		URLFoto:            f.urlFoto.String,
		URLDescargaCV:      f.urlCV.String,
		Genero:             f.genero.String,
		ErrorProceso:       f.errorProceso.String,
		TipoErrorProceso:   f.tipoErrorProceso.String,
		ReintentosTecnicos: int(f.reintentosTecnicos.Int64),
		EsApto:             f.dictamen == "apto",
		PostulacionID:      postID,
		IdentidadEstable:   "post:" + postID,
		PersonaID:          idTexto(f.personaID),
		OfertaID:           f.ofertaIDCT.String,
		OfertaTitulo:       f.ofertaTitulo.String,
		Origen:             f.ofertaOrigen.String,
		SlugUnico:          slugUnico,
	}
	if f.omision.Valid {
		var om modelos.Omision
		if err := json.Unmarshal([]byte(f.omision.String), &om); err != nil {
			return modelos.Candidato{}, fmt.Errorf("omisión ilegible en la postulación %s: %w", postID, err)
		}
		c.Omision = &om
	}
	if f.proximoReintento.Valid {
		t := f.proximoReintento.Time
		c.ProximoReintentoEn = &t
	}
	// Solo los estados de pausa llegan al candidato; "completado", "pendiente"... son del flujo normal.
	if modelos.EnPausa(f.etapa) {
		c.EstadoProceso = f.etapa
	}
	if f.edadFicha.Valid && f.edadFicha.Int64 > 0 {
		c.Edad = int(f.edadFicha.Int64) // la de la ficha; si hay fecha de nacimiento, la de abajo manda
	}
	if len(f.nacimientoCifrado) > 0 {
		if texto, err := a.claves.Descifrar(f.nacimientoCifrado); err == nil {
			if nacimiento, err := time.Parse("2006-01-02", texto); err == nil {
				c.Edad = edadEn(nacimiento, time.Now().UTC())
			}
		}
	}
	if f.evaluacionID != nil {
		ev := &modelos.EvaluacionIdoneidad{
			EsApto:                f.evEsApto.Bool,
			Genero:                f.evGenero.String,
			CumpleGenero:          f.cumpleGenero.Bool,
			CumpleEPS:             f.cumpleEPS.Bool,
			DetalleEPS:            f.detalleEPS.String,
			CumpleRunt:            f.cumpleRunt.Bool,
			DetalleRunt:           f.detalleRunt.String,
			CumpleSimit:           f.cumpleSimit.Bool,
			DetalleSimit:          f.detalleSimit.String,
			DescarteTemprano:      f.descarte.Bool,
			VerificacionPendiente: f.verifPendiente.Bool,
			ReglaVersion:          int(f.reglaVersion.Int64),
			Clasificacion:         f.clasificacion.String,
		}
		if f.semillero.Valid {
			_ = json.Unmarshal([]byte(f.semillero.String), &ev.Semillero) // un JSON dañado solo pierde el detalle azul
		}
		c.EvaluacionIdoneidad = ev
		// EsApto sale del dictamen (arriba), igual que los totales de OfertasProcesadas: si saliera de la
		// evaluación, la lista y el contador de la vacante podrían no coincidir.
		if c.Genero == "" {
			c.Genero = ev.Genero
		}
	}
	return c, nil
}

// asignarResultado devuelve al candidato el resultado original de una fuente.
func asignarResultado(c *modelos.Candidato, fuente, datos string) {
	switch fuente {
	case "adres":
		var r modelos.ResultadoAdres
		if json.Unmarshal([]byte(datos), &r) == nil {
			c.ResultadoAdres = &r
		}
	case "runt":
		var r modelos.ResultadoRunt
		if json.Unmarshal([]byte(datos), &r) == nil {
			c.ResultadoRunt = &r
		}
	case "simit":
		var r modelos.ResultadoSimit
		if json.Unmarshal([]byte(datos), &r) == nil {
			c.ResultadoSimit = &r
		}
	case "procuraduria":
		var r modelos.ResultadoProcuraduria
		if json.Unmarshal([]byte(datos), &r) == nil {
			c.ResultadoProcuraduria = &r
		}
	case "ofac":
		var r modelos.ResultadoOfac
		if json.Unmarshal([]byte(datos), &r) == nil {
			c.ResultadoOfac = &r
		}
	case "sarlaft":
		var r modelos.ResultadoSarlaft
		if json.Unmarshal([]byte(datos), &r) == nil {
			c.ResultadoSarlaft = &r
		}
	case "reintegro":
		var r modelos.ResultadoReintegro
		if json.Unmarshal([]byte(datos), &r) == nil {
			c.ResultadoReintegro = &r
		}
	}
}

// asignarArchivo devuelve al candidato la ruta de cada archivo; el texto del perfil se lee del disco.
func (a *Almacen) asignarArchivo(c *modelos.Candidato, tipo, etapa, rel string) {
	ruta := a.rutaAbsoluta(rel)
	switch tipo {
	case "cv_pdf":
		c.RutaPDF = ruta
	case "cv_original":
		c.RutaCVOriginal = ruta
	case "perfil_pdf":
		c.RutaPerfilPDF = ruta
	case "foto":
		c.RutaFoto = ruta
	case "captura":
		if etapa != "" {
			if c.Capturas == nil {
				c.Capturas = map[string]string{}
			}
			c.Capturas[etapa] = ruta
		}
	case "texto_perfil":
		if b, err := os.ReadFile(ruta); err == nil {
			c.TextoPerfil = string(b)
		}
	}
}
