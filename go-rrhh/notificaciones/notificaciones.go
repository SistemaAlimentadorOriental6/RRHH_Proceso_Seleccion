// Package notificaciones envía mensajes a candidatos por un canal intercambiable (correo hoy,
// WhatsApp mañana): cada canal implementa Notificador y el resto del sistema no cambia.
package notificaciones

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

// Mensaje es el contenido a entregar; Destino es una dirección de correo, un teléfono, etc. según el canal.
type Mensaje struct {
	Destino string
	Copias  []string // Destinatarios visibles en CC para el canal de correo.
	Asunto  string
	Cuerpo  string
	// HTML es opcional: si viene, el correo sale multipart con Cuerpo como alternativa en texto plano.
	HTML string
	// Adjuntos solo aplica al correo.
	Adjuntos []Adjunto

	// Solo canales de plantilla (WhatsApp): nombre de la plantilla aprobada y variables nombradas del cuerpo.
	// Sin Plantilla, WhatsApp envía Cuerpo como texto libre (solo dentro de las 24 h desde el último mensaje de la persona).
	Plantilla string
	Variables map[string]string
	// ImagenEncabezado es la URL pública de la imagen si la plantilla tiene encabezado de imagen.
	ImagenEncabezado string
	// SufijoBotonURL es lo que se añade a la URL dinámica del botón "Ir al sitio web" de la plantilla (su {{1}}).
	SufijoBotonURL string
	// Idioma de la plantilla si no es el de la configuración (la de "no asistiré" está registrada en inglés).
	Idioma string
	// Botones de respuesta rápida: cada payload vuelve en el aviso cuando la persona pulsa ese botón.
	Botones []string
}

// Notificador entrega un mensaje por un canal concreto.
type Notificador interface {
	Enviar(ctx context.Context, m Mensaje) error
}

// ErrNoConfigurado indica que el canal no tiene las credenciales necesarias.
var ErrNoConfigurado = errors.New("canal de notificación no configurado")

// ConfigSMTP reúne los datos del servidor de correo saliente.
type ConfigSMTP struct {
	Host, Puerto, Usuario, Clave, Remitente string
}

// SMTP envía correos con net/smtp (STARTTLS automático si el servidor lo ofrece, p. ej. puerto 587).
// shortcut: no soporta TLS implícito (puerto 465) ni reintentos/cola; migrar a un proveedor transaccional
// con cola si el volumen crece.
type SMTP struct {
	cfg ConfigSMTP
}

// Adjunto es un archivo que viaja con el correo.
type Adjunto struct {
	Nombre, Tipo string
	Datos        []byte
}

func NuevoSMTP(cfg ConfigSMTP) *SMTP {
	if cfg.Puerto == "" {
		cfg.Puerto = "587"
	}
	if cfg.Remitente == "" {
		cfg.Remitente = cfg.Usuario
	}
	return &SMTP{cfg: cfg}
}

// escribirBase64 vuelca el texto en base64 con líneas de 76 caracteres (RFC 2045).
func escribirBase64(w *strings.Builder, texto string) {
	b := base64.StdEncoding.EncodeToString([]byte(texto))
	for len(b) > 76 {
		w.WriteString(b[:76] + "\r\n")
		b = b[76:]
	}
	w.WriteString(b + "\r\n")
}

func (s *SMTP) Enviar(ctx context.Context, m Mensaje) error {
	if s.cfg.Host == "" || s.cfg.Remitente == "" {
		return fmt.Errorf("%w: faltan SMTP_HOST / SMTP_REMITENTE", ErrNoConfigurado)
	}
	// ParseAddress rechaza saltos de línea: evita inyección de cabeceras con un destino manipulado.
	destino, err := mail.ParseAddress(m.Destino)
	if err != nil {
		return fmt.Errorf("correo destino inválido: %w", err)
	}
	remitente, err := mail.ParseAddress(s.cfg.Remitente)
	if err != nil {
		return fmt.Errorf("%w: SMTP_REMITENTE inválido", ErrNoConfigurado)
	}

	var msg strings.Builder
	msg.WriteString("From: " + remitente.String() + "\r\n")
	msg.WriteString("To: " + destino.String() + "\r\n")
	destinatarios := []string{destino.Address}
	vistos := map[string]bool{strings.ToLower(destino.Address): true}
	var copias []string
	for _, valor := range m.Copias {
		copia, err := mail.ParseAddress(valor)
		if err != nil || strings.ContainsAny(valor, "\r\n") {
			return errors.New("dirección inválida en las copias del correo")
		}
		clave := strings.ToLower(copia.Address)
		if vistos[clave] {
			continue
		}
		vistos[clave] = true
		destinatarios = append(destinatarios, copia.Address)
		copias = append(copias, copia.String())
	}
	if len(copias) > 0 {
		msg.WriteString("Cc: " + strings.Join(copias, ",\r\n ") + "\r\n")
	}
	msg.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", strings.NewReplacer("\r", " ", "\n", " ").Replace(m.Asunto)) + "\r\n")
	// Message-ID propio: permite rastrear el correo en los logs del servidor SMTP.
	aleatorio := make([]byte, 8)
	_, _ = rand.Read(aleatorio)
	idMensaje := fmt.Sprintf("<%d.%x%s>", time.Now().UnixNano(), aleatorio, remitente.Address[strings.LastIndex(remitente.Address, "@"):])
	msg.WriteString("Message-ID: " + idMensaje + "\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	msg.WriteString("MIME-Version: 1.0\r\n")
	const limiteMixto = "=_rrhh_mix_boundary"
	if len(m.Adjuntos) > 0 {
		// El cuerpo es la primera parte del sobre mixto y detrás va un archivo por parte.
		msg.WriteString("Content-Type: multipart/mixed; boundary=\"" + limiteMixto + "\"\r\n\r\n--" + limiteMixto + "\r\n")
	}
	if m.HTML == "" {
		msg.WriteString("Content-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		escribirBase64(&msg, m.Cuerpo)
	} else {
		const limite = "=_rrhh_alt_boundary"
		msg.WriteString("Content-Type: multipart/alternative; boundary=\"" + limite + "\"\r\n\r\n")
		for _, p := range []struct{ tipo, contenido string }{{"text/plain", m.Cuerpo}, {"text/html", m.HTML}} {
			msg.WriteString("--" + limite + "\r\nContent-Type: " + p.tipo + "; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
			escribirBase64(&msg, p.contenido)
		}
		msg.WriteString("--" + limite + "--\r\n")
	}
	if len(m.Adjuntos) > 0 {
		for _, a := range m.Adjuntos {
			msg.WriteString("--" + limiteMixto + "\r\n")
			msg.WriteString("Content-Type: " + mime.FormatMediaType(a.Tipo, map[string]string{"name": a.Nombre}) + "\r\n")
			msg.WriteString("Content-Disposition: " + mime.FormatMediaType("attachment", map[string]string{"filename": a.Nombre}) + "\r\n")
			msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
			escribirBase64(&msg, string(a.Datos))
		}
		msg.WriteString("--" + limiteMixto + "--\r\n")
	}

	var auth smtp.Auth
	if s.cfg.Usuario != "" {
		auth = smtp.PlainAuth("", s.cfg.Usuario, s.cfg.Clave, s.cfg.Host)
	}
	// smtp.SendMail no acepta contexto: se corre aparte para respetar el plazo del llamador.
	log.Printf("[correo] enviando a %s (de %s vía %s:%s, id %s)", destino.Address, remitente.Address, s.cfg.Host, s.cfg.Puerto, idMensaje)
	inicio := time.Now()
	hecho := make(chan error, 1)
	go func() {
		hecho <- smtp.SendMail(net.JoinHostPort(s.cfg.Host, s.cfg.Puerto), auth, remitente.Address, destinatarios, []byte(msg.String()))
	}()
	select {
	case err := <-hecho:
		if err != nil {
			log.Printf("[correo] FALLÓ el envío a %s tras %s: %v", destino.Address, time.Since(inicio).Round(time.Millisecond), err)
		} else {
			log.Printf("[correo] el servidor SMTP aceptó el correo para %s en %s (id %s); si no llega, revisar spam/remitente", destino.Address, time.Since(inicio).Round(time.Millisecond), idMensaje)
		}
		return err
	case <-ctx.Done():
		log.Printf("[correo] tiempo agotado enviando a %s: %v", destino.Address, ctx.Err())
		return ctx.Err()
	}
}
