package agentes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-rrhh/configuracion"
)

func agenteOllama(t *testing.T, url string) *AgenteIA {
	t.Helper()
	cfg := &configuracion.Configuracion{ProveedorIA: "ollama", OllamaURL: url, OllamaContexto: 16384}
	return NuevoAgenteIA(cfg, "gemma2:2b")
}

func TestOllamaEnviaElPromptYLeeLaRespuesta(t *testing.T) {
	var recibido map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			t.Errorf("ruta %s, quiero /api/generate", r.URL.Path)
		}
		cuerpo, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(cuerpo, &recibido)
		_, _ = w.Write([]byte(`{"model":"gemma2:2b","response":"  {\"score_total\": 80}  ","done":true,"done_reason":"stop"}`))
	}))
	defer srv.Close()

	a := agenteOllama(t, srv.URL)
	if !a.Disponible() {
		t.Fatal("con OLLAMA_URL el motor debe estar disponible, sin APIKEY_IA")
	}
	texto, err := a.generar(context.Background(), "califica", true, 512)
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if texto != `{"score_total": 80}` {
		t.Errorf("respuesta %q, quiero el JSON sin espacios sobrantes", texto)
	}
	if recibido["model"] != "gemma2:2b" || recibido["prompt"] != "califica" || recibido["stream"] != false || recibido["format"] != "json" {
		t.Errorf("cuerpo enviado incorrecto: %v", recibido)
	}
	opciones, _ := recibido["options"].(map[string]any)
	if opciones["num_ctx"] != float64(16384) {
		t.Errorf("num_ctx = %v, quiero 16384", opciones["num_ctx"])
	}
}

func TestOllamaRecuperaRepeticion(t *testing.T) {
	llamadas := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadas++
		if llamadas == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":"prediction aborted, token repeat limit reached"}`)
			return
		}
		var peticion struct {
			Options map[string]float64
		}
		if err := json.NewDecoder(r.Body).Decode(&peticion); err != nil || peticion.Options["seed"] == 7 || peticion.Options["repeat_penalty"] <= 1 {
			t.Errorf("reintento sin ajuste de generación: %v, %v", peticion, err)
		}
		fmt.Fprint(w, `{"response":"recuperado"}`)
	}))
	defer srv.Close()
	texto, err := agenteOllama(t, srv.URL).generar(context.Background(), "prueba", true, 512)
	if err != nil || llamadas != 2 || texto != "recuperado" {
		t.Fatalf("llamadas=%d, texto=%q, err=%v", llamadas, texto, err)
	}
}

func TestOllamaRechazaArchivos(t *testing.T) {
	llamadas := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { llamadas++ }))
	defer srv.Close()

	a := agenteOllama(t, srv.URL)
	partes := []any{map[string]any{"inlineData": map[string]string{"mimeType": "application/pdf", "data": "AAAA"}}}
	if _, err := a.generarPartes(context.Background(), partes, false, 512); err == nil || !strings.Contains(err.Error(), "solo lee texto") {
		t.Fatalf("un archivo debe rechazarse con un error claro, salió: %v", err)
	}
	if llamadas != 0 {
		t.Errorf("no debió llamar al modelo con un archivo (llamadas: %d)", llamadas)
	}
}

func TestOllamaRespuestaVaciaYErrorDeServidor(t *testing.T) {
	respuesta := `{"response":"","done_reason":"length"}`
	codigo := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(codigo)
		_, _ = w.Write([]byte(respuesta))
	}))
	defer srv.Close()
	a := agenteOllama(t, srv.URL)

	if _, err := a.generar(context.Background(), "x", false, 512); err == nil || !strings.Contains(err.Error(), "vacía") {
		t.Errorf("respuesta vacía: salió %v", err)
	}

	respuesta, codigo = `oops`, http.StatusInternalServerError
	if _, err := a.generar(context.Background(), "x", false, 512); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("error 500: salió %v", err)
	}
}

func TestSinOllamaNiGeminiNoHayMotor(t *testing.T) {
	cfg := &configuracion.Configuracion{ProveedorIA: "ollama"}
	if NuevoAgenteIA(cfg, "").Disponible() {
		t.Error("ollama sin OLLAMA_URL no debe estar disponible")
	}
	cfg = &configuracion.Configuracion{ProveedorIA: "vertex", APIKeyIA: "AQ.x", OllamaURL: "http://x"}
	if !NuevoAgenteIA(cfg, "").Disponible() {
		t.Error("con Gemini configurado debe seguir disponible aunque haya OLLAMA_URL")
	}
}

func TestOllamaModeloRapidoSinPensar(t *testing.T) {
	var recibido map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cuerpo, _ := io.ReadAll(r.Body)
		recibido = map[string]any{} // Unmarshal sobre un mapa lleno conserva las claves de la petición anterior
		_ = json.Unmarshal(cuerpo, &recibido)
		_, _ = w.Write([]byte(`{"response":"{\"genero\":\"Hombre\"}","done_reason":"stop"}`))
	}))
	defer srv.Close()
	cfg := &configuracion.Configuracion{ProveedorIA: "ollama", OllamaURL: srv.URL, OllamaContexto: 8192, ModeloRapidoIA: "deepseek-r1:1.5b"}
	a := NuevoAgenteIA(cfg, "gemma2:2b")

	if _, err := a.generarRapido(context.Background(), "nombre: Jhon", true, 200); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if recibido["model"] != "deepseek-r1:1.5b" || recibido["think"] != false {
		t.Errorf("el rápido debe usar deepseek sin pensar: %v", recibido)
	}

	if _, err := a.generar(context.Background(), "califica", true, 200); err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if recibido["model"] != "gemma2:2b" {
		t.Errorf("el principal debe usar gemma2:2b, usó %v", recibido["model"])
	}
	if _, hay := recibido["think"]; hay {
		t.Errorf("el principal no debe mandar think: %v", recibido)
	}
}

func TestSinModeloRapidoUsaElPrincipal(t *testing.T) {
	cfg := &configuracion.Configuracion{ProveedorIA: "ollama", OllamaURL: "http://x", OllamaContexto: 8192}
	if a := NuevoAgenteIA(cfg, "gemma2:2b"); a.modeloRapido != "gemma2:2b" {
		t.Errorf("sin IA_MODEL_RAPIDO debe usarse el principal, salió %q", a.modeloRapido)
	}
}
