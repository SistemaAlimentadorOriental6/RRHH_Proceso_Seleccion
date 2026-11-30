package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// preguntasPrueba es la cantidad de preguntas de la prueba de conocimiento.
// shortcut: el número también está en frontend/src/dominios/pruebas/modelos/pruebaConocimiento.ts; si cambia la prueba, cambiar ambos.
const preguntasPrueba = 10

// ErrPruebaInvalida trae en el mensaje lo que falta, para mostrárselo a la persona.
type ErrPruebaInvalida struct{ Motivo string }

func (e ErrPruebaInvalida) Error() string { return e.Motivo }

// ErrSinPruebaAsignada indica que la cuenta no es de un candidato con una postulación.
var ErrSinPruebaAsignada = errors.New("esta cuenta no tiene una prueba asignada")

// EnvioPrueba es lo que el candidato manda al terminar la prueba.
type EnvioPrueba struct {
	Fecha      string         `json:"fecha"` // AAAA-MM-DD, cuando entró a la prueba
	Hora       string         `json:"hora"`  // HH:MM
	Respuestas map[int]string `json:"respuestas"`
}

// EstadoPrueba dice si la cuenta ya envió su prueba y cuándo.
type EstadoPrueba struct {
	Enviada   bool       `json:"enviada"`
	EnviadaEn *time.Time `json:"enviada_en,omitempty"`
}

// GuardarPrueba guarda la prueba de la cuenta de candidato. Si ya estaba enviada no cambia nada y devuelve la
// fecha del primer envío: así repetir el envío (doble clic, conexión lenta) no la duplica.
func (a *Almacen) GuardarPrueba(ctx context.Context, usuarioID string, e EnvioPrueba) (time.Time, error) {
	if err := validarEnvioPrueba(e); err != nil {
		return time.Time{}, err
	}
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return time.Time{}, err
	}
	var (
		postulacion []byte
		nombre      string
	)
	err = a.db.QueryRowContext(ctx,
		`SELECT postulacion_id, nombre FROM usuarios WHERE id = ? AND rol = ? AND activo = 1`, cuenta, RolCandidato).
		Scan(&postulacion, &nombre)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && postulacion == nil) {
		return time.Time{}, ErrSinPruebaAsignada
	}
	if err != nil {
		return time.Time{}, err
	}
	respuestas, err := json.Marshal(e.Respuestas)
	if err != nil {
		return time.Time{}, err
	}
	id, err := nuevoID()
	if err != nil {
		return time.Time{}, err
	}
	// La clave única de la postulación evita la segunda fila; ON DUPLICATE KEY deja la primera tal cual.
	_, err = a.db.ExecContext(ctx,
		`INSERT INTO pruebas_conocimiento (id, postulacion_id, usuario_id, nombre, fecha_inicio, hora_inicio, respuestas, enviada_en)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE id = id`,
		id, postulacion, cuenta, strings.TrimSpace(nombre), e.Fecha, e.Hora+":00", respuestas, time.Now().UTC())
	if err != nil {
		return time.Time{}, err
	}
	var enviada time.Time
	err = a.db.QueryRowContext(ctx, `SELECT enviada_en FROM pruebas_conocimiento WHERE postulacion_id = ?`, postulacion).Scan(&enviada)
	return enviada, err
}

// EstadoPruebaDe dice si la cuenta ya envió su prueba.
func (a *Almacen) EstadoPruebaDe(ctx context.Context, usuarioID string) (EstadoPrueba, error) {
	cuenta, err := idBytes(usuarioID)
	if err != nil {
		return EstadoPrueba{}, err
	}
	var enviada sql.NullTime
	err = a.db.QueryRowContext(ctx,
		`SELECT pc.enviada_en FROM usuarios u
		   LEFT JOIN pruebas_conocimiento pc ON pc.postulacion_id = u.postulacion_id
		  WHERE u.id = ?`, cuenta).Scan(&enviada)
	if errors.Is(err, sql.ErrNoRows) {
		return EstadoPrueba{}, nil
	}
	if err != nil {
		return EstadoPrueba{}, err
	}
	if !enviada.Valid {
		return EstadoPrueba{}, nil
	}
	return EstadoPrueba{Enviada: true, EnviadaEn: &enviada.Time}, nil
}

// ResultadoPrueba es una prueba enviada con el perfil de quien la presentó (sin la hora de cita).
type ResultadoPrueba struct {
	Persona    PersonaAsistencia `json:"persona"`
	Fecha      string            `json:"fecha"` // AAAA-MM-DD, cuando entró a la prueba
	Hora       string            `json:"hora"`  // HH:MM
	EnviadaEn  time.Time         `json:"enviada_en"`
	Respuestas map[string]string `json:"respuestas"` // número de pregunta -> letra
}

// ResultadosPruebas lista las pruebas enviadas, las más recientes primero. La calificación la hace quien las muestra.
func (a *Almacen) ResultadosPruebas(ctx context.Context, f FiltroPersonas) ([]ResultadoPrueba, error) {
	donde, args := f.sobrePostulaciones("po.id")
	filas, err := a.db.QueryContext(ctx,
		`SELECT po.id, pc.nombre, pe.cedula_cifrada, pf.edad, pf.url_foto,
		        (SELECT dd.fecha_nacimiento_cifrada FROM datos_declarados dd
		          WHERE dd.postulacion_id = po.id ORDER BY dd.id DESC LIMIT 1),
		        o.id_computrabajo, o.titulo, ia.experiencia_conduccion_meses, ia.sintesis,
		        DATE_FORMAT(pc.fecha_inicio, '%Y-%m-%d'), TIME_FORMAT(pc.hora_inicio, '%H:%i'), pc.enviada_en, pc.respuestas
		   FROM pruebas_conocimiento pc
		   JOIN postulaciones po ON po.id = pc.postulacion_id
		   JOIN personas pe ON pe.id = po.persona_id
		   JOIN ofertas o ON o.id = po.oferta_id
		   LEFT JOIN perfiles pf ON pf.postulacion_id = po.id
		   LEFT JOIN evaluaciones_ia ia ON ia.postulacion_id = po.id AND ia.vigente = 1
		  WHERE `+donde+`
		  ORDER BY pc.enviada_en DESC`, args...)
	if err != nil {
		return nil, err
	}
	type fila struct {
		postulacion, cedulaCifrada, nacimientoCifrado, sintesis, respuestas []byte
		nombre, idVacante, vacante, fecha, hora                             string
		edadFicha, expMeses                                                 sql.NullInt64
		fotoURL                                                             sql.NullString
		enviada                                                             time.Time
	}
	var leidas []fila
	for filas.Next() {
		var f fila
		if err := filas.Scan(&f.postulacion, &f.nombre, &f.cedulaCifrada, &f.edadFicha, &f.fotoURL, &f.nacimientoCifrado,
			&f.idVacante, &f.vacante, &f.expMeses, &f.sintesis, &f.fecha, &f.hora, &f.enviada, &f.respuestas); err != nil {
			filas.Close()
			return nil, err
		}
		leidas = append(leidas, f)
	}
	if err := filas.Err(); err != nil {
		return nil, err
	}
	filas.Close()

	lista := []ResultadoPrueba{}
	for _, f := range leidas {
		p := PersonaAsistencia{
			PostulacionID: idTexto(f.postulacion),
			Nombre:        f.nombre,
			FotoURL:       f.fotoURL.String,
			VacanteID:     f.idVacante,
			VacanteTitulo: f.vacante,
		}
		if p.Cedula, err = a.claves.Descifrar(f.cedulaCifrada); err != nil {
			return nil, err
		}
		p.Edad = a.edadDeFicha(f.edadFicha, f.nacimientoCifrado)
		contacto, err := a.contacto(ctx, a.db, f.postulacion)
		if err != nil {
			return nil, err
		}
		p.Telefono = contacto.Telefono
		if p.Licencias, err = a.licenciasVigentes(ctx, f.postulacion); err != nil {
			return nil, err
		}
		if f.expMeses.Valid {
			meses := int(f.expMeses.Int64)
			p.ExperienciaConduccionMeses = &meses
		}
		p.EmpresasConduccion = empresasDeConduccion(f.sintesis)
		respuestas := map[string]string{}
		if err := json.Unmarshal(f.respuestas, &respuestas); err != nil {
			return nil, err
		}
		lista = append(lista, ResultadoPrueba{Persona: p, Fecha: f.fecha, Hora: f.hora, EnviadaEn: f.enviada, Respuestas: respuestas})
	}
	return lista, nil
}

// validarEnvioPrueba revisa el envío antes de guardarlo: la persona no puede dejar preguntas sin responder.
func validarEnvioPrueba(e EnvioPrueba) error {
	if _, err := time.Parse("2006-01-02", e.Fecha); err != nil {
		return ErrPruebaInvalida{"La fecha de la prueba no es válida."}
	}
	if _, err := time.Parse("15:04", e.Hora); err != nil {
		return ErrPruebaInvalida{"La hora de la prueba no es válida."}
	}
	for n := 1; n <= preguntasPrueba; n++ {
		if l := e.Respuestas[n]; len(l) != 1 || !strings.Contains("ABCD", l) {
			return ErrPruebaInvalida{fmt.Sprintf("Falta responder la pregunta %d.", n)}
		}
	}
	if len(e.Respuestas) != preguntasPrueba {
		return ErrPruebaInvalida{"Hay respuestas que no corresponden a una pregunta de la prueba."}
	}
	return nil
}
