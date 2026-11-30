package almacen

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// ErrEnviosSIES24Pendiente indica que falta la tabla envios_sies24 (migración 036).
var ErrEnviosSIES24Pendiente = errors.New("falta aplicar la migración 036_envios_sies24.sql en la base de datos")

func traducirEnvioSIES24(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1146 {
		return ErrEnviosSIES24Pendiente
	}
	return err
}

// ValidacionRango lista a las personas confirmadas con cita entre desde y hasta (AAAA-MM-DD) con el estado de cada etapa.
func (a *Almacen) ValidacionRango(ctx context.Context, desde, hasta string) ([]PersonaValidacion, error) {
	f := FiltroPersonas{Desde: desde, Hasta: hasta}
	personas, err := a.Asistentes(ctx, f, false)
	if err != nil || len(personas) == 0 {
		return nil, err
	}
	return a.conEtapas(ctx, f, personas)
}

// EnviosSIES24Registrados devuelve las postulaciones ya enviadas o en envío (no hay que volver a incluirlas).
func (a *Almacen) EnviosSIES24Registrados(ctx context.Context) (map[string]bool, error) {
	res := map[string]bool{}
	err := a.leer(ctx, `SELECT postulacion_id FROM envios_sies24`, nil, func(f *sql.Rows) error {
		var id []byte
		if err := f.Scan(&id); err != nil {
			return err
		}
		res[idTexto(id)] = true
		return nil
	})
	return res, traducirEnvioSIES24(err)
}

// ReclamarEnviosSIES24 reserva (estado 'enviando') las postulaciones que nadie más tiene y devuelve solo las que
// consiguió (un reclamo de más de 6 horas es de un proceso que murió a mitad y se descarta;
// shortcut: si ese sí alcanzó a enviar, la persona se reenviaría: rarísimo, se acepta). El INSERT sobre la clave primaria es el candado atómico contra envíos simultáneos.
func (a *Almacen) ReclamarEnviosSIES24(ctx context.Context, ids []string, origen string) ([]string, error) {
	if _, err := a.db.ExecContext(ctx,
		`DELETE FROM envios_sies24 WHERE estado = 'enviando' AND enviado_en < UTC_TIMESTAMP(3) - INTERVAL 6 HOUR`); err != nil {
		return nil, traducirEnvioSIES24(err)
	}
	var reclamados []string
	for _, id := range ids {
		b, err := idBytes(id)
		if err != nil {
			continue
		}
		r, err := a.db.ExecContext(ctx,
			`INSERT IGNORE INTO envios_sies24 (postulacion_id, estado, enviado_en, origen) VALUES (?, 'enviando', UTC_TIMESTAMP(3), ?)`,
			b, origen)
		if err != nil {
			_ = a.LiberarEnviosSIES24(context.WithoutCancel(ctx), reclamados) // no dejar medio lote reservado
			return nil, traducirEnvioSIES24(err)
		}
		if n, _ := r.RowsAffected(); n == 1 {
			reclamados = append(reclamados, id)
		}
	}
	return reclamados, nil
}

func (a *Almacen) conIDsSIES24(ctx context.Context, consulta string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	marcas := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		b, err := idBytes(id)
		if err != nil {
			return err
		}
		marcas[i], args[i] = "?", b
	}
	_, err := a.db.ExecContext(ctx, strings.Replace(consulta, "(?)", "("+strings.Join(marcas, ",")+")", 1), args...)
	return traducirEnvioSIES24(err)
}

// ConfirmarEnviosSIES24 marca como enviadas (ahora) las postulaciones reclamadas, tras el éxito del SMTP.
func (a *Almacen) ConfirmarEnviosSIES24(ctx context.Context, ids []string) error {
	return a.conIDsSIES24(ctx, `UPDATE envios_sies24 SET estado = 'enviado', enviado_en = UTC_TIMESTAMP(3) WHERE estado = 'enviando' AND postulacion_id IN (?)`, ids)
}

// LiberarEnviosSIES24 devuelve a pendientes las reclamadas cuyo envío falló.
func (a *Almacen) LiberarEnviosSIES24(ctx context.Context, ids []string) error {
	return a.conIDsSIES24(ctx, `DELETE FROM envios_sies24 WHERE estado = 'enviando' AND postulacion_id IN (?)`, ids)
}

// UltimoEnvioSIES24 devuelve cuándo salió el último lote (solo los automáticos si soloAutomatico); nil si nunca.
func (a *Almacen) UltimoEnvioSIES24(ctx context.Context, soloAutomatico bool) (*time.Time, error) {
	consulta := `SELECT MAX(enviado_en) FROM envios_sies24 WHERE estado = 'enviado'`
	if soloAutomatico {
		consulta += ` AND origen = 'automatico'`
	}
	var t sql.NullTime
	if err := a.db.QueryRowContext(ctx, consulta).Scan(&t); err != nil {
		return nil, traducirEnvioSIES24(err)
	}
	if !t.Valid {
		return nil, nil
	}
	return &t.Time, nil
}
