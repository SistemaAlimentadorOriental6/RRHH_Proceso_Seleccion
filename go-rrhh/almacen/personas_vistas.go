package almacen

import (
	"context"
	"time"
)

// MarcarPersonaVista guarda (o quita) la marca «visto» de un usuario sobre una persona.
func (a *Almacen) MarcarPersonaVista(ctx context.Context, usuario, personaID string, visto bool) error {
	id, err := idBytes(personaID)
	if err != nil {
		return err
	}
	if visto {
		_, err = a.db.ExecContext(ctx,
			`INSERT INTO personas_vistas (usuario, persona_id, visto_en) VALUES (?, ?, ?)
			 ON DUPLICATE KEY UPDATE visto_en = VALUES(visto_en)`, usuario, id, time.Now().UTC())
		return err
	}
	_, err = a.db.ExecContext(ctx, `DELETE FROM personas_vistas WHERE usuario = ? AND persona_id = ?`, usuario, id)
	return err
}

// personasVistas devuelve las personas que el usuario ya marcó (clave: persona_id binario).
func (a *Almacen) personasVistas(ctx context.Context, usuario string) (map[string]bool, error) {
	filas, err := a.db.QueryContext(ctx, `SELECT persona_id FROM personas_vistas WHERE usuario = ?`, usuario)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	vistas := map[string]bool{}
	for filas.Next() {
		var id []byte
		if err := filas.Scan(&id); err != nil {
			return nil, err
		}
		vistas[string(id)] = true
	}
	return vistas, filas.Err()
}
