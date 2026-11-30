package almacen

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go-rrhh/modelos"
)

// prefijoCarpeta marca las ofertas importadas desde las carpetas de descargas, de las que no se
// conoce el id de Computrabajo. En cuanto se analiza la misma vacante en vivo (mismo slug) se
// adopta ese registro y se le pone el id real.
const prefijoCarpeta = "carpeta:"

// maxIDOferta es el largo de ofertas.id_computrabajo (VARCHAR(32)).
const maxIDOferta = 32

const idOfertaCorreo = "CORREOHOJASDEVIDA"

// huellaCorta resume un texto largo en 16 caracteres hexadecimales estables.
func huellaCorta(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// IDCarpeta es el id provisional de una oferta importada desde su carpeta de descargas. Se resume
// con una huella porque el nombre de la carpeta es más largo que la columna.
func IDCarpeta(nombre string) string { return prefijoCarpeta + huellaCorta(nombre) }

// ClaveOferta devuelve el valor normalizado de ofertas.id_computrabajo (<= 32 chars): el id de
// Computrabajo si cabe en la columna; si falta o supera 32 caracteres, una clave corta estable.
func ClaveOferta(id, slug string) string {
	id = strings.TrimSpace(id)
	switch {
	case id == "":
		return "titulo:" + huellaCorta(slug)
	case len(id) > maxIDOferta:
		return "id:" + huellaCorta(id)
	}
	return id
}

func claveOferta(id, slug string) string { return ClaveOferta(id, slug) }

func origenDeOferta(idCT string) string {
	switch {
	case strings.EqualFold(strings.TrimSpace(idCT), idOfertaCorreo):
		return "correo"
	case strings.HasPrefix(idCT, prefijoCarpeta):
		return "carpeta"
	default:
		return "computrabajo"
	}
}

// AsegurarOfertaID garantiza la existencia de la oferta en la tabla ofertas y retorna su UUID binario.
func (a *Almacen) AsegurarOfertaID(ctx context.Context, o modelos.OfertaLaboral) ([]byte, error) {
	return a.asegurarOferta(ctx, o)
}

// asegurarOferta devuelve el id de la oferta, creándola si hace falta.
func (a *Almacen) asegurarOferta(ctx context.Context, o modelos.OfertaLaboral) ([]byte, error) {
	slug := texto(a.slug(o.Titulo), 255).String
	idCT := ClaveOferta(o.ID, slug)
	idExterno := texto(o.ID, 128)
	if !idExterno.Valid {
		idExterno = texto(idCT, 128)
	}
	origen := origenDeOferta(idCT)
	urlCand := texto(o.URLCandidatos, 500)

	a.mu.Lock()
	if id, ok := a.ofertas[idCT]; ok {
		a.mu.Unlock()
		return id, nil
	}
	a.mu.Unlock()

	titulo := texto(o.Titulo, 255).String
	ahora := time.Now().UTC()
	var id []byte
	err := a.enTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT id FROM ofertas WHERE id_computrabajo = ?`, idCT).Scan(&id)
		switch {
		case err == nil:
			_, err = tx.ExecContext(ctx,
				`UPDATE ofertas
				    SET titulo = ?, slug = ?,
				        id_externo = COALESCE(NULLIF(?, ''), id_externo),
				        origen = ?,
				        url_candidatos = COALESCE(NULLIF(?, ''), url_candidatos),
				        cuenta_indice = IF(? >= 0, ?, cuenta_indice),
				        actualizado_en = ?
				  WHERE id = ?`,
				titulo, slug, idExterno, origen, urlCand, o.Cuenta, o.Cuenta, ahora, id)
			return err
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}

		if !strings.HasPrefix(idCT, prefijoCarpeta) {
			res, err := tx.ExecContext(ctx,
				`UPDATE ofertas
				    SET id_computrabajo = ?, id_externo = COALESCE(NULLIF(?, ''), id_externo),
				        origen = ?, url_candidatos = COALESCE(NULLIF(?, ''), url_candidatos),
				        cuenta_indice = IF(? >= 0, ?, cuenta_indice),
				        titulo = ?, actualizado_en = ?
				  WHERE slug = ? AND id_computrabajo LIKE 'carpeta:%' LIMIT 1`,
				idCT, idExterno, origen, urlCand, o.Cuenta, o.Cuenta, titulo, ahora, slug)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				return tx.QueryRowContext(ctx, `SELECT id FROM ofertas WHERE id_computrabajo = ?`, idCT).Scan(&id)
			}
		}

		nuevoOferta, err := nuevoID()
		if err != nil {
			return err
		}
		cuenta := o.Cuenta
		if cuenta < 0 {
			cuenta = 0
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO ofertas (id, id_computrabajo, id_externo, titulo, slug, origen, url_candidatos, cuenta_indice, excluida, activa_portal, creado_en, actualizado_en)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 1, ?, ?)
			 ON DUPLICATE KEY UPDATE
			   titulo = VALUES(titulo),
			   slug = VALUES(slug),
			   id_externo = COALESCE(VALUES(id_externo), id_externo),
			   origen = VALUES(origen),
			   url_candidatos = COALESCE(VALUES(url_candidatos), url_candidatos),
			   actualizado_en = VALUES(actualizado_en)`,
			nuevoOferta, idCT, idExterno, titulo, slug, origen, urlCand, cuenta, ahora, ahora); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT id FROM ofertas WHERE id_computrabajo = ?`, idCT).Scan(&id)
	})
	if err != nil {
		return nil, err
	}

	a.mu.Lock()
	a.ofertas[idCT] = id
	a.mu.Unlock()
	return id, nil
}
