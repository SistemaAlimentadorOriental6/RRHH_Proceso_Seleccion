package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"go-rrhh/modelos"
)

// ErrCorridasProgramadasPendiente indica que falta la tabla corridas_programadas (migración 042).
var ErrCorridasProgramadasPendiente = errors.New("falta aplicar la migración 042_corridas_programadas.sql en la base de datos")

// ErrCorridaNoEnCurso indica que la corrida ya no está en curso (se cerró o un reinicio la marcó como error).
var ErrCorridaNoEnCurso = errors.New("la corrida programada no está en curso")

const columnasCorrida = `id, clave_ventana, origen, hora_programada_utc, estado, iniciada_en, terminada_en, actualizado_en, resumen_json, error_mensaje`

func traducirCorridas(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1146 && strings.Contains(me.Message, "corridas_programadas") {
		return ErrCorridasProgramadasPendiente
	}
	return err
}

// leerCorridas ejecuta SELECT columnasCorrida con el sufijo dado (WHERE, ORDER BY, LIMIT, FOR UPDATE).
func leerCorridas(ctx context.Context, q consultor, sufijo string, args ...any) ([]modelos.CorridaProgramada, error) {
	filas, err := q.QueryContext(ctx, `SELECT `+columnasCorrida+` FROM corridas_programadas `+sufijo, args...)
	if err != nil {
		return nil, traducirCorridas(err)
	}
	defer filas.Close()
	var res []modelos.CorridaProgramada
	for filas.Next() {
		var id []byte
		var terminada sql.NullTime
		var resumen, errMsg sql.NullString
		var c modelos.CorridaProgramada
		if err := filas.Scan(&id, &c.ClaveVentana, &c.Origen, &c.HoraProgramadaUTC, &c.Estado, &c.IniciadaEn,
			&terminada, &c.ActualizadoEn, &resumen, &errMsg); err != nil {
			return nil, err
		}
		c.ID = idTexto(id)
		if terminada.Valid {
			c.TerminadaEn = &terminada.Time
		}
		if resumen.Valid && resumen.String != "" {
			// Un resumen ilegible no debe ocultar la corrida: queda en ceros.
			_ = json.Unmarshal([]byte(resumen.String), &c.Resumen)
		}
		c.Error = errMsg.String
		res = append(res, c)
	}
	return res, filas.Err()
}

// ReclamarCorridaVentana toma la ventana para ejecutarla. En una transacción:
//   - si la ventana ya tiene fila, no la reclama y devuelve esa fila en corrida (la ventana no se repite);
//   - si hay otra corrida en curso, no la reclama y la devuelve en activa (solapamiento);
//   - si no, inserta la fila 'en_curso' y devuelve reclamada = true.
func (a *Almacen) ReclamarCorridaVentana(ctx context.Context, claveVentana string, horaProgramadaUTC time.Time, origen string) (corrida modelos.CorridaProgramada, reclamada bool, activa *modelos.CorridaProgramada, err error) {
	claveVentana = strings.TrimSpace(claveVentana)
	if claveVentana == "" {
		return corrida, false, nil, errors.New("la clave de ventana es obligatoria")
	}
	if origen = strings.TrimSpace(origen); origen == "" {
		origen = modelos.OrigenCorridaProgramada
	}
	err = a.enTx(ctx, func(tx *sql.Tx) error {
		corrida, reclamada, activa = modelos.CorridaProgramada{}, false, nil // la transacción puede repetirse
		// FOR UPDATE bloquea el rango 'en_curso': dos reclamos simultáneos no pueden quedar ambos en curso.
		enCurso, err := leerCorridas(ctx, tx, `WHERE estado = ? ORDER BY iniciada_en LIMIT 1 FOR UPDATE`, modelos.EstadoCorridaEnCurso)
		if err != nil {
			return err
		}
		previas, err := leerCorridas(ctx, tx, `WHERE clave_ventana = ?`, claveVentana)
		if err != nil {
			return err
		}
		if len(previas) > 0 {
			corrida = previas[0]
			return nil
		}
		if len(enCurso) > 0 {
			activa = &enCurso[0]
			return nil
		}
		id, err := nuevoID()
		if err != nil {
			return err
		}
		ahora := time.Now().UTC()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO corridas_programadas (id, clave_ventana, origen, hora_programada_utc, estado, iniciada_en, actualizado_en)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, claveVentana, origen, horaProgramadaUTC.UTC(), modelos.EstadoCorridaEnCurso, ahora, ahora); err != nil {
			return traducirCorridas(err)
		}
		corrida = modelos.CorridaProgramada{
			ID: idTexto(id), ClaveVentana: claveVentana, Origen: origen, HoraProgramadaUTC: horaProgramadaUTC.UTC(),
			Estado: modelos.EstadoCorridaEnCurso, IniciadaEn: ahora, ActualizadoEn: ahora,
		}
		reclamada = true
		return nil
	})
	if err != nil {
		return modelos.CorridaProgramada{}, false, nil, err
	}
	return corrida, reclamada, activa, nil
}

// RegistrarCorridaOmitidaSolapamiento deja constancia de la ventana que no corrió porque la anterior seguía en
// curso. Si la ventana ya tenía fila no hace nada.
func (a *Almacen) RegistrarCorridaOmitidaSolapamiento(ctx context.Context, claveVentana string, horaProgramadaUTC time.Time, corridaActivaID string) error {
	id, err := nuevoID()
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	_, err = a.db.ExecContext(ctx,
		`INSERT IGNORE INTO corridas_programadas (id, clave_ventana, origen, hora_programada_utc, estado, iniciada_en, terminada_en, actualizado_en, error_mensaje)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, strings.TrimSpace(claveVentana), modelos.OrigenCorridaProgramada, horaProgramadaUTC.UTC(),
		modelos.EstadoCorridaOmitidaSolapamiento, ahora, ahora, ahora,
		texto("seguía en curso la corrida "+strings.TrimSpace(corridaActivaID), 500))
	return traducirCorridas(err)
}

// actualizarCorrida aplica el SET solo si la corrida sigue en curso; si no, devuelve ErrCorridaNoEnCurso.
func (a *Almacen) actualizarCorrida(ctx context.Context, id, set string, args ...any) error {
	b, err := idBytes(id)
	if err != nil {
		return err
	}
	args = append(args, b, modelos.EstadoCorridaEnCurso)
	r, err := a.db.ExecContext(ctx, `UPDATE corridas_programadas SET `+set+` WHERE id = ? AND estado = ?`, args...)
	if err != nil {
		return traducirCorridas(err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrCorridaNoEnCurso
	}
	return nil
}

// ActualizarProgresoCorrida guarda los contadores de una corrida que sigue en curso.
func (a *Almacen) ActualizarProgresoCorrida(ctx context.Context, id string, resumen modelos.ResumenCorridaProgramada) error {
	j, err := json.Marshal(resumen)
	if err != nil {
		return err
	}
	return a.actualizarCorrida(ctx, id, `resumen_json = ?, actualizado_en = ?`, string(j), time.Now().UTC())
}

// FinalizarCorrida cierra una corrida en curso con un estado terminal, su resumen final y el motivo (si lo hay).
func (a *Almacen) FinalizarCorrida(ctx context.Context, id string, estado string, resumen modelos.ResumenCorridaProgramada, errMsg string) error {
	if !modelos.EstadoCorridaTerminal(estado) {
		return fmt.Errorf("estado final de corrida inválido: %q", estado)
	}
	j, err := json.Marshal(resumen)
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	return a.actualizarCorrida(ctx, id, `estado = ?, terminada_en = ?, actualizado_en = ?, resumen_json = ?, error_mensaje = ?`,
		estado, ahora, ahora, string(j), texto(errMsg, 500))
}

// RecuperarCorridasInterrumpidas marca como 'error' las corridas que un reinicio dejó 'en_curso' y dice cuántas.
// Se llama una sola vez al arrancar, antes de programar ventanas.
// shortcut: supone un único proceso del servicio; con varias instancias hay que cerrar solo las propias.
func (a *Almacen) RecuperarCorridasInterrumpidas(ctx context.Context) (int64, error) {
	ahora := time.Now().UTC()
	r, err := a.db.ExecContext(ctx,
		`UPDATE corridas_programadas SET estado = ?, terminada_en = ?, actualizado_en = ?, error_mensaje = ? WHERE estado = ?`,
		modelos.EstadoCorridaError, ahora, ahora, "interrumpida por un reinicio del servicio", modelos.EstadoCorridaEnCurso)
	if err != nil {
		return 0, traducirCorridas(err)
	}
	return r.RowsAffected()
}

// ListarCorridasProgramadas devuelve las corridas más recientes primero (límite entre 1 y 200; por defecto 50).
func (a *Almacen) ListarCorridasProgramadas(ctx context.Context, limite int) ([]modelos.CorridaProgramada, error) {
	if limite < 1 {
		limite = 50
	}
	limite = min(limite, 200)
	return leerCorridas(ctx, a.db, `ORDER BY hora_programada_utc DESC, iniciada_en DESC LIMIT ?`, limite)
}

// UltimaSincronizacionComputrabajo es la última vez que se sincronizó una vacante de Computrabajo (nil si nunca).
// Sirve para reponer "ultima_en" tras un reinicio.
func (a *Almacen) UltimaSincronizacionComputrabajo(ctx context.Context) (*time.Time, error) {
	var ultima sql.NullTime
	if err := a.db.QueryRowContext(ctx,
		`SELECT MAX(ultima_sincronizacion_en) FROM ofertas WHERE origen = 'computrabajo'`).Scan(&ultima); err != nil {
		return nil, err
	}
	if !ultima.Valid {
		return nil, nil
	}
	return &ultima.Time, nil
}
