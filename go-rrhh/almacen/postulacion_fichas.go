package almacen

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go-rrhh/utilidades"
)

// registrarFichaTx inserta o refresca la relación ficha -> postulación en postulacion_fichas,
// evitando que una segunda URL o correo de la misma persona en la oferta borre el vínculo anterior.
func (a *Almacen) registrarFichaTx(ctx context.Context, tx *sql.Tx, postulacionID, ofertaID []byte, urlDetalle, origen string, momento time.Time, esPrincipal bool) error {
	clave := utilidades.ClaveFicha(urlDetalle)
	if clave == "" {
		return nil
	}
	hash := utilidades.HashClaveFicha(urlDetalle)
	if hash == "" {
		return nil
	}
	if origen == "" {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(urlDetalle)), "correo:") {
			origen = "correo"
		} else {
			origen = "computrabajo"
		}
	}
	id, err := nuevoID()
	if err != nil {
		return err
	}
	return exec(ctx, tx,
		`INSERT INTO postulacion_fichas
		   (id, postulacion_id, oferta_id, clave_ficha_hash, clave_ficha, url_detalle, origen, es_principal, creado_en, visto_en)
		 VALUES (?,?,?,?,?,?,?,?,?,?)
		 ON DUPLICATE KEY UPDATE
		   postulacion_id = VALUES(postulacion_id),
		   clave_ficha = VALUES(clave_ficha),
		   url_detalle = VALUES(url_detalle),
		   visto_en = VALUES(visto_en)`,
		id, postulacionID, ofertaID, hash, texto(clave, 500).String, texto(urlDetalle, 500).String,
		texto(origen, 20).String, esPrincipal, momento, momento)
}

// resolverPostulacionPorFichaTx busca si una ficha (por su clave normalizada o texto original backfilleado)
// ya está asociada a una postulación y persona dentro de la oferta.
func resolverPostulacionPorFichaTx(ctx context.Context, tx *sql.Tx, ofertaID []byte, urlDetalle string) (postulacionID, personaID []byte, ok bool, err error) {
	hashClave := utilidades.HashClaveFicha(urlDetalle)
	hashCrudo := utilidades.HashTextoNormalizado(urlDetalle)
	if hashClave == "" && hashCrudo == "" {
		return nil, nil, false, nil
	}
	err = tx.QueryRowContext(ctx,
		`SELECT pf.postulacion_id, po.persona_id
		   FROM postulacion_fichas pf
		   JOIN postulaciones po ON po.id = pf.postulacion_id
		  WHERE pf.oferta_id = ? AND pf.clave_ficha_hash IN (?, ?)
		  LIMIT 1`,
		ofertaID, hashClave, hashCrudo).Scan(&postulacionID, &personaID)
	if err == nil {
		return postulacionID, personaID, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false, err
	}

	// Respaldo para filas previas sin backfill completo en postulacion_fichas.
	err = tx.QueryRowContext(ctx,
		`SELECT po.id, po.persona_id
		   FROM postulaciones po
		   JOIN perfiles pr ON pr.postulacion_id = po.id
		  WHERE po.oferta_id = ? AND pr.url_detalle = ?
		  LIMIT 1`,
		ofertaID, strings.TrimSpace(urlDetalle)).Scan(&postulacionID, &personaID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, err
	}
	return postulacionID, personaID, true, nil
}

// fichasDeOferta devuelve todas las fichas registradas en postulacion_fichas para una oferta,
// indexadas por su clave/URL hacia el id binario de su postulación.
func (a *Almacen) fichasDeOferta(ctx context.Context, ofertaID []byte) ([]fichaPostulacion, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT postulacion_id, clave_ficha, url_detalle FROM postulacion_fichas WHERE oferta_id = ?`, ofertaID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var salida []fichaPostulacion
	for filas.Next() {
		var f fichaPostulacion
		if err := filas.Scan(&f.postulacionID, &f.claveFicha, &f.urlDetalle); err != nil {
			return nil, err
		}
		salida = append(salida, f)
	}
	return salida, filas.Err()
}

type fichaPostulacion struct {
	postulacionID []byte
	claveFicha    string
	urlDetalle    string
}

// RegistrarFichaPostulacion asocia una URL/ficha adicional a una postulación existente de manera idempotente.
func (a *Almacen) RegistrarFichaPostulacion(ctx context.Context, postulacionID, ofertaID, urlDetalle, origen string) error {
	pID, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	oID, err := idBytes(ofertaID)
	if err != nil {
		return err
	}
	return a.enTx(ctx, func(tx *sql.Tx) error {
		return a.registrarFichaTx(ctx, tx, pID, oID, urlDetalle, origen, time.Now().UTC(), false)
	})
}
