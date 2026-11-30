package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"go-rrhh/modelos"
)

// Estados de una citación (migración 012).
const (
	CitPendienteEnvio    = "pendiente_envio"
	CitInvitada          = "invitada"
	CitConfirmada        = "confirmada"
	CitRechazada         = "rechazada"
	CitEsperandoOpcion   = "esperando_opcion"
	CitSinDisponibilidad = "sin_disponibilidad"
	CitErrorEnvio        = "error_envio"
	CitCerrada           = "cerrada" // no siguió el flujo tras varios intentos: no se le responde más
)

// maxIntentosNoValidos son las respuestas que no son una opción válida antes de cerrar la conversación.
const maxIntentosNoValidos = 3

// avanzarNoValidos suma una respuesta no válida y dice si con ella se llega al cierre.
func avanzarNoValidos(intentos int) (int, bool) {
	intentos++
	return intentos, intentos >= maxIntentosNoValidos
}

// Resultados de ResponderCitacion además de los estados a los que se llega.
const (
	ResTextoNoValido  = "texto_no_valido" // escribió algo en vez de tocar un botón (esperando asistencia)
	ResCerrada        = "cerrada"         // tercera respuesta no válida: se cerró la conversación
	ResOpcionInvalida = "opcion_invalida" // respondió algo distinto de las opciones ofrecidas
	ResRepetida       = "repetida"        // ya había respondido: Meta reenvía avisos y los botones se pueden volver a pulsar
	ResSinCitacion    = "sin_citacion"    // no hay citación a la que corresponda el mensaje
	ResNoElegible     = "no_elegible"     // ya no es reclutado_p1 con IA vigente: no se confirma y se cierra
)

// maxIntentosEnvioCitacion son las veces que se intenta entregar la invitación a n8n antes de rendirse.
const maxIntentosEnvioCitacion = 3

// esperaReintentoCitacion es lo que se espera antes de reintentar un envío que falló. También es lo que dura la
// reserva de un envío en curso: debe superar el plazo del envío a Meta (30 s).
const esperaReintentoCitacion = time.Minute

// diasMinimosCitacion son los días futuros habilitados para poder invitar: la fecha inicial y las dos de reagendar.
const diasMinimosCitacion = 3

// Motivos por los que una citación espera sin enviarse. El texto se muestra tal cual en el panel.
var (
	ErrNoPreseleccionada = errors.New("la persona no está clasificada como reclutado_p1")
	ErrSinEvaluacionIA   = errors.New("la persona todavía no tiene la calificación de la IA")
	ErrSinCelular        = errors.New("la persona no tiene un celular válido guardado")
	ErrSinAgenda         = errors.New("la agenda de citaciones necesita al menos 3 fechas futuras habilitadas")
)

// EsBloqueoCitacion indica que err es uno de los motivos de espera: se resuelve solo al corregir el dato.
func EsBloqueoCitacion(err error) bool {
	return errors.Is(err, ErrNoPreseleccionada) || errors.Is(err, ErrSinEvaluacionIA) ||
		errors.Is(err, ErrSinCelular) || errors.Is(err, ErrSinAgenda)
}

var (
	// ErrCitacionNoPendiente: ya no hay envío que hacer (respondió, otro proceso lo tiene o se agotaron los intentos).
	ErrCitacionNoPendiente = errors.New("la citación no tiene un envío pendiente por tomar")

	ErrCitacionExiste    = errors.New("la postulación ya tiene una citación")
	ErrAccionInvalida    = errors.New("acción de respuesta inválida")
	ErrCitacionPendiente = errors.New("falta aplicar la migración 012_citaciones.sql en la base de datos")
)

// OpcionCita es una fecha de la agenda ofrecida a quien pide reagendar.
type OpcionCita struct {
	Fecha string `json:"fecha"` // AAAA-MM-DD
	Hora  string `json:"hora"`  // HH:MM
}

// Citacion es la invitación a entrevista de una postulación.
type Citacion struct {
	ID            string
	PostulacionID string
	Fecha, Hora   string // AAAA-MM-DD y HH:MM
	Estado        string
	Opciones      []OpcionCita
	Intentos      int
}

// RespuestaCitacion es lo que contestó la persona. Con el botón llega CitacionID (va en el payload);
// con la respuesta "1" o "2" solo se sabe el Telefono desde el que escribe.
type RespuestaCitacion struct {
	CitacionID string
	Telefono   string
	Accion     string // si | no | reagendar | opcion
	Opcion     int    // 1 o 2, con Accion = opcion
	Texto      string // lo que escribió o el texto del botón, solo para la conversación
}

// ResultadoCitacion dice qué pasó con la respuesta y cómo quedó la citación.
type ResultadoCitacion struct {
	Resultado string // confirmada | rechazada | esperando_opcion | sin_disponibilidad | ResOpcionInvalida | ResRepetida | ResSinCitacion
	Citacion  Citacion
}

func traducirCitacion(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1146 {
		return ErrCitacionPendiente
	}
	return err
}

// hmacDestino es el pseudónimo del número al que se escribe: sirve para ubicar la respuesta sin guardar el teléfono.
func (a *Almacen) hmacDestino(telefono string) string {
	return a.claves.Pseudonimo("citacion:" + soloDigitos(telefono))
}

// ErrSinCitacion indica que la postulación todavía no tiene citación.
var ErrSinCitacion = errors.New("la postulación no tiene citación")

// CitacionDe lee la citación de una postulación (la única que tiene, por la clave única de la tabla).
func (a *Almacen) CitacionDe(ctx context.Context, postulacionID string) (Citacion, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return Citacion{}, err
	}
	var cit Citacion
	var id []byte
	err = a.db.QueryRowContext(ctx,
		`SELECT id, DATE_FORMAT(fecha_cita, '%Y-%m-%d'), TIME_FORMAT(hora_cita, '%H:%i'), estado
		   FROM citaciones WHERE postulacion_id = ?`, postulacion).Scan(&id, &cit.Fecha, &cit.Hora, &cit.Estado)
	if errors.Is(err, sql.ErrNoRows) {
		return cit, ErrSinCitacion
	}
	if err != nil {
		return cit, traducirCitacion(err)
	}
	cit.ID, cit.PostulacionID = idTexto(id), postulacionID
	return cit, nil
}

// CitacionesPorCrear lista las postulaciones reclutado_p1 que ya tienen la calificación de la IA y todavía
// no tienen citación. Si la agenda no tiene diasMinimosCitacion desde desde (AAAA-MM-DD), no hay nada que crear.
// El orden es al azar para que las que siguen bloqueadas (sin celular) no dejen a las demás fuera del lote.
func (a *Almacen) CitacionesPorCrear(ctx context.Context, desde string) ([]string, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT po.id FROM postulaciones po
		  WHERE po.clasificacion = ?
		    AND EXISTS (SELECT 1 FROM evaluaciones_ia ia WHERE ia.postulacion_id = po.id AND ia.vigente = 1)
		    AND NOT EXISTS (SELECT 1 FROM citaciones c WHERE c.postulacion_id = po.id)
		    AND (SELECT COUNT(*) FROM agenda_citaciones ag WHERE ag.habilitado = 1 AND ag.fecha >= ?) >= ?
		  ORDER BY RAND() LIMIT 100`, modelos.ClasificacionReclutadoP1, desde, diasMinimosCitacion)
	if err != nil {
		return nil, traducirCitacion(err)
	}
	defer filas.Close()
	var ids []string
	for filas.Next() {
		var id []byte
		if err := filas.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, idTexto(id))
	}
	return ids, traducirCitacion(filas.Err())
}

// siguientesDias devuelve hasta n días habilitados desde desde (incluido), sin contar el día excluir.
func siguientesDias(ctx context.Context, q consultor, desde, excluir string, n int) ([]OpcionCita, error) {
	filas, err := q.QueryContext(ctx,
		`SELECT DATE_FORMAT(fecha, '%Y-%m-%d'), TIME_FORMAT(hora_llegada, '%H:%i') FROM agenda_citaciones
		  WHERE habilitado = 1 AND fecha >= ? AND fecha <> ? ORDER BY fecha LIMIT ?`, desde, excluir, n)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	var dias []OpcionCita
	for filas.Next() {
		var d OpcionCita
		if err := filas.Scan(&d.Fecha, &d.Hora); err != nil {
			return nil, err
		}
		dias = append(dias, d)
	}
	return dias, filas.Err()
}

// revisarCitable es la única regla de elegibilidad (crear, enviar y consultar): preseleccionada con IA vigente,
// celular y agenda suficiente. Devuelve los primeros días disponibles o el motivo de la espera.
func revisarCitable(ctx context.Context, q consultor, postulacion []byte, destino, desde string) ([]OpcionCita, error) {
	if err := revisarElegible(ctx, q, postulacion); err != nil {
		return nil, err
	}
	if len(soloDigitos(destino)) < 10 { // el mismo mínimo que exige el envío por WhatsApp
		return nil, ErrSinCelular
	}
	dias, err := siguientesDias(ctx, q, desde, "1900-01-01", diasMinimosCitacion) // ningún día que excluir
	if err != nil {
		return nil, err
	}
	if len(dias) < diasMinimosCitacion {
		return nil, ErrSinAgenda
	}
	return dias, nil
}

// revisarElegible: la postulación sigue preseleccionada (reclutado_p1) y con la calificación de la IA vigente.
func revisarElegible(ctx context.Context, q consultor, postulacion []byte) error {
	var clasificacion string
	var conIA bool
	err := q.QueryRowContext(ctx,
		`SELECT COALESCE(po.clasificacion, ''),
		        EXISTS (SELECT 1 FROM evaluaciones_ia ia WHERE ia.postulacion_id = po.id AND ia.vigente = 1)
		   FROM postulaciones po WHERE po.id = ?`, postulacion).Scan(&clasificacion, &conIA)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrPostulacionNoEncontrada
	case err != nil:
		return err
	case clasificacion != modelos.ClasificacionReclutadoP1:
		return ErrNoPreseleccionada
	case !conIA:
		return ErrSinEvaluacionIA
	}
	return nil
}

// horaVigente da la hora de llegada actual de fecha en la agenda y si la cita todavía no pasó (ahora en hora de
// Colombia). Una fecha deshabilitada o inexistente no es vigente.
func horaVigente(ctx context.Context, q consultor, fecha string, ahora time.Time) (string, bool, error) {
	hoy := ahora.Format(formatoFecha)
	var hora string
	err := q.QueryRowContext(ctx,
		`SELECT TIME_FORMAT(hora_llegada, '%H:%i') FROM agenda_citaciones WHERE habilitado = 1 AND fecha = ? AND fecha >= ?`,
		fecha, hoy).Scan(&hora)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return hora, fecha > hoy || hora > ahora.Format(formatoHora), nil
}

// BloqueoCitacion dice, sin escribir nada, por qué no se puede invitar a la postulación (nil si se puede).
func (a *Almacen) BloqueoCitacion(ctx context.Context, postulacionID, destino, desde string) error {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return err
	}
	_, err = revisarCitable(ctx, a.db, postulacion, destino, desde)
	return traducirCitacion(err)
}

// CrearCitacion crea la citación con el primer día habilitado desde desde (AAAA-MM-DD). destino es el número
// al que se le va a escribir. Si no es citable devuelve el motivo (EsBloqueoCitacion) y no crea nada.
func (a *Almacen) CrearCitacion(ctx context.Context, postulacionID, destino, desde string) (Citacion, error) {
	postulacion, err := idBytes(postulacionID)
	if err != nil {
		return Citacion{}, err
	}
	id, err := nuevoID()
	if err != nil {
		return Citacion{}, err
	}
	ahora := time.Now().UTC()
	var cit Citacion
	err = a.enTx(ctx, func(tx *sql.Tx) error {
		dias, err := revisarCitable(ctx, tx, postulacion, destino, desde)
		if err != nil {
			return err
		}
		if err := exec(ctx, tx,
			`INSERT INTO citaciones (id, postulacion_id, fecha_cita, hora_cita, estado, destino_hmac, creado_en, actualizado_en)
			 VALUES (?,?,?,?,?,?,?,?)`,
			id, postulacion, dias[0].Fecha, dias[0].Hora, CitPendienteEnvio, a.hmacDestino(destino), ahora, ahora); err != nil {
			return err
		}
		cit = Citacion{ID: idTexto(id), PostulacionID: postulacionID, Fecha: dias[0].Fecha, Hora: dias[0].Hora, Estado: CitPendienteEnvio}
		return historialTx(ctx, tx, postulacion, "citacion.creada", map[string]string{"fecha": cit.Fecha, "hora": cit.Hora, "estado": cit.Estado})
	})
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return Citacion{}, ErrCitacionExiste
	}
	return cit, traducirCitacion(err)
}

// CitacionesPorEnviar lista las citaciones cuya invitación falta entregar a n8n (las que ya fallaron esperan un minuto).
func (a *Almacen) CitacionesPorEnviar(ctx context.Context) ([]Citacion, error) {
	filas, err := a.db.QueryContext(ctx,
		`SELECT id, postulacion_id, DATE_FORMAT(fecha_cita, '%Y-%m-%d'), TIME_FORMAT(hora_cita, '%H:%i'), intentos_envio
		   FROM citaciones
		  WHERE estado = ? AND (intentos_envio = 0 OR actualizado_en < ?)
		  ORDER BY RAND() LIMIT 50`, CitPendienteEnvio, time.Now().UTC().Add(-esperaReintentoCitacion)) // al azar: las bloqueadas no tapan a las demás
	if err != nil {
		return nil, traducirCitacion(err)
	}
	defer filas.Close()
	var lista []Citacion
	for filas.Next() {
		var c Citacion
		var id, postulacion []byte
		if err := filas.Scan(&id, &postulacion, &c.Fecha, &c.Hora, &c.Intentos); err != nil {
			return nil, err
		}
		c.ID, c.PostulacionID, c.Estado = idTexto(id), idTexto(postulacion), CitPendienteEnvio
		lista = append(lista, c)
	}
	return lista, traducirCitacion(filas.Err())
}

// PrepararEnvioCitacion se llama justo antes de cada envío o reintento. En una transacción revalida
// elegibilidad, celular y agenda, y reserva el envío (gasta el intento) para que el trabajador y la citación
// manual no manden la misma invitación. La fecha se conserva si sigue habilitada y futura; si no, pasa a la
// primera disponible. Bloqueada, devuelve el motivo y no escribe nada: se vuelve a revisar en otro ciclo.
func (a *Almacen) PrepararEnvioCitacion(ctx context.Context, id, destino, desde string) (Citacion, error) {
	citacion, err := idBytes(id)
	if err != nil {
		return Citacion{}, err
	}
	var cit Citacion
	var agotada bool
	err = a.enTx(ctx, func(tx *sql.Tx) error {
		cit, agotada = Citacion{}, false
		ahora := time.Now().UTC()
		var postulacion []byte
		var fecha, hora string
		var intentos int
		err := tx.QueryRowContext(ctx,
			`SELECT postulacion_id, DATE_FORMAT(fecha_cita, '%Y-%m-%d'), TIME_FORMAT(hora_cita, '%H:%i'), intentos_envio
			   FROM citaciones WHERE id = ? AND estado = ? AND (intentos_envio = 0 OR actualizado_en < ?) FOR UPDATE`,
			citacion, CitPendienteEnvio, ahora.Add(-esperaReintentoCitacion)).Scan(&postulacion, &fecha, &hora, &intentos)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrCitacionNoPendiente
		}
		if err != nil {
			return err
		}
		if intentos >= maxIntentosEnvioCitacion { // el proceso murió sin registrar el último intento
			agotada = true
			return exec(ctx, tx, `UPDATE citaciones SET estado = ?, actualizado_en = ? WHERE id = ?`, CitErrorEnvio, ahora, citacion)
		}
		dias, err := revisarCitable(ctx, tx, postulacion, destino, desde)
		if err != nil {
			return err
		}
		elegida := OpcionCita{Fecha: fecha}
		err = tx.QueryRowContext(ctx,
			`SELECT TIME_FORMAT(hora_llegada, '%H:%i') FROM agenda_citaciones WHERE habilitado = 1 AND fecha = ? AND fecha >= ?`,
			fecha, desde).Scan(&elegida.Hora)
		if errors.Is(err, sql.ErrNoRows) {
			elegida = dias[0]
		} else if err != nil {
			return err
		}
		if err := exec(ctx, tx,
			`UPDATE citaciones SET fecha_cita = ?, hora_cita = ?, destino_hmac = ?, intentos_envio = ?, actualizado_en = ? WHERE id = ?`,
			elegida.Fecha, elegida.Hora, a.hmacDestino(destino), intentos+1, ahora, citacion); err != nil {
			return err
		}
		cit = Citacion{ID: id, PostulacionID: idTexto(postulacion), Fecha: elegida.Fecha, Hora: elegida.Hora, Estado: CitPendienteEnvio, Intentos: intentos + 1}
		if elegida.Fecha == fecha && elegida.Hora == hora {
			return nil
		}
		return historialTx(ctx, tx, postulacion, "citacion.reprogramada", map[string]string{"fecha": elegida.Fecha, "hora": elegida.Hora})
	})
	if err == nil && agotada {
		err = ErrCitacionNoPendiente
	}
	return cit, traducirCitacion(err)
}

// MarcarEnvioCitacion registra el resultado de un envío reservado con PrepararEnvioCitacion (que ya contó el
// intento): con fallo nil queda invitada; si falló vuelve a la cola, y tras maxIntentosEnvioCitacion intentos
// queda en error_envio.
func (a *Almacen) MarcarEnvioCitacion(ctx context.Context, id string, fallo error) error {
	citacion, err := idBytes(id)
	if err != nil {
		return err
	}
	ahora := time.Now().UTC()
	return a.enTx(ctx, func(tx *sql.Tx) error {
		var postulacion []byte
		var intentos int
		if err := tx.QueryRowContext(ctx,
			`SELECT postulacion_id, intentos_envio FROM citaciones WHERE id = ? AND estado = ? FOR UPDATE`,
			citacion, CitPendienteEnvio).Scan(&postulacion, &intentos); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil // ya respondió o cambió de estado: no hay nada que marcar
			}
			return err
		}
		if fallo == nil {
			if err := exec(ctx, tx,
				`UPDATE citaciones SET estado = ?, ultimo_error = NULL, invitada_en = ?, actualizado_en = ? WHERE id = ?`,
				CitInvitada, ahora, ahora, citacion); err != nil {
				return err
			}
			return historialTx(ctx, tx, postulacion, "citacion.invitada", map[string]int{"intento": intentos})
		}
		estado := CitPendienteEnvio
		if intentos >= maxIntentosEnvioCitacion {
			estado = CitErrorEnvio
		}
		if err := exec(ctx, tx,
			`UPDATE citaciones SET estado = ?, ultimo_error = ?, actualizado_en = ? WHERE id = ?`,
			estado, texto(fallo.Error(), 255), ahora, citacion); err != nil {
			return err
		}
		return historialTx(ctx, tx, postulacion, "citacion.envio_fallido", map[string]any{"intento": intentos, "estado": estado})
	})
}

// ResponderCitacion aplica la respuesta de la persona. Solo la primera respuesta (Sí, No o Reagendar) cuenta:
// los botones de WhatsApp se pueden volver a pulsar y Meta reenvía avisos, así que lo repetido devuelve
// ResRepetida sin cambiar nada. enColombia es el momento actual en hora de Colombia: la fecha que se confirma debe
// seguir habilitada y sin pasar (si no, se ofrecen otras), y las que se ofrecen van desde mañana.
func (a *Almacen) ResponderCitacion(ctx context.Context, r RespuestaCitacion, enColombia time.Time) (ResultadoCitacion, error) {
	switch r.Accion {
	case "si", "no", "reagendar", "opcion":
	default:
		return ResultadoCitacion{}, ErrAccionInvalida
	}
	desde := enColombia.AddDate(0, 0, 1).Format(formatoFecha)
	ahora := time.Now().UTC() // marcas de tiempo guardadas

	var res ResultadoCitacion
	err := a.enTx(ctx, func(tx *sql.Tx) error {
		res = ResultadoCitacion{Resultado: ResSinCitacion}
		var consulta string
		var arg any
		switch {
		case r.CitacionID != "":
			id, err := idBytes(r.CitacionID)
			if err != nil {
				return nil // un payload manipulado o viejo no es un error del servidor
			}
			consulta, arg = `WHERE id = ?`, id
		case soloDigitos(r.Telefono) != "":
			consulta, arg = `WHERE destino_hmac = ? AND estado IN ('esperando_opcion', 'invitada')
			                      ORDER BY estado = 'esperando_opcion' DESC, actualizado_en DESC LIMIT 1`, a.hmacDestino(r.Telefono)
		default:
			return nil
		}

		var id, postulacion []byte
		var opciones sql.NullString
		var c Citacion
		var intentos int
		err := tx.QueryRowContext(ctx,
			`SELECT id, postulacion_id, DATE_FORMAT(fecha_cita, '%Y-%m-%d'), TIME_FORMAT(hora_cita, '%H:%i'), estado, opciones, intentos_no_validos
			   FROM citaciones `+consulta+` FOR UPDATE`, arg).Scan(&id, &postulacion, &c.Fecha, &c.Hora, &c.Estado, &opciones, &intentos)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		c.ID, c.PostulacionID = idTexto(id), idTexto(postulacion)
		if opciones.Valid {
			if err := json.Unmarshal([]byte(opciones.String), &c.Opciones); err != nil {
				return fmt.Errorf("opciones de la citación ilegibles: %w", err)
			}
		}
		res = ResultadoCitacion{Resultado: ResRepetida, Citacion: c}

		cambiar := func(estado string, extra string, args ...any) error {
			args = append(args, estado, ahora, ahora, id)
			if err := exec(ctx, tx,
				`UPDATE citaciones SET `+extra+`intentos_no_validos = 0, estado = ?, respondida_en = ?, actualizado_en = ? WHERE id = ?`, args...); err != nil {
				return err
			}
			c.Estado = estado
			res = ResultadoCitacion{Resultado: estado, Citacion: c}
			return historialTx(ctx, tx, postulacion, "citacion.respuesta", map[string]string{"accion": r.Accion, "estado": estado})
		}

		// noValido cuenta una respuesta que no es una opción; al tercero la conversación se cierra.
		noValido := func(resultado string) error {
			nuevos, cerrar := avanzarNoValidos(intentos)
			estado := c.Estado
			if cerrar {
				estado, resultado = CitCerrada, ResCerrada
			}
			if err := exec(ctx, tx,
				`UPDATE citaciones SET intentos_no_validos = ?, estado = ?, actualizado_en = ? WHERE id = ?`,
				nuevos, estado, ahora, id); err != nil {
				return err
			}
			c.Estado = estado
			res = ResultadoCitacion{Resultado: resultado, Citacion: c}
			return historialTx(ctx, tx, postulacion, "citacion.no_valida", map[string]any{"intentos": nuevos, "estado": estado})
		}

		// ofrecer pasa a esperar que elija una de dos fechas nuevas; sin dos fechas queda sin_disponibilidad.
		ofrecer := func() error {
			dias, err := siguientesDias(ctx, tx, desde, c.Fecha, 2)
			if err != nil {
				return err
			}
			if len(dias) < 2 { // la plantilla de reagendamiento lleva dos fechas: con menos no hay con qué reagendar
				c.Opciones = nil
				return cambiar(CitSinDisponibilidad, "opciones = NULL, ")
			}
			c.Opciones = dias
			serializadas, _ := json.Marshal(dias)
			return cambiar(CitEsperandoOpcion, "opciones = ?, ", string(serializadas))
		}

		// Solo se confirma la fecha y hora que la persona recibió y aceptó.
		confirmar := func(fecha, horaOfrecida string) error {
			hora, vigente, err := horaVigente(ctx, tx, fecha, enColombia)
			if err != nil {
				return err
			}
			if !vigente || hora != horaOfrecida {
				return ofrecer()
			}
			c.Fecha, c.Hora = fecha, hora
			return cambiar(CitConfirmada, "fecha_cita = ?, hora_cita = ?, ", fecha, hora)
		}

		esperandoRespuesta := c.Estado == CitInvitada || c.Estado == CitPendienteEnvio
		avanza := (r.Accion == "si" || r.Accion == "reagendar") && esperandoRespuesta ||
			r.Accion == "opcion" && c.Estado == CitEsperandoOpcion && r.Opcion >= 1 && r.Opcion <= len(c.Opciones)
		if avanza { // solo quien sigue preseleccionada puede confirmar o reagendar
			err := revisarElegible(ctx, tx, postulacion)
			if errors.Is(err, ErrNoPreseleccionada) || errors.Is(err, ErrSinEvaluacionIA) || errors.Is(err, ErrPostulacionNoEncontrada) {
				if err := cambiar(CitCerrada, ""); err != nil {
					return err
				}
				res.Resultado = ResNoElegible
				return nil
			}
			if err != nil {
				return err
			}
		}
		switch {
		case r.Accion == "si" && esperandoRespuesta:
			return confirmar(c.Fecha, c.Hora)
		case r.Accion == "no" && esperandoRespuesta:
			return cambiar(CitRechazada, "")
		case r.Accion == "reagendar" && esperandoRespuesta:
			return ofrecer()
		case r.Accion == "opcion" && c.Estado == CitEsperandoOpcion:
			if !avanza {
				return noValido(ResOpcionInvalida)
			}
			elegida := c.Opciones[r.Opcion-1]
			return confirmar(elegida.Fecha, elegida.Hora)
		case r.Accion == "opcion" && c.Estado == CitInvitada:
			// Escribió algo en vez de tocar un botón: se le recuerdan las opciones.
			return noValido(ResTextoNoValido)
		}
		return nil
	})
	return res, traducirCitacion(err)
}

var (
	nombresDias  = [...]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}
	nombresMeses = [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
)

// TextoFecha escribe una fecha AAAA-MM-DD como "12 de noviembre de 2026" (lo que lleva la plantilla).
func TextoFecha(fecha string) string {
	t, err := time.Parse(formatoFecha, fecha)
	if err != nil {
		return fecha
	}
	return fmt.Sprintf("%d de %s de %d", t.Day(), nombresMeses[t.Month()-1], t.Year())
}

// hora12 convierte HH:MM a hora de 12 horas: "14:30" -> ("2:30", "p. m.").
func hora12(hora string) (string, string) {
	t, err := time.Parse(formatoHora, hora)
	if err != nil {
		return hora, ""
	}
	h, sufijo := t.Hour()%12, "a. m."
	if h == 0 {
		h = 12
	}
	if t.Hour() >= 12 {
		sufijo = "p. m."
	}
	return fmt.Sprintf("%d:%02d", h, t.Minute()), sufijo
}

// TextoHora escribe una hora HH:MM como "10:00 a. m." (lo que lleva la plantilla).
func TextoHora(hora string) string {
	h, sufijo := hora12(hora)
	return strings.TrimSpace(h + " " + sufijo)
}

// TextoOpcion escribe una fecha ofrecida al reagendar: "1. Jueves 12 de Nov a las 8:00 AM".
func TextoOpcion(n int, o OpcionCita) string {
	t, err := time.Parse(formatoFecha, o.Fecha)
	if err != nil {
		return fmt.Sprintf("%d. %s %s", n, o.Fecha, o.Hora)
	}
	dia := strings.ToUpper(nombresDias[t.Weekday()][:1]) + nombresDias[t.Weekday()][1:]
	mes := strings.ToUpper(nombresMeses[t.Month()-1][:1]) + nombresMeses[t.Month()-1][1:3]
	h, sufijo := hora12(o.Hora)
	meridiano := strings.ToUpper(strings.NewReplacer(".", "", " ", "").Replace(sufijo)) // "p. m." -> "PM"
	return fmt.Sprintf("%d. %s %d de %s a las %s %s", n, dia, t.Day(), mes, h, meridiano)
}
