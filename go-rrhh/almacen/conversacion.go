package almacen

import (
	"context"
	"fmt"
	"time"
)

// MensajeConversacion es un mensaje de la conversación de una citación, tal como se muestra en la pantalla.
type MensajeConversacion struct {
	Sentido  string    `json:"sentido"` // saliente | entrante
	Tipo     string    `json:"tipo"`    // plantilla | texto | boton
	Texto    string    `json:"texto"`
	CreadoEn time.Time `json:"creadoEn"`
}

// RegistrarMensaje guarda un mensaje de la conversación, cifrado. Los errores se devuelven para que quien llama
// decida; un fallo aquí no debe impedir el envío ni la respuesta.
func (a *Almacen) RegistrarMensaje(ctx context.Context, postulacionID, sentido, tipo, texto string) error {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	cifrado, err := a.claves.Cifrar(texto)
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO mensajes_citacion (postulacion_id, sentido, tipo, contenido, creado_en) VALUES (?,?,?,?,?)`,
		postulacion, sentido, tipo, cifrado, time.Now().UTC())
	return err
}

// ConversacionDe devuelve los mensajes de la postulación en orden, descifrados.
func (a *Almacen) ConversacionDe(ctx context.Context, postulacionID string) ([]MensajeConversacion, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return nil, err
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT sentido, tipo, contenido, creado_en FROM mensajes_citacion WHERE postulacion_id = ? ORDER BY id`, postulacion)
	if err != nil {
		return nil, traducirCitacion(err)
	}
	defer filas.Close()
	lista := []MensajeConversacion{}
	for filas.Next() {
		var m MensajeConversacion
		var cifrado []byte
		if err := filas.Scan(&m.Sentido, &m.Tipo, &cifrado, &m.CreadoEn); err != nil {
			return nil, traducirCitacion(err)
		}
		if m.Texto, err = a.claves.Descifrar(cifrado); err != nil {
			return nil, fmt.Errorf("no se pudo descifrar un mensaje (¿cambió RRHH_CLAVE_CIFRADO?): %w", err)
		}
		lista = append(lista, m)
	}
	return lista, traducirCitacion(filas.Err())
}
