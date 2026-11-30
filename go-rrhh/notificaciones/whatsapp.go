package notificaciones

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ConfigWhatsApp reúne los datos de la API de nube de WhatsApp (Meta): URL del número emisor
// (…/v23.0/<id>/messages), token de acceso e idioma de las plantillas.
type ConfigWhatsApp struct {
	URL, Token, Idioma string
}

// WhatsApp envía mensajes de plantilla aprobada (Mensaje.Plantilla/Variables) por la API de Meta.
// shortcut: sin cola ni reintentos ni seguimiento de entrega (webhooks); agregar si el volumen crece.
type WhatsApp struct {
	cfg     ConfigWhatsApp
	cliente *http.Client
}

func NuevoWhatsApp(cfg ConfigWhatsApp) *WhatsApp {
	if cfg.Idioma == "" {
		cfg.Idioma = "es"
	}
	return &WhatsApp{cfg: cfg, cliente: &http.Client{Timeout: 30 * time.Second}}
}

// ErrTelefonoInvalido: el destino no tiene un número utilizable (error permanente, no se reintenta).
var ErrTelefonoInvalido = errors.New("teléfono destino inválido")

// ErrRespuestaWhatsApp es una respuesta no 2xx de la API de Meta; Codigo distingue 4xx permanentes de 429/5xx.
type ErrRespuestaWhatsApp struct{ Codigo int }

func (e *ErrRespuestaWhatsApp) Error() string { return fmt.Sprintf("whatsapp respondió %d", e.Codigo) }

// enmascarar deja solo los últimos 4 dígitos del teléfono para los logs.
func enmascarar(tel string) string {
	if len(tel) <= 4 {
		return "***"
	}
	return "***" + tel[len(tel)-4:]
}

var reNumeroLargo = regexp.MustCompile(`\d{7,}`)

// cuerpoParaLog recorta la respuesta de Meta a 200 caracteres y tapa cualquier número largo (teléfonos).
func cuerpoParaLog(b []byte) string {
	s := reNumeroLargo.ReplaceAllString(string(b), "***")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

var reNoDigito = regexp.MustCompile(`\D`)

// TelefonoInternacional devuelve el número con indicativo para WhatsApp: un celular colombiano de
// 10 dígitos (3XXXXXXXXX) recibe el 57; un número que ya trae indicativo se deja igual.
func TelefonoInternacional(tel string) string {
	d := reNoDigito.ReplaceAllString(tel, "")
	if len(d) == 10 && d[0] == '3' {
		return "57" + d
	}
	return d
}

// limpiarVariable evita lo que Meta rechaza en una variable: saltos de línea, tabulaciones y 4+ espacios seguidos.
func limpiarVariable(s string) string { return strings.Join(strings.Fields(s), " ") }

// cargaMensaje arma el JSON de la API de Meta: texto libre si no hay plantilla; si la hay, sus variables y
// sus botones de respuesta rápida (el payload de cada botón vuelve en el aviso de la respuesta).
func (w *WhatsApp) cargaMensaje(destino string, m Mensaje) ([]byte, error) {
	if m.Plantilla == "" {
		return json.Marshal(map[string]any{
			"messaging_product": "whatsapp", "to": destino, "type": "text",
			"text": map[string]string{"body": m.Cuerpo},
		})
	}
	componentes := []any{}
	if m.ImagenEncabezado != "" {
		// Una URL pública va como "link"; cualquier otro valor es el ID de una imagen subida a Meta.
		imagen := map[string]string{"id": m.ImagenEncabezado}
		if strings.HasPrefix(m.ImagenEncabezado, "http") {
			imagen = map[string]string{"link": m.ImagenEncabezado}
		}
		componentes = append(componentes, map[string]any{
			"type":       "header",
			"parameters": []any{map[string]any{"type": "image", "image": imagen}},
		})
	}
	if len(m.Variables) > 0 {
		type param map[string]string
		cuerpo := []param{}
		for nombre, valor := range m.Variables {
			cuerpo = append(cuerpo, param{"type": "text", "parameter_name": nombre, "text": limpiarVariable(valor)})
		}
		componentes = append(componentes, map[string]any{"type": "body", "parameters": cuerpo})
	}
	if m.SufijoBotonURL != "" {
		componentes = append(componentes, map[string]any{
			"type": "button", "sub_type": "url", "index": "0",
			"parameters": []any{map[string]string{"type": "text", "text": m.SufijoBotonURL}},
		})
	}
	for i, payload := range m.Botones {
		componentes = append(componentes, map[string]any{
			"type": "button", "sub_type": "quick_reply", "index": strconv.Itoa(i),
			"parameters": []any{map[string]string{"type": "payload", "payload": payload}},
		})
	}
	idioma := m.Idioma
	if idioma == "" {
		idioma = w.cfg.Idioma
	}
	return json.Marshal(map[string]any{
		"messaging_product": "whatsapp", "to": destino, "type": "template",
		"template": map[string]any{"name": m.Plantilla, "language": map[string]string{"code": idioma}, "components": componentes},
	})
}

func (w *WhatsApp) Enviar(ctx context.Context, m Mensaje) error {
	if w.cfg.URL == "" || w.cfg.Token == "" {
		return fmt.Errorf("%w: faltan WHATSAPP_API_URL / ACCESS_TOKEN_WHATSAPP", ErrNoConfigurado)
	}
	destino := TelefonoInternacional(m.Destino)
	if len(destino) < 10 {
		return ErrTelefonoInvalido
	}

	carga, err := w.cargaMensaje(destino, m)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.cfg.URL, bytes.NewReader(carga))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+w.cfg.Token)
	req.Header.Set("Content-Type", "application/json")

	// El enlace lleva el token del candidato (una credencial): no se escribe en el log.
	log.Printf("[whatsapp] enviando plantilla %q a %s", m.Plantilla, enmascarar(destino))
	inicio := time.Now()
	resp, err := w.cliente.Do(req)
	if err != nil {
		log.Printf("[whatsapp] FALLÓ el envío a %s tras %s: %v", enmascarar(destino), time.Since(inicio).Round(time.Millisecond), err)
		return err
	}
	defer resp.Body.Close()
	cuerpoResp, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode/100 != 2 {
		log.Printf("[whatsapp] FALLÓ el envío a %s (%d): %s", enmascarar(destino), resp.StatusCode, cuerpoParaLog(cuerpoResp))
		return &ErrRespuestaWhatsApp{Codigo: resp.StatusCode}
	}
	log.Printf("[whatsapp] Meta aceptó el mensaje para %s en %s: %s", enmascarar(destino), time.Since(inicio).Round(time.Millisecond), cuerpoParaLog(cuerpoResp))
	return nil
}
