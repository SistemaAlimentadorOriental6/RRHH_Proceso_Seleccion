package almacen

import (
	"context"
)

// Asistente es una persona que confirmó que viene a la cita (respondió Sí, o eligió una fecha al reagendar).
type Asistente struct {
	PostulacionID string `json:"postulacion_id"`
	Fecha         string `json:"fecha"` // AAAA-MM-DD
	Hora          string `json:"hora"`  // HH:MM
	Nombre        string `json:"nombre"`
	Indice        int    `json:"indice"` // número de la persona en su vacante: arma la ruta de su flujo
	VacanteID     string `json:"vacante_id"`
	VacanteTitulo string `json:"vacante_titulo"`
}

// AsistentesEntre lista a quienes confirmaron su cita entre desde y hasta (AAAA-MM-DD, incluidos), por día y hora.
// Lo que alimenta el calendario es la citación misma: su fecha ya es la que la persona eligió.
func (a *Almacen) AsistentesEntre(ctx context.Context, desde, hasta string) ([]Asistente, error) {
	lista, err := a.asistentesDe(ctx,
		`SELECT c.postulacion_id, po.oferta_id, DATE_FORMAT(c.fecha_cita, '%Y-%m-%d'), TIME_FORMAT(c.hora_cita, '%H:%i'),
		        COALESCE(pf.nombre, ''), COALESCE(pf.indice, 0), o.id_computrabajo, o.titulo
		   FROM citaciones c
		   JOIN postulaciones po ON po.id = c.postulacion_id
		   JOIN ofertas o ON o.id = po.oferta_id
		   LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
		  WHERE c.estado = ? AND c.fecha_cita BETWEEN ? AND ?
		  ORDER BY c.fecha_cita, c.hora_cita, pf.nombre`, CitConfirmada, desde, hasta)
	return lista, traducirCitacion(err)
}

// asistentesDe ejecuta una consulta con las columnas de AsistentesEntre y renumera a las personas como lo hace la pantalla.
// Los errores salen sin traducir: cada llamador conoce su tabla.
func (a *Almacen) asistentesDe(ctx context.Context, consulta string, args ...any) ([]Asistente, error) {
	filas, err := a.db.QueryContext(ctx, consulta, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	lista := []Asistente{}
	ofertas := map[string][]byte{} // id_computrabajo -> oferta, para renumerar como lo hace la pantalla
	for filas.Next() {
		var as Asistente
		var postulacion, oferta []byte
		if err := filas.Scan(&postulacion, &oferta, &as.Fecha, &as.Hora, &as.Nombre, &as.Indice, &as.VacanteID, &as.VacanteTitulo); err != nil {
			return nil, err
		}
		as.PostulacionID = idTexto(postulacion)
		ofertas[as.VacanteID] = oferta
		lista = append(lista, as)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	filas.Close()

	// El número guardado en el perfil puede repetirse entre personas; la pantalla usa el que reconstruye candidatosDe
	// (indicesUnicos), y es el que forma la ruta del flujo de cada una.
	indices := map[string]map[string]int{} // vacante -> postulación -> número
	for vacante, oferta := range ofertas {
		candidatos, err := a.candidatosDe(ctx, oferta, true, false)
		if err != nil {
			return nil, err
		}
		indices[vacante] = make(map[string]int, len(candidatos))
		for _, c := range candidatos {
			indices[vacante][c.PostulacionID] = c.Indice
		}
	}
	for i := range lista {
		if n, ok := indices[lista[i].VacanteID][lista[i].PostulacionID]; ok {
			lista[i].Indice = n
		}
	}
	return lista, nil
}
