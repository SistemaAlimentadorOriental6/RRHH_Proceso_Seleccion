package almacen

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"go-rrhh/modelos"
)

// MaxReintentosTecnicos limita los reintentos automáticos tras fallos transitorios de portales/red.
const MaxReintentosTecnicos = 3

var escalonBackoffTecnico = []time.Duration{
	10 * time.Minute,
	1 * time.Hour,
	6 * time.Hour,
}

// ProximoReintentoTecnico devuelve el instante del próximo reintento automático con backoff
// exponencial, o nil cuando se alcanzó el máximo de intentos permitidos.
func ProximoReintentoTecnico(intentos int, ahora time.Time) *time.Time {
	if intentos <= 0 || intentos >= MaxReintentosTecnicos {
		return nil
	}
	idx := intentos - 1
	if idx >= len(escalonBackoffTecnico) {
		idx = len(escalonBackoffTecnico) - 1
	}
	t := ahora.UTC().Add(escalonBackoffTecnico[idx])
	return &t
}

func calcularEstadoReintento(c *modelos.Candidato, reintentosActuales int, ahora time.Time) (tipoError sql.NullString, reintentos int, proximo sql.NullTime) {
	if c.TipoErrorProceso == modelos.TipoErrorDatosRevision || c.EstadoProceso == modelos.EstadoIdentidadEnRevision {
		return sql.NullString{String: modelos.TipoErrorDatosRevision, Valid: true}, 0, sql.NullTime{}
	}
	if strings.TrimSpace(c.ErrorProceso) == "" {
		return sql.NullString{}, 0, sql.NullTime{}
	}
	// Cortar un análisis no es un fallo del portal: ni gasta un reintento ni programa espera.
	if strings.HasSuffix(c.ErrorProceso, modelos.ErrorInterrumpido) {
		return sql.NullString{String: modelos.TipoErrorTransitorio, Valid: true}, reintentosActuales, sql.NullTime{}
	}
	nuevos := reintentosActuales + 1
	if nuevos > 255 {
		nuevos = 255
	}
	prox := ProximoReintentoTecnico(nuevos, ahora)
	var nullProx sql.NullTime
	if prox != nil {
		nullProx = sql.NullTime{Time: *prox, Valid: true}
	}
	return sql.NullString{String: modelos.TipoErrorTransitorio, Valid: true}, nuevos, nullProx
}

// ValidacionesVigentesDePersona consulta las validaciones más recientes y válidas (sin error técnico)
// que ya existan en la base para la misma cédula, excluyendo opcionalmente la oferta actual.
// Permite reutilizar resultados entre vacantes del mismo grupo o por correo sin repetir consultas externas.
func (a *Almacen) ValidacionesVigentesDePersona(ctx context.Context, cedula, excluirOfertaID string) ([]modelos.ValidacionVigente, error) {
	digitos := soloDigitos(cedula)
	if len(digitos) < 6 {
		return nil, nil
	}
	hmacPersona := a.claves.Pseudonimo("cc:" + digitos)
	var ofertaExcluir []byte
	if idCT := strings.TrimSpace(excluirOfertaID); idCT != "" {
		clave := ClaveOferta(idCT, "")
		_ = a.db.QueryRowContext(ctx, `SELECT id FROM ofertas WHERE id_computrabajo = ?`, clave).Scan(&ofertaExcluir)
	}

	consulta := `
		SELECT v.id, v.postulacion_id, o.id_computrabajo, v.fuente_codigo, v.resultado,
		       COALESCE(v.codigo_estado, ''), COALESCE(v.detalle, ''), v.datos, v.consultado_en
		  FROM validaciones v
		  JOIN postulaciones po ON po.id = v.postulacion_id
		  JOIN personas pe      ON pe.id = po.persona_id
		  JOIN ofertas o        ON o.id = po.oferta_id
		 WHERE pe.cedula_hmac = ?
		   AND v.resultado IN ('ok', 'rechazado', 'alerta')
		   AND v.datos IS NOT NULL`
	args := []any{hmacPersona}
	if len(ofertaExcluir) > 0 {
		consulta += ` AND po.oferta_id <> ?`
		args = append(args, ofertaExcluir)
	}
	consulta += ` ORDER BY v.consultado_en DESC, v.id DESC`

	filas, err := a.db.QueryContext(ctx, consulta, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	vistas := map[string]bool{}
	var salida []modelos.ValidacionVigente
	for filas.Next() {
		var valID, postID []byte
		var item modelos.ValidacionVigente
		if err := filas.Scan(&valID, &postID, &item.OfertaOrigenID, &item.FuenteCodigo,
			&item.Resultado, &item.CodigoEstado, &item.Detalle, &item.DatosJSON, &item.ConsultadoEn); err != nil {
			return nil, err
		}
		if vistas[item.FuenteCodigo] {
			continue
		}
		vistas[item.FuenteCodigo] = true
		item.ValidacionID = idTexto(valID)
		item.PostulacionOrigenID = idTexto(postID)
		salida = append(salida, item)
	}
	return salida, filas.Err()
}

// RegistrarReintentoTecnico actualiza el contador de reintentos y programa el siguiente intento
// con backoff exponencial, o marca el error como datos_revision si requiere intervención humana.
func (a *Almacen) RegistrarReintentoTecnico(ctx context.Context, postulacionID, tipoError, mensaje string, ahora time.Time) error {
	pID, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	return a.enTx(ctx, func(tx *sql.Tx) error {
		var actuales int
		if err := tx.QueryRowContext(ctx, `SELECT reintentos_tecnicos FROM postulaciones WHERE id = ?`, pID).Scan(&actuales); err != nil {
			return err
		}
		c := &modelos.Candidato{ErrorProceso: mensaje, TipoErrorProceso: tipoError}
		if tipoError == modelos.TipoErrorDatosRevision {
			c.EstadoProceso = modelos.EstadoIdentidadEnRevision
		}
		tErr, reint, prox := calcularEstadoReintento(c, actuales, ahora)
		etapa := "pendiente"
		if tipoError == modelos.TipoErrorDatosRevision {
			etapa = modelos.EstadoIdentidadEnRevision
		}
		return exec(ctx, tx,
			`UPDATE postulaciones
			    SET etapa_actual = ?,
			        verificacion_pendiente = 1,
			        error_proceso = ?,
			        tipo_error_proceso = ?,
			        reintentos_tecnicos = ?,
			        proximo_reintento_en = ?,
			        actualizado_en = ?
			  WHERE id = ?`,
			etapa, texto(mensaje, 255), tErr, reint, prox, ahora.UTC(), pID)
	})
}

// PostulacionesParaReintento devuelve las postulaciones activas de una oferta cuyo fallo transitorio
// ya cumplió su tiempo de backoff y no ha superado MaxReintentosTecnicos.
func (a *Almacen) PostulacionesParaReintento(ctx context.Context, idComputrabajo string, ahora time.Time) ([]modelos.Candidato, error) {
	clave := ClaveOferta(idComputrabajo, "")
	var ofertaID []byte
	err := a.db.QueryRowContext(ctx, `SELECT id FROM ofertas WHERE id_computrabajo = ?`, clave).Scan(&ofertaID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return a.candidatosDonde(ctx, false,
		`po.oferta_id = ? AND po.activa = 1
		 AND po.tipo_error_proceso = ?
		 AND po.reintentos_tecnicos < ?
		 AND (po.proximo_reintento_en IS NULL OR po.proximo_reintento_en <= ?)`,
		ofertaID, modelos.TipoErrorTransitorio, MaxReintentosTecnicos, ahora.UTC())
}
