package almacen

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go-rrhh/modelos"
)

const tipoAnalisisVacante = "analisis_vacante"

// RecuperarTrabajosAnalisisInterrumpidos marca como error los jobs de análisis que quedaron en curso
// tras un cierre o reinicio del servidor, evitando que bloqueen nuevos análisis con 409.
func (a *Almacen) RecuperarTrabajosAnalisisInterrumpidos(ctx context.Context) (int, error) {
	ahora := time.Now().UTC()
	res, err := a.db.ExecContext(ctx,
		`UPDATE trabajos
		    SET estado = 'error',
		        error = COALESCE(NULLIF(error, ''), 'el servidor se reinició antes de terminar el análisis'),
		        terminado_en = ?,
		        actualizado_en = ?
		  WHERE tipo = ? AND estado IN ('pendiente', 'en_curso')`,
		ahora, ahora, tipoAnalisisVacante)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// CrearORecuperarTrabajoAnalisis crea un nuevo job de análisis o recupera uno activo de forma
// idempotente (por clave_idempotencia o por oferta en curso). Si existe otro análisis en curso
// para una oferta distinta, devuelve conflictoOtro sin crear fila nueva.
func (a *Almacen) CrearORecuperarTrabajoAnalisis(
	ctx context.Context,
	oferta modelos.OfertaLaboral,
	opcionesJSON, claveIdempotencia, solicitadoPor string,
) (trabajo modelos.TrabajoAnalisis, creado bool, conflictoOtro *modelos.TrabajoAnalisis, err error) {
	ofertaID, err := a.asegurarOferta(ctx, oferta)
	if err != nil {
		return modelos.TrabajoAnalisis{}, false, nil, err
	}
	claveIdem := strings.TrimSpace(claveIdempotencia)
	if strings.TrimSpace(opcionesJSON) == "" {
		opcionesJSON = "{}"
	}
	ahora := time.Now().UTC()
	nuevoTrabajoID, err := nuevoID()
	if err != nil {
		return modelos.TrabajoAnalisis{}, false, nil, err
	}

	err = a.enTx(ctx, func(tx *sql.Tx) error {
		creado = false
		conflictoOtro = nil

		if claveIdem != "" {
			t, ok, errQ := leerTrabajoPorCondicion(ctx, tx, `t.tipo = ? AND t.clave_idempotencia = ?`, tipoAnalisisVacante, claveIdem)
			if errQ != nil {
				return errQ
			}
			if ok {
				trabajo = t
				return nil
			}
		}

		activo, hayActivo, errQ := leerTrabajoPorCondicion(ctx, tx, `t.tipo = ? AND t.estado IN ('pendiente', 'en_curso') ORDER BY t.creado_en DESC LIMIT 1`, tipoAnalisisVacante)
		if errQ != nil {
			return errQ
		}
		if hayActivo {
			if activo.OfertaUUID == idTexto(ofertaID) {
				trabajo = activo
				return nil
			}
			conflictoOtro = &activo
			return nil
		}

		var claveCol sql.NullString
		if claveIdem != "" {
			claveCol = texto(claveIdem, 128)
		}
		if _, errExec := tx.ExecContext(ctx,
			`INSERT INTO trabajos
			   (id, tipo, oferta_id, regla_version_id, opciones, clave_idempotencia, estado, cancelar, intentos,
			    solicitado_por, creado_en, iniciado_en, actualizado_en)
			 VALUES (?,?,?,?,?,?, 'en_curso', 0, 1, ?, ?, ?, ?)`,
			nuevoTrabajoID, tipoAnalisisVacante, ofertaID, a.reglaVigente(), opcionesJSON, claveCol,
			texto(solicitadoPor, 120), ahora, ahora, ahora); errExec != nil {
			return errExec
		}
		creado = true
		leido, _, errQ := leerTrabajoPorCondicion(ctx, tx, `t.id = ?`, nuevoTrabajoID)
		if errQ != nil {
			return errQ
		}
		trabajo = leido
		return nil
	})
	return trabajo, creado, conflictoOtro, err
}

// ActualizarProgresoTrabajoAnalisis guarda un snapshot incremental de conteos del job en curso.
func (a *Almacen) ActualizarProgresoTrabajoAnalisis(ctx context.Context, trabajoID, progresoJSON string) error {
	id, err := idBytes(trabajoID)
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx,
		`UPDATE trabajos SET progreso_resumen = ?, actualizado_en = ? WHERE id = ?`,
		texto(progresoJSON, 65000), time.Now().UTC(), id)
	return err
}

// ActualizarEstadoTrabajoAnalisis cierra o actualiza el estado final de un job de análisis.
func (a *Almacen) ActualizarEstadoTrabajoAnalisis(ctx context.Context, trabajoID, estado, resumenJSON, errMsg string) error {
	id, err := idBytes(trabajoID)
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	var terminado sql.NullTime
	if estado == "completado" || estado == "error" || estado == "cancelado" {
		terminado = sql.NullTime{Time: ahora, Valid: true}
	}
	var resumenCol sql.NullString
	if strings.TrimSpace(resumenJSON) != "" {
		resumenCol = sql.NullString{String: resumenJSON, Valid: true}
	}
	_, err = a.db.ExecContext(ctx,
		`UPDATE trabajos
		    SET estado = ?,
		        resumen = COALESCE(?, resumen),
		        progreso_resumen = COALESCE(?, progreso_resumen),
		        error = ?,
		        terminado_en = COALESCE(?, terminado_en),
		        actualizado_en = ?
		  WHERE id = ?`,
		estado, resumenCol, resumenCol, texto(errMsg, 500), terminado, ahora, id)
	return err
}

// ObtenerTrabajoAnalisis recupera un trabajo por su UUID.
func (a *Almacen) ObtenerTrabajoAnalisis(ctx context.Context, trabajoID string) (*modelos.TrabajoAnalisis, error) {
	id, err := idBytes(trabajoID)
	if err != nil {
		return nil, nil // no es un UUID: no hay trabajo guardado con ese id (p. ej. el job local del correo)
	}
	t, ok, err := leerTrabajoPorCondicion(ctx, a.db, `t.id = ? AND t.tipo = ?`, id, tipoAnalisisVacante)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return &t, nil
}

// ListarTrabajosAnalisis devuelve los trabajos de análisis recientes ordenados del más nuevo al más antiguo.
func (a *Almacen) ListarTrabajosAnalisis(ctx context.Context, estado string, limite int) ([]modelos.TrabajoAnalisis, error) {
	if limite <= 0 || limite > 100 {
		limite = 20
	}
	cond := `t.tipo = ?`
	args := []any{tipoAnalisisVacante}
	if strings.TrimSpace(estado) != "" {
		cond += ` AND t.estado = ?`
		args = append(args, strings.TrimSpace(estado))
	}
	args = append(args, limite)

	filas, err := a.db.QueryContext(ctx, selectTrabajosBase+` WHERE `+cond+` ORDER BY t.creado_en DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []modelos.TrabajoAnalisis
	for filas.Next() {
		t, err := escanearTrabajo(filas)
		if err != nil {
			return nil, err
		}
		salida = append(salida, t)
	}
	return salida, filas.Err()
}

// SolicitarCancelacionTrabajo marca cancelar = 1 en la tabla trabajos si el análisis sigue en curso.
func (a *Almacen) SolicitarCancelacionTrabajo(ctx context.Context, trabajoID string) (encontrado bool, yaTerminado bool, err error) {
	id, err := idBytes(trabajoID)
	if err != nil {
		return false, false, nil
	}
	err = a.enTx(ctx, func(tx *sql.Tx) error {
		var estado string
		e := tx.QueryRowContext(ctx, `SELECT estado FROM trabajos WHERE id = ? AND tipo = ?`, id, tipoAnalisisVacante).Scan(&estado)
		if errors.Is(e, sql.ErrNoRows) {
			encontrado = false
			return nil
		}
		if e != nil {
			return e
		}
		encontrado = true
		if estado != "pendiente" && estado != "en_curso" {
			yaTerminado = true
			return nil
		}
		return exec(ctx, tx, `UPDATE trabajos SET cancelar = 1, actualizado_en = ? WHERE id = ?`, time.Now().UTC(), id)
	})
	return encontrado, yaTerminado, err
}

// RegistrarEventoTrabajo persiste un evento SSE en eventos_trabajo y retorna su id autoincremental.
func (a *Almacen) RegistrarEventoTrabajo(ctx context.Context, trabajoID, tipo, datosJSON string) (int64, error) {
	id, err := idBytes(trabajoID)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(datosJSON) == "" {
		datosJSON = "{}"
	}
	res, err := a.db.ExecContext(ctx,
		`INSERT INTO eventos_trabajo (trabajo_id, tipo, datos, creado_en) VALUES (?,?,?,?)`,
		id, texto(tipo, 60).String, datosJSON, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// EventosTrabajoDesde devuelve eventos persistidos posteriores a desdeID para replay tras reconexión o reinicio.
func (a *Almacen) EventosTrabajoDesde(ctx context.Context, trabajoID string, desdeID int64, limite int) ([]modelos.EventoTrabajo, error) {
	id, err := idBytes(trabajoID)
	if err != nil {
		return nil, err
	}
	if limite <= 0 || limite > 5000 {
		limite = 1000
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT id, tipo, datos, creado_en
		   FROM eventos_trabajo
		  WHERE trabajo_id = ? AND id > ?
		  ORDER BY id ASC
		  LIMIT ?`, id, desdeID, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var salida []modelos.EventoTrabajo
	for filas.Next() {
		var ev modelos.EventoTrabajo
		var raw []byte
		if err := filas.Scan(&ev.ID, &ev.Tipo, &raw, &ev.CreadoEn); err != nil {
			return nil, err
		}
		ev.TrabajoID = trabajoID
		ev.Datos = raw
		salida = append(salida, ev)
	}
	return salida, filas.Err()
}

const selectTrabajosBase = `
	SELECT t.id, t.tipo, t.oferta_id, COALESCE(o.id_computrabajo, ''), COALESCE(o.titulo, ''),
	       t.estado, t.cancelar, t.intentos, COALESCE(CAST(t.opciones AS CHAR), '{}'),
	       COALESCE(t.clave_idempotencia, ''), COALESCE(CAST(t.resumen AS CHAR), ''),
	       COALESCE(CAST(t.progreso_resumen AS CHAR), ''), COALESCE(t.error, ''),
	       COALESCE(t.solicitado_por, ''), t.creado_en, t.iniciado_en, t.actualizado_en, t.terminado_en,
	       (SELECT COUNT(*) FROM eventos_trabajo et WHERE et.trabajo_id = t.id)
	  FROM trabajos t
	  LEFT JOIN ofertas o ON o.id = t.oferta_id`

type escanerTrabajo interface {
	Scan(dest ...any) error
}

func escanearTrabajo(s escanerTrabajo) (modelos.TrabajoAnalisis, error) {
	var id, ofertaID []byte
	var t modelos.TrabajoAnalisis
	var iniciado, terminado sql.NullTime
	if err := s.Scan(&id, &t.Tipo, &ofertaID, &t.OfertaID, &t.Titulo,
		&t.Estado, &t.Cancelar, &t.Intentos, &t.OpcionesJSON,
		&t.ClaveIdempotencia, &t.ResumenJSON, &t.ProgresoResumenJSON, &t.Error,
		&t.SolicitadoPor, &t.CreadoEn, &iniciado, &t.ActualizadoEn, &terminado,
		&t.TotalEventos); err != nil {
		return modelos.TrabajoAnalisis{}, err
	}
	t.ID = idTexto(id)
	t.OfertaUUID = idTexto(ofertaID)
	if iniciado.Valid {
		v := iniciado.Time
		t.IniciadoEn = &v
	}
	if terminado.Valid {
		v := terminado.Time
		t.TerminadoEn = &v
	}
	t.URLStream = "/api/v2/jobs/" + t.ID + "/eventos"
	return t, nil
}

func leerTrabajoPorCondicion(ctx context.Context, q consultor, cond string, args ...any) (modelos.TrabajoAnalisis, bool, error) {
	fila := q.QueryRowContext(ctx, selectTrabajosBase+` WHERE `+cond, args...)
	t, err := escanearTrabajo(fila)
	if errors.Is(err, sql.ErrNoRows) {
		return modelos.TrabajoAnalisis{}, false, nil
	}
	if err != nil {
		return modelos.TrabajoAnalisis{}, false, err
	}
	return t, true, nil
}
