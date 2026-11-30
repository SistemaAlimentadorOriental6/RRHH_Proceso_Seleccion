package notificaciones

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Definicion es una plantilla tal como está aprobada en Meta: su cuerpo con las variables como {{nombre}}, sus
// botones de respuesta rápida y, si tiene, su encabezado y pie.
type Definicion struct {
	Cuerpo     string
	Encabezado string
	Pie        string
	Botones    []string
}

// PlantillasMeta lee las definiciones de las plantillas desde la API de Meta (WABA). Guarda cada una un rato
// en memoria para no consultar en cada mensaje.
type PlantillasMeta struct {
	token, waba, base string
	cliente           *http.Client
	mu                sync.Mutex
	cache             map[string]entradaCache
}

type entradaCache struct {
	def    Definicion
	expira time.Time
}

// ttlPlantillas es cuánto se reutiliza una definición antes de volver a preguntarla a Meta.
const ttlPlantillas = 10 * time.Minute

// NuevoPlantillasMeta arma el lector. base es la raíz de la API (sin barra final); vacía usa la de Meta.
func NuevoPlantillasMeta(token, waba, base string) *PlantillasMeta {
	if base == "" {
		base = "https://graph.facebook.com/v23.0"
	}
	return &PlantillasMeta{token: token, waba: waba, base: base, cliente: &http.Client{Timeout: 20 * time.Second}, cache: map[string]entradaCache{}}
}

// Definicion devuelve la plantilla aprobada con ese nombre e idioma.
func (p *PlantillasMeta) Definicion(ctx context.Context, nombre, idioma string) (Definicion, error) {
	if p.token == "" || p.waba == "" {
		return Definicion{}, fmt.Errorf("%w: faltan ACCESS_TOKEN_WHATSAPP o WHATSAPP_BUSINESS_ACCOUNT_ID", ErrNoConfigurado)
	}
	clave := nombre + "|" + idioma
	p.mu.Lock()
	if e, ok := p.cache[clave]; ok && time.Now().Before(e.expira) {
		p.mu.Unlock()
		return e.def, nil
	}
	p.mu.Unlock()

	def, err := p.consultar(ctx, nombre, idioma)
	if err != nil {
		return Definicion{}, err
	}
	p.mu.Lock()
	p.cache[clave] = entradaCache{def: def, expira: time.Now().Add(ttlPlantillas)}
	p.mu.Unlock()
	return def, nil
}

func (p *PlantillasMeta) consultar(ctx context.Context, nombre, idioma string) (Definicion, error) {
	consulta := url.Values{}
	consulta.Set("name", nombre)
	consulta.Set("fields", "name,language,components")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+"/"+p.waba+"/message_templates?"+consulta.Encode(), nil)
	if err != nil {
		return Definicion{}, err
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	resp, err := p.cliente.Do(req)
	if err != nil {
		return Definicion{}, fmt.Errorf("Meta no respondió al pedir la plantilla: %w", err)
	}
	defer resp.Body.Close()
	cuerpo, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode/100 != 2 {
		return Definicion{}, fmt.Errorf("Meta respondió %d al pedir la plantilla", resp.StatusCode)
	}

	var r struct {
		Data []struct {
			Name       string `json:"name"`
			Language   string `json:"language"`
			Components []struct {
				Type    string `json:"type"`
				Text    string `json:"text"`
				Buttons []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"buttons"`
			} `json:"components"`
		} `json:"data"`
	}
	if err := json.Unmarshal(cuerpo, &r); err != nil {
		return Definicion{}, fmt.Errorf("respuesta de Meta ilegible: %w", err)
	}
	for _, t := range r.Data {
		if t.Name != nombre || t.Language != idioma {
			continue
		}
		var def Definicion
		for _, c := range t.Components {
			switch strings.ToUpper(c.Type) {
			case "BODY":
				def.Cuerpo = c.Text
			case "HEADER":
				def.Encabezado = c.Text
			case "FOOTER":
				def.Pie = c.Text
			case "BUTTONS":
				for _, b := range c.Buttons {
					def.Botones = append(def.Botones, b.Text)
				}
			}
		}
		return def, nil
	}
	return Definicion{}, fmt.Errorf("Meta no tiene la plantilla %q en %q", nombre, idioma)
}

// Render pone los valores en las variables del cuerpo y arma el texto que ve la persona, con encabezado, pie
// y botones como los define Meta.
func (d Definicion) Render(valores map[string]string) string {
	partes := []string{}
	if d.Encabezado != "" {
		partes = append(partes, d.Encabezado)
	}
	cuerpo := d.Cuerpo
	for nombre, valor := range valores {
		cuerpo = strings.ReplaceAll(cuerpo, "{{"+nombre+"}}", valor)
	}
	partes = append(partes, cuerpo)
	if d.Pie != "" {
		partes = append(partes, d.Pie)
	}
	texto := strings.Join(partes, "\n\n")
	if len(d.Botones) > 0 {
		texto += "\n\nBotones: " + strings.Join(d.Botones, " · ")
	}
	return texto
}
