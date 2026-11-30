package almacen

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Estados de una etapa de la validación. Pendiente es la que aún no tiene formato.
const (
	EtapaPendiente = "pendiente"
	EtapaCompleto  = "completo"
	EtapaAprobado  = "aprobado"
	EtapaReprobado = "reprobado"
)

// EtapaValidacion es el estado de una etapa de la validación de una persona.
type EtapaValidacion struct {
	Estado  string `json:"estado"`
	Detalle string `json:"detalle,omitempty"` // "8/10", "Registrada en SIMA"…
}

// PersonaValidacion es una persona confirmada con el estado de cada etapa (entrevista, psicosensometrica,
// conocimiento, tecnica, fisioterapeuta) y, si ya se registró en SIMA, ese resultado.
type PersonaValidacion struct {
	PersonaAsistencia
	Etapas map[string]EtapaValidacion `json:"etapas"`
	Psico  *PruebaPsicosensometrica   `json:"psico"`
	// MiParteLista: el rol de la sesión ya hizo lo que le toca (lo calcula la API de la lista semanal).
	MiParteLista bool `json:"mi_parte_lista"`
}

// shortcut: la clave y el 80% de aprobación son espejo de frontend/src/dominios/pruebas/modelos/pruebaConocimiento.ts
// (CLAVE_RESPUESTAS, PORCENTAJE_APROBACION) y de UMBRAL_TECNICA en validacionPersonal/modelos/etapasValidacion.ts;
// si cambian, cambiarlos en los dos lados hasta que la clave viva solo aquí.
var claveConocimiento = map[string]string{"1": "C", "2": "B", "3": "D", "4": "B", "5": "D", "6": "B", "7": "B", "8": "C", "9": "C", "10": "B"}

const umbralAprobacion = 0.8

// semanaDe devuelve el lunes y el domingo (AAAA-MM-DD) de la semana de esa fecha: el identificador del grupo de días.
func semanaDe(fecha string) (lunes, domingo string, err error) {
	t, err := time.Parse("2006-01-02", fecha)
	if err != nil {
		return "", "", fmt.Errorf("fecha inválida: %w", err)
	}
	l := t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
	return l.Format("2006-01-02"), l.AddDate(0, 0, 6).Format("2006-01-02"), nil
}

// ValidacionSemana lista a las personas confirmadas de la semana de esa fecha (lunes a domingo) con el estado de
// cada etapa. Es la lista liviana: sin teléfono, licencias ni respuestas de las pruebas.
func (a *Almacen) ValidacionSemana(ctx context.Context, fecha string) ([]PersonaValidacion, error) {
	lunes, domingo, err := semanaDe(fecha)
	if err != nil {
		return nil, err
	}
	f := FiltroPersonas{Desde: lunes, Hasta: domingo}
	personas, err := a.Asistentes(ctx, f, false)
	if err != nil {
		return nil, err
	}
	return a.conEtapas(ctx, f, personas)
}

// ValidacionDe devuelve a una persona confirmada con teléfono, licencias y el estado de cada etapa; nil si no está.
func (a *Almacen) ValidacionDe(ctx context.Context, postulacionID string) (*PersonaValidacion, error) {
	f := FiltroPersonas{Postulacion: postulacionID}
	personas, err := a.Asistentes(ctx, f, true)
	if err != nil || len(personas) == 0 {
		return nil, err
	}
	lista, err := a.conEtapas(ctx, f, personas)
	if err != nil {
		return nil, err
	}
	return &lista[0], nil
}

// ValidacionConteos cuenta las personas confirmadas por día entre desde y hasta (AAAA-MM-DD); los días sin nadie no salen.
func (a *Almacen) ValidacionConteos(ctx context.Context, desde, hasta string) (map[string]int, error) {
	conteos := map[string]int{}
	err := a.leer(ctx,
		`SELECT DATE_FORMAT(fecha_cita, '%Y-%m-%d'), COUNT(*) FROM citaciones
		  WHERE estado = ? AND fecha_cita BETWEEN ? AND ? GROUP BY fecha_cita`,
		[]any{CitConfirmada, desde, hasta},
		func(filas *sql.Rows) error {
			var dia string
			var n int
			if err := filas.Scan(&dia, &n); err != nil {
				return err
			}
			conteos[dia] = n
			return nil
		})
	return conteos, traducirCitacion(err)
}

// ValidacionSeccion devuelve lo de una pestaña del detalle (entrevista, consentimiento, conocimiento, tecnica o
// psicosensometrica) con la misma forma que las pantallas de resultados; nil si la persona aún no tiene esa prueba.
// ok es false si la sección no existe.
func (a *Almacen) ValidacionSeccion(ctx context.Context, postulacionID, seccion string) (dato any, ok bool, err error) {
	f := FiltroPersonas{Postulacion: postulacionID}
	switch seccion {
	case "entrevista":
		l, err := a.ListarFormulariosSeleccion(ctx, f)
		return primero(l, err)
	case "consentimiento":
		l, err := a.ListarConsentimientos(ctx, f)
		return primero(l, err)
	case "conocimiento":
		l, err := a.ResultadosPruebas(ctx, f)
		return primero(l, err)
	case "tecnica":
		l, err := a.PruebasConduccion(ctx, f)
		return primero(l, err)
	case "psicosensometrica":
		l, err := a.Psicosensometricas(ctx, f)
		return primero(l, err)
	}
	return nil, false, nil
}

func primero[T any](lista []T, err error) (any, bool, error) {
	if err != nil || len(lista) == 0 {
		return nil, true, err
	}
	return lista[0], true, nil
}

// leer ejecuta la consulta y llama a escanear por cada fila.
func (a *Almacen) leer(ctx context.Context, consulta string, args []any, escanear func(*sql.Rows) error) error {
	filas, err := a.db.QueryContext(ctx, consulta, args...)
	if err != nil {
		return err
	}
	defer filas.Close()
	for filas.Next() {
		if err := escanear(filas); err != nil {
			return err
		}
	}
	return filas.Err()
}

// conEtapas arma el estado de cada etapa de las personas con una consulta por etapa, acotada por el mismo filtro con
// el que se leyeron las personas.
func (a *Almacen) conEtapas(ctx context.Context, f FiltroPersonas, personas []PersonaAsistencia) ([]PersonaValidacion, error) {
	lista := make([]PersonaValidacion, len(personas))
	porID := make(map[string]*PersonaValidacion, len(personas))
	for i, p := range personas {
		lista[i] = PersonaValidacion{PersonaAsistencia: p, Etapas: map[string]EtapaValidacion{
			"consentimiento": {Estado: EtapaPendiente}, "entrevista": {Estado: EtapaPendiente},
			"psicotecnica": {Estado: EtapaPendiente}, "fisioterapeuta": {Estado: EtapaPendiente},
			"psicosensometrica": {Estado: EtapaPendiente}, "conocimiento": {Estado: EtapaPendiente},
			"tecnica": {Estado: EtapaPendiente},
		}}
		porID[p.PostulacionID] = &lista[i]
	}
	if len(lista) == 0 {
		return lista, nil
	}

	// La entrevista se une por la cédula: el HMAC de los formularios no lleva el prefijo que lleva el de personas.
	porHMAC := map[string][]*PersonaValidacion{}
	marcas := make([]string, 0, len(lista))
	hmacs := make([]any, 0, len(lista))
	for i := range lista {
		h := a.claves.Pseudonimo(strings.TrimSpace(lista[i].Cedula))
		if len(porHMAC[h]) == 0 {
			marcas, hmacs = append(marcas, "?"), append(hmacs, h)
		}
		porHMAC[h] = append(porHMAC[h], &lista[i])
	}
	err := a.leer(ctx, `SELECT cedula_hmac FROM formularios_seleccion WHERE cedula_hmac IN (`+strings.Join(marcas, ",")+`)`, hmacs,
		func(filas *sql.Rows) error {
			var h string
			if err := filas.Scan(&h); err != nil {
				return err
			}
			for _, p := range porHMAC[h] {
				p.Etapas["entrevista"] = EtapaValidacion{EtapaCompleto, "Diligenciada"}
			}
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = a.leer(ctx, `SELECT cedula_hmac FROM consentimientos_informados WHERE cedula_hmac IN (`+strings.Join(marcas, ",")+`)`, hmacs,
		func(filas *sql.Rows) error {
			var h string
			if err := filas.Scan(&h); err != nil {
				return err
			}
			for _, p := range porHMAC[h] {
				p.Etapas["consentimiento"] = EtapaValidacion{EtapaCompleto, "Firmado"}
			}
			return nil
		})
	if err != nil {
		return nil, err
	}

	psicos, err := a.Psicosensometricas(ctx, f)
	if err != nil {
		return nil, err
	}
	for _, s := range psicos {
		if p := porID[s.PostulacionID]; p != nil {
			s := s
			p.Psico = &s
			p.Etapas["psicosensometrica"] = EtapaValidacion{EtapaReprobado, "Error en SIMA"}
			if s.Estado == "completado" {
				detalle := "Registrada en SIMA"
				if s.PDFCargado {
					detalle = "PDF cargado"
				}
				p.Etapas["psicosensometrica"] = EtapaValidacion{EtapaCompleto, detalle}
			}
		}
	}

	donde, args := f.sobrePostulaciones("postulacion_id")
	err = a.leer(ctx, `SELECT postulacion_id, respuestas FROM pruebas_conocimiento WHERE `+donde, args,
		func(filas *sql.Rows) error {
			var id, crudas []byte
			if err := filas.Scan(&id, &crudas); err != nil {
				return err
			}
			respuestas := map[string]string{}
			if err := json.Unmarshal(crudas, &respuestas); err != nil {
				return err
			}
			aciertos := 0
			for n, letra := range claveConocimiento {
				if respuestas[n] == letra {
					aciertos++
				}
			}
			if p := porID[idTexto(id)]; p != nil {
				estado := EtapaReprobado
				if float64(aciertos)/float64(len(claveConocimiento)) >= umbralAprobacion {
					estado = EtapaAprobado
				}
				p.Etapas["conocimiento"] = EtapaValidacion{estado, fmt.Sprintf("%d/%d", aciertos, len(claveConocimiento))}
			}
			return nil
		})
	if err != nil {
		return nil, err
	}

	donde, args = f.sobrePostulaciones("p.postulacion_id")
	err = a.leer(ctx,
		`SELECT p.postulacion_id, COALESCE(SUM(c.resultado = 'SI'), 0), COUNT(c.criterio)
		   FROM pruebas_tecnicas_conduccion p
		   LEFT JOIN prueba_conduccion_criterios c ON c.prueba_id = p.id
		  WHERE `+donde+` GROUP BY p.id, p.postulacion_id`, args,
		func(filas *sql.Rows) error {
			var id []byte
			var si, total int
			if err := filas.Scan(&id, &si, &total); err != nil {
				return err
			}
			if p := porID[idTexto(id)]; p != nil {
				estado := EtapaReprobado
				if total > 0 && float64(si)/float64(total) >= umbralAprobacion {
					estado = EtapaAprobado
				}
				p.Etapas["tecnica"] = EtapaValidacion{estado, fmt.Sprintf("%d/%d", si, total)}
			}
			return nil
		})
	if err != nil {
		return nil, err
	}

	donde, args = f.sobrePostulaciones("postulacion_id")
	err = a.leer(ctx, `SELECT postulacion_id, dictamen FROM valoraciones_fisioterapeuta WHERE `+donde, args,
		func(filas *sql.Rows) error {
			var id []byte
			var dictamen string
			if err := filas.Scan(&id, &dictamen); err != nil {
				return err
			}
			if p := porID[idTexto(id)]; p != nil {
				switch dictamen {
				case "apto":
					p.Etapas["fisioterapeuta"] = EtapaValidacion{EtapaAprobado, "Apto"}
				case "no_apto":
					p.Etapas["fisioterapeuta"] = EtapaValidacion{EtapaReprobado, "No apto"}
				}
			}
			return nil
		})
	return lista, err
}

// etapasParaAreas son las etapas que deben estar completas o aprobadas para que las cuentas SIES24 y SST vean a la
// persona. La psicotécnica no entra: aún no tiene formato ni datos.
var etapasParaAreas = []string{"consentimiento", "entrevista", "fisioterapeuta", "psicosensometrica", "conocimiento", "tecnica"}

// ProcesoAprobado indica si la persona terminó todas las etapas de etapasParaAreas sin reprobar ni dejar pendiente
// ninguna. Es la regla que habilita a SIES24 y SST a ver a la persona.
func (p PersonaValidacion) ProcesoAprobado() bool {
	for _, clave := range etapasParaAreas {
		if e := p.Etapas[clave].Estado; e != EtapaCompleto && e != EtapaAprobado {
			return false
		}
	}
	return true
}
