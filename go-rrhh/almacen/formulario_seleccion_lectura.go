package almacen

import (
	"context"
	"database/sql"
	"strconv"
	"time"
)

// FormularioSeleccionGuardado es el formulario ya enviado. Las claves de Respuestas son las mismas de la pantalla.
type FormularioSeleccionGuardado struct {
	ID           string            `json:"id"`
	RegistradoEn time.Time         `json:"registrado_en"`
	Respuestas   map[string]string `json:"respuestas"`
}

// columnasInternasFormulario son las columnas que no se muestran a la persona.
var columnasInternasFormulario = map[string]bool{
	"postulacion_id": true, "registrado_por": true, "cedula_hmac": true,
}

// FormularioSeleccionDe devuelve el formulario enviado con esa cédula, o nil si todavía no hay ninguno.
func (a *Almacen) FormularioSeleccionDe(ctx context.Context, cedula string) (*FormularioSeleccionGuardado, error) {
	filas, err := a.db.QueryContext(ctx, `SELECT * FROM formularios_seleccion WHERE cedula_hmac = ?`, a.claves.Pseudonimo(cedula))
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	if !filas.Next() {
		return nil, filas.Err()
	}
	guardado, err := a.leerFila(filas)
	if err != nil {
		return nil, err
	}
	return guardado, nil
}

// ListarFormulariosSeleccion devuelve todos los formularios enviados, los más recientes primero.
func (a *Almacen) ListarFormulariosSeleccion(ctx context.Context, f FiltroPersonas) ([]FormularioSeleccionGuardado, error) {
	donde, args, err := a.sobreCedulas(ctx, f, "cedula_hmac")
	if err != nil {
		return nil, err
	}
	filas, err := a.db.QueryContext(ctx, `SELECT * FROM formularios_seleccion WHERE `+donde+` ORDER BY registrado_en DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	lista := []FormularioSeleccionGuardado{}
	for filas.Next() {
		guardado, err := a.leerFila(filas)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *guardado)
	}
	return lista, filas.Err()
}

// leerFila convierte la fila actual en un formulario con las claves de la pantalla.
func (a *Almacen) leerFila(filas *sql.Rows) (*FormularioSeleccionGuardado, error) {
	columnas, err := filas.Columns()
	if err != nil {
		return nil, err
	}
	valores := make([]any, len(columnas))
	punteros := make([]any, len(columnas))
	for i := range valores {
		punteros[i] = &valores[i]
	}
	if err := filas.Scan(punteros...); err != nil {
		return nil, err
	}

	booleanos := map[string]bool{"certificado_discapacidad": true}
	for _, c := range booleanosFormulario {
		booleanos[c] = true
	}
	guardado := &FormularioSeleccionGuardado{Respuestas: map[string]string{}}
	for i, columna := range columnas {
		if columnasInternasFormulario[columna] {
			continue
		}
		valor := valores[i]
		switch columna {
		case "id":
			if b, ok := valor.([]byte); ok {
				guardado.ID = idTexto(b)
			}
			continue
		case "cedula_cifrada":
			if cifrada, ok := valor.([]byte); ok {
				cedulaTexto, err := a.claves.Descifrar(cifrada)
				if err != nil {
					return nil, err
				}
				guardado.Respuestas["numero_identificacion"] = cedulaTexto
			}
			continue
		case "registrado_en":
			if t, ok := valor.(time.Time); ok {
				guardado.RegistradoEn = t
			}
			continue
		}
		switch v := valor.(type) {
		case []byte:
			guardado.Respuestas[columna] = string(v)
		case string:
			guardado.Respuestas[columna] = v
		case time.Time:
			guardado.Respuestas[columna] = v.Format("2006-01-02")
		case int64:
			if booleanos[columna] {
				guardado.Respuestas[columna] = map[bool]string{true: "Sí", false: "No"}[v == 1]
			} else {
				guardado.Respuestas[columna] = strconv.FormatInt(v, 10)
			}
		}
	}
	return guardado, nil
}
