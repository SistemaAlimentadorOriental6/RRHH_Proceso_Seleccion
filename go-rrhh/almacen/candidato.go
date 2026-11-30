package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go-rrhh/modelos"
)

// GuardarCandidato guarda al candidato tal como quedó al terminar su análisis: persona,
// postulación, perfil, archivos, una fila por cada validación consultada y su evaluación de
// idoneidad con los motivos. Todo en una sola transacción: o queda completo o no queda nada.
func (a *Almacen) GuardarCandidato(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato) error {
	_, err := a.guardar(ctx, oferta, c, time.Now().UTC(), false)
	return err
}

// ImportarCandidato guarda un candidato leído de los JSON que ya existían. Devuelve true si
// escribió algo. Si su postulación ya está completa en la base no hace nada (así importar dos veces
// no duplica el historial). momento es la fecha que se registra como de la consulta (la del archivo
// de origen).
func (a *Almacen) ImportarCandidato(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato, momento time.Time) (bool, error) {
	return a.guardar(ctx, oferta, c, momento.UTC(), true)
}

// identidad devuelve la clave con la que se reconoce a la persona y su cédula. Sin cédula válida
// se usa la URL de su ficha de Computrabajo.
//
// shortcut: la persona sin cédula queda provisional bajo la URL; si luego se lee su cédula se crea
// otra persona y la provisional queda huérfana. Consolidarlas cuando haya datos reales de ese caso.
func identidad(c *modelos.Candidato) (clave, cedula string) {
	cedula = soloDigitos(c.Cedula)
	if len(cedula) >= 6 {
		return "cc:" + cedula, cedula
	}
	if u := strings.TrimSpace(c.URLDetalle); u != "" {
		return "url:" + u, ""
	}
	return "", ""
}

// anotarOmisionTx deja la ficha repetida en la postulación de referencia. Si esa ficha ya tenía otra
// postulación sin dictamen, es esa la que queda omitida (con sus enlaces revocados) y no se reapunta.
func (a *Almacen) anotarOmisionTx(ctx context.Context, tx *sql.Tx, referencia, ofertaID []byte, urlDetalle, origen string, omision sql.NullString, momento time.Time) error {
	propia, _, ok, err := resolverPostulacionPorFichaTx(ctx, tx, ofertaID, urlDetalle)
	if err != nil {
		return err
	}
	if !ok || string(propia) == string(referencia) {
		return a.registrarFichaTx(ctx, tx, referencia, ofertaID, urlDetalle, origen, momento, false)
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE postulaciones SET etapa_actual = ?, omision = ?, verificacion_pendiente = 0, error_proceso = NULL,
		   tipo_error_proceso = NULL, proximo_reintento_en = NULL, actualizado_en = ? WHERE id = ? AND dictamen = 'pendiente'`,
		etapaOmitida, omision, momento, propia)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if err := exec(ctx, tx, `UPDATE evaluaciones_idoneidad SET vigente = 0 WHERE postulacion_id = ? AND vigente = 1`, propia); err != nil {
		return err
	}
	return exec(ctx, tx,
		`UPDATE solicitudes_datos SET estado = 'revocada', actualizada_en = ?
		  WHERE postulacion_id = ? AND estado IN ('pendiente_envio','enviada','abierta')`, momento, propia)
}

// etapaOmitida marca la aparición que no se validó porque la cédula ya estaba registrada.
const etapaOmitida = "omitido_previa"

// estadoPostulacion resume dónde quedó el candidato.
func estadoPostulacion(c *modelos.Candidato) (etapa, dictamen string, pendiente bool) {
	ev := c.EvaluacionIdoneidad
	switch {
	case c.Omision != nil:
		return etapaOmitida, "pendiente", false
	case c.TipoErrorProceso == modelos.TipoErrorDatosRevision && c.EstadoProceso == "":
		return modelos.EstadoIdentidadEnRevision, "pendiente", true
	case modelos.EnPausa(c.EstadoProceso):
		// En pausa por un dato que falta: no es un rechazo ni un error, sigue pendiente.
		return c.EstadoProceso, "pendiente", true
	case ev == nil:
		return "perfil", "pendiente", true
	case ev.VerificacionPendiente:
		return "pendiente", "pendiente", true
	case ev.DescarteTemprano:
		etapa = "descartado_temprano"
	default:
		etapa = "completado"
	}
	if ev.EsApto {
		return etapa, "apto", false
	}
	return etapa, "no_apto", false
}

// triEstado guarda una regla como sin evaluar (NULL) si no llegó a comprobarse.
func triEstado(cumple bool, detalle string) sql.NullBool {
	if noVerificado(detalle) {
		return sql.NullBool{}
	}
	return nullBool(cumple)
}

// tipoMotivo clasifica un motivo de descarte comparándolo con los detalles de cada regla, que son
// de donde salió el texto; no se adivina por palabras.
func tipoMotivo(motivo string, ev *modelos.EvaluacionIdoneidad) string {
	switch {
	case strings.HasPrefix(motivo, "Verificación pendiente"):
		return "pendiente"
	case strings.HasPrefix(motivo, "Género"):
		return "genero"
	case strings.HasPrefix(motivo, "Cédula"):
		return "cedula"
	case strings.HasPrefix(motivo, "Edad"):
		return "edad"
	case strings.HasPrefix(motivo, "Reintegro"):
		return "reintegro"
	case strings.HasPrefix(motivo, "Incidente"):
		return "incidente"
	case motivo == ev.DetalleEPS:
		return "eps"
	case motivo == ev.DetalleRunt:
		return "runt"
	case motivo == ev.DetalleSimit:
		return "simit"
	}
	// Texto no reconocido: se atribuye a la primera regla que no se cumple.
	switch {
	case !ev.CumpleGenero:
		return "genero"
	case !ev.CumpleEPS:
		return "eps"
	case !ev.CumpleRunt:
		return "runt"
	case !ev.CumpleSimit:
		return "simit"
	}
	return "pendiente"
}

// vincularFichaConPersona mueve a persona la postulación de esa ficha si estaba guardada bajo otra
// persona y persona todavía no tiene postulación en la vacante. La persona anterior se borra si
// queda sin postulaciones.
func (a *Almacen) vincularFichaConPersona(ctx context.Context, tx *sql.Tx, ofertaID []byte, urlDetalle string, persona []byte) error {
	postulacion, personaVieja, ok, err := resolverPostulacionPorFichaTx(ctx, tx, ofertaID, urlDetalle)
	if err != nil || !ok || string(personaVieja) == string(persona) {
		return err
	}
	var yaTiene int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM postulaciones WHERE persona_id = ? AND oferta_id = ?`, persona, ofertaID).Scan(&yaTiene); err != nil {
		return err
	}
	if yaTiene > 0 {
		return nil // dos postulaciones distintas de la misma persona en la vacante: no se mezclan solas
	}
	if err := exec(ctx, tx, `UPDATE postulaciones SET persona_id = ? WHERE id = ?`, persona, postulacion); err != nil {
		return err
	}
	if err := exec(ctx, tx,
		`DELETE FROM personas WHERE id = ? AND NOT EXISTS (SELECT 1 FROM postulaciones po WHERE po.persona_id = ?)`,
		personaVieja, personaVieja); err != nil {
		return err
	}
	return historialTx(ctx, tx, postulacion, "persona.vinculada", map[string]any{"detalle": "la ficha pasó a la persona con cédula"})
}

func (a *Almacen) guardar(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato, momento time.Time, soloNueva bool) (bool, error) {
	clave, cedula := identidad(c)
	if clave == "" {
		return false, errors.New("el candidato no tiene cédula ni URL de ficha: no se puede identificar")
	}
	ofertaID, err := a.asegurarOferta(ctx, oferta)
	if err != nil {
		return false, err
	}
	hmacPersona := a.claves.Pseudonimo(clave)

	// Una importación no repite lo que ya está en la base, salvo que sus validaciones se guardaron
	// antes de existir la columna datos: esas no se pueden devolver tal cual y se vuelven a guardar.
	mejorarLegado := false
	if soloNueva {
		var existe, sinDatos int
		err := a.db.QueryRowContext(ctx,
			`SELECT COUNT(DISTINCT po.id), COUNT(v.id)
			   FROM postulaciones po JOIN personas pe ON pe.id = po.persona_id
			   LEFT JOIN validaciones v ON v.postulacion_id = po.id AND v.datos IS NULL
			  WHERE pe.cedula_hmac = ? AND po.oferta_id = ?`, hmacPersona, ofertaID).Scan(&existe, &sinDatos)
		if err != nil {
			return false, err
		}
		if existe > 0 && sinDatos == 0 {
			return false, nil
		}
		mejorarLegado = existe > 0
	}

	cifrada, err := a.claves.Cifrar(cedula)
	if err != nil {
		return false, err
	}
	personaID, err := nuevoID()
	if err != nil {
		return false, err
	}
	postulacionID, err := nuevoID()
	if err != nil {
		return false, err
	}
	archivos := a.prepararArchivos(c)
	vals := a.validaciones(c, momento)
	validacionIDs := make([][]byte, len(vals))
	for i := range vals {
		if validacionIDs[i], err = nuevoID(); err != nil {
			return false, err
		}
	}
	ev := c.EvaluacionIdoneidad
	var evaluacionID []byte
	if ev != nil {
		if evaluacionID, err = nuevoID(); err != nil {
			return false, err
		}
	}
	etapa, dictamen, pendiente := estadoPostulacion(c)
	var clasificacion sql.NullString // reclutado_p1, semillero o descartado; NULL sin dictamen
	semillero := sql.NullString{}
	if ev != nil && ev.Clasificacion != "" {
		clasificacion = sql.NullString{String: ev.Clasificacion, Valid: true}
		semillero = sql.NullString{String: jsonLista(ev.Semillero), Valid: true}
	}

	var omision sql.NullString
	if c.Omision != nil {
		b, err := json.Marshal(c.Omision)
		if err != nil {
			return false, err
		}
		omision = sql.NullString{String: string(b), Valid: true}
	}

	creada, intacta := false, false
	var postulacionFinal, personaFinal []byte
	var tipoErrFinal string
	var reintentosFinal int
	var proximoFinal *time.Time
	origenOferta := origenDeOferta(ClaveOferta(oferta.ID, a.slug(oferta.Titulo)))
	err = a.enTx(ctx, func(tx *sql.Tx) error {
		creada, intacta = false, false

		// 1. Persona (única por cédula) y postulación (única por persona y vacante).
		if err := exec(ctx, tx,
			`INSERT INTO personas (id, cedula_hmac, cedula_cifrada, creado_en, actualizado_en) VALUES (?,?,?,?,?)
			 ON DUPLICATE KEY UPDATE actualizado_en = VALUES(actualizado_en)`,
			personaID, hmacPersona, cifrada, momento, momento); err != nil {
			return err
		}
		var persona []byte
		if err := tx.QueryRowContext(ctx, `SELECT id FROM personas WHERE cedula_hmac = ?`, hmacPersona).Scan(&persona); err != nil {
			return err
		}
		personaFinal = persona

		// Si esta misma ficha ya estaba guardada bajo otra persona (la provisional de cuando no se
		// conocía la cédula) esa postulación pasa a la persona con cédula, en vez de duplicarla.
		if cedula != "" && c.URLDetalle != "" {
			if err := a.vincularFichaConPersona(ctx, tx, ofertaID, c.URLDetalle, persona); err != nil {
				return err
			}
		}

		postulacion := postulacionID
		var reintentosActuales int
		err := tx.QueryRowContext(ctx, `SELECT id, reintentos_tecnicos FROM postulaciones WHERE persona_id = ? AND oferta_id = ?`,
			persona, ofertaID).Scan(&postulacion, &reintentosActuales)
		if err == nil && (c.Omision != nil || dictamen == "pendiente") {
			var guardado string
			if err := tx.QueryRowContext(ctx, `SELECT dictamen FROM postulaciones WHERE id = ?`, postulacion).Scan(&guardado); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			cerrado := guardado == "apto" || guardado == "no_apto"
			// Ni una omisión ni un resultado a medias pisan un dictamen; tampoco se omite a la propia
			// postulación de referencia.
			if c.Omision == nil && cerrado {
				intacta = true
				return historialTx(ctx, tx, postulacion, "dictamen.conservado", map[string]any{"motivo": c.ErrorProceso})
			}
			if c.Omision != nil && (cerrado || c.Omision.PostulacionID == idTexto(postulacion)) {
				intacta = true
				if err := a.anotarOmisionTx(ctx, tx, postulacion, ofertaID, c.URLDetalle, origenOferta, omision, momento); err != nil {
					return err
				}
				return historialTx(ctx, tx, postulacion, "cedula.omitida", map[string]any{"motivo": c.Omision.Motivo})
			}
		}
		tipoErr, reintentos, proximo := calcularEstadoReintento(c, reintentosActuales, momento)
		tipoErrFinal = tipoErr.String
		reintentosFinal = reintentos
		if proximo.Valid {
			t := proximo.Time
			proximoFinal = &t
		} else {
			proximoFinal = nil
		}
		switch {
		case err == nil:
			if err := exec(ctx, tx,
				`UPDATE postulaciones SET etapa_actual = ?, dictamen = ?, clasificacion = ?, activa = 1, verificacion_pendiente = ?,
				   error_proceso = ?, tipo_error_proceso = ?, reintentos_tecnicos = ?, proximo_reintento_en = ?,
				   omision = ?, ausencias_consecutivas = 0, actualizado_en = ? WHERE id = ?`,
				etapa, dictamen, clasificacion, pendiente, texto(c.ErrorProceso, 255),
				tipoErr, reintentos, proximo, omision, momento, postulacion); err != nil {
				return err
			}
			if mejorarLegado {
				if err := exec(ctx, tx, `DELETE FROM validaciones WHERE postulacion_id = ? AND datos IS NULL`, postulacion); err != nil {
					return err
				}
			}
		case errors.Is(err, sql.ErrNoRows):
			creada = true
			if err := exec(ctx, tx,
				`INSERT INTO postulaciones (id, persona_id, oferta_id, trabajo_id, etapa_actual, dictamen, clasificacion, activa,
				   verificacion_pendiente, error_proceso, tipo_error_proceso, reintentos_tecnicos, proximo_reintento_en,
				   omision, ausencias_consecutivas, creado_en, actualizado_en)
				 VALUES (?,?,?,NULL,?,?,?,1,?,?,?,?,?,?,0,?,?)`,
				postulacion, persona, ofertaID, etapa, dictamen, clasificacion, pendiente,
				texto(c.ErrorProceso, 255), tipoErr, reintentos, proximo, omision, momento, momento); err != nil {
				return err
			}
		default:
			return err
		}
		postulacionFinal = postulacion

		// Si el candidato salió de la pausa por otra vía (se halló su cédula, o se reprocesó) el
		// enlace que se le mandó ya no debe servir.
		if !modelos.EnPausa(etapa) {
			res, err := tx.ExecContext(ctx,
				`UPDATE solicitudes_datos SET estado = 'revocada', actualizada_en = ?
				  WHERE postulacion_id = ? AND estado IN ('pendiente_envio','enviada','abierta')`, momento, postulacion)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				if err := historialTx(ctx, tx, postulacion, "solicitud.revocada", map[string]any{"motivo": "el análisis siguió por otra vía"}); err != nil {
					return err
				}
			}
		}

		// 2. Perfil: conserva url_detalle principal si ya existía; las variantes quedan en postulacion_fichas.
		if err := exec(ctx, tx,
			`INSERT INTO perfiles (postulacion_id, indice, nombre, slug_persona, genero_inferido, edad, url_detalle, url_cv, url_foto, leido_en)
			 VALUES (?,?,?,?,?,?,?,?,?,?)
			 ON DUPLICATE KEY UPDATE indice = VALUES(indice), nombre = VALUES(nombre), slug_persona = VALUES(slug_persona),
			   genero_inferido = VALUES(genero_inferido), edad = COALESCE(VALUES(edad), edad),
			   url_detalle = COALESCE(NULLIF(url_detalle, ''), VALUES(url_detalle)),
			   url_cv = VALUES(url_cv), url_foto = VALUES(url_foto), leido_en = VALUES(leido_en)`,
			postulacion, c.Indice, texto(c.Nombre, 200), texto(a.slugPersona(c.Nombre), 200), texto(c.Genero, 30),
			edadParaGuardar(c.Edad), texto(c.URLDetalle, 500), texto(c.URLDescargaCV, 500), texto(c.URLFoto, 500), momento); err != nil {
			return err
		}
		if err := a.registrarFichaTx(ctx, tx, postulacion, ofertaID, c.URLDetalle, origenOferta, momento, true); err != nil {
			return err
		}

		// 3. Archivos: UPSERT por rol lógico para preservar capturas previas en BD cuando no haya nuevas en disco.
		textoID, err := sincronizarArchivosTx(ctx, tx, postulacion, archivos, momento)
		if err != nil {
			return err
		}
		if textoID != nil {
			if err := exec(ctx, tx, `UPDATE perfiles SET texto_perfil_archivo_id = ? WHERE postulacion_id = ?`, textoID, postulacion); err != nil {
				return err
			}
		}

		// 4. Validaciones: se agregan al historial (incluyendo origen_reuso_id cuando vino de otra vacante).
		for i, v := range vals {
			var origenReuso []byte
			if idOrig := c.OrigenReusoValidaciones[v.fuente]; idOrig != "" {
				if b, errParse := idBytes(idOrig); errParse == nil {
					origenReuso = b
				}
			}
			if err := exec(ctx, tx,
				`INSERT INTO validaciones (id, postulacion_id, fuente_codigo, trabajo_id, origen_reuso_id, resultado, codigo_estado, detalle,
				   datos, intentos, duracion_ms, consultado_en)
				 VALUES (?,?,?,NULL,?,?,?,?,?,1,NULL,?)`,
				validacionIDs[i], postulacion, v.fuente, origenReuso, v.resultado, texto(v.codigo, 60), texto(v.detalle, 16000),
				sql.NullString{String: v.datos, Valid: v.datos != ""}, momento); err != nil {
				return err
			}
			if v.insertar == nil { // fuente sin tabla de detalle: el JSON de la validación basta
				continue
			}
			if err := v.insertar(ctx, tx, validacionIDs[i]); err != nil {
				return err
			}
		}

		// Quien queda omitido no conserva como vigente la evaluación a medias que tuviera.
		if c.Omision != nil {
			if err := exec(ctx, tx, `UPDATE evaluaciones_idoneidad SET vigente = 0 WHERE postulacion_id = ? AND vigente = 1`, postulacion); err != nil {
				return err
			}
		}

		// 5. Evaluación de idoneidad: la nueva pasa a ser la vigente y la anterior queda en el historial.
		if ev != nil {
			reglaID, err := a.reglaDeVersion(ctx, tx, ev.ReglaVersion)
			if err != nil {
				return err
			}
			if err := exec(ctx, tx, `UPDATE evaluaciones_idoneidad SET vigente = 0 WHERE postulacion_id = ? AND vigente = 1`, postulacion); err != nil {
				return err
			}
			if err := exec(ctx, tx,
				`INSERT INTO evaluaciones_idoneidad (id, postulacion_id, regla_version_id, trabajo_id, es_apto, genero, cumple_genero,
				   cumple_eps, cumple_runt, cumple_simit, detalle_eps, detalle_runt, detalle_simit,
				   descarte_temprano, verificacion_pendiente, vigente, evaluado_en, clasificacion, semillero)
				 VALUES (?,?,?,NULL,?,?,?,?,?,?,?,?,?,?,?,1,?,?,?)`,
				evaluacionID, postulacion, reglaID, ev.EsApto, texto(ev.Genero, 30), nullBool(ev.CumpleGenero),
				triEstado(ev.CumpleEPS, ev.DetalleEPS), triEstado(ev.CumpleRunt, ev.DetalleRunt),
				triEstado(ev.CumpleSimit, ev.DetalleSimit),
				texto(ev.DetalleEPS, 16000), texto(ev.DetalleRunt, 16000), texto(ev.DetalleSimit, 16000),
				ev.DescarteTemprano, ev.VerificacionPendiente, momento, clasificacion, semillero); err != nil {
				return err
			}
			for _, m := range ev.MotivosDescarte {
				motivoID, err := nuevoID()
				if err != nil {
					return err
				}
				if err := exec(ctx, tx,
					`INSERT INTO postulacion_motivos (id, evaluacion_id, tipo, detalle) VALUES (?,?,?,?)`,
					motivoID, evaluacionID, tipoMotivo(m, ev), texto(m, 16000).String); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if intacta {
		// c se queda sin postulacion_id: no debe suplantar a la original en las pantallas.
		return false, nil
	}
	a.subirArchivos(ctx, cedula, postulacionFinal, archivos)
	c.PostulacionID = idTexto(postulacionFinal)
	c.PersonaID = idTexto(personaFinal)
	c.OfertaID = ClaveOferta(oferta.ID, a.slug(oferta.Titulo))
	c.OfertaTitulo = oferta.Titulo
	c.Origen = origenOferta
	c.IdentidadEstable = "post:" + c.PostulacionID
	c.SlugUnico = construirSlugUnico(c.PostulacionID, a.slugPersona(c.Nombre))
	c.TipoErrorProceso = tipoErrFinal
	c.ReintentosTecnicos = reintentosFinal
	c.ProximoReintentoEn = proximoFinal
	return creada || mejorarLegado, nil
}
