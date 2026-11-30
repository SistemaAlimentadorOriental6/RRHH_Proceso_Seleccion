package almacen

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

// ErrColaExamenesPendiente indica que falta la tabla cola_notificacion_examenes (migración 037).
var ErrColaExamenesPendiente = errors.New("falta aplicar la migración 037_cola_notificacion_examenes.sql en la base de datos")

func traducirColaExamenes(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1146 {
		return ErrColaExamenesPendiente
	}
	return err
}

// TrabajoExamenes es una notificación reclamada por un worker.
type TrabajoExamenes struct {
	PostulacionID string
	Intentos      int
	Reclamo       string // marca del reclamo: solo quien la tiene puede cerrar el trabajo
}

// EstadoColaExamenes es lo que se muestra de una persona; Estado "sin_cola" si no tiene fila.
type EstadoColaExamenes struct {
	Estado     string
	Intentos   int
	EnviadoEn  *time.Time
	Fecha      string
	Error      string
	ModoPrueba bool
}

// MaxIntentosExamenes son los envíos fallidos tras los que la fila queda en 'fallido'.
const MaxIntentosExamenes = 5

const huerfanoExamenes = 30 * time.Minute

// EncolarExamenes agrega a la persona como pendiente; si ya tiene fila (en cualquier estado) no hace nada.
func (a *Almacen) EncolarExamenes(ctx context.Context, postulacionID string) error {
	b, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	_, err = a.db.ExecContext(ctx,
		`INSERT IGNORE INTO cola_notificacion_examenes (postulacion_id, estado, proximo_intento_en, creado_en, actualizado_en)
		 VALUES (?, 'pendiente', ?, ?, ?)`, b, ahora, ahora, ahora)
	return traducirColaExamenes(err)
}

// CancelarExamenesPendiente borra la fila si aún está pendiente (el estudio pasó a 'no'); enviada o fallida no se toca.
func (a *Almacen) CancelarExamenesPendiente(ctx context.Context, postulacionID string) error {
	b, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx, `DELETE FROM cola_notificacion_examenes WHERE postulacion_id = ? AND estado = 'pendiente'`, b)
	return traducirColaExamenes(err)
}

// EncolarExamenesFaltantes encola a quien tenga el estudio admisible='si' guardado desde 'desde' y no tenga fila.
func (a *Almacen) EncolarExamenesFaltantes(ctx context.Context, desde time.Time) (int, error) {
	ahora := time.Now().UTC()
	r, err := a.db.ExecContext(ctx,
		`INSERT IGNORE INTO cola_notificacion_examenes (postulacion_id, estado, proximo_intento_en, creado_en, actualizado_en)
		 SELECT e.postulacion_id, 'pendiente', ?, ?, ? FROM estudios_seguridad e
		 LEFT JOIN cola_notificacion_examenes c ON c.postulacion_id = e.postulacion_id
		 WHERE e.admisible = 'si' AND e.actualizado_en >= ? AND c.postulacion_id IS NULL`,
		ahora, ahora, ahora, desde.UTC())
	if err != nil {
		return 0, traducirColaExamenes(err)
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}

// ReclamarExamenes devuelve hasta 'limite' pendientes cuyo turno llegó y los marca 'enviando' con una marca única:
// el UPDATE es el candado atómico, varios workers nunca reciben la misma fila. Los 'enviando' de más de 30 min vuelven a pendientes.
func (a *Almacen) ReclamarExamenes(ctx context.Context, limite int) ([]TrabajoExamenes, error) {
	ahora := time.Now().UTC()
	if _, err := a.db.ExecContext(ctx,
		`UPDATE cola_notificacion_examenes SET estado = 'pendiente', actualizado_en = ?
		 WHERE estado = 'enviando' AND actualizado_en < ?`, ahora, ahora.Add(-huerfanoExamenes)); err != nil {
		return nil, traducirColaExamenes(err)
	}
	marca := uuid.NewString()
	r, err := a.db.ExecContext(ctx,
		`UPDATE cola_notificacion_examenes SET estado = 'enviando', reclamo = ?, actualizado_en = ?
		 WHERE estado = 'pendiente' AND proximo_intento_en <= ? ORDER BY proximo_intento_en LIMIT ?`,
		marca, ahora, ahora, limite)
	if err != nil {
		return nil, traducirColaExamenes(err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil, nil
	}
	var res []TrabajoExamenes
	err = a.leer(ctx, `SELECT postulacion_id, intentos FROM cola_notificacion_examenes WHERE estado = 'enviando' AND reclamo = ?`,
		[]any{marca}, func(f *sql.Rows) error {
			var id []byte
			var t TrabajoExamenes
			if err := f.Scan(&id, &t.Intentos); err != nil {
				return err
			}
			t.PostulacionID, t.Reclamo = idTexto(id), marca
			res = append(res, t)
			return nil
		})
	return res, traducirColaExamenes(err)
}

// cerrarExamenes actualiza la fila solo si sigue 'enviando' con la marca de quien la reclamó: un worker lento
// no pisa una fila que ya reclamó otro.
func (a *Almacen) cerrarExamenes(ctx context.Context, t TrabajoExamenes, set string, args ...any) error {
	b, err := idBytes(t.PostulacionID)
	if err != nil {
		return err
	}
	args = append(args, time.Now().UTC(), b, t.Reclamo)
	_, err = a.db.ExecContext(ctx, `UPDATE cola_notificacion_examenes SET `+set+`, actualizado_en = ? WHERE postulacion_id = ? AND estado = 'enviando' AND reclamo = ?`, args...)
	return traducirColaExamenes(err)
}

// ConfirmarExamenes marca la fila como enviada.
func (a *Almacen) ConfirmarExamenes(ctx context.Context, t TrabajoExamenes, fecha string, modoPrueba bool) error {
	return a.cerrarExamenes(ctx, t, `estado = 'enviado', enviado_en = UTC_TIMESTAMP(3), fecha_examenes = ?, modo_prueba = ?, ultimo_error = '', reclamo = ''`, fecha, modoPrueba)
}

// ReprogramarExamenes devuelve la fila a pendiente para reintentar desde 'proximo'.
func (a *Almacen) ReprogramarExamenes(ctx context.Context, t TrabajoExamenes, intentos int, proximo time.Time, motivo string) error {
	return a.cerrarExamenes(ctx, t, `estado = 'pendiente', intentos = ?, proximo_intento_en = ?, ultimo_error = ?, reclamo = ''`, intentos, proximo.UTC(), motivo)
}

// FallarExamenes deja la fila en 'fallido' (sin más reintentos automáticos).
func (a *Almacen) FallarExamenes(ctx context.Context, t TrabajoExamenes, intentos int, motivo string) error {
	return a.cerrarExamenes(ctx, t, `estado = 'fallido', intentos = ?, ultimo_error = ?, reclamo = ''`, intentos, motivo)
}

// EstadoExamenes lee el estado de la persona; sin fila devuelve Estado "sin_cola".
func (a *Almacen) EstadoExamenes(ctx context.Context, postulacionID string) (EstadoColaExamenes, error) {
	b, err := idBytes(postulacionID)
	if err != nil {
		return EstadoColaExamenes{}, ErrPostulacionNoEncontrada
	}
	var e EstadoColaExamenes
	var enviado sql.NullTime
	err = a.db.QueryRowContext(ctx,
		`SELECT estado, intentos, enviado_en, fecha_examenes, ultimo_error, modo_prueba FROM cola_notificacion_examenes WHERE postulacion_id = ?`, b).
		Scan(&e.Estado, &e.Intentos, &enviado, &e.Fecha, &e.Error, &e.ModoPrueba)
	if errors.Is(err, sql.ErrNoRows) {
		return EstadoColaExamenes{Estado: "sin_cola"}, nil
	}
	if err != nil {
		return EstadoColaExamenes{}, traducirColaExamenes(err)
	}
	if enviado.Valid {
		e.EnviadoEn = &enviado.Time
	}
	return e, nil
}

// ReintentarExamenes pasa un 'fallido' a 'pendiente' con un único intento disponible (no reinicia el conteo);
// false si no estaba fallido.
func (a *Almacen) ReintentarExamenes(ctx context.Context, postulacionID string) (bool, error) {
	b, err := idBytes(postulacionID)
	if err != nil {
		return false, ErrPostulacionNoEncontrada
	}
	ahora := time.Now().UTC()
	r, err := a.db.ExecContext(ctx,
		`UPDATE cola_notificacion_examenes SET estado = 'pendiente', intentos = ?, proximo_intento_en = ?, actualizado_en = ?
		 WHERE postulacion_id = ? AND estado = 'fallido'`, MaxIntentosExamenes-1, ahora, ahora, b)
	if err != nil {
		return false, traducirColaExamenes(err)
	}
	n, _ := r.RowsAffected()
	return n == 1, nil
}
