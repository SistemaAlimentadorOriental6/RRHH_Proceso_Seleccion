package almacen

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Pruebas que admiten dictamen y observación de RRHH (migración 024).
const (
	PruebaConocimiento = "conocimiento"
	PruebaTecnica      = "tecnica"
)

// ErrTipoPruebaInvalido indica una prueba distinta de conocimiento o tecnica.
var ErrTipoPruebaInvalido = errors.New("la prueba debe ser conocimiento o tecnica")

// ErrDictamenPruebaInvalido indica un dictamen de prueba distinto de apto o no_apto.
var ErrDictamenPruebaInvalido = errors.New("el dictamen debe ser apto o no_apto")

// ValoracionPrueba es el dictamen y la observación guardados de una prueba. Sin registro: Dictamen y Observacion vacíos.
type ValoracionPrueba struct {
	PostulacionID string    `json:"postulacion_id"`
	Prueba        string    `json:"prueba"`
	Dictamen      string    `json:"dictamen"`
	Observacion   string    `json:"observacion"`
	ActualizadaEn time.Time `json:"actualizada_en"`
}

// ValoracionPruebaDe devuelve lo guardado de la prueba; sin registro devuelve uno vacío.
func (a *Almacen) ValoracionPruebaDe(ctx context.Context, postulacionID, prueba string) (ValoracionPrueba, error) {
	if prueba != PruebaConocimiento && prueba != PruebaTecnica {
		return ValoracionPrueba{}, ErrTipoPruebaInvalido
	}
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return ValoracionPrueba{}, ErrPostulacionNoEncontrada
	}
	v := ValoracionPrueba{PostulacionID: postulacionID, Prueba: prueba}
	err = a.db.QueryRowContext(ctx,
		`SELECT dictamen, observacion, actualizada_en FROM valoraciones_prueba WHERE postulacion_id = ? AND prueba = ?`,
		postulacion, prueba).Scan(&v.Dictamen, &v.Observacion, &v.ActualizadaEn)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ValoracionPrueba{}, err
	}
	return v, nil
}

// GuardarValoracionPrueba crea o reemplaza el dictamen y la observación de la prueba.
func (a *Almacen) GuardarValoracionPrueba(ctx context.Context, usuarioID, postulacionID, prueba, dictamen, observacion string) (ValoracionPrueba, error) {
	if prueba != PruebaConocimiento && prueba != PruebaTecnica {
		return ValoracionPrueba{}, ErrTipoPruebaInvalido
	}
	if dictamen != FisioApto && dictamen != FisioNoApto {
		return ValoracionPrueba{}, ErrDictamenPruebaInvalido
	}
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return ValoracionPrueba{}, ErrPostulacionNoEncontrada
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return ValoracionPrueba{}, err
	}
	if r := []rune(observacion); len(r) > 1000 {
		observacion = string(r[:1000])
	}
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO valoraciones_prueba (postulacion_id, prueba, dictamen, observacion, actualizada_por, actualizada_en)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE dictamen = VALUES(dictamen), observacion = VALUES(observacion),
		   actualizada_por = VALUES(actualizada_por), actualizada_en = VALUES(actualizada_en)`,
		postulacion, prueba, dictamen, observacion, cuenta, time.Now().UTC())
	if err != nil {
		return ValoracionPrueba{}, err
	}
	return a.ValoracionPruebaDe(ctx, postulacionID, prueba)
}
