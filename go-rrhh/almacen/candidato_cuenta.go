package almacen

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// ContactoDeCuenta devuelve el correo y el celular que la persona dejó en su postulación. Vacíos si no hay.
func (a *Almacen) ContactoDeCuenta(ctx context.Context, usuarioID string) (Contacto, error) {
	postulacion, err := a.postulacionDeCuenta(ctx, usuarioID)
	if err != nil || postulacion == nil {
		return Contacto{}, err
	}
	return a.contacto(ctx, a.db, postulacion)
}

// EPSDeCuenta devuelve la EPS que ADRES reportó en la última consulta válida de la postulación. Vacía si no hay una.
func (a *Almacen) EPSDeCuenta(ctx context.Context, usuarioID string) (string, error) {
	postulacion, err := a.postulacionDeCuenta(ctx, usuarioID)
	if err != nil || postulacion == nil {
		return "", err
	}
	var eps sql.NullString
	err = a.db.QueryRowContext(ctx,
		`SELECT va.eps
		   FROM validaciones v
		   JOIN val_adres va ON va.validacion_id = v.id
		  WHERE v.postulacion_id = ? AND v.fuente_codigo = 'adres' AND va.eps IS NOT NULL
		  ORDER BY v.consultado_en DESC
		  LIMIT 1`, postulacion).Scan(&eps)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return epsReal(eps.String), nil
}

// epsReal descarta los textos que ADRES o el agente ponen cuando no hay una EPS que mostrar.
func epsReal(texto string) string {
	t := strings.TrimSpace(texto)
	upper := strings.ToUpper(t)
	if t == "" || upper == "ERROR" || strings.HasPrefix(upper, "NO ") {
		return ""
	}
	return t
}

// postulacionDeCuenta devuelve la postulación de una cuenta (nil si no tiene).
func (a *Almacen) postulacionDeCuenta(ctx context.Context, usuarioID string) ([]byte, error) {
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return nil, err
	}
	var postulacion []byte
	err = a.db.QueryRowContext(ctx, `SELECT postulacion_id FROM usuarios WHERE id = ?`, cuenta).Scan(&postulacion)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return postulacion, nil
}
