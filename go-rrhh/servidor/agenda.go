package servidor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"go-rrhh/almacen"
)

// agendaBase lo implementa almacen.Almacen: lee y guarda los días del calendario de citaciones.
type agendaBase interface {
	AgendaEntre(ctx context.Context, desde, hasta string) ([]almacen.DiaAgenda, error)
	GuardarDia(ctx context.Context, d almacen.DiaAgenda, quien string, hoy time.Time) (almacen.DiaAgenda, error)
	AgendaContratosEntre(ctx context.Context, desde, hasta string) ([]almacen.DiaAgenda, error)
	GuardarDiaContrato(ctx context.Context, d almacen.DiaAgenda, quien string, hoy time.Time) (almacen.DiaAgenda, error)
	SiguienteDiaContrato(ctx context.Context, desde string) (almacen.DiaAgenda, error)
}

// ManejarAgenda devuelve los días configurados entre ?desde= y ?hasta= (AAAA-MM-DD, incluidos).
// GET /api/agenda-citaciones
func (c *ControladorRRHH) ManejarAgenda(w http.ResponseWriter, r *http.Request) {
	if c.hayAgenda(w) {
		c.leerAgenda(w, r, c.agenda.AgendaEntre)
	}
}

// ManejarAgendaContratos es ManejarAgenda para la agenda de firma de contrato.
// GET /api/agenda-contratos
func (c *ControladorRRHH) ManejarAgendaContratos(w http.ResponseWriter, r *http.Request) {
	if c.hayAgenda(w) {
		c.leerAgenda(w, r, c.agenda.AgendaContratosEntre)
	}
}

func (c *ControladorRRHH) leerAgenda(w http.ResponseWriter, r *http.Request, leer func(context.Context, string, string) ([]almacen.DiaAgenda, error)) {
	consulta := r.URL.Query()
	lista, err := leer(r.Context(), consulta.Get("desde"), consulta.Get("hasta"))
	if responderErrorAgenda(w, err) {
		return
	}
	ResponderJSON(w, http.StatusOK, lista)
}

// ManejarDiaAgenda guarda la configuración de un día: habilitado y hora de llegada.
// PUT /api/agenda-citaciones/{fecha}
func (c *ControladorRRHH) ManejarDiaAgenda(w http.ResponseWriter, r *http.Request) {
	if c.hayAgenda(w) {
		c.guardarAgenda(w, r, c.agenda.GuardarDia)
	}
}

// ManejarDiaAgendaContrato es ManejarDiaAgenda para la agenda de firma de contrato.
// PUT /api/agenda-contratos/{fecha}
func (c *ControladorRRHH) ManejarDiaAgendaContrato(w http.ResponseWriter, r *http.Request) {
	if c.hayAgenda(w) {
		c.guardarAgenda(w, r, c.agenda.GuardarDiaContrato)
	}
}

func (c *ControladorRRHH) guardarAgenda(w http.ResponseWriter, r *http.Request, guardar func(context.Context, almacen.DiaAgenda, string, time.Time) (almacen.DiaAgenda, error)) {
	cuerpo, err := leerDiaAgenda(w, r)
	if err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	quien := ""
	if u, ok := c.usuarioDe(r); ok {
		quien = u.Correo
	}
	dia := almacen.DiaAgenda{Fecha: r.PathValue("fecha"), Habilitado: *cuerpo.Habilitado, Hora: cuerpo.Hora, Cupo: cuerpo.Cupo}
	guardado, err := guardar(r.Context(), dia, quien, hoyLocal())
	if responderErrorAgenda(w, err) {
		return
	}
	ResponderJSON(w, http.StatusOK, guardado)
}

func (c *ControladorRRHH) hayAgenda(w http.ResponseWriter) bool {
	if c.agenda == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La agenda se guarda en la base de datos, que no está configurada"})
		return false
	}
	return true
}

// cuerpoDiaAgenda: habilitado es puntero para distinguir "falta" de false.
type cuerpoDiaAgenda struct {
	Habilitado *bool  `json:"habilitado"`
	Hora       string `json:"hora"`
	Cupo       int    `json:"cupo"`
}

func leerDiaAgenda(w http.ResponseWriter, r *http.Request) (cuerpoDiaAgenda, error) {
	var c cuerpoDiaAgenda
	invalida := errors.New("solicitud inválida: falta habilitado o tiene un tipo incorrecto")
	cuerpo, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	if err != nil {
		return c, invalida
	}
	dec := json.NewDecoder(bytes.NewReader(cuerpo))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil || c.Habilitado == nil {
		return c, invalida
	}
	return c, nil
}

// responderErrorAgenda escribe la respuesta si hubo error y devuelve true; sin error no escribe nada.
func responderErrorAgenda(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, almacen.ErrDiaInvalido):
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, almacen.ErrAgendaPendiente), errors.Is(err, almacen.ErrCupoPendiente), errors.Is(err, almacen.ErrContratosPendiente):
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	default:
		log.Printf("[!] Error con la agenda de citaciones: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer o guardar la agenda en la base de datos"})
	}
	return true
}

// hoyLocal es el inicio del día de hoy en la hora local del servidor.
func hoyLocal() time.Time {
	ahora := time.Now()
	return time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, ahora.Location())
}
