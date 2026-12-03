package almacen

import (
	"context"
	"time"

	"go-rrhh/modelos"
)

// estadosComunicados son los de una citación cuyo mensaje ya salió hacia la persona.
var estadosComunicados = map[string]bool{
	"invitada": true, "confirmada": true, "rechazada": true, "esperando_opcion": true, "sin_disponibilidad": true,
}

// citacionesPorPostulacion lee el estado de todas las citaciones (clave: id binario de la postulación).
func (a *Almacen) citacionesPorPostulacion(ctx context.Context) (map[string]modelos.ResumenCitacion, error) {
	filas, err := a.db.QueryContext(ctx, `SELECT postulacion_id, estado, invitada_en FROM citaciones`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	salida := map[string]modelos.ResumenCitacion{}
	for filas.Next() {
		var id []byte
		var estado string
		var invitada *time.Time
		if err := filas.Scan(&id, &estado, &invitada); err != nil {
			return nil, err
		}
		salida[string(id)] = modelos.ResumenCitacion{Estado: estado, InvitadaEn: invitada, Comunicada: estadosComunicados[estado]}
	}
	return salida, filas.Err()
}

// citacionDePersona toma la citación de la postulación principal o, si no, la de otra postulación de la misma persona
// (con la deduplicación la principal puede no ser la que se citó); prefiere la ya comunicada.
func citacionDePersona(citaciones map[string]modelos.ResumenCitacion, c cabeceraPostulacion) *modelos.ResumenCitacion {
	var elegida *modelos.ResumenCitacion
	probar := func(id []byte) {
		if ci, ok := citaciones[string(id)]; ok && (elegida == nil || (ci.Comunicada && !elegida.Comunicada)) {
			elegida = &ci
		}
	}
	probar(c.postulacionID)
	for _, r := range c.relacionadas {
		if b, err := idBytes(r.PostulacionID); err == nil {
			probar(b)
		}
	}
	return elegida
}
