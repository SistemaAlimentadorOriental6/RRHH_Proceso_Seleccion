package almacen

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// DocumentoCandidato es un PDF que la persona cargó (migración 028).
type DocumentoCandidato struct {
	ID            string `json:"id"`
	PostulacionID string `json:"-"`
	// ClaveAlmacen es la clave en S3; vacía si el archivo está en disco (migración 029).
	ClaveAlmacen string    `json:"-"`
	Tipo         string    `json:"tipo"`
	Nombre       string    `json:"nombre"`
	Bytes        int64     `json:"bytes"`
	SubidoEn     time.Time `json:"subido_en"`
}

// PostulacionExiste dice si hay una postulación con ese id.
func (a *Almacen) PostulacionExiste(ctx context.Context, postulacionID string) (bool, error) {
	id, err := idBytes(postulacionID)
	if err != nil {
		return false, nil
	}
	var n int
	err = a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM postulaciones WHERE id = ?`, id).Scan(&n)
	return n > 0, err
}

// DocumentosCandidato lista lo que la persona ya cargó, del más antiguo al más nuevo.
func (a *Almacen) DocumentosCandidato(ctx context.Context, postulacionID string) ([]DocumentoCandidato, error) {
	id, err := idBytes(postulacionID)
	if err != nil {
		return nil, ErrPostulacionNoEncontrada
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT id, tipo, nombre_original, bytes, subido_en, IFNULL(clave_almacen, '') FROM documentos_candidato WHERE postulacion_id = ? ORDER BY subido_en`, id)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	lista := []DocumentoCandidato{}
	for filas.Next() {
		var d DocumentoCandidato
		var b []byte
		if err := filas.Scan(&b, &d.Tipo, &d.Nombre, &d.Bytes, &d.SubidoEn, &d.ClaveAlmacen); err != nil {
			return nil, err
		}
		d.ID, d.PostulacionID = idTexto(b), postulacionID
		lista = append(lista, d)
	}
	return lista, filas.Err()
}

// GuardarDocumentoCandidato registra un archivo. Con unico, reemplaza los que la persona tenía de ese tipo y devuelve
// esos registros para que el llamador borre los archivos.
func (a *Almacen) GuardarDocumentoCandidato(ctx context.Context, d DocumentoCandidato, unico bool) ([]DocumentoCandidato, error) {
	postulacion, err := idBytes(d.PostulacionID)
	if err != nil {
		return nil, ErrPostulacionNoEncontrada
	}
	id, err := idBytes(d.ID)
	if err != nil {
		return nil, err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var anteriores []DocumentoCandidato
	if unico {
		filas, err := tx.QueryContext(ctx, `SELECT id, IFNULL(clave_almacen, '') FROM documentos_candidato WHERE postulacion_id = ? AND tipo = ?`, postulacion, d.Tipo)
		if err != nil {
			return nil, err
		}
		for filas.Next() {
			var b []byte
			var viejo DocumentoCandidato
			if err := filas.Scan(&b, &viejo.ClaveAlmacen); err != nil {
				filas.Close()
				return nil, err
			}
			viejo.ID = idTexto(b)
			anteriores = append(anteriores, viejo)
		}
		filas.Close()
		if _, err := tx.ExecContext(ctx, `DELETE FROM documentos_candidato WHERE postulacion_id = ? AND tipo = ?`, postulacion, d.Tipo); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO documentos_candidato (id, postulacion_id, tipo, nombre_original, bytes, subido_en, clave_almacen) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, postulacion, d.Tipo, d.Nombre, d.Bytes, time.Now().UTC(), sql.NullString{String: d.ClaveAlmacen, Valid: d.ClaveAlmacen != ""}); err != nil {
		return nil, err
	}
	return anteriores, tx.Commit()
}

// BorrarDocumentoCandidato quita el registro y lo devuelve para que el llamador borre el archivo; false si ese
// archivo no es de esa postulación.
func (a *Almacen) BorrarDocumentoCandidato(ctx context.Context, postulacionID, documentoID string) (DocumentoCandidato, bool, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return DocumentoCandidato{}, false, nil
	}
	id, err := idBytes(documentoID)
	if err != nil {
		return DocumentoCandidato{}, false, nil
	}
	d := DocumentoCandidato{ID: documentoID, PostulacionID: postulacionID}
	err = a.db.QueryRowContext(ctx,
		`SELECT tipo, IFNULL(clave_almacen, '') FROM documentos_candidato WHERE id = ? AND postulacion_id = ?`, id, postulacion).
		Scan(&d.Tipo, &d.ClaveAlmacen)
	if errors.Is(err, sql.ErrNoRows) {
		return DocumentoCandidato{}, false, nil
	}
	if err != nil {
		return DocumentoCandidato{}, false, err
	}
	if _, err := a.db.ExecContext(ctx, `DELETE FROM documentos_candidato WHERE id = ? AND postulacion_id = ?`, id, postulacion); err != nil {
		return DocumentoCandidato{}, false, err
	}
	return d, true, nil
}
