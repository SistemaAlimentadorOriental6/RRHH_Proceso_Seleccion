package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// GuardarEvaluacionIA guarda la calificación de la IA de una postulación y la deja como la vigente
// (la anterior queda en el historial). Se ata a la evaluación de idoneidad vigente, que debe existir.
// El documento completo va en la columna sintesis: de ahí se reconstruye al leer.
func (a *Almacen) GuardarEvaluacionIA(ctx context.Context, postulacionID string, ev *modelos.EvaluacionIA) error {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	id, err := nuevoID()
	if err != nil {
		return err
	}
	doc, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	evaluadoEn := ev.EvaluadoEn
	// NULL si la IA no devolvió experiencia: no es lo mismo que haber trabajado 0 meses como conductor.
	var conduccion sql.NullInt64
	if len(ev.Experiencia) > 0 {
		hoy := evaluadoEn
		if hoy.IsZero() {
			hoy = time.Now()
		}
		conduccion = sql.NullInt64{Int64: int64(utilidades.MesesDeConduccion(ev.Experiencia, hoy)), Valid: true}
	}
	return a.enTx(ctx, func(tx *sql.Tx) error {
		var idoneidad []byte
		if err := tx.QueryRowContext(ctx,
			`SELECT id FROM evaluaciones_idoneidad WHERE postulacion_id = ? AND vigente = 1`, postulacion).Scan(&idoneidad); err != nil {
			return err
		}
		if err := exec(ctx, tx, `UPDATE evaluaciones_ia SET vigente = 0 WHERE postulacion_id = ? AND vigente = 1`, postulacion); err != nil {
			return err
		}
		return exec(ctx, tx,
			`INSERT INTO evaluaciones_ia (id, postulacion_id, evaluacion_id, modelo, prompt_version, cargo,
			   score_total, score_experiencia, score_conduccion_normativo, score_estabilidad, score_afinidad,
			   dictamen, por_que, fortalezas, alerta, nivel_educativo, anos_experiencia, habilidades, observaciones,
			   sintesis, duracion_ms, evaluado_en, experiencia_conduccion_meses, vigente)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`,
			id, postulacion, idoneidad, texto(ev.Modelo, 60).String, texto(ev.PromptVersion, 20).String, texto(ev.Cargo, 255).String,
			ev.ScoreTotal, ev.ScoreExperiencia, ev.ScoreConduccionNormativo, ev.ScoreEstabilidad, ev.ScoreAfinidad,
			texto(ev.Dictamen, 60).String, texto(ev.PorQueEsElHombre, 16000), jsonLista(ev.Fortalezas), texto(ev.Alerta, 16000),
			texto(ev.NivelEducativo, 60), ev.AnosExperiencia, jsonLista(ev.Habilidades), texto(ev.Observaciones, 16000),
			string(doc), ev.DuracionMS, evaluadoEn, conduccion)
	})
}

// leerEvaluacionesIA devuelve a cada candidato su calificación vigente de la IA. indice relaciona
// cada postulación con su posición en candidatos; cond es la condición sobre el alias po.
func (a *Almacen) leerEvaluacionesIA(ctx context.Context, cond string, indice map[string]int, candidatos []modelos.Candidato, args ...any) error {
	filas, err := a.db.QueryContext(ctx,
		`SELECT ia.postulacion_id, ia.sintesis
		   FROM evaluaciones_ia ia JOIN postulaciones po ON po.id = ia.postulacion_id
		  WHERE ia.vigente = 1 AND `+cond, args...)
	if err != nil {
		return err
	}
	defer filas.Close()
	for filas.Next() {
		var postulacion []byte
		var doc sql.NullString
		if err := filas.Scan(&postulacion, &doc); err != nil {
			return err
		}
		i, ok := indice[string(postulacion)]
		if !ok || !doc.Valid {
			continue
		}
		var ev modelos.EvaluacionIA
		if json.Unmarshal([]byte(doc.String), &ev) == nil {
			candidatos[i].EvaluacionIA = &ev
		}
	}
	return filas.Err()
}

// TieneRankingIAEnBase informa si existe al menos una calificación de IA vigente en MySQL.
func (a *Almacen) TieneRankingIAEnBase(ctx context.Context) (bool, error) {
	var existe int
	err := a.db.QueryRowContext(ctx,
		`SELECT 1 FROM evaluaciones_ia ia
		   JOIN postulaciones po ON po.id = ia.postulacion_id AND po.activa = 1
		  WHERE ia.vigente = 1 LIMIT 1`).Scan(&existe)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// RankingIADesdeBase construye el ranking de candidatos aptos desde evaluaciones_ia en MySQL,
// evitando leer archivos JSON en disco cuando la base de datos está activa.
func (a *Almacen) RankingIADesdeBase(ctx context.Context, idComputrabajoOpcional string) ([]modelos.CandidatoCalificadoIA, error) {
	cond := `po.activa = 1 AND po.dictamen = 'apto'`
	var args []any
	if id := ClaveOferta(idComputrabajoOpcional, ""); idComputrabajoOpcional != "" {
		cond += ` AND o.id_computrabajo IN (?, ?)`
		args = append(args, idComputrabajoOpcional, id)
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT po.id, ia.sintesis, ia.evaluado_en
		   FROM evaluaciones_ia ia
		   JOIN postulaciones po ON po.id = ia.postulacion_id
		   JOIN ofertas o        ON o.id = po.oferta_id
		  WHERE ia.vigente = 1 AND `+cond+`
		  ORDER BY ia.score_total DESC, ia.evaluado_en DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	type filaRanking struct {
		postID     []byte
		doc        string
		evaluadoEn time.Time
	}
	var leidos []filaRanking
	for filas.Next() {
		var r filaRanking
		var doc sql.NullString
		if err := filas.Scan(&r.postID, &doc, &r.evaluadoEn); err != nil {
			return nil, err
		}
		if doc.Valid && doc.String != "" {
			r.doc = doc.String
			leidos = append(leidos, r)
		}
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	filas.Close()
	if len(leidos) == 0 {
		return []modelos.CandidatoCalificadoIA{}, nil
	}

	cands, err := a.candidatosDonde(ctx, false, cond, args...)
	if err != nil {
		return nil, err
	}
	porPostulacion := make(map[string]modelos.Candidato, len(cands))
	for _, c := range cands {
		porPostulacion[c.PostulacionID] = c
	}

	salida := make([]modelos.CandidatoCalificadoIA, 0, len(leidos))
	for _, item := range leidos {
		c, ok := porPostulacion[idTexto(item.postID)]
		if !ok {
			continue
		}
		var ev modelos.EvaluacionIA
		if err := json.Unmarshal([]byte(item.doc), &ev); err != nil {
			continue
		}
		salida = append(salida, modelos.CandidatoCalificadoIA{
			Puesto: len(salida) + 1,
			Candidato: modelos.RegistroApto{
				Nombre:            c.Nombre,
				Cedula:            c.Cedula,
				Genero:            c.Genero,
				RutaPDF:           c.RutaPDF,
				RutaCVOriginal:    c.RutaCVOriginal,
				RutaPerfilPDF:     c.RutaPerfilPDF,
				Adres:             c.ResultadoAdres,
				Runt:              c.ResultadoRunt,
				Simit:             c.ResultadoSimit,
				Procuraduria:      c.ResultadoProcuraduria,
				SarlaftONU:        c.ResultadoSarlaft,
				Ofac:              c.ResultadoOfac,
				FechaCalificacion: item.evaluadoEn,
			},
			EvaluacionIA: ev,
		})
	}
	return salida, nil
}
