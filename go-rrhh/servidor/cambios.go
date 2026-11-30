package servidor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const bufferSuscriptorCambios = 256

// difusor avisa a las pantallas abiertas cuando cambia el estado en segundo plano.
type difusor struct {
	mu   sync.Mutex
	subs map[*suscriptorCambios]struct{}
}

type suscriptorCambios struct {
	ch         chan aviso
	desbordado atomic.Bool
}

type aviso struct{ evento, datos string }

func nuevoDifusor() *difusor {
	return &difusor{subs: map[*suscriptorCambios]struct{}{}}
}

func (d *difusor) suscribirConResync() (*suscriptorCambios, func()) {
	sub := &suscriptorCambios{ch: make(chan aviso, bufferSuscriptorCambios)}
	d.mu.Lock()
	d.subs[sub] = struct{}{}
	d.mu.Unlock()
	return sub, func() {
		d.mu.Lock()
		delete(d.subs, sub)
		d.mu.Unlock()
	}
}

func (d *difusor) suscribir() (<-chan aviso, func()) {
	sub, salir := d.suscribirConResync()
	return sub.ch, salir
}

// Publicar implementa BusEventos emitiendo un aviso de cambio tipado.
func (d *difusor) Publicar(tipo string) {
	d.publicar(tipo)
}

// Emitir implementa BusEventos enviando un evento SSE con su carga JSON.
func (d *difusor) Emitir(evento string, datos any) {
	d.emitir(evento, datos)
}

func (d *difusor) publicar(tipo string) {
	d.emitir("cambio", map[string]string{"tipo": tipo})
}

// emitir nunca bloquea: si un suscriptor lento desborda el buffer de 256 avisos, se marca desbordado
// para emitir resync_requerido al liberarse espacio.
func (d *difusor) emitir(evento string, datos any) {
	if d == nil {
		return
	}
	cuerpo, err := json.Marshal(datos)
	if err != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for sub := range d.subs {
		select {
		case sub.ch <- aviso{evento, string(cuerpo)}:
		default:
			sub.desbordado.Store(true)
		}
	}
}

// reporteroReanudacion lleva el avance de una reanudación (etapa por etapa) a las pantallas abiertas.
type reporteroReanudacion struct {
	d             *difusor
	postulacionID string
}

func (r reporteroReanudacion) Emitir(tipo string, datos any) {
	if tipo != "candidato.etapa" && tipo != "candidato.completo" {
		return
	}
	cuerpo, err := json.Marshal(datos)
	if err != nil {
		return
	}
	var mapa map[string]any
	if json.Unmarshal(cuerpo, &mapa) != nil {
		return
	}
	mapa["postulacion_id"] = r.postulacionID
	r.d.emitir(tipo, mapa)
}

// ManejarCambios transmite como SSE los avisos globales (/api/cambios y /api/v2/cambios).
func (c *ControladorRRHH) ManejarCambios(w http.ResponseWriter, r *http.Request) {
	if c.cambios == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Avisos no disponibles"})
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	cab := w.Header()
	cab.Set("Content-Type", "text/event-stream; charset=utf-8")
	cab.Set("Cache-Control", "no-cache, no-transform")
	cab.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, "retry: 3000\n\n"); err != nil || rc.Flush() != nil {
		return
	}

	sub, desuscribir := c.cambios.suscribirConResync()
	defer desuscribir()
	ping := time.NewTicker(intervaloPing)
	defer ping.Stop()

	enviarResyncSiDesbordado := func() error {
		if sub.desbordado.Swap(false) {
			if _, err := fmt.Fprint(w, "event: resync_requerido\ndata: {\"motivo\":\"buffer_lleno\"}\n\n"); err != nil {
				return err
			}
			return rc.Flush()
		}
		return nil
	}

	for {
		select {
		case av := <-sub.ch:
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", av.evento, av.datos); err != nil || rc.Flush() != nil {
				return
			}
			if enviarResyncSiDesbordado() != nil {
				return
			}
		case <-ping.C:
			if enviarResyncSiDesbordado() != nil {
				return
			}
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case <-r.Context().Done():
			return
		case <-c.base.Done():
			return
		}
	}
}
