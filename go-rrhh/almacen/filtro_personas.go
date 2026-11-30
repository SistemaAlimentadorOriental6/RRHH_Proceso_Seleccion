package almacen

import (
	"context"
	"strings"
)

// FiltroPersonas acota una lectura de validación a las personas confirmadas entre Desde y Hasta (AAAA-MM-DD) o a una
// sola postulación. Vacío no filtra. El servidor valida los valores antes de armarlo.
type FiltroPersonas struct{ Desde, Hasta, Postulacion string }

func (f FiltroPersonas) vacio() bool { return f.Desde == "" && f.Postulacion == "" }

// sobrePostulaciones devuelve la condición SQL que deja solo las filas cuya columna col (id de postulación) cumple el filtro.
func (f FiltroPersonas) sobrePostulaciones(col string) (string, []any) {
	var condiciones []string
	var args []any
	if f.Postulacion != "" {
		id, _ := idBytes(f.Postulacion) // inválido = nil: no coincide con nada
		condiciones = append(condiciones, col+" = ?")
		args = append(args, id)
	}
	if f.Desde != "" {
		condiciones = append(condiciones, col+" IN (SELECT c.postulacion_id FROM citaciones c WHERE c.estado = ? AND c.fecha_cita BETWEEN ? AND ?)")
		args = append(args, CitConfirmada, f.Desde, f.Hasta)
	}
	if len(condiciones) == 0 {
		return "1 = 1", nil
	}
	return strings.Join(condiciones, " AND "), args
}

// sobreCedulas es lo mismo para tablas que guardan el HMAC de la cédula sin prefijo (formularios, consentimientos).
// El HMAC de personas lleva el prefijo "cc:", así que no se puede cruzar en SQL: se descifran las cédulas de las
// personas del filtro y se compara con el HMAC de cada una.
func (a *Almacen) sobreCedulas(ctx context.Context, f FiltroPersonas, col string) (string, []any, error) {
	if f.vacio() {
		return "1 = 1", nil, nil
	}
	cond, args := f.sobrePostulaciones("po.id")
	filas, err := a.db.QueryContext(ctx,
		`SELECT pe.cedula_cifrada FROM postulaciones po JOIN personas pe ON pe.id = po.persona_id WHERE `+cond, args...)
	if err != nil {
		return "", nil, err
	}
	defer filas.Close()
	var marcas []string
	var hmacs []any
	for filas.Next() {
		var cifrada []byte
		if err := filas.Scan(&cifrada); err != nil {
			return "", nil, err
		}
		cedula, err := a.claves.Descifrar(cifrada)
		if err != nil {
			return "", nil, err
		}
		marcas, hmacs = append(marcas, "?"), append(hmacs, a.claves.Pseudonimo(strings.TrimSpace(cedula)))
	}
	if err := filas.Err(); err != nil {
		return "", nil, err
	}
	if len(hmacs) == 0 {
		return "1 = 0", nil, nil
	}
	return col + " IN (" + strings.Join(marcas, ",") + ")", hmacs, nil
}
