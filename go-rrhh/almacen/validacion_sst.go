package almacen

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrAceptadoInvalido indica un valor de aceptado distinto de si o no.
var ErrAceptadoInvalido = errors.New("aceptado debe ser si o no")

// ValidacionSST es el resultado guardado de la validación SST de una persona. Sin registro: Aceptado y Observaciones vacíos.
type ValidacionSST struct {
	PostulacionID string    `json:"postulacion_id"`
	Aceptado      string    `json:"aceptado"`
	Observaciones string    `json:"observaciones"`
	ActualizadoEn time.Time `json:"actualizado_en"`
	PDFCargado    bool      `json:"pdf_cargado"` // falso en las registradas antes de exigir el PDF (migración 040)
	ClaveAlmacen  string    `json:"-"`           // clave del PDF en S3: no sale por la API
}

// ValidacionSSTDe devuelve lo guardado; sin registro devuelve uno vacío (migración 030).
func (a *Almacen) ValidacionSSTDe(ctx context.Context, postulacionID string) (ValidacionSST, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return ValidacionSST{}, ErrPostulacionNoEncontrada
	}
	v := ValidacionSST{PostulacionID: postulacionID}
	err = a.db.QueryRowContext(ctx,
		`SELECT aceptado, observaciones, actualizado_en, COALESCE(clave_almacen, '') FROM validaciones_sst WHERE postulacion_id = ?`,
		postulacion).Scan(&v.Aceptado, &v.Observaciones, &v.ActualizadoEn, &v.ClaveAlmacen)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ValidacionSST{}, err
	}
	v.PDFCargado = v.ClaveAlmacen != ""
	return v, nil
}

// GuardarValidacionSST registra la validación SST de la persona UNA sola vez: si ya existe devuelve ErrYaRegistrado (atómico, por la clave primaria).
func (a *Almacen) GuardarValidacionSST(ctx context.Context, usuarioID, postulacionID, aceptado, observaciones, claveAlmacen string) (ValidacionSST, error) {
	if aceptado != "si" && aceptado != "no" {
		return ValidacionSST{}, ErrAceptadoInvalido
	}
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return ValidacionSST{}, ErrPostulacionNoEncontrada
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return ValidacionSST{}, err
	}
	if r := []rune(observaciones); len(r) > 4000 {
		observaciones = string(r[:4000])
	}
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO validaciones_sst (postulacion_id, aceptado, observaciones, actualizado_por, actualizado_en, clave_almacen)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		postulacion, aceptado, observaciones, cuenta, time.Now().UTC(), claveAlmacen)
	if err != nil {
		return ValidacionSST{}, errEscrituraUnica(err)
	}
	return a.ValidacionSSTDe(ctx, postulacionID)
}
