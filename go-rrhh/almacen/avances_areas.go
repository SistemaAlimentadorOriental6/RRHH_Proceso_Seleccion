package almacen

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// AvanceAreas es lo que cada área ya registró de una persona, además del estado de sus etapas.
type AvanceAreas struct {
	SIES24, SST      bool // ya respondieron, sea sí o no
	DictamenesPrueba int  // cuántas pruebas (teórica y técnica) tienen dictamen guardado
}

// AvancesDeAreas lee en lotes lo registrado de esas postulaciones. Una tabla que aún no existe cuenta como sin registros.
func (a *Almacen) AvancesDeAreas(ctx context.Context, ids []string) (map[string]AvanceAreas, error) {
	salida := map[string]AvanceAreas{}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		if b, err := idBytes(id); err == nil {
			args = append(args, b)
		}
	}
	consultas := []struct {
		sql   string
		sumar func(*AvanceAreas)
	}{
		{`SELECT postulacion_id FROM estudios_seguridad WHERE postulacion_id IN `, func(v *AvanceAreas) { v.SIES24 = true }},
		{`SELECT postulacion_id FROM validaciones_sst WHERE postulacion_id IN `, func(v *AvanceAreas) { v.SST = true }},
		{`SELECT postulacion_id FROM valoraciones_prueba WHERE postulacion_id IN `, func(v *AvanceAreas) { v.DictamenesPrueba++ }},
	}
	for len(args) > 0 {
		n := min(len(args), maxIDsPorConsulta)
		for _, c := range consultas {
			err := a.leer(ctx, c.sql+`(?`+strings.Repeat(",?", n-1)+`)`, args[:n], func(f *sql.Rows) error {
				var b []byte
				if err := f.Scan(&b); err != nil {
					return err
				}
				v := salida[idTexto(b)]
				c.sumar(&v)
				salida[idTexto(b)] = v
				return nil
			})
			var me *mysql.MySQLError
			if err != nil && !(errors.As(err, &me) && me.Number == 1146) {
				return nil, err
			}
		}
		args = args[n:]
	}
	return salida, nil
}
