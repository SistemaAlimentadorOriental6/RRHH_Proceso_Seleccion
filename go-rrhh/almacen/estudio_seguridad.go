package almacen

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

// ErrAdmisibleInvalido indica un valor de admisible distinto de si o no.
var ErrAdmisibleInvalido = errors.New("admisible debe ser si o no")

// ErrYaRegistrado indica que el resultado (estudio de seguridad o validación SST) ya se guardó: se escribe una sola vez.
var ErrYaRegistrado = errors.New("Este resultado ya fue registrado y no se puede modificar")

// errEscrituraUnica traduce el fallo de un INSERT de resultado único: clave duplicada (1062) = ya registrado;
// clave foránea (1452) = la postulación no existe.
func errEscrituraUnica(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1062:
			return ErrYaRegistrado
		case 1452:
			return ErrPostulacionNoEncontrada
		}
	}
	return err
}

// EstudioSeguridad es el resultado guardado del SIES24 de una persona. Sin registro: Admisible y Conclusiones vacíos.
type EstudioSeguridad struct {
	PostulacionID string    `json:"postulacion_id"`
	Admisible     string    `json:"admisible"`
	Conclusiones  string    `json:"conclusiones"`
	ActualizadoEn time.Time `json:"actualizado_en"`
}

// EstudioSeguridadDe devuelve lo guardado; sin registro devuelve uno vacío (migración 027).
func (a *Almacen) EstudioSeguridadDe(ctx context.Context, postulacionID string) (EstudioSeguridad, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return EstudioSeguridad{}, ErrPostulacionNoEncontrada
	}
	e := EstudioSeguridad{PostulacionID: postulacionID}
	err = a.db.QueryRowContext(ctx,
		`SELECT admisible, conclusiones, actualizado_en FROM estudios_seguridad WHERE postulacion_id = ?`,
		postulacion).Scan(&e.Admisible, &e.Conclusiones, &e.ActualizadoEn)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return EstudioSeguridad{}, err
	}
	return e, nil
}

// GuardarEstudioSeguridad registra el resultado del SIES24 de la persona UNA sola vez: si ya existe devuelve ErrYaRegistrado (atómico, por la clave primaria).
func (a *Almacen) GuardarEstudioSeguridad(ctx context.Context, usuarioID, postulacionID, admisible, conclusiones string) (EstudioSeguridad, error) {
	if admisible != "si" && admisible != "no" {
		return EstudioSeguridad{}, ErrAdmisibleInvalido
	}
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return EstudioSeguridad{}, ErrPostulacionNoEncontrada
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return EstudioSeguridad{}, err
	}
	if r := []rune(conclusiones); len(r) > 4000 {
		conclusiones = string(r[:4000])
	}
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO estudios_seguridad (postulacion_id, admisible, conclusiones, actualizado_por, actualizado_en)
		 VALUES (?, ?, ?, ?, ?)`,
		postulacion, admisible, conclusiones, cuenta, time.Now().UTC())
	if err != nil {
		return EstudioSeguridad{}, errEscrituraUnica(err)
	}
	return a.EstudioSeguridadDe(ctx, postulacionID)
}

var avisoSinEstudios sync.Once

// AdmisiblesSIES24 devuelve, en UNA consulta, cuáles de las postulaciones tienen el estudio de seguridad con admisible = 'si'.
// Si la tabla no existe (migración 027 sin aplicar) ninguna es admisible y se avisa una sola vez.
func (a *Almacen) AdmisiblesSIES24(ctx context.Context, ids []string) (map[string]bool, error) {
	salida := map[string]bool{}
	if len(ids) == 0 {
		return salida, nil
	}
	for len(ids) > 0 {
		n := min(len(ids), maxIDsPorConsulta)
		if err := a.admisiblesLote(ctx, ids[:n], salida); err != nil {
			return nil, err
		}
		ids = ids[n:]
	}
	return salida, nil
}

const maxIDsPorConsulta = 1000

func (a *Almacen) admisiblesLote(ctx context.Context, ids []string, salida map[string]bool) error {
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		b, err := idBytes(id)
		if err != nil {
			continue
		}
		args = append(args, b)
	}
	if len(args) == 0 {
		return nil
	}
	filas, err := a.db.QueryContext(ctx,
		`SELECT postulacion_id FROM estudios_seguridad WHERE admisible = 'si' AND postulacion_id IN (?`+strings.Repeat(",?", len(args)-1)+`)`, args...)
	if err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1146 {
			avisoSinEstudios.Do(func() { log.Printf("[!] Falta la tabla estudios_seguridad (migración 027): SST no verá a nadie") })
			return nil
		}
		return err
	}
	defer filas.Close()
	for filas.Next() {
		var b []byte
		if err := filas.Scan(&b); err != nil {
			return err
		}
		if u, err := uuid.FromBytes(b); err == nil {
			salida[u.String()] = true
		}
	}
	return filas.Err()
}
