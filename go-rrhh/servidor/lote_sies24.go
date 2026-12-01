package servidor

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"strings"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/notificaciones"
)

// envioSIES24Base lo implementa almacen.Almacen (almacen/envios_sies24.go, migración 036).
type envioSIES24Base interface {
	ValidacionRango(ctx context.Context, desde, hasta string) ([]almacen.PersonaValidacion, error)
	EnviosSIES24Registrados(ctx context.Context) (map[string]bool, error)
	ReclamarEnviosSIES24(ctx context.Context, ids []string, origen string) ([]string, error)
	ConfirmarEnviosSIES24(ctx context.Context, ids []string) error
	LiberarEnviosSIES24(ctx context.Context, ids []string) error
	UltimoEnvioSIES24(ctx context.Context, soloAutomatico bool) (*time.Time, error)
}

const (
	// ventanaLoteSIES24 son los días hacia atrás (con cita confirmada hasta hoy) que se revisan.
	// shortcut: quien terminó el proceso con una cita de hace más de 60 días no entra al lote; subir si hace falta.
	ventanaLoteSIES24 = 60
	horaLoteSIES24    = 17 // hora de Colombia
)

var errLoteSinConfigurar = fmt.Errorf("%w: faltan CORREO_SIES24_SMTP_RECIPIENT y CORREO_EXAMANES_MEDICOS_SMTP_*", notificaciones.ErrNoConfigurado)

func (c *ControladorRRHH) destinoSIES24Configurado() bool {
	return c.cfg.ExamenesHost != "" && c.cfg.SIES24Destinatario != ""
}

// zonaColombia es America/Bogota; sin base de zonas horarias (Windows) usa UTC-5 fijo (Colombia no tiene horario de verano).
func zonaColombia() *time.Location {
	if z, err := time.LoadLocation("America/Bogota"); err == nil {
		return z
	}
	return time.FixedZone("-05", -5*3600)
}

// cuerpoLoteSIES24 arma el correo de solicitud de validación: CEDULA | NOMBRE | CARGO | EMPRESA (HTML y texto plano).
func cuerpoLoteSIES24(personas []almacen.PersonaValidacion) (texto, cuerpoHTML string) {
	const cargo, empresa = "OPERADOR", "SAO6"
	var t, h strings.Builder
	t.WriteString("Atentamente solicitamos validación de las siguientes personas:\r\n\r\nCEDULA\tNOMBRE\tCARGO\tEMPRESA\r\n")
	h.WriteString(`<div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;color:#222">` +
		`<p>Atentamente solicitamos validación de las siguientes personas:</p>` +
		`<table cellpadding="6" cellspacing="0" style="border-collapse:collapse;font-size:13px"><tr>`)
	for _, titulo := range []string{"CEDULA", "NOMBRE", "CARGO", "EMPRESA"} {
		h.WriteString(`<th style="background:#c6e0b4;border:1px solid #333;text-align:center">` + titulo + `</th>`)
	}
	h.WriteString(`</tr>`)
	for _, p := range personas {
		t.WriteString(fmt.Sprintf("%s\t%s\t%s\t%s\r\n", p.Cedula, p.Nombre, cargo, empresa))
		h.WriteString(`<tr><td style="border:1px solid #333;text-align:right">` + html.EscapeString(p.Cedula) + `</td>` +
			`<td style="border:1px solid #333">` + html.EscapeString(p.Nombre) + `</td>` +
			`<td style="border:1px solid #333;text-align:center">` + cargo + `</td>` +
			`<td style="border:1px solid #333;text-align:center">` + empresa + `</td></tr>`)
	}
	h.WriteString(`</table></div>`)
	return t.String(), h.String()
}

// pendientesLoteSIES24 son las personas con el proceso aprobado en la ventana a las que aún no se les envió.
func (c *ControladorRRHH) pendientesLoteSIES24(ctx context.Context) ([]almacen.PersonaValidacion, error) {
	hoy := c.ahoraSIES24().In(zonaColombia())
	personas, err := c.envioSIES24.ValidacionRango(ctx, hoy.AddDate(0, 0, -ventanaLoteSIES24).Format("2006-01-02"), hoy.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	registradas, err := c.envioSIES24.EnviosSIES24Registrados(ctx)
	if err != nil {
		return nil, err
	}
	vistas := map[string]bool{}
	var pendientes []almacen.PersonaValidacion
	for _, p := range personas {
		if !p.ProcesoAprobado() || registradas[p.PostulacionID] || vistas[p.PostulacionID] {
			continue
		}
		vistas[p.PostulacionID] = true
		pendientes = append(pendientes, p)
	}
	return pendientes, nil
}

// enviarLoteSIES24 envía a SIES24 las personas pendientes (origen "automatico" o "manual") y devuelve cuántas fueron.
// Reclama las filas antes de enviar y las libera si el SMTP falla; el mutex serializa manual y automático.
func (c *ControladorRRHH) enviarLoteSIES24(ctx context.Context, origen string) (int, error) {
	if !c.destinoSIES24Configurado() {
		return 0, errLoteSinConfigurar
	}
	c.muLoteSIES24.Lock()
	defer c.muLoteSIES24.Unlock()
	pendientes, err := c.pendientesLoteSIES24(ctx)
	if err != nil || len(pendientes) == 0 {
		return 0, err
	}
	ids := make([]string, len(pendientes))
	for i, p := range pendientes {
		ids[i] = p.PostulacionID
	}
	reclamados, err := c.envioSIES24.ReclamarEnviosSIES24(ctx, ids, origen)
	if err != nil || len(reclamados) == 0 {
		return 0, err
	}
	en := map[string]bool{}
	for _, id := range reclamados {
		en[id] = true
	}
	var filas []almacen.PersonaValidacion
	for _, p := range pendientes {
		if en[p.PostulacionID] {
			filas = append(filas, p)
		}
	}
	texto, cuerpoHTML := cuerpoLoteSIES24(filas)
	fin := context.WithoutCancel(ctx) // aunque se cancele la petición, el registro debe quedar consistente
	// Si el cliente corta la petición a mitad del SMTP, el correo igual puede salir: sin cancelación no se liberan
	// reclamos de un correo ya entregado (reenvío duplicado).
	envio, cancelar := context.WithTimeout(fin, 2*time.Minute)
	defer cancelar()
	err = c.correoExamenes.Enviar(envio, notificaciones.Mensaje{
		Destino: c.cfg.SIES24Destinatario,
		Copias:  c.cfg.SIES24Copias,
		Asunto:  "Solicitud de validación de personal SAO6",
		Cuerpo:  texto,
		HTML:    cuerpoHTML,
	})
	if len(reclamados) < len(pendientes) {
		log.Printf("[!] SIES24 lote: %d personas ya estaban reclamadas por otro envío y se omitieron", len(pendientes)-len(reclamados))
	}
	if err != nil {
		if e := c.envioSIES24.LiberarEnviosSIES24(fin, reclamados); e != nil {
			log.Printf("[!] SIES24 lote: no se pudieron liberar %d reclamos tras fallar el correo (se descartan solos a las 6 h): %v", len(reclamados), e)
		}
		return 0, err
	}
	for i := 0; i < 3; i++ {
		if err = c.envioSIES24.ConfirmarEnviosSIES24(fin, reclamados); err == nil {
			return len(reclamados), nil
		}
	}
	// El correo salió pero no quedó marcado: se avisa fuerte; los reclamos 'enviando' siguen bloqueando el reenvío.
	log.Printf("[!] SIES24 lote: el correo salió pero no se pudo marcar como enviado a %d personas: %v", len(reclamados), err)
	return len(reclamados), nil
}

func (c *ControladorRRHH) ahoraSIES24() time.Time {
	if c.reloj != nil {
		return c.reloj()
	}
	return time.Now()
}

// soloRRHH valida la sesión y el rol; si falla ya respondió.
func (c *ControladorRRHH) soloRRHH(w http.ResponseWriter, r *http.Request) bool {
	if c.envioSIES24 == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValidacion})
		return false
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return false
	}
	if u.Rol != almacen.RolRRHH {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de RRHH puede usar el envío a SIES24"})
		return false
	}
	return true
}

func responderErrorLote(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, almacen.ErrEnviosSIES24Pendiente), errors.Is(err, notificaciones.ErrNoConfigurado):
		log.Printf("[!] SIES24 lote no disponible: %v", err)
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El envío a SIES24 no está disponible (falta configuración o aplicar la migración 036)"})
	default:
		log.Printf("[!] SIES24 lote: %v", err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No se pudo completar el envío a SIES24"})
	}
}

// ManejarLoteSIES24Estado dice cuántas personas están pendientes de envío y cuándo salió el último lote.
// GET /api/validacion-personal/sies24-lote → {"pendientes":N,"ultimo_envio":"RFC3339"|null,"destino_configurado":bool}
func (c *ControladorRRHH) ManejarLoteSIES24Estado(w http.ResponseWriter, r *http.Request) {
	if !c.soloRRHH(w, r) {
		return
	}
	pendientes, err := c.pendientesLoteSIES24(r.Context())
	if err != nil {
		responderErrorLote(w, err)
		return
	}
	ultimo, err := c.envioSIES24.UltimoEnvioSIES24(r.Context(), false)
	if err != nil {
		responderErrorLote(w, err)
		return
	}
	var u any
	if ultimo != nil {
		u = ultimo.UTC().Format(time.RFC3339)
	}
	ResponderJSON(w, http.StatusOK, map[string]any{"pendientes": len(pendientes), "ultimo_envio": u, "destino_configurado": c.destinoSIES24Configurado()})
}

// ManejarLoteSIES24Enviar envía ahora a las personas pendientes (origen manual); con 0 pendientes responde 200 sin enviar.
// POST /api/validacion-personal/sies24-lote → {"enviadas":N,"destino":"..."}
func (c *ControladorRRHH) ManejarLoteSIES24Enviar(w http.ResponseWriter, r *http.Request) {
	if !c.soloRRHH(w, r) {
		return
	}
	n, err := c.enviarLoteSIES24(r.Context(), "manual")
	if err != nil {
		responderErrorLote(w, err)
		return
	}
	ResponderJSON(w, http.StatusOK, map[string]any{"enviadas": n, "destino": c.cfg.SIES24Destinatario})
}

// planificadorSIES24 envía el lote a las 17:00 de Colombia de lunes a viernes. Reloj y espera son inyectables.
type planificadorSIES24 struct {
	zona       *time.Location
	ahora      func() time.Time
	esperar    func(ctx context.Context, d time.Duration) bool // false si se canceló el contexto
	enviar     func(ctx context.Context) (int, error)
	ultimoAuto func(ctx context.Context) (*time.Time, error)
	reintentos []time.Duration

	iniciado bool
	hechoDia string // AAAA-MM-DD (Colombia) del último lote automático exitoso
	avisado  bool   // ya se logueó el error de configuración/migración
}

var reintentosSIES24 = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

func esperarReal(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// hastaProximo devuelve cuánto falta para las 17:00 del siguiente día hábil (o de hoy si aún no llega).
func (p *planificadorSIES24) hastaProximo(ahora time.Time) time.Duration {
	d := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), horaLoteSIES24, 0, 0, 0, p.zona)
	for !d.After(ahora) || d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = time.Date(d.Year(), d.Month(), d.Day()+1, horaLoteSIES24, 0, 0, 0, p.zona)
	}
	return d.Sub(ahora)
}

// paso evalúa una vez y devuelve cuánto esperar antes de volver a evaluar.
func (p *planificadorSIES24) paso(ctx context.Context) time.Duration {
	ahora := p.ahora().In(p.zona)
	dia := ahora.Format("2006-01-02")
	if !p.iniciado { // si el servidor arranca tras las 17:00, esto evita repetir un lote que ya salió hoy
		p.iniciado = true
		if u, err := p.ultimoAuto(ctx); err == nil && u != nil && u.In(p.zona).Format("2006-01-02") == dia {
			p.hechoDia = dia
		}
	}
	habil := ahora.Weekday() != time.Saturday && ahora.Weekday() != time.Sunday
	if !habil || ahora.Hour() < horaLoteSIES24 || p.hechoDia == dia {
		return min(p.hastaProximo(ahora), time.Hour) // tope de 1 h: robusto a cambios de reloj / suspensión
	}
	var err error
	for i := 0; ; i++ {
		var n int
		if n, err = p.enviar(ctx); err == nil {
			p.hechoDia, p.avisado = dia, false
			if n > 0 {
				log.Printf("[auto] SIES24: lote de %d personas enviado", n)
			}
			return min(p.hastaProximo(p.ahora().In(p.zona)), time.Hour)
		}
		if errors.Is(err, almacen.ErrEnviosSIES24Pendiente) || errors.Is(err, notificaciones.ErrNoConfigurado) {
			if !p.avisado { // no se reintenta: no se arregla solo; se avisa una vez
				p.avisado = true
				log.Printf("[!] SIES24 lote diario NO enviado: %v", err)
			}
			return time.Hour
		}
		if i >= len(p.reintentos) {
			break
		}
		log.Printf("[!] SIES24 lote: falló el envío (%v); reintento en %s", err, p.reintentos[i])
		if !p.esperar(ctx, p.reintentos[i]) {
			return time.Hour
		}
	}
	log.Printf("[!] SIES24 lote: sigue fallando (%v); se reintenta en 30 min mientras sea el mismo día", err)
	return 30 * time.Minute
}

func (p *planificadorSIES24) ejecutar(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[PANIC] planificador SIES24: %v", r)
		}
	}()
	for ctx.Err() == nil {
		if !p.esperar(ctx, p.paso(ctx)) {
			return
		}
	}
}

// IniciarEnvioSIES24 arranca el envío diario a SIES24; se detiene con el servidor (c.base).
func (c *ControladorRRHH) IniciarEnvioSIES24() {
	if c.envioSIES24 == nil {
		return
	}
	if !c.destinoSIES24Configurado() {
		log.Printf("[auto] Envío diario a SIES24 apagado: falta CORREO_SIES24_SMTP_RECIPIENT o la cuenta SMTP de exámenes")
		return
	}
	p := &planificadorSIES24{
		zona:    zonaColombia(),
		ahora:   c.ahoraSIES24,
		esperar: esperarReal,
		enviar:  func(ctx context.Context) (int, error) { return c.enviarLoteSIES24(ctx, "automatico") },
		ultimoAuto: func(ctx context.Context) (*time.Time, error) {
			return c.envioSIES24.UltimoEnvioSIES24(ctx, true)
		},
		reintentos: reintentosSIES24,
	}
	log.Printf("[auto] Envío diario a SIES24 a las %d:00 (Colombia), de lunes a viernes", horaLoteSIES24)
	go p.ejecutar(c.base)
}
