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

// ErrColaNotificacionesPendiente indica que falta la tabla cola_notificaciones (migración 038).
var ErrColaNotificacionesPendiente = errors.New("falta aplicar la migración 038_cola_notificaciones.sql en la base de datos")

// Tipos de la cadena automática disparada por la validación SST.
const (
	NotifDocumentos = "solicitar_documentos"
	NotifFirma      = "firma_contrato"
)

// TiposNotificacion son los únicos tipos válidos, en el orden de la cadena.
var TiposNotificacion = []string{NotifDocumentos, NotifFirma}

// MaxIntentosNotificaciones son los envíos fallidos tras los que la fila queda en 'fallido'.
const MaxIntentosNotificaciones = 5

const huerfanoNotificaciones = 30 * time.Minute

// SeparacionFirma es el mínimo entre el envío de documentos y el de la firma, para que lleguen en orden.
const SeparacionFirma = time.Minute

func traducirColaNotificaciones(err error) error {
	var me *mysql.MySQLError
	// Solo la tabla de la cola: un 1146 de validaciones_sst o citaciones_contrato (migraciones 030/034) es otro problema.
	if errors.As(err, &me) && me.Number == 1146 && strings.Contains(me.Message, "cola_notificaciones") {
		return ErrColaNotificacionesPendiente
	}
	return err
}

// TrabajoNotificacion es una notificación reclamada por un worker.
type TrabajoNotificacion struct {
	PostulacionID string
	Tipo          string
	Intentos      int
	CreadoEn      time.Time
	Reclamo       string // solo quien la tiene puede cerrar el trabajo
}

// EstadoNotificacion es lo que se muestra de un tipo; Estado "sin_cola" si no tiene fila.
type EstadoNotificacion struct {
	Estado     string
	Intentos   int
	EnviadoEn  *time.Time
	Fecha      string
	Hora       string
	Error      string
	ModoPrueba bool
}

// EncolarNotificacion agrega la notificación como pendiente desde 'desde'. Si ya hay fila no hace nada, salvo que
// esté 'fallido' por 'cancelado' (la validación volvió a 'si'): entonces vuelve a pendiente con intentos en cero.
func (a *Almacen) EncolarNotificacion(ctx context.Context, postulacionID, tipo string, desde time.Time) error {
	b, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	// El orden importa: MySQL evalúa las asignaciones de izquierda a derecha, así que 'estado' va al final.
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO cola_notificaciones (postulacion_id, tipo, estado, proximo_intento_en, creado_en, actualizado_en)
		 VALUES (?, ?, 'pendiente', ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		   intentos = IF(estado = 'fallido' AND ultimo_error = 'cancelado', 0, intentos),
		   proximo_intento_en = IF(estado = 'fallido' AND ultimo_error = 'cancelado', VALUES(proximo_intento_en), proximo_intento_en),
		   actualizado_en = IF(estado = 'fallido' AND ultimo_error = 'cancelado', VALUES(actualizado_en), actualizado_en),
		   estado = IF(estado = 'fallido' AND ultimo_error = 'cancelado', 'pendiente', estado)`,
		b, tipo, desde.UTC(), ahora, ahora)
	return traducirColaNotificaciones(err)
}

// CancelarNotificacionesPendientes borra lo aún pendiente de la persona (la validación pasó a 'no'); lo enviado o fallido no se toca.
func (a *Almacen) CancelarNotificacionesPendientes(ctx context.Context, postulacionID string) error {
	b, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx, `DELETE FROM cola_notificaciones WHERE postulacion_id = ? AND estado = 'pendiente'`, b)
	return traducirColaNotificaciones(err)
}

// EncolarNotificacionesFaltantes encola documentos para quien tenga la validación SST 'si' guardada desde 'desde', no tenga
// fila y no haya sido citado ya a firma (citaciones_contrato: contactado a mano), y firma para quien tenga documentos
// enviados, SST aún 'si' y ninguna fila de firma (un minuto después del envío de documentos).
// shortcut: el llamador pasa una ventana de 24 h para que el despliegue no encole a todo el histórico; quien se perdió el
// encolado al guardar y pasó más de un día no se encola solo (usar el botón manual).
func (a *Almacen) EncolarNotificacionesFaltantes(ctx context.Context, desde time.Time) (int, error) {
	ahora := time.Now().UTC()
	r, err := a.db.ExecContext(ctx,
		`INSERT IGNORE INTO cola_notificaciones (postulacion_id, tipo, estado, proximo_intento_en, creado_en, actualizado_en)
		 SELECT v.postulacion_id, 'solicitar_documentos', 'pendiente', ?, ?, ? FROM validaciones_sst v
		 LEFT JOIN cola_notificaciones c ON c.postulacion_id = v.postulacion_id AND c.tipo = 'solicitar_documentos'
		 WHERE v.aceptado = 'si' AND v.actualizado_en >= ? AND c.postulacion_id IS NULL
		   AND NOT EXISTS (SELECT 1 FROM citaciones_contrato cc WHERE cc.postulacion_id = v.postulacion_id)`,
		ahora, ahora, ahora, desde.UTC())
	if err != nil {
		return 0, traducirColaNotificaciones(err)
	}
	n1, _ := r.RowsAffected()
	r, err = a.db.ExecContext(ctx,
		`INSERT IGNORE INTO cola_notificaciones (postulacion_id, tipo, estado, proximo_intento_en, creado_en, actualizado_en)
		 SELECT d.postulacion_id, 'firma_contrato', 'pendiente', DATE_ADD(d.enviado_en, INTERVAL 1 MINUTE), ?, ?
		 FROM cola_notificaciones d
		 JOIN validaciones_sst v ON v.postulacion_id = d.postulacion_id AND v.aceptado = 'si'
		 LEFT JOIN cola_notificaciones c ON c.postulacion_id = d.postulacion_id AND c.tipo = 'firma_contrato'
		 WHERE d.tipo = 'solicitar_documentos' AND d.estado = 'enviado' AND c.postulacion_id IS NULL`,
		ahora, ahora)
	if err != nil {
		return int(n1), traducirColaNotificaciones(err)
	}
	n2, _ := r.RowsAffected()
	return int(n1 + n2), nil
}

// ReclamarNotificaciones devuelve hasta 'limite' pendientes cuyo turno llegó y los marca 'enviando' con una marca única:
// el UPDATE es el candado atómico. Los 'enviando' de más de 30 min vuelven a pendientes.
func (a *Almacen) ReclamarNotificaciones(ctx context.Context, limite int) ([]TrabajoNotificacion, error) {
	ahora := time.Now().UTC()
	if _, err := a.db.ExecContext(ctx,
		`UPDATE cola_notificaciones SET estado = 'pendiente', actualizado_en = ?
		 WHERE estado = 'enviando' AND actualizado_en < ?`, ahora, ahora.Add(-huerfanoNotificaciones)); err != nil {
		return nil, traducirColaNotificaciones(err)
	}
	marca := uuid.NewString()
	r, err := a.db.ExecContext(ctx,
		`UPDATE cola_notificaciones SET estado = 'enviando', reclamo = ?, actualizado_en = ?
		 WHERE estado = 'pendiente' AND proximo_intento_en <= ? ORDER BY proximo_intento_en LIMIT ?`,
		marca, ahora, ahora, limite)
	if err != nil {
		return nil, traducirColaNotificaciones(err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil, nil
	}
	var res []TrabajoNotificacion
	err = a.leer(ctx, `SELECT postulacion_id, tipo, intentos, creado_en FROM cola_notificaciones WHERE estado = 'enviando' AND reclamo = ?`,
		[]any{marca}, func(f *sql.Rows) error {
			var id []byte
			var t TrabajoNotificacion
			if err := f.Scan(&id, &t.Tipo, &t.Intentos, &t.CreadoEn); err != nil {
				return err
			}
			t.PostulacionID, t.Reclamo = idTexto(id), marca
			res = append(res, t)
			return nil
		})
	return res, traducirColaNotificaciones(err)
}

// cerrarNotificacion actualiza la fila solo si sigue 'enviando' con la marca de quien la reclamó.
func (a *Almacen) cerrarNotificacion(ctx context.Context, t TrabajoNotificacion, set string, args ...any) error {
	b, err := idBytes(t.PostulacionID)
	if err != nil {
		return err
	}
	args = append(args, time.Now().UTC(), b, t.Tipo, t.Reclamo)
	_, err = a.db.ExecContext(ctx, `UPDATE cola_notificaciones SET `+set+`, actualizado_en = ? WHERE postulacion_id = ? AND tipo = ? AND estado = 'enviando' AND reclamo = ?`, args...)
	return traducirColaNotificaciones(err)
}

// ConfirmarNotificacion marca la fila como enviada.
func (a *Almacen) ConfirmarNotificacion(ctx context.Context, t TrabajoNotificacion, fecha, hora string, modoPrueba bool) error {
	return a.cerrarNotificacion(ctx, t, `estado = 'enviado', enviado_en = UTC_TIMESTAMP(3), fecha = ?, hora = ?, modo_prueba = ?, ultimo_error = '', reclamo = ''`, fecha, hora, modoPrueba)
}

// ReprogramarNotificacion devuelve la fila a pendiente para reintentar desde 'proximo'.
func (a *Almacen) ReprogramarNotificacion(ctx context.Context, t TrabajoNotificacion, intentos int, proximo time.Time, motivo string) error {
	return a.cerrarNotificacion(ctx, t, `estado = 'pendiente', intentos = ?, proximo_intento_en = ?, ultimo_error = ?, reclamo = ''`, intentos, proximo.UTC(), motivo)
}

// FallarNotificacion deja la fila en 'fallido' (sin más reintentos automáticos).
func (a *Almacen) FallarNotificacion(ctx context.Context, t TrabajoNotificacion, intentos int, motivo string) error {
	return a.cerrarNotificacion(ctx, t, `estado = 'fallido', intentos = ?, ultimo_error = ?, reclamo = ''`, intentos, motivo)
}

// EstadosNotificaciones lee el estado de cada tipo de la persona; los que no tienen fila quedan "sin_cola".
func (a *Almacen) EstadosNotificaciones(ctx context.Context, postulacionID string) (map[string]EstadoNotificacion, error) {
	b, err := idBytes(postulacionID)
	if err != nil {
		return nil, ErrPostulacionNoEncontrada
	}
	res := map[string]EstadoNotificacion{}
	for _, t := range TiposNotificacion {
		res[t] = EstadoNotificacion{Estado: "sin_cola"}
	}
	err = a.leer(ctx, `SELECT tipo, estado, intentos, enviado_en, fecha, hora, ultimo_error, modo_prueba FROM cola_notificaciones WHERE postulacion_id = ?`,
		[]any{b}, func(f *sql.Rows) error {
			var tipo string
			var e EstadoNotificacion
			var enviado sql.NullTime
			if err := f.Scan(&tipo, &e.Estado, &e.Intentos, &enviado, &e.Fecha, &e.Hora, &e.Error, &e.ModoPrueba); err != nil {
				return err
			}
			if enviado.Valid {
				e.EnviadoEn = &enviado.Time
			}
			res[tipo] = e
			return nil
		})
	if err != nil {
		return nil, traducirColaNotificaciones(err)
	}
	return res, nil
}

// ReintentarNotificacion pasa un 'fallido' a 'pendiente' con un único intento disponible; false si no estaba fallido.
func (a *Almacen) ReintentarNotificacion(ctx context.Context, postulacionID, tipo string) (bool, error) {
	b, err := idBytes(postulacionID)
	if err != nil {
		return false, ErrPostulacionNoEncontrada
	}
	ahora := time.Now().UTC()
	r, err := a.db.ExecContext(ctx,
		`UPDATE cola_notificaciones SET estado = 'pendiente', intentos = ?, proximo_intento_en = ?, actualizado_en = ?
		 WHERE postulacion_id = ? AND tipo = ? AND estado = 'fallido'`, MaxIntentosNotificaciones-1, ahora, ahora, b, tipo)
	if err != nil {
		return false, traducirColaNotificaciones(err)
	}
	n, _ := r.RowsAffected()
	return n == 1, nil
}
