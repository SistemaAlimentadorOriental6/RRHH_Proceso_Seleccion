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

	"go-rrhh/notificaciones"
)

// maxPersonasAtencion acota cuántas personas caben en un correo.
const maxPersonasAtencion = 100

// cargoSolicitudAtencion es el cargo que sale en la tabla del correo.
// shortcut: por ahora todos son OPERADOR; leerlo de la vacante de cada persona cuando haya más cargos.
const cargoSolicitudAtencion = "OPERADOR"

type filaAtencion struct{ Cedula, Nombre, Cargo string }

// cuerpoSolicitudAtencion arma el correo con la tabla CÉDULA / NOMBRE / CARGO (HTML y texto plano de respaldo).
func cuerpoSolicitudAtencion(filas []filaAtencion) (texto, cuerpoHTML string) {
	var t, h strings.Builder
	t.WriteString("Cordial saludo,\r\n\r\nAmablemente solicito atención a las siguientes personas:\r\n\r\n")
	h.WriteString(`<div style="font-family:Arial,Helvetica,sans-serif;font-size:14px;color:#222">` +
		`<p>Cordial saludo,</p><p>Amablemente solicito atención a las siguientes personas:</p>` +
		`<table cellpadding="6" cellspacing="0" style="border-collapse:collapse;font-size:13px">` +
		`<tr>`)
	for _, titulo := range []string{"CEDULA", "NOMBRE", "CARGO"} {
		h.WriteString(`<th style="background:#c6e0b4;border:1px solid #333;text-align:center">` + titulo + `</th>`)
	}
	h.WriteString(`</tr>`)
	for _, f := range filas {
		t.WriteString(fmt.Sprintf("%s\t%s\t%s\r\n", f.Cedula, f.Nombre, f.Cargo))
		h.WriteString(`<tr>`)
		for _, v := range []string{f.Cedula, f.Nombre, f.Cargo} {
			h.WriteString(`<td style="border:1px solid #333">` + html.EscapeString(v) + `</td>`)
		}
		h.WriteString(`</tr>`)
	}
	t.WriteString("\r\nCordialmente,\r\n")
	h.WriteString(`</table><p>Cordialmente,</p></div>`)
	return t.String(), h.String()
}

func (c *ControladorRRHH) mensajeAtencion(filas []filaAtencion) notificaciones.Mensaje {
	texto, cuerpoHTML := cuerpoSolicitudAtencion(filas)
	return notificaciones.Mensaje{
		Destino: c.cfg.ExamenesDestinatario,
		Copias:  c.cfg.ExamenesCopias,
		Asunto:  "Solicitud de atención a personas",
		Cuerpo:  texto,
		HTML:    cuerpoHTML,
	}
}

// ManejarSolicitudAtencion envía por correo la tabla de las personas elegidas (cédula, nombre y cargo) al destinatario de
// exámenes médicos del .env. Solo la cuenta rrhh puede hacerlo. POST /api/validacion-personal/solicitar-atencion {personas: [id...]}
func (c *ControladorRRHH) ManejarSolicitudAtencion(w http.ResponseWriter, r *http.Request) {
	if c.cfg.ExamenesHost == "" || c.cfg.ExamenesDestinatario == "" {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El correo de exámenes médicos no está configurado (CORREO_EXAMANES_MEDICOS_SMTP_*)"})
		return
	}
	personas, ok := c.personasElegidas(w, r)
	if !ok {
		return
	}
	filas := make([]filaAtencion, 0, len(personas))
	for _, p := range personas {
		filas = append(filas, filaAtencion{Cedula: p.Cedula, Nombre: p.Nombre, Cargo: cargoSolicitudAtencion})
	}
	m := c.mensajeAtencion(filas)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(plazoEnvioAdjunto + time.Minute))
	ctx, cancel := context.WithTimeout(r.Context(), plazoEnvioAdjunto)
	defer cancel()
	// Cada persona va con su PDF psicosensométrico: si falta alguno o no caben, no sale nada.
	var sinPDF []string
	total := 0
	for _, p := range personas {
		pdf, err := c.pdfPsicosensometrico(ctx, p.PostulacionID)
		switch {
		case errors.Is(err, errSinPDFPsico):
			sinPDF = append(sinPDF, p.Nombre)
			continue
		case errors.Is(err, errPDFPsicoGrande):
			total = maxBytesAdjuntosCorreo + 1
		case err != nil:
			log.Printf("[!] No se pudo leer el PDF psicosensométrico para la solicitud de atención (%s): %v", p.PostulacionID, err)
			ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No fue posible leer el PDF psicosensométrico de " + p.Nombre})
			return
		}
		if total += len(pdf); total > maxBytesAdjuntosCorreo {
			ResponderJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Los PDF superan los 15 MB que admite un correo: envía menos personas a la vez (a partir de " + p.Nombre + ")"})
			return
		}
		m.Adjuntos = append(m.Adjuntos, adjuntoPsico(p.Cedula, pdf))
	}
	if len(sinPDF) > 0 {
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "Falta el PDF psicosensométrico de: " + strings.Join(sinPDF, ", ")})
		return
	}
	err := c.correoExamenes.Enviar(ctx, m)
	if err != nil {
		if errors.Is(err, notificaciones.ErrNoConfigurado) {
			ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("[!] No se pudo enviar la solicitud de atención: %v", err)
		ResponderJSON(w, http.StatusBadGateway, map[string]string{"error": "No se pudo enviar el correo"})
		return
	}
	if c.colaCorreo != nil {
		for _, p := range personas {
			if e := c.colaCorreo.MarcarCorreoEnviado(context.WithoutCancel(r.Context()), p.PostulacionID); e != nil {
				log.Printf("[!] El correo salió pero la cola puede repetirlo (postulación %s): %v", p.PostulacionID, e)
			}
		}
	}
	ResponderJSON(w, http.StatusOK, map[string]any{"enviadas": len(filas), "destino": c.cfg.ExamenesDestinatario})
}
