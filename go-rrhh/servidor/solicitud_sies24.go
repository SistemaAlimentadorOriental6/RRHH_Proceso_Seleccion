package servidor

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"go-rrhh/almacen"
	"go-rrhh/notificaciones"
)

type filaSIES24 struct{ Nombre, Cedula, Admisible, Conclusiones string }

// cuerpoSIES24 arma el correo con la tabla del estudio de seguridad: nombre, documento, si el evento es admisible y
// las conclusiones (HTML y texto plano de respaldo).
func cuerpoSIES24(filas []filaSIES24) (texto, cuerpoHTML string) {
	var t, h strings.Builder
	t.WriteString("Cordial saludo,\r\n\r\nEste es el resultado del estudio de seguridad de las siguientes personas:\r\n\r\n")
	h.WriteString(`<div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;color:#222">` +
		`<p>Cordial saludo,</p><p>Este es el resultado del estudio de seguridad de las siguientes personas:</p>` +
		`<table cellpadding="6" cellspacing="0" style="border-collapse:collapse;font-size:13px"><tr>`)
	for _, titulo := range []string{"NOMBRE DEL EVALUADO", "DOCUMENTO DE IDENTIDAD", "EL EVENTO ESTÁ CLASIFICADO COMO ADMISIBLE POR EL CLIENTE", "CONCLUSIONES DEL ESTUDIO"} {
		h.WriteString(`<th style="background:#c6e0b4;border:1px solid #333;text-align:center">` + titulo + `</th>`)
	}
	h.WriteString(`</tr>`)
	for _, f := range filas {
		admisible := strings.ToUpper(f.Admisible)
		fondo := "#92d050" // admisible; no admisible va en rojo suave
		if f.Admisible != "si" {
			fondo = "#f4b6b6"
		}
		t.WriteString(fmt.Sprintf("%s\t%s\t%s\t%s\r\n", f.Nombre, f.Cedula, admisible, f.Conclusiones))
		h.WriteString(`<tr><td style="border:1px solid #333">` + html.EscapeString(f.Nombre) + `</td>` +
			`<td style="border:1px solid #333;text-align:right">` + html.EscapeString(f.Cedula) + `</td>` +
			`<td style="border:1px solid #333;text-align:center;font-weight:bold;background:` + fondo + `">` + admisible + `</td>` +
			`<td style="border:1px solid #333;text-align:center;background:` + fondo + `">` +
			strings.ReplaceAll(html.EscapeString(f.Conclusiones), "\n", "<br>") + `</td></tr>`)
	}
	t.WriteString("\r\nCordialmente,\r\n")
	h.WriteString(`</table><p>Cordialmente,</p></div>`)
	return t.String(), h.String()
}

// personasElegidas valida la sesión (solo rrhh) y el cuerpo {personas: [id...]} y devuelve a las personas elegidas, sin
// repetir. Si algo falla ya respondió al cliente y devuelve false.
func (c *ControladorRRHH) personasElegidas(w http.ResponseWriter, r *http.Request) ([]*almacen.PersonaValidacion, bool) {
	if c.validacion == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseValidacion})
		return nil, false
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return nil, false
	}
	if u.Rol != almacen.RolRRHH {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de RRHH puede enviar esta solicitud"})
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var cuerpo struct {
		Personas []string `json:"personas"`
	}
	if err := json.NewDecoder(r.Body).Decode(&cuerpo); err != nil || len(cuerpo.Personas) == 0 || len(cuerpo.Personas) > maxPersonasAtencion {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("Elige entre 1 y %d personas", maxPersonasAtencion)})
		return nil, false
	}
	personas := make([]*almacen.PersonaValidacion, 0, len(cuerpo.Personas))
	vistas := map[string]bool{}
	for _, id := range cuerpo.Personas {
		if _, err := uuid.Parse(id); err != nil {
			ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "postulación inválida"})
			return nil, false
		}
		if vistas[id] {
			continue
		}
		vistas[id] = true
		p, err := c.validacion.ValidacionDe(r.Context(), id)
		if err != nil {
			responderErrorValidacion(w, err, "solicitud de atención")
			return nil, false
		}
		if p == nil {
			ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "Una de las personas ya no está entre las citas confirmadas"})
			return nil, false
		}
		personas = append(personas, p)
	}
	return personas, true
}

// ManejarSolicitudSIES24 envía por correo el resultado del estudio de seguridad de las personas elegidas al destinatario
// CORREO_SIES24_SMTP_RECIPIENT, por la misma cuenta SMTP del correo de exámenes. Si a alguna le falta el estudio no se
// envía nada y se dice a quién. POST /api/validacion-personal/enviar-sies24 {personas: [id...]}
func (c *ControladorRRHH) ManejarSolicitudSIES24(w http.ResponseWriter, r *http.Request) {
	if c.cfg.ExamenesHost == "" || c.cfg.SIES24Destinatario == "" {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El correo de SIES24 no está configurado (CORREO_SIES24_SMTP_RECIPIENT y CORREO_EXAMANES_MEDICOS_SMTP_*)"})
		return
	}
	if c.estudioSeguridad == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": sinBaseEstudioSeguridad})
		return
	}
	personas, ok := c.personasElegidas(w, r)
	if !ok {
		return
	}
	filas := make([]filaSIES24, 0, len(personas))
	var sinEstudio []string
	for _, p := range personas {
		e, err := c.estudioSeguridad.EstudioSeguridadDe(r.Context(), p.PostulacionID)
		if err != nil {
			log.Printf("[!] No se pudo leer el estudio de seguridad para el correo: %v", err)
			ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer el estudio de seguridad"})
			return
		}
		if e.Admisible == "" {
			sinEstudio = append(sinEstudio, p.Nombre)
			continue
		}
		filas = append(filas, filaSIES24{Nombre: p.Nombre, Cedula: p.Cedula, Admisible: e.Admisible, Conclusiones: e.Conclusiones})
	}
	if len(sinEstudio) > 0 {
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "Falta el estudio SIES24 de: " + strings.Join(sinEstudio, ", ")})
		return
	}
	texto, cuerpoHTML := cuerpoSIES24(filas)
	err := c.correoExamenes.Enviar(r.Context(), notificaciones.Mensaje{
		Destino: c.cfg.SIES24Destinatario,
		Copias:  c.cfg.SIES24Copias,
		Asunto:  "Resultado del estudio de seguridad SIES24",
		Cuerpo:  texto,
		HTML:    cuerpoHTML,
	})
	if err != nil {
		if errors.Is(err, notificaciones.ErrNoConfigurado) {
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("[!] No se pudo enviar el correo de SIES24: %v", err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No se pudo enviar el correo"})
		return
	}
	ResponderJSON(w, http.StatusOK, map[string]any{"enviadas": len(filas), "destino": c.cfg.SIES24Destinatario})
}
