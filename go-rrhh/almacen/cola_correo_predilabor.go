package almacen

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

// ErrColaCorreoPendiente indica que falta la tabla cola_correo_predilabor (migración 041).
var ErrColaCorreoPendiente = errors.New("falta aplicar la migración 041_cola_correo_predilabor.sql en la base de datos")

func traducirColaCorreo(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1146 && strings.Contains(me.Message, "cola_correo_predilabor") {
		return ErrColaCorreoPendiente
	}
	return err
}

// TrabajoCorreo es un correo reclamado por el proceso de envío.
type TrabajoCorreo struct {
	PostulacionID string
	Intentos      int
	CreadoEn      time.Time
	Reclamo       string // solo quien la tiene puede cerrar el trabajo
}

// EstadoCorreo es lo que se muestra de una persona; Estado "sin_cola" si no tiene fila.
type EstadoCorreo struct {
	Estado    string
	Intentos  int
	EnviadoEn *time.Time
	Error     string
}

const huerfanoCorreo = 30 * time.Minute

// EncolarCorreo agrega a la persona como pendiente; si ya tiene fila (en cualquier estado) no hace nada.
func (a *Almacen) EncolarCorreo(ctx context.Context, postulacionID string) error {
	b, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	_, err = a.db.ExecContext(ctx,
		`INSERT IGNORE INTO cola_correo_predilabor (postulacion_id, estado, proximo_intento_en, creado_en, actualizado_en)
		 VALUES (?, 'pendiente', ?, ?, ?)`, b, ahora, ahora, ahora)
	return traducirColaCorreo(err)
}

// EncolarCorreosFaltantes encola a quien quedó admisible='si' desde que se activó la cola (migración 041) y no tiene
// fila. Lo anterior a la activación no se toca: esos correos ya salieron por el envío directo o a mano.
func (a *Almacen) EncolarCorreosFaltantes(ctx context.Context) (int, error) {
	ahora := time.Now().UTC()
	r, err := a.db.ExecContext(ctx,
		`INSERT IGNORE INTO cola_correo_predilabor (postulacion_id, estado, proximo_intento_en, creado_en, actualizado_en)
		 SELECT e.postulacion_id, 'pendiente', ?, ?, ? FROM estudios_seguridad e
		 JOIN schema_migraciones m ON m.version = 41
		 LEFT JOIN cola_correo_predilabor c ON c.postulacion_id = e.postulacion_id
		 WHERE e.admisible = 'si' AND e.actualizado_en >= m.aplicada_en AND c.postulacion_id IS NULL`,
		ahora, ahora, ahora)
	if err != nil {
		return 0, traducirColaCorreo(err)
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}

// ReclamarCorreos devuelve hasta 'limite' pendientes cuyo turno llegó y los marca 'enviando' con una marca única: el
// UPDATE es el candado atómico. Los 'enviando' de más de 30 min (proceso que murió) vuelven a pendientes.
func (a *Almacen) ReclamarCorreos(ctx context.Context, limite int) ([]TrabajoCorreo, error) {
	ahora := time.Now().UTC()
	if _, err := a.db.ExecContext(ctx,
		`UPDATE cola_correo_predilabor SET estado = 'pendiente', actualizado_en = ?
		 WHERE estado = 'enviando' AND actualizado_en < ?`, ahora, ahora.Add(-huerfanoCorreo)); err != nil {
		return nil, traducirColaCorreo(err)
	}
	marca := uuid.NewString()
	r, err := a.db.ExecContext(ctx,
		`UPDATE cola_correo_predilabor SET estado = 'enviando', reclamo = ?, actualizado_en = ?
		 WHERE estado = 'pendiente' AND proximo_intento_en <= ? ORDER BY proximo_intento_en LIMIT ?`,
		marca, ahora, ahora, limite)
	if err != nil {
		return nil, traducirColaCorreo(err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil, nil
	}
	var res []TrabajoCorreo
	err = a.leer(ctx, `SELECT postulacion_id, intentos, creado_en FROM cola_correo_predilabor WHERE estado = 'enviando' AND reclamo = ?`,
		[]any{marca}, func(f *sql.Rows) error {
			var id []byte
			t := TrabajoCorreo{Reclamo: marca}
			if err := f.Scan(&id, &t.Intentos, &t.CreadoEn); err != nil {
				return err
			}
			t.PostulacionID = idTexto(id)
			res = append(res, t)
			return nil
		})
	return res, traducirColaCorreo(err)
}

// cerrarCorreo actualiza la fila solo si sigue 'enviando' con la marca de quien la reclamó.
func (a *Almacen) cerrarCorreo(ctx context.Context, t TrabajoCorreo, set string, args ...any) error {
	b, err := idBytes(t.PostulacionID)
	if err != nil {
		return err
	}
	args = append(args, time.Now().UTC(), b, t.Reclamo)
	_, err = a.db.ExecContext(ctx, `UPDATE cola_correo_predilabor SET `+set+`, actualizado_en = ? WHERE postulacion_id = ? AND estado = 'enviando' AND reclamo = ?`, args...)
	return traducirColaCorreo(err)
}

// ConfirmarCorreo marca la fila como enviada.
func (a *Almacen) ConfirmarCorreo(ctx context.Context, t TrabajoCorreo) error {
	return a.cerrarCorreo(ctx, t, `estado = 'enviado', enviado_en = UTC_TIMESTAMP(3), ultimo_error = '', reclamo = ''`)
}

// ReprogramarCorreo devuelve la fila a pendiente para reintentar desde 'proximo'.
func (a *Almacen) ReprogramarCorreo(ctx context.Context, t TrabajoCorreo, intentos int, proximo time.Time, motivo string) error {
	return a.cerrarCorreo(ctx, t, `estado = 'pendiente', intentos = ?, proximo_intento_en = ?, ultimo_error = ?, reclamo = ''`, intentos, proximo.UTC(), motivo)
}

// FallarCorreo deja la fila en 'fallido' (sin más reintentos automáticos).
func (a *Almacen) FallarCorreo(ctx context.Context, t TrabajoCorreo, intentos int, motivo string) error {
	return a.cerrarCorreo(ctx, t, `estado = 'fallido', intentos = ?, ultimo_error = ?, reclamo = ''`, intentos, motivo)
}

// MarcarCorreoEnviado cierra lo pendiente o fallido de quien RRHH envió a mano, para que la cola no lo repita.
func (a *Almacen) MarcarCorreoEnviado(ctx context.Context, postulacionID string) error {
	b, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx,
		`UPDATE cola_correo_predilabor SET estado = 'enviado', enviado_en = UTC_TIMESTAMP(3), ultimo_error = '', actualizado_en = UTC_TIMESTAMP(3)
		 WHERE postulacion_id = ? AND estado IN ('pendiente', 'fallido')`, b)
	return traducirColaCorreo(err)
}

// EstadoDelCorreo lee el estado de la persona; sin fila devuelve Estado "sin_cola".
func (a *Almacen) EstadoDelCorreo(ctx context.Context, postulacionID string) (EstadoCorreo, error) {
	b, err := idBytes(postulacionID)
	if err != nil {
		return EstadoCorreo{}, ErrPostulacionNoEncontrada
	}
	var e EstadoCorreo
	var enviado sql.NullTime
	err = a.db.QueryRowContext(ctx,
		`SELECT estado, intentos, enviado_en, ultimo_error FROM cola_correo_predilabor WHERE postulacion_id = ?`, b).
		Scan(&e.Estado, &e.Intentos, &enviado, &e.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return EstadoCorreo{Estado: "sin_cola"}, nil
	}
	if err != nil {
		return EstadoCorreo{}, traducirColaCorreo(err)
	}
	if enviado.Valid {
		e.EnviadoEn = &enviado.Time
	}
	return e, nil
}

// ReintentarCorreo pasa un 'fallido' a 'pendiente' con un único intento disponible y reinicia la espera del PDF;
// false si no estaba fallido.
func (a *Almacen) ReintentarCorreo(ctx context.Context, postulacionID string) (bool, error) {
	b, err := idBytes(postulacionID)
	if err != nil {
		return false, ErrPostulacionNoEncontrada
	}
	ahora := time.Now().UTC()
	r, err := a.db.ExecContext(ctx,
		`UPDATE cola_correo_predilabor SET estado = 'pendiente', intentos = ?, proximo_intento_en = ?, creado_en = ?, actualizado_en = ?
		 WHERE postulacion_id = ? AND estado = 'fallido'`, MaxIntentosExamenes-1, ahora, ahora, ahora, b)
	if err != nil {
		return false, traducirColaCorreo(err)
	}
	n, _ := r.RowsAffected()
	return n == 1, nil
}
