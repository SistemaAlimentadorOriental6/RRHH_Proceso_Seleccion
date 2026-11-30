package almacen

import (
	"context"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
)

// RegistrarCitacionContrato guarda la citación a firma de contrato enviada a una postulación (migración 034).
// Reenviarla actualiza el día y la hora de la misma fila. fecha es AAAA-MM-DD y hora HH:MM.
func (a *Almacen) RegistrarCitacionContrato(ctx context.Context, postulacionID, fecha, hora string) error {
	pid, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	id, err := nuevoID()
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO citaciones_contrato (id, postulacion_id, fecha, hora, enviada_en) VALUES (?,?,?,?,?)
		 ON DUPLICATE KEY UPDATE fecha = VALUES(fecha), hora = VALUES(hora), enviada_en = VALUES(enviada_en)`,
		id, pid, fecha, hora, time.Now().UTC())
	return traducirCitacionContrato(err)
}

// CitadosContratoEntre lista a quienes se les envió la citación a firma de contrato para un día entre desde y hasta
// (AAAA-MM-DD, incluidos), con la misma forma que AsistentesEntre.
func (a *Almacen) CitadosContratoEntre(ctx context.Context, desde, hasta string) ([]Asistente, error) {
	lista, err := a.asistentesDe(ctx,
		`SELECT c.postulacion_id, po.oferta_id, DATE_FORMAT(c.fecha, '%Y-%m-%d'), TIME_FORMAT(c.hora, '%H:%i'),
		        COALESCE(pf.nombre, ''), COALESCE(pf.indice, 0), o.id_computrabajo, o.titulo
		   FROM citaciones_contrato c
		   JOIN postulaciones po ON po.id = c.postulacion_id
		   JOIN ofertas o ON o.id = po.oferta_id
		   LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
		  WHERE c.fecha BETWEEN ? AND ?
		  ORDER BY c.fecha, c.hora, pf.nombre`, desde, hasta)
	return lista, traducirCitacionContrato(err)
}

// ErrCitacionContratoPendiente indica que la base aún no tiene la tabla de la migración 034.
var ErrCitacionContratoPendiente = errors.New("falta aplicar la migración 034_citaciones_contrato.sql en la base de datos")

func traducirCitacionContrato(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1146 {
		return ErrCitacionContratoPendiente
	}
	return err
}
