package almacen

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ErrPostulacionNoEncontrada indica que la persona citada no existe en la base.
var ErrPostulacionNoEncontrada = errors.New("la persona citada no existe")

// ErrPruebaYaRegistrada indica que el formato de esa persona ya se diligenció: se muestra, no se vuelve a crear.
var ErrPruebaYaRegistrada = errors.New("el formato de esta persona ya fue diligenciado")

var (
	regexTelefonoConduccion = regexp.MustCompile(`^\+?[\d\s()-]{7,20}$`)
	regexCedulaConduccion   = regexp.MustCompile(`^\d{5,12}$`)
)

// EnvioPruebaConduccion es el formato de la prueba técnica de conducción tal como lo diligencia RRHH.
type EnvioPruebaConduccion struct {
	PostulacionID       string         `json:"postulacion_id"`
	Nombres             string         `json:"nombres"`
	FechaPrueba         string         `json:"fecha_prueba"` // AAAA-MM-DD
	Telefono            string         `json:"telefono"`
	Cedula              string         `json:"cedula"` // debe coincidir con la de la persona citada
	Edad                int            `json:"edad"`
	CategoriaLicencia   string         `json:"categoria_licencia"`
	VencimientoLicencia string         `json:"vencimiento_licencia"` // AAAA-MM-DD
	AnosExperiencia     int            `json:"anos_experiencia"`
	Empresas            string         `json:"empresas"`
	Vehiculos           string         `json:"vehiculos"`
	Criterios           map[int]string `json:"criterios"` // número de criterio -> "SI" o "NO"
	EstadoEmocional     []string       `json:"estado_emocional"`
}

// CriterioPrueba es un criterio de evaluación con lo que se marcó en el formato.
type CriterioPrueba struct {
	Numero    int    `json:"numero"`
	Texto     string `json:"texto"`
	Resultado string `json:"resultado"` // SI o NO
}

// PruebaConduccion es un formato ya diligenciado, con sus criterios y estados observados.
type PruebaConduccion struct {
	ID                  string           `json:"id"`
	PostulacionID       string           `json:"postulacion_id"`
	Nombres             string           `json:"nombres"`
	FechaPrueba         string           `json:"fecha_prueba"`
	Telefono            string           `json:"telefono"`
	Edad                int              `json:"edad"`
	CategoriaLicencia   string           `json:"categoria_licencia"`
	VencimientoLicencia string           `json:"vencimiento_licencia"`
	AnosExperiencia     int              `json:"anos_experiencia"`
	Empresas            string           `json:"empresas"`
	Vehiculos           string           `json:"vehiculos"`
	RegistradaEn        time.Time        `json:"registrada_en"`
	Criterios           []CriterioPrueba `json:"criterios"`
	EstadoEmocional     []string         `json:"estado_emocional"`
}

// GuardarPruebaConduccion registra el formato de una persona citada en una sola transacción: el formato, sus
// criterios y sus estados. Si ya existía, no cambia nada y devuelve ErrPruebaYaRegistrada.
func (a *Almacen) GuardarPruebaConduccion(ctx context.Context, usuarioID string, e EnvioPruebaConduccion) (PruebaConduccion, error) {
	if err := validarEnvioPruebaConduccion(e); err != nil {
		return PruebaConduccion{}, err
	}
	postulacion, err := idBytes(e.PostulacionID)
	if err != nil {
		return PruebaConduccion{}, ErrPostulacionNoEncontrada
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return PruebaConduccion{}, err
	}
	var cedulaCifrada []byte
	err = a.db.QueryRowContext(ctx,
		`SELECT pe.cedula_cifrada FROM postulaciones po JOIN personas pe ON pe.id = po.persona_id WHERE po.id = ?`, postulacion).
		Scan(&cedulaCifrada)
	if errors.Is(err, sql.ErrNoRows) {
		return PruebaConduccion{}, ErrPostulacionNoEncontrada
	}
	if err != nil {
		return PruebaConduccion{}, err
	}
	cedula, err := a.claves.Descifrar(cedulaCifrada)
	if err != nil {
		return PruebaConduccion{}, err
	}
	if cedula != strings.TrimSpace(e.Cedula) {
		return PruebaConduccion{}, ErrPruebaInvalida{"La cédula no coincide con la persona citada."}
	}

	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return PruebaConduccion{}, err
	}
	defer tx.Rollback()

	numeros, codigos, err := catalogoPruebaConduccion(ctx, tx)
	if err != nil {
		return PruebaConduccion{}, err
	}
	if len(e.Criterios) != len(numeros) {
		return PruebaConduccion{}, ErrPruebaInvalida{"Falta marcar algún criterio de evaluación."}
	}
	for n := range numeros {
		if r := e.Criterios[n]; r != "SI" && r != "NO" {
			return PruebaConduccion{}, ErrPruebaInvalida{fmt.Sprintf("Falta marcar el criterio %d.", n)}
		}
	}
	vistos := map[string]bool{}
	for _, estado := range e.EstadoEmocional {
		if !codigos[estado] {
			return PruebaConduccion{}, ErrPruebaInvalida{fmt.Sprintf("El estado emocional %q no existe.", estado)}
		}
		vistos[estado] = true
	}

	id, err := nuevoID()
	if err != nil {
		return PruebaConduccion{}, err
	}
	// Igual que la prueba de conocimiento: la clave única de la postulación hace que un segundo envío no cambie nada.
	res, err := tx.ExecContext(ctx,
		`INSERT INTO pruebas_tecnicas_conduccion
		   (id, postulacion_id, registrada_por, nombres, fecha_prueba, telefono, edad, categoria_licencia,
		    vencimiento_licencia, anos_experiencia, empresas, vehiculos, registrada_en)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE id = id`,
		id, postulacion, cuenta, strings.TrimSpace(e.Nombres), e.FechaPrueba, strings.TrimSpace(e.Telefono), e.Edad,
		e.CategoriaLicencia, e.VencimientoLicencia, e.AnosExperiencia, strings.TrimSpace(e.Empresas),
		strings.TrimSpace(e.Vehiculos), time.Now().UTC())
	if err != nil {
		return PruebaConduccion{}, err
	}
	if filas, err := res.RowsAffected(); err != nil {
		return PruebaConduccion{}, err
	} else if filas == 0 {
		return PruebaConduccion{}, ErrPruebaYaRegistrada
	}
	for n, resultado := range e.Criterios {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO prueba_conduccion_criterios (prueba_id, criterio, resultado) VALUES (?, ?, ?)`, id, n, resultado); err != nil {
			return PruebaConduccion{}, err
		}
	}
	for estado := range vistos {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO prueba_conduccion_estados (prueba_id, estado) VALUES (?, ?)`, id, estado); err != nil {
			return PruebaConduccion{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return PruebaConduccion{}, err
	}

	guardadas, err := a.leerPruebasConduccion(ctx, `p.postulacion_id = ?`, postulacion)
	if err != nil {
		return PruebaConduccion{}, err
	}
	if len(guardadas) == 0 {
		return PruebaConduccion{}, errors.New("la prueba se guardó pero no se pudo volver a leer")
	}
	return guardadas[0], nil
}

// PruebasConduccion devuelve los formatos ya diligenciados de las personas que cumplen el filtro.
func (a *Almacen) PruebasConduccion(ctx context.Context, f FiltroPersonas) ([]PruebaConduccion, error) {
	donde, args := f.sobrePostulaciones("p.postulacion_id")
	return a.leerPruebasConduccion(ctx, donde, args...)
}

// leerPruebasConduccion carga los formatos que cumplen la condición (solo se pasan constantes del código) con sus
// criterios y estados.
func (a *Almacen) leerPruebasConduccion(ctx context.Context, condicion string, args ...any) ([]PruebaConduccion, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT p.id, p.postulacion_id, p.nombres, DATE_FORMAT(p.fecha_prueba, '%Y-%m-%d'), p.telefono, p.edad,
		        p.categoria_licencia, DATE_FORMAT(p.vencimiento_licencia, '%Y-%m-%d'), p.anos_experiencia,
		        p.empresas, p.vehiculos, p.registrada_en
		   FROM pruebas_tecnicas_conduccion p
		  WHERE `+condicion+`
		  ORDER BY p.registrada_en DESC`, args...)
	if err != nil {
		return nil, err
	}
	lista := []PruebaConduccion{}
	for filas.Next() {
		var (
			id, postulacion []byte
			p               PruebaConduccion
		)
		if err := filas.Scan(&id, &postulacion, &p.Nombres, &p.FechaPrueba, &p.Telefono, &p.Edad, &p.CategoriaLicencia,
			&p.VencimientoLicencia, &p.AnosExperiencia, &p.Empresas, &p.Vehiculos, &p.RegistradaEn); err != nil {
			filas.Close()
			return nil, err
		}
		p.ID = idTexto(id)
		p.PostulacionID = idTexto(postulacion)
		lista = append(lista, p)
	}
	if err := filas.Err(); err != nil {
		filas.Close()
		return nil, err
	}
	filas.Close()

	for i := range lista {
		if lista[i].Criterios, err = a.criteriosDePrueba(ctx, lista[i].ID); err != nil {
			return nil, err
		}
		if lista[i].EstadoEmocional, err = a.estadosDePrueba(ctx, lista[i].ID); err != nil {
			return nil, err
		}
	}
	return lista, nil
}

func (a *Almacen) criteriosDePrueba(ctx context.Context, id string) ([]CriterioPrueba, error) {
	idBin, err := idBytes(id)
	if err != nil {
		return nil, err
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT cc.numero, cc.texto, pc.resultado
		   FROM prueba_conduccion_criterios pc
		   JOIN criterios_conduccion cc ON cc.numero = pc.criterio
		  WHERE pc.prueba_id = ?
		  ORDER BY cc.numero`, idBin)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	lista := []CriterioPrueba{}
	for filas.Next() {
		var c CriterioPrueba
		if err := filas.Scan(&c.Numero, &c.Texto, &c.Resultado); err != nil {
			return nil, err
		}
		lista = append(lista, c)
	}
	return lista, filas.Err()
}

func (a *Almacen) estadosDePrueba(ctx context.Context, id string) ([]string, error) {
	idBin, err := idBytes(id)
	if err != nil {
		return nil, err
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT pe.estado
		   FROM prueba_conduccion_estados pe
		   JOIN estados_emocionales ee ON ee.codigo = pe.estado
		  WHERE pe.prueba_id = ?
		  ORDER BY ee.orden`, idBin)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	lista := []string{}
	for filas.Next() {
		var estado string
		if err := filas.Scan(&estado); err != nil {
			return nil, err
		}
		lista = append(lista, estado)
	}
	return lista, filas.Err()
}

// catalogoPruebaConduccion devuelve los números de criterio y los códigos de estado que existen en la base.
func catalogoPruebaConduccion(ctx context.Context, tx *sql.Tx) (map[int]bool, map[string]bool, error) {
	numeros := map[int]bool{}
	filas, err := tx.QueryContext(ctx, `SELECT numero FROM criterios_conduccion`)
	if err != nil {
		return nil, nil, err
	}
	for filas.Next() {
		var n int
		if err := filas.Scan(&n); err != nil {
			filas.Close()
			return nil, nil, err
		}
		numeros[n] = true
	}
	if err := filas.Err(); err != nil {
		filas.Close()
		return nil, nil, err
	}
	filas.Close()

	codigos := map[string]bool{}
	filas, err = tx.QueryContext(ctx, `SELECT codigo FROM estados_emocionales`)
	if err != nil {
		return nil, nil, err
	}
	for filas.Next() {
		var c string
		if err := filas.Scan(&c); err != nil {
			filas.Close()
			return nil, nil, err
		}
		codigos[c] = true
	}
	if err := filas.Err(); err != nil {
		filas.Close()
		return nil, nil, err
	}
	filas.Close()
	return numeros, codigos, nil
}

// validarEnvioPruebaConduccion revisa los datos del formato que no dependen de la base. Los criterios y los estados
// se revisan después contra el catálogo, dentro de la transacción.
func validarEnvioPruebaConduccion(e EnvioPruebaConduccion) error {
	if len(strings.TrimSpace(e.Nombres)) < 3 {
		return ErrPruebaInvalida{"Escribe nombres y apellidos."}
	}
	if _, err := time.Parse("2006-01-02", e.FechaPrueba); err != nil {
		return ErrPruebaInvalida{"La fecha de la prueba no es válida."}
	}
	if !regexTelefonoConduccion.MatchString(strings.TrimSpace(e.Telefono)) {
		return ErrPruebaInvalida{"El teléfono no es válido."}
	}
	if !regexCedulaConduccion.MatchString(strings.TrimSpace(e.Cedula)) {
		return ErrPruebaInvalida{"La cédula debe tener solo números (5 a 12 dígitos)."}
	}
	if e.Edad < 18 || e.Edad > 99 {
		return ErrPruebaInvalida{"La edad debe estar entre 18 y 99 años."}
	}
	if !licenciasValidas[e.CategoriaLicencia] {
		return ErrPruebaInvalida{"Selecciona la categoría de licencia."}
	}
	if _, err := time.Parse("2006-01-02", e.VencimientoLicencia); err != nil {
		return ErrPruebaInvalida{"Indica el vencimiento de la licencia."}
	}
	if e.AnosExperiencia < 0 || e.AnosExperiencia > 60 {
		return ErrPruebaInvalida{"Los años de experiencia deben estar entre 0 y 60."}
	}
	if len(strings.TrimSpace(e.Empresas)) < 3 {
		return ErrPruebaInvalida{"Indica las empresas."}
	}
	if len(strings.TrimSpace(e.Vehiculos)) < 3 {
		return ErrPruebaInvalida{"Indica marca, año y tipología de los vehículos."}
	}
	return nil
}
