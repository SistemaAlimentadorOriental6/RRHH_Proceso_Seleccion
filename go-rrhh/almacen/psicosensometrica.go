package almacen

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Estados de la prueba psicosensométrica en SIMA (migración 020).
const (
	PsicoCompletado = "completado"
	PsicoError      = "error"
)

// ErrSinFormularioSeleccion indica que la persona no ha diligenciado el formulario de selección, de donde salen sus datos.
var ErrSinFormularioSeleccion = errors.New("la persona aún no ha diligenciado el formulario de selección")

// ErrPsicoYaCompletada indica que SIMA ya creó el evaluado de esa persona: no se vuelve a registrar.
var ErrPsicoYaCompletada = errors.New("la prueba psicosensométrica de esta persona ya está completada")

// ErrPsicoRegistradaSima impide reemplazar con un PDF cargado una prueba que SIMA ya registró.
var ErrPsicoRegistradaSima = errors.New("la prueba psicosensométrica de esta persona ya se registró en SIMA")

// DatosPsicosensometrica es lo necesario para registrar a la persona en SIMA.
type DatosPsicosensometrica struct {
	Cedula     string
	FechaCita  string            // AAAA-MM-DD: el día en que presenta la prueba
	Respuestas map[string]string // formulario de selección, con las claves de la pantalla
}

// PruebaPsicosensometrica es el resultado guardado (sin la captura, que se pide aparte).
type PruebaPsicosensometrica struct {
	ID            string    `json:"id"`
	PostulacionID string    `json:"postulacion_id"`
	FechaPrueba   string    `json:"fecha_prueba"`
	Estado        string    `json:"estado"`
	Mensaje       string    `json:"mensaje"`
	URLSima       string    `json:"url_sima,omitempty"`
	TieneCaptura  bool      `json:"tiene_captura"`
	PDFCargado    bool      `json:"pdf_cargado"` // se completó cargando el PDF, sin SIMA
	RegistradaEn  time.Time `json:"registrada_en"`
}

// DatosParaPsicosensometrica reúne la cédula, el día de la cita confirmada y el formulario de selección de la
// postulación. Devuelve ErrPsicoYaCompletada si SIMA ya la tiene.
func (a *Almacen) DatosParaPsicosensometrica(ctx context.Context, postulacionID string) (DatosPsicosensometrica, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return DatosPsicosensometrica{}, ErrPostulacionNoEncontrada
	}
	var estado sql.NullString
	if err := a.db.QueryRowContext(ctx,
		`SELECT estado FROM pruebas_psicosensometricas WHERE postulacion_id = ?`, postulacion).Scan(&estado); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return DatosPsicosensometrica{}, err
	}
	if estado.String == PsicoCompletado {
		return DatosPsicosensometrica{}, ErrPsicoYaCompletada
	}

	var (
		cedulaCifrada []byte
		d             DatosPsicosensometrica
	)
	err = a.db.QueryRowContext(ctx,
		`SELECT pe.cedula_cifrada, DATE_FORMAT(c.fecha_cita, '%Y-%m-%d')
		   FROM postulaciones po
		   JOIN personas pe ON pe.id = po.persona_id
		   JOIN citaciones c ON c.postulacion_id = po.id AND c.estado = ?
		  WHERE po.id = ?
		  ORDER BY c.fecha_cita DESC LIMIT 1`, CitConfirmada, postulacion).Scan(&cedulaCifrada, &d.FechaCita)
	if errors.Is(err, sql.ErrNoRows) {
		return DatosPsicosensometrica{}, ErrPostulacionNoEncontrada
	}
	if err != nil {
		return DatosPsicosensometrica{}, err
	}
	if d.Cedula, err = a.claves.Descifrar(cedulaCifrada); err != nil {
		return DatosPsicosensometrica{}, err
	}
	formulario, err := a.FormularioSeleccionDe(ctx, d.Cedula)
	if err != nil {
		return DatosPsicosensometrica{}, err
	}
	if formulario == nil {
		return DatosPsicosensometrica{}, ErrSinFormularioSeleccion
	}
	d.Respuestas = formulario.Respuestas
	return d, nil
}

// GuardarPsicosensometrica guarda el resultado del proceso en SIMA. Un registro con error se reemplaza al
// reintentar; uno completado no se toca (DatosParaPsicosensometrica ya lo impide antes de ir a SIMA).
func (a *Almacen) GuardarPsicosensometrica(ctx context.Context, usuarioID, postulacionID, fechaPrueba, estado, mensaje, urlSima string, captura []byte) (PruebaPsicosensometrica, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return PruebaPsicosensometrica{}, ErrPostulacionNoEncontrada
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return PruebaPsicosensometrica{}, err
	}
	id, err := nuevoID()
	if err != nil {
		return PruebaPsicosensometrica{}, err
	}
	if len(mensaje) > 500 {
		mensaje = mensaje[:500]
	}
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO pruebas_psicosensometricas
		   (id, postulacion_id, registrada_por, fecha_prueba, estado, mensaje, url_sima, captura, registrada_en)
		 VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?)
		 ON DUPLICATE KEY UPDATE
		   registrada_por = IF(estado = 'completado', registrada_por, VALUES(registrada_por)),
		   fecha_prueba   = IF(estado = 'completado', fecha_prueba, VALUES(fecha_prueba)),
		   mensaje        = IF(estado = 'completado', mensaje, VALUES(mensaje)),
		   url_sima       = IF(estado = 'completado', url_sima, VALUES(url_sima)),
		   captura        = IF(estado = 'completado', captura, VALUES(captura)),
		   registrada_en  = IF(estado = 'completado', registrada_en, VALUES(registrada_en)),
		   estado         = IF(estado = 'completado', estado, VALUES(estado))`,
		id, postulacion, cuenta, fechaPrueba, estado, mensaje, urlSima, captura, time.Now().UTC())
	if err != nil {
		return PruebaPsicosensometrica{}, err
	}
	lista, err := a.leerPsicosensometricas(ctx, `p.postulacion_id = ?`, postulacion)
	if err != nil {
		return PruebaPsicosensometrica{}, err
	}
	if len(lista) == 0 {
		return PruebaPsicosensometrica{}, errors.New("la prueba se guardó pero no se pudo volver a leer")
	}
	return lista[0], nil
}

// Psicosensometricas devuelve los resultados de las personas que cumplen el filtro.
func (a *Almacen) Psicosensometricas(ctx context.Context, f FiltroPersonas) ([]PruebaPsicosensometrica, error) {
	donde, args := f.sobrePostulaciones("p.postulacion_id")
	return a.leerPsicosensometricas(ctx, donde, args...)
}

// CapturaPsicosensometrica devuelve el JPEG del formulario lleno (nil si no hay).
func (a *Almacen) CapturaPsicosensometrica(ctx context.Context, postulacionID string) ([]byte, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return nil, nil
	}
	var captura []byte
	err = a.db.QueryRowContext(ctx,
		`SELECT captura FROM pruebas_psicosensometricas WHERE postulacion_id = ?`, postulacion).Scan(&captura)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return captura, err
}

// DatosParaInformePsicosensometrica devuelve la cédula y el momento en que se registró a la persona en SIMA.
// ErrPostulacionNoEncontrada si no está registrada (completada) en SIMA.
func (a *Almacen) DatosParaInformePsicosensometrica(ctx context.Context, postulacionID string) (cedula string, registrada time.Time, err error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return "", time.Time{}, ErrPostulacionNoEncontrada
	}
	var cedulaCifrada []byte
	err = a.db.QueryRowContext(ctx,
		`SELECT pe.cedula_cifrada, p.registrada_en
		   FROM pruebas_psicosensometricas p
		   JOIN postulaciones po ON po.id = p.postulacion_id
		   JOIN personas pe ON pe.id = po.persona_id
		  WHERE p.postulacion_id = ? AND p.estado = ? AND p.clave_almacen IS NULL`, postulacion, PsicoCompletado).Scan(&cedulaCifrada, &registrada)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, ErrPostulacionNoEncontrada
	}
	if err != nil {
		return "", time.Time{}, err
	}
	cedula, err = a.claves.Descifrar(cedulaCifrada)
	return cedula, registrada, err
}

// GuardarInformePsicosensometrica guarda (o reemplaza) el PDF del informe de SIMA.
func (a *Almacen) GuardarInformePsicosensometrica(ctx context.Context, postulacionID string, pdf []byte) error {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return ErrPostulacionNoEncontrada
	}
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO informes_psicosensometricos (postulacion_id, pdf, obtenido_en) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE pdf = VALUES(pdf), obtenido_en = VALUES(obtenido_en)`,
		postulacion, pdf, time.Now().UTC())
	return err
}

// InformePsicosensometrica devuelve el PDF del informe (nil si no se ha traído).
func (a *Almacen) InformePsicosensometrica(ctx context.Context, postulacionID string) ([]byte, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return nil, nil
	}
	var pdf []byte
	err = a.db.QueryRowContext(ctx,
		`SELECT pdf FROM informes_psicosensometricos WHERE postulacion_id = ?`, postulacion).Scan(&pdf)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return pdf, err
}

// DatosParaPDFPsicosensometrica devuelve la cédula y el día de la cita confirmada, para cargar el PDF del resultado.
// ErrPsicoRegistradaSima si SIMA ya la registró; un PDF cargado antes sí se puede reemplazar.
func (a *Almacen) DatosParaPDFPsicosensometrica(ctx context.Context, postulacionID string) (cedula, fechaCita string, err error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return "", "", ErrPostulacionNoEncontrada
	}
	var enSima bool
	if err := a.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM pruebas_psicosensometricas WHERE postulacion_id = ? AND estado = ? AND clave_almacen IS NULL)`,
		postulacion, PsicoCompletado).Scan(&enSima); err != nil {
		return "", "", err
	}
	if enSima {
		return "", "", ErrPsicoRegistradaSima
	}
	var cedulaCifrada []byte
	err = a.db.QueryRowContext(ctx,
		`SELECT pe.cedula_cifrada, DATE_FORMAT(c.fecha_cita, '%Y-%m-%d')
		   FROM postulaciones po
		   JOIN personas pe ON pe.id = po.persona_id
		   JOIN citaciones c ON c.postulacion_id = po.id AND c.estado = ?
		  WHERE po.id = ?
		  ORDER BY c.fecha_cita DESC LIMIT 1`, CitConfirmada, postulacion).Scan(&cedulaCifrada, &fechaCita)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrPostulacionNoEncontrada
	}
	if err != nil {
		return "", "", err
	}
	cedula, err = a.claves.Descifrar(cedulaCifrada)
	return cedula, fechaCita, err
}

// GuardarPDFPsicosensometrica deja la prueba completada con el PDF que está en S3 en clave. Reemplaza un error de
// SIMA o un PDF anterior; una registrada en SIMA no se toca. El orden importa: MariaDB asigna de izquierda a derecha.
func (a *Almacen) GuardarPDFPsicosensometrica(ctx context.Context, usuarioID, postulacionID, fechaPrueba, clave string) (PruebaPsicosensometrica, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return PruebaPsicosensometrica{}, ErrPostulacionNoEncontrada
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return PruebaPsicosensometrica{}, err
	}
	id, err := nuevoID()
	if err != nil {
		return PruebaPsicosensometrica{}, err
	}
	const enSima = `estado = 'completado' AND clave_almacen IS NULL`
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO pruebas_psicosensometricas
		   (id, postulacion_id, registrada_por, fecha_prueba, estado, mensaje, clave_almacen, registrada_en)
		 VALUES (?, ?, ?, ?, 'completado', 'Completada con el PDF cargado', ?, ?)
		 ON DUPLICATE KEY UPDATE
		   registrada_por = IF(`+enSima+`, registrada_por, VALUES(registrada_por)),
		   fecha_prueba   = IF(`+enSima+`, fecha_prueba, VALUES(fecha_prueba)),
		   mensaje        = IF(`+enSima+`, mensaje, VALUES(mensaje)),
		   url_sima       = IF(`+enSima+`, url_sima, NULL),
		   captura        = IF(`+enSima+`, captura, NULL),
		   registrada_en  = IF(`+enSima+`, registrada_en, VALUES(registrada_en)),
		   clave_almacen  = IF(`+enSima+`, clave_almacen, VALUES(clave_almacen)),
		   estado         = IF(`+enSima+`, estado, VALUES(estado))`,
		id, postulacion, cuenta, fechaPrueba, clave, time.Now().UTC())
	if err != nil {
		return PruebaPsicosensometrica{}, err
	}
	lista, err := a.leerPsicosensometricas(ctx, `p.postulacion_id = ?`, postulacion)
	if err != nil {
		return PruebaPsicosensometrica{}, err
	}
	if len(lista) == 0 {
		return PruebaPsicosensometrica{}, errors.New("la prueba se guardó pero no se pudo volver a leer")
	}
	if !lista[0].PDFCargado { // SIMA la completó mientras se subía el archivo
		return PruebaPsicosensometrica{}, ErrPsicoRegistradaSima
	}
	return lista[0], nil
}

// ClavePDFPsicosensometrica devuelve la clave en S3 del PDF cargado ("" si no hay).
func (a *Almacen) ClavePDFPsicosensometrica(ctx context.Context, postulacionID string) (string, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return "", nil
	}
	var clave sql.NullString
	err = a.db.QueryRowContext(ctx,
		`SELECT clave_almacen FROM pruebas_psicosensometricas WHERE postulacion_id = ?`, postulacion).Scan(&clave)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return clave.String, err
}

// leerPsicosensometricas carga los resultados que cumplen la condición (solo se pasan constantes del código).
func (a *Almacen) leerPsicosensometricas(ctx context.Context, condicion string, args ...any) ([]PruebaPsicosensometrica, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT p.id, p.postulacion_id, DATE_FORMAT(p.fecha_prueba, '%Y-%m-%d'), p.estado, p.mensaje,
		        COALESCE(p.url_sima, ''), p.captura IS NOT NULL, p.clave_almacen IS NOT NULL, p.registrada_en
		   FROM pruebas_psicosensometricas p
		  WHERE `+condicion+`
		  ORDER BY p.registrada_en DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	lista := []PruebaPsicosensometrica{}
	for filas.Next() {
		var (
			id, postulacion []byte
			p               PruebaPsicosensometrica
		)
		if err := filas.Scan(&id, &postulacion, &p.FechaPrueba, &p.Estado, &p.Mensaje, &p.URLSima, &p.TieneCaptura, &p.PDFCargado, &p.RegistradaEn); err != nil {
			return nil, err
		}
		p.ID = idTexto(id)
		p.PostulacionID = idTexto(postulacion)
		lista = append(lista, p)
	}
	return lista, filas.Err()
}
