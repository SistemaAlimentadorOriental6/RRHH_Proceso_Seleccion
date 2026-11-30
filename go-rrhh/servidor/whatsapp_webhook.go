package servidor

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"go-rrhh/almacen"
)

// avisoWhatsApp es el cuerpo que Meta envía al webhook; solo se leen los campos que usamos.
type avisoWhatsApp struct {
	Entry []struct {
		Changes []struct {
			Value struct {
				Messages []struct {
					From string `json:"from"`
					Type string `json:"type"`
					Text struct {
						Body string `json:"body"`
					} `json:"text"`
					Button struct {
						Payload string `json:"payload"`
					} `json:"button"`
					Interactive struct {
						ButtonReply struct {
							ID string `json:"id"`
						} `json:"button_reply"`
					} `json:"interactive"`
				} `json:"messages"`
				Statuses []struct {
					Status      string `json:"status"`
					RecipientID string `json:"recipient_id"`
					Errors      []struct {
						Code    int    `json:"code"`
						Title   string `json:"title"`
						Message string `json:"message"`
					} `json:"errors"`
				} `json:"statuses"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

var (
	rePayloadCitacion = regexp.MustCompile(`(?i)^CIT:([0-9a-f-]{36}):(si|no|reagendar)$`)
	reOpcionNumero    = regexp.MustCompile(`^(\d+)\s*[.)]?$`)
)

// ManejarWebhookWhatsApp recibe los avisos de Meta. GET verifica el webhook; POST procesa las respuestas de
// las personas, firmadas con el secreto de la app. Meta reintenta si no recibe 200, así que siempre se responde 200
// a un aviso firmado.
// GET/POST /api/whatsapp/webhook
func (c *ControladorRRHH) ManejarWebhookWhatsApp(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		c.verificarWebhookWhatsApp(w, r)
		return
	}
	if c.citaciones == nil || c.cfg.WhatsAppAppSecret == "" {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "El webhook de WhatsApp no está configurado (base de datos y WHATSAPP_APP_SECRET)"})
		return
	}
	cuerpo, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "solicitud demasiado grande"})
		return
	}
	if !firmaWhatsAppValida(cuerpo, r.Header.Get("X-Hub-Signature-256"), c.cfg.WhatsAppAppSecret) {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "firma inválida"})
		return
	}
	var aviso avisoWhatsApp
	if err := json.Unmarshal(cuerpo, &aviso); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "aviso ilegible"})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), plazoRespuestaWhatsApp)
	defer cancel()
	for _, entrada := range aviso.Entry {
		for _, cambio := range entrada.Changes {
			// Meta informa aquí si el mensaje salió, llegó o falló (y por qué): «accepted» al enviar no garantiza la entrega.
			for _, s := range cambio.Value.Statuses {
				if len(s.Errors) == 0 {
					log.Printf("[whatsapp] estado para %s: %s", s.RecipientID, s.Status)
				}
				for _, e := range s.Errors {
					log.Printf("[whatsapp] estado para %s: %s - error %d: %s %s", s.RecipientID, s.Status, e.Code, e.Title, e.Message)
				}
			}
			for _, m := range cambio.Value.Messages {
				payload := m.Button.Payload
				if payload == "" {
					payload = m.Interactive.ButtonReply.ID
				}
				respuesta, ok := respuestaDeMensaje(m.From, m.Type, payload, m.Text.Body)
				if !ok {
					continue
				}
				if err := c.responderCitacionWA(ctx, respuesta); err != nil {
					log.Printf("[!] No se pudo procesar la respuesta de WhatsApp: %v", err)
				}
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

// verificarWebhookWhatsApp contesta el desafío que Meta hace al configurar el webhook.
func (c *ControladorRRHH) verificarWebhookWhatsApp(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	token := c.cfg.WhatsAppVerifyToken
	if q.Get("hub.mode") != "subscribe" || token == "" ||
		subtle.ConstantTimeCompare([]byte(q.Get("hub.verify_token")), []byte(token)) != 1 {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "verificación rechazada"})
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(q.Get("hub.challenge")))
}

// firmaWhatsAppValida compara la firma HMAC-SHA256 del cuerpo (cabecera X-Hub-Signature-256) en tiempo constante.
func firmaWhatsAppValida(cuerpo []byte, cabecera, secreto string) bool {
	recibida, ok := strings.CutPrefix(cabecera, "sha256=")
	if !ok {
		return false
	}
	firma, err := hex.DecodeString(recibida)
	if err != nil {
		return false
	}
	m := hmac.New(sha256.New, []byte(secreto))
	m.Write(cuerpo)
	return hmac.Equal(m.Sum(nil), firma)
}

// respuestaDeMensaje convierte un mensaje de la persona en una acción: un botón trae "CIT:<id>:<acción>"; un
// texto cuenta como elegir fecha (1 o 2) y Go decide si hay alguna esperando. Lo demás (imágenes, avisos) se ignora.
func respuestaDeMensaje(desde, tipo, payload, texto string) (almacen.RespuestaCitacion, bool) {
	if coincidencia := rePayloadCitacion.FindStringSubmatch(payload); coincidencia != nil {
		accion := strings.ToLower(coincidencia[2])
		return almacen.RespuestaCitacion{CitacionID: coincidencia[1], Telefono: desde, Accion: accion, Texto: etiquetasBoton[accion]}, true
	}
	if tipo != "text" {
		return almacen.RespuestaCitacion{}, false
	}
	opcion := 0 // 0 = no es un número: se rechaza como opción inválida
	if coincidencia := reOpcionNumero.FindStringSubmatch(strings.TrimSpace(texto)); coincidencia != nil {
		opcion, _ = strconv.Atoi(coincidencia[1]) // el número solo tiene dígitos; si es enorme, Atoi da 0 y es inválida
	}
	return almacen.RespuestaCitacion{Telefono: desde, Accion: "opcion", Opcion: opcion, Texto: texto}, true
}

// etiquetasBoton es el texto de cada botón de la invitación, para la conversación.
var etiquetasBoton = map[string]string{"si": "Sí, asistiré", "no": "No asistiré", "reagendar": "Reagendar cita"}
