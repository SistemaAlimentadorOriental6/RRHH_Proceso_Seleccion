package almacen

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go-rrhh/modelos"
	"go-rrhh/utilidades"
)

// situacionCedula compara a quien pide validar con la reserva y la postulación original de su cédula.
type situacionCedula struct {
	mismaOferta  bool // su vacante es la de la reserva
	mismaFicha   bool // su ficha es la que reservó
	esLaOriginal bool // su postulación o su ficha ya son de la original
	hayOriginal  bool // la original ya está guardada
	conDictamen  bool // la original quedó apta o no apta
}

// decidirCedula devuelve el motivo de la omisión ("" si puede validar) y si quien pregunta es la
// propia original ya terminada.
func decidirCedula(s situacionCedula) (motivo string, propia bool) {
	// Una ficha nueva solo es la dueña mientras la original no exista; después manda lo guardado.
	duena := s.mismaOferta && (s.esLaOriginal || (s.mismaFicha && !s.hayOriginal))
	switch {
	case duena && !s.conDictamen:
		return "", false
	case s.conDictamen:
		return modelos.OmisionValidacionPrevia, duena
	case s.hayOriginal:
		return modelos.OmisionPostulacionPrevia, false
	}
	return modelos.OmisionValidacionEnCurso, false
}

// sqlSinConfirmar son las que quedaron en revisión porque la cédula no resultó ser de esa persona (sin
// error de proceso; las de datos del RUNT sí lo traen y sí cuentan).
const sqlSinConfirmar = `(po.etapa_actual = 'identidad_en_revision' AND COALESCE(po.error_proceso, '') = '')`

// La original es la postulación más antigua con trabajo hecho. No cuentan las omitidas ni las que
// no confirmaron la cédula.
const sqlOriginalHistorica = `
SELECT po.oferta_id, COALESCE(pf.url_detalle, ''), po.creado_en
  FROM postulaciones po
  JOIN personas pe ON pe.id = po.persona_id
  LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
 WHERE pe.cedula_hmac = ? AND po.omision IS NULL
   AND NOT ` + sqlSinConfirmar + `
 ORDER BY (po.dictamen <> 'pendiente') DESC,
          EXISTS (SELECT 1 FROM validaciones v WHERE v.postulacion_id = po.id AND v.origen_reuso_id IS NULL) DESC,
          po.creado_en, po.id
 LIMIT 1`

// ReservarCedula implementa orquestador.ControlCedula. La fila de reservas_cedula (única por cédula)
// hace atómica la reserva: entre dos cuentas simultáneas solo una puede validar.
//
// shortcut: dos análisis simultáneos de la MISMA ficha pasan ambos; hoy lo impide que no corren dos
// análisis de una vacante a la vez. Añadir un lease si eso cambia.
func (a *Almacen) ReservarCedula(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato) (*modelos.Omision, error) {
	digitos := soloDigitos(c.Cedula)
	if len(digitos) < 6 {
		return nil, nil
	}
	hmac := a.claves.Pseudonimo("cc:" + digitos)
	ofertaID, err := a.asegurarOferta(ctx, oferta)
	if err != nil {
		return nil, err
	}
	ficha := utilidades.HashClaveFicha(c.URLDetalle)

	// Con historial anterior a esta tabla, la reserva nace a nombre de la postulación original. Se lee
	// fuera de la transacción para que la primera sentencia de esta ya tome el bloqueo y sus lecturas vean
	// lo que confirmó quien lo tenía antes.
	semillaOferta, semillaFicha, semillaFecha := ofertaID, ficha, time.Now().UTC()
	var ofertaVieja []byte
	var urlVieja string
	var fechaVieja time.Time
	switch err := a.db.QueryRowContext(ctx, sqlOriginalHistorica, hmac).Scan(&ofertaVieja, &urlVieja, &fechaVieja); {
	case err == nil:
		semillaOferta, semillaFicha, semillaFecha = ofertaVieja, utilidades.HashClaveFicha(urlVieja), fechaVieja
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}

	var omision *modelos.Omision
	err = a.enTx(ctx, func(tx *sql.Tx) error {
		omision = nil
		var duenaOferta []byte
		var duenaFicha string
		var creada time.Time
		if err := exec(ctx, tx,
			`INSERT INTO reservas_cedula (cedula_hmac, oferta_id, ficha_hash, creada_en) VALUES (?,?,?,?)
			 ON DUPLICATE KEY UPDATE cedula_hmac = cedula_hmac`,
			hmac, semillaOferta, semillaFicha, semillaFecha); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx,
			`SELECT oferta_id, ficha_hash, creada_en FROM reservas_cedula WHERE cedula_hmac = ? FOR UPDATE`,
			hmac).Scan(&duenaOferta, &duenaFicha, &creada); err != nil {
			return err
		}

		if err := apartarSinConfirmarTx(ctx, tx, hmac, ofertaID, c); err != nil {
			return err
		}

		s := situacionCedula{
			mismaOferta: string(duenaOferta) == string(ofertaID),
			mismaFicha:  ficha != "" && ficha == duenaFicha,
		}
		var original []byte
		var dictamen, titulo string
		fecha := creada
		propiaID, _ := idBytes(c.PostulacionID) // nil si aún no tiene postulación
		err := tx.QueryRowContext(ctx,
			`SELECT po.id, po.dictamen, po.creado_en FROM postulaciones po JOIN personas pe ON pe.id = po.persona_id
			  WHERE pe.cedula_hmac = ? AND po.oferta_id = ? AND po.omision IS NULL
			    AND (po.id = ? OR NOT `+sqlSinConfirmar+`)`,
			hmac, duenaOferta, propiaID).Scan(&original, &dictamen, &fecha)
		switch {
		case err == nil:
			s.hayOriginal = true
			s.conDictamen = dictamen == "apto" || dictamen == "no_apto"
			s.esLaOriginal = c.PostulacionID == idTexto(original)
			if !s.esLaOriginal && s.mismaOferta && c.URLDetalle != "" {
				id, _, ok, err := resolverPostulacionPorFichaTx(ctx, tx, ofertaID, c.URLDetalle)
				if err != nil {
					return err
				}
				s.esLaOriginal = ok && string(id) == string(original)
			}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}

		motivo, propia := decidirCedula(s)
		if motivo == "" {
			return nil
		}
		if err := tx.QueryRowContext(ctx, `SELECT titulo FROM ofertas WHERE id = ?`, duenaOferta).Scan(&titulo); err != nil {
			return err
		}
		omision = &modelos.Omision{Motivo: motivo, Fecha: fecha, OfertaTitulo: titulo, Propia: propia}
		if s.hayOriginal {
			omision.PostulacionID = idTexto(original)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return omision, nil
}

// apartarSinConfirmarTx saca de la cédula a OTRA postulación de la vacante que la usó sin confirmarla:
// solo cabe una por persona y vacante, y el titular real heredaría la fila ajena. Pasa a una persona
// provisional y conserva todo lo demás.
func apartarSinConfirmarTx(ctx context.Context, tx *sql.Tx, hmac string, ofertaID []byte, c *modelos.Candidato) error {
	var ajena []byte
	err := tx.QueryRowContext(ctx,
		`SELECT po.id FROM postulaciones po JOIN personas pe ON pe.id = po.persona_id
		  WHERE pe.cedula_hmac = ? AND po.oferta_id = ? AND `+sqlSinConfirmar, hmac, ofertaID).Scan(&ajena)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || c.PostulacionID == idTexto(ajena) {
		return err
	}
	if c.URLDetalle != "" {
		id, _, ok, err := resolverPostulacionPorFichaTx(ctx, tx, ofertaID, c.URLDetalle)
		if err != nil || (ok && string(id) == string(ajena)) {
			return err
		}
	}
	provisional, err := nuevoID()
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	// La clave "revision:<postulación>" no coincide con ninguna cédula; la cifrada queda como estaba.
	if err := exec(ctx, tx,
		`INSERT INTO personas (id, cedula_hmac, cedula_cifrada, creado_en, actualizado_en)
		 SELECT ?, SHA2(CONCAT('revision:', ?), 256), pe.cedula_cifrada, ?, ?
		   FROM postulaciones po JOIN personas pe ON pe.id = po.persona_id WHERE po.id = ?`,
		provisional, idTexto(ajena), ahora, ahora, ajena); err != nil {
		return err
	}
	return exec(ctx, tx, `UPDATE postulaciones SET persona_id = ? WHERE id = ?`, provisional, ajena)
}

// LiberarCedula implementa orquestador.ControlCedula: solo la vacante que la reservó puede soltarla.
//
// shortcut: quien quedó omitido mientras la cédula estuvo reservada por error sigue omitido; se corrige
// a mano si llega a pasar.
func (a *Almacen) LiberarCedula(ctx context.Context, oferta modelos.OfertaLaboral, c *modelos.Candidato) error {
	digitos := soloDigitos(c.Cedula)
	if len(digitos) < 6 {
		return nil
	}
	ofertaID, err := a.asegurarOferta(ctx, oferta)
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx, `DELETE FROM reservas_cedula WHERE cedula_hmac = ? AND oferta_id = ?`,
		a.claves.Pseudonimo("cc:"+digitos), ofertaID)
	return err
}
