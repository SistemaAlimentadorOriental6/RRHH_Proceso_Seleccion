package almacen

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Dictámenes del fisioterapeuta (migración 022).
const (
	FisioPendiente = "pendiente"
	FisioApto      = "apto"
	FisioNoApto    = "no_apto"
)

// ErrDictamenInvalido indica un dictamen fuera de los tres permitidos.
var ErrDictamenInvalido = errors.New("el dictamen debe ser pendiente, apto o no_apto")

// ValoracionFisioterapeuta es el dictamen guardado de una persona.
type ValoracionFisioterapeuta struct {
	PostulacionID string    `json:"postulacion_id"`
	Dictamen      string    `json:"dictamen"`
	Observacion   string    `json:"observacion"`
	ActualizadaEn time.Time `json:"actualizada_en"`
}

// ValoracionFisioterapeutaDe devuelve el dictamen de la postulación; sin registro devuelve uno pendiente y vacío.
func (a *Almacen) ValoracionFisioterapeutaDe(ctx context.Context, postulacionID string) (ValoracionFisioterapeuta, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return ValoracionFisioterapeuta{}, ErrPostulacionNoEncontrada
	}
	v := ValoracionFisioterapeuta{PostulacionID: postulacionID, Dictamen: FisioPendiente}
	err = a.db.QueryRowContext(ctx,
		`SELECT dictamen, observacion, actualizada_en FROM valoraciones_fisioterapeuta WHERE postulacion_id = ?`,
		postulacion).Scan(&v.Dictamen, &v.Observacion, &v.ActualizadaEn)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ValoracionFisioterapeuta{}, err
	}
	return v, nil
}

// GuardarValoracionFisioterapeuta crea o reemplaza el dictamen y la observación de la postulación.
func (a *Almacen) GuardarValoracionFisioterapeuta(ctx context.Context, usuarioID, postulacionID, dictamen, observacion string) (ValoracionFisioterapeuta, error) {
	if dictamen != FisioPendiente && dictamen != FisioApto && dictamen != FisioNoApto {
		return ValoracionFisioterapeuta{}, ErrDictamenInvalido
	}
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return ValoracionFisioterapeuta{}, ErrPostulacionNoEncontrada
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return ValoracionFisioterapeuta{}, err
	}
	if r := []rune(observacion); len(r) > 1000 {
		observacion = string(r[:1000])
	}
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO valoraciones_fisioterapeuta (postulacion_id, dictamen, observacion, actualizada_por, actualizada_en)
		 VALUES (?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE dictamen = VALUES(dictamen), observacion = VALUES(observacion),
		   actualizada_por = VALUES(actualizada_por), actualizada_en = VALUES(actualizada_en)`,
		postulacion, dictamen, observacion, cuenta, time.Now().UTC())
	if err != nil {
		return ValoracionFisioterapeuta{}, err
	}
	return a.ValoracionFisioterapeutaDe(ctx, postulacionID)
}
