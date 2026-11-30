package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
)

// DiaAgenda es un día del calendario de citaciones (migración 011). Hora es HH:MM y queda vacía si el día
// no está habilitado.
type DiaAgenda struct {
	Fecha      string `json:"fecha"` // AAAA-MM-DD
	Habilitado bool   `json:"habilitado"`
	Hora       string `json:"hora"`
	Cupo       int    `json:"cupo"` // máximo de participantes por día, 1 a maxCupoDia (migración 031)
}

const (
	formatoFecha  = "2006-01-02"
	formatoHora   = "15:04"
	maxDiasAgenda = 366 // rango máximo que se lee de una vez
	maxCupoDia    = 30
)

// ErrDiaInvalido envuelve el motivo por el que un día no se acepta (se muestra tal cual).
var ErrDiaInvalido = errors.New("día inválido")

// ErrAgendaPendiente indica que la base aún no tiene la tabla de la migración 011.
var ErrAgendaPendiente = errors.New("falta aplicar la migración 011_agenda_citaciones.sql en la base de datos")

// ValidarDia revisa un día antes de guardarlo: fecha real, desde hoy en adelante, sin fin de semana y con
// hora si está habilitado. hoy es el día de referencia (se pasa para poder probarlo).
func ValidarDia(d DiaAgenda, hoy time.Time) (time.Time, error) {
	invalido := func(f string, a ...any) error {
		return fmt.Errorf("%w: %s", ErrDiaInvalido, fmt.Sprintf(f, a...))
	}
	fecha, err := time.ParseInLocation(formatoFecha, d.Fecha, hoy.Location())
	if err != nil {
		return fecha, invalido("la fecha debe tener formato AAAA-MM-DD")
	}
	if fecha.Before(hoy) {
		return fecha, invalido("no se puede configurar un día anterior a hoy")
	}
	if wd := fecha.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return fecha, invalido("no se citan sábados ni domingos")
	}
	if d.Habilitado {
		if _, err := time.Parse(formatoHora, d.Hora); err != nil {
			return fecha, invalido("la hora de llegada debe tener formato HH:MM")
		}
		if d.Cupo < 1 || d.Cupo > maxCupoDia {
			return fecha, invalido("los participantes por fecha deben estar entre 1 y %d", maxCupoDia)
		}
	}
	return fecha, nil
}

// tablaAgenda identifica una de las agendas del panel; las dos tienen el mismo esquema. nombre es una
// constante del programa (nunca viene de la petición), por eso se puede interpolar en el SQL.
type tablaAgenda struct {
	nombre    string
	accion    string
	pendiente error
}

var (
	agendaCitaciones = tablaAgenda{"agenda_citaciones", "agenda.guardar", ErrAgendaPendiente}
	agendaContratos  = tablaAgenda{"agenda_contratos", "agenda_contratos.guardar", ErrContratosPendiente}
)

// ErrContratosPendiente indica que la base aún no tiene la tabla de la migración 032.
var ErrContratosPendiente = errors.New("falta aplicar la migración 032_agenda_contratos.sql en la base de datos")

// AgendaEntre lee los días con configuración entre desde y hasta (incluidos, AAAA-MM-DD).
func (a *Almacen) AgendaEntre(ctx context.Context, desde, hasta string) ([]DiaAgenda, error) {
	return a.agendaEntre(ctx, agendaCitaciones, desde, hasta)
}

// ErrSinDiaContrato indica que la agenda de firma de contrato no tiene un día habilitado desde la fecha pedida.
var ErrSinDiaContrato = errors.New("no hay un día habilitado en la agenda de firma de contrato")

// SiguienteDiaContrato devuelve el primer día habilitado de la agenda de firma de contrato desde desde
// (AAAA-MM-DD, incluido). Quien llama pasa mañana para no ofrecer nunca el día de hoy.
func (a *Almacen) SiguienteDiaContrato(ctx context.Context, desde string) (DiaAgenda, error) {
	var d DiaAgenda
	err := a.db.QueryRowContext(ctx,
		`SELECT DATE_FORMAT(fecha, '%Y-%m-%d'), habilitado, IFNULL(TIME_FORMAT(hora_llegada, '%H:%i'), ''), cupo
		   FROM `+agendaContratos.nombre+` WHERE habilitado = 1 AND fecha >= ? ORDER BY fecha LIMIT 1`, desde).
		Scan(&d.Fecha, &d.Habilitado, &d.Hora, &d.Cupo)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrSinDiaContrato
	}
	return d, traducirAgenda(err, agendaContratos)
}

// AgendaContratosEntre es AgendaEntre para la agenda de firma de contrato.
func (a *Almacen) AgendaContratosEntre(ctx context.Context, desde, hasta string) ([]DiaAgenda, error) {
	return a.agendaEntre(ctx, agendaContratos, desde, hasta)
}

func (a *Almacen) agendaEntre(ctx context.Context, t tablaAgenda, desde, hasta string) ([]DiaAgenda, error) {
	ini, err1 := time.Parse(formatoFecha, desde)
	fin, err2 := time.Parse(formatoFecha, hasta)
	if err1 != nil || err2 != nil || fin.Before(ini) || fin.Sub(ini) > maxDiasAgenda*24*time.Hour {
		return nil, fmt.Errorf("%w: el rango debe ser de fechas AAAA-MM-DD, con hasta posterior a desde y de como máximo %d días", ErrDiaInvalido, maxDiasAgenda)
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT DATE_FORMAT(fecha, '%Y-%m-%d'), habilitado, IFNULL(TIME_FORMAT(hora_llegada, '%H:%i'), ''), cupo
		   FROM `+t.nombre+` WHERE fecha BETWEEN ? AND ? ORDER BY fecha`, desde, hasta)
	if err != nil {
		return nil, traducirAgenda(err, t)
	}
	defer filas.Close()
	lista := []DiaAgenda{}
	for filas.Next() {
		var d DiaAgenda
		if err := filas.Scan(&d.Fecha, &d.Habilitado, &d.Hora, &d.Cupo); err != nil {
			return nil, traducirAgenda(err, t)
		}
		lista = append(lista, d)
	}
	return lista, traducirAgenda(filas.Err(), t)
}

// GuardarDia crea o actualiza la configuración de un día y deja una fila en auditoria. hoy es la fecha de
// referencia para no aceptar días pasados.
func (a *Almacen) GuardarDia(ctx context.Context, d DiaAgenda, quien string, hoy time.Time) (DiaAgenda, error) {
	return a.guardarDia(ctx, agendaCitaciones, d, quien, hoy)
}

// GuardarDiaContrato es GuardarDia para la agenda de firma de contrato.
func (a *Almacen) GuardarDiaContrato(ctx context.Context, d DiaAgenda, quien string, hoy time.Time) (DiaAgenda, error) {
	return a.guardarDia(ctx, agendaContratos, d, quien, hoy)
}

func (a *Almacen) guardarDia(ctx context.Context, t tablaAgenda, d DiaAgenda, quien string, hoy time.Time) (DiaAgenda, error) {
	fecha, err := ValidarDia(d, hoy)
	if err != nil {
		return d, err
	}
	hora := sql.NullString{} // un día sin habilitar no guarda hora
	if d.Habilitado {
		hora = sql.NullString{String: d.Hora, Valid: true}
	} else {
		d.Hora = ""
		d.Cupo = maxCupoDia
	}
	nuevoUUID, err := nuevoID()
	if err != nil {
		return d, err
	}
	ahora := time.Now().UTC()
	err = a.enTx(ctx, func(tx *sql.Tx) error {
		if err := exec(ctx, tx,
			`INSERT INTO `+t.nombre+` (id, fecha, habilitado, hora_llegada, cupo, creado_en, actualizado_en)
			 VALUES (?,?,?,?,?,?,?)
			 ON DUPLICATE KEY UPDATE habilitado = VALUES(habilitado), hora_llegada = VALUES(hora_llegada),
			   cupo = VALUES(cupo), actualizado_en = VALUES(actualizado_en)`,
			nuevoUUID, fecha.Format(formatoFecha), d.Habilitado, hora, d.Cupo, ahora, ahora); err != nil {
			return err
		}
		detalle, _ := json.Marshal(map[string]any{"fecha": d.Fecha, "habilitado": d.Habilitado, "hora": d.Hora, "cupo": d.Cupo})
		return exec(ctx, tx,
			`INSERT INTO auditoria (quien, accion, objetivo_tipo, objetivo_id, detalle, creado_en) VALUES (?,?,?,?,?,?)`,
			texto(quien, 120), t.accion, t.nombre, nil, string(detalle), ahora)
	})
	if err != nil {
		return d, traducirAgenda(err, t)
	}
	return d, nil
}

// ErrCupoPendiente indica que a la tabla le falta la columna cupo de la migración 031.
var ErrCupoPendiente = errors.New("falta aplicar la migración 031_agenda_cupo.sql en la base de datos")

// traducirAgenda convierte "Table doesn't exist" (1146) en ErrAgendaPendiente y "Unknown column" (1054) en ErrCupoPendiente.
func traducirAgenda(err error, t tablaAgenda) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1146:
			return t.pendiente
		case 1054:
			return ErrCupoPendiente
		}
	}
	return err
}
