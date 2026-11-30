package servidor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/textproto"
	"sync"
	"time"

	"go-rrhh/almacen"
	"go-rrhh/notificaciones"
)

// colaCorreoBase la implementa almacen.Almacen (almacen/cola_correo_predilabor.go, migración 041).
type colaCorreoBase interface {
	EncolarCorreo(ctx context.Context, postulacionID string) error
	EncolarCorreosFaltantes(ctx context.Context) (int, error)
	ReclamarCorreos(ctx context.Context, limite int) ([]almacen.TrabajoCorreo, error)
	ConfirmarCorreo(ctx context.Context, t almacen.TrabajoCorreo) error
	ReprogramarCorreo(ctx context.Context, t almacen.TrabajoCorreo, intentos int, proximo time.Time, motivo string) error
	FallarCorreo(ctx context.Context, t almacen.TrabajoCorreo, intentos int, motivo string) error
	MarcarCorreoEnviado(ctx context.Context, postulacionID string) error
	EstadoDelCorreo(ctx context.Context, postulacionID string) (almacen.EstadoCorreo, error)
	ReintentarCorreo(ctx context.Context, postulacionID string) (bool, error)
}

const (
	// maxBytesAdjuntosCorreo es el total de adjuntos por correo: en base64 crecen un tercio y los servidores limitan el tamaño.
	maxBytesAdjuntosCorreo = 15 << 20
	// esperaPDFPsico y maxEsperaPDFPsico: cada cuánto se revisa si ya está el PDF y hasta cuándo, sin gastar intentos.
	esperaPDFPsico    = time.Hour
	maxEsperaPDFPsico = 7 * 24 * time.Hour
	// plazoEnvioAdjunto es holgado: cortar un envío que sigue en curso haría que el reintento lo duplique.
	plazoEnvioAdjunto = 5 * time.Minute
	// loteCorreo por plazoEnvioAdjunto debe quedar bajo los 30 min tras los que un 'enviando' se reclama otra vez.
	loteCorreo = 3
)

var (
	errSinPDFPsico    = errors.New("la prueba psicosensométrica aún no tiene PDF")
	errPDFPsicoGrande = errors.New("el PDF psicosensométrico supera los 15 MB que admite el correo")
	avisoColaCorreo   sync.Once
)

// pdfPsicosensometrico trae el PDF de la prueba: el cargado en S3 o, si se registró en SIMA, el informe ya traído.
// No entra a SIMA a buscarlo.
func (c *ControladorRRHH) pdfPsicosensometrico(ctx context.Context, postulacionID string) ([]byte, error) {
	if c.psicosensometrica == nil {
		return nil, errors.New("no hay base de datos para leer la prueba psicosensométrica")
	}
	clave, err := c.psicosensometrica.ClavePDFPsicosensometrica(ctx, postulacionID)
	if err != nil {
		return nil, err
	}
	var datos []byte
	if clave != "" {
		if c.nube == nil {
			return nil, fmt.Errorf("%w: el PDF está en S3 y el bucket no está configurado", notificaciones.ErrNoConfigurado)
		}
		f, err := c.nube.Abrir(ctx, clave)
		if err != nil {
			return nil, fmt.Errorf("no se pudo leer el PDF de S3: %w", err)
		}
		defer f.Close()
		if datos, err = io.ReadAll(io.LimitReader(f, maxBytesAdjuntosCorreo+1)); err != nil {
			return nil, fmt.Errorf("no se pudo leer el PDF de S3: %w", err)
		}
	} else if datos, err = c.psicosensometrica.InformePsicosensometrica(ctx, postulacionID); err != nil {
		return nil, err
	}
	switch {
	case len(datos) == 0:
		return nil, errSinPDFPsico
	case len(datos) > maxBytesAdjuntosCorreo:
		return nil, errPDFPsicoGrande
	}
	return datos, nil
}

func adjuntoPsico(cedula string, datos []byte) notificaciones.Adjunto {
	return notificaciones.Adjunto{Nombre: "prueba-psicosensometrica-" + soloDigitos(cedula) + ".pdf", Tipo: "application/pdf", Datos: datos}
}

// enviarCorreoCola arma y envía el correo de una persona. Sin su PDF no sale.
func (c *ControladorRRHH) enviarCorreoCola(ctx context.Context, postulacionID string) error {
	if c.validacion == nil {
		return errors.New("no hay base de datos para leer a la persona")
	}
	p, err := c.validacion.ValidacionDe(ctx, postulacionID)
	if err != nil {
		return err
	}
	if p == nil {
		return errors.New("la persona no está entre las citas confirmadas")
	}
	pdf, err := c.pdfPsicosensometrico(ctx, postulacionID)
	if err != nil {
		return err
	}
	m := c.mensajeAtencion([]filaAtencion{{Cedula: p.Cedula, Nombre: p.Nombre, Cargo: cargoSolicitudAtencion}})
	m.Adjuntos = []notificaciones.Adjunto{adjuntoPsico(p.Cedula, pdf)}
	return c.correoExamenes.Enviar(ctx, m)
}

// categoriaCorreo es lo único que se guarda y se muestra de un fallo; el detalle va solo al log.
func categoriaCorreo(err error) string {
	var respuesta *textproto.Error
	var red net.Error
	switch {
	case errors.Is(err, errPDFPsicoGrande):
		return "pdf_grande"
	case errors.Is(err, notificaciones.ErrNoConfigurado):
		return "no_configurado"
	case errors.As(err, &respuesta):
		return "correo" // el servidor de correo lo rechazó
	case errors.As(err, &red), errors.Is(err, context.DeadlineExceeded):
		return "red"
	}
	return "interno"
}

// encolarCorreoPredilabor deja el correo en la cola. Mejor esfuerzo: nunca falla el guardado del estudio, y el barrido
// recupera lo que no haya entrado.
func (c *ControladorRRHH) encolarCorreoPredilabor(ctx context.Context, postulacionID string) {
	if c.colaCorreo == nil {
		log.Printf("[!] Correo Predilabor sin encolar (postulación %s): la cola necesita la base de datos", postulacionID)
		return
	}
	if err := c.colaCorreo.EncolarCorreo(ctx, postulacionID); err != nil {
		log.Printf("[!] Correo Predilabor sin encolar (postulación %s): %v", postulacionID, err)
	}
}

// trabajadorCorreo envía la cola de uno en uno, a cualquier hora; reloj y envío se inyectan en las pruebas.
type trabajadorCorreo struct {
	cola          colaCorreoBase
	ahora         func() time.Time
	enviar        func(ctx context.Context, postulacionID string) error
	cadaBarrido   time.Duration
	ultimoBarrido time.Time
}

// paso hace una ronda (barrido, reclamo y envío) y devuelve cuánto esperar antes de la siguiente.
func (w *trabajadorCorreo) paso(ctx context.Context) time.Duration {
	if ahora := w.ahora(); ahora.Sub(w.ultimoBarrido) >= w.cadaBarrido {
		w.ultimoBarrido = ahora
		n, err := w.cola.EncolarCorreosFaltantes(ctx)
		if errors.Is(err, almacen.ErrColaCorreoPendiente) {
			avisoColaCorreo.Do(func() {
				log.Printf("[!] NO se está enviando el correo Predilabor automático: %v", err)
			})
			w.ultimoBarrido = time.Time{}
			return 5 * time.Minute
		} else if err != nil {
			log.Printf("[!] Cola del correo Predilabor: no se pudo barrer: %v", err)
		} else if n > 0 {
			log.Printf("[auto] Cola del correo Predilabor: %d personas encoladas por el barrido", n)
		}
	}
	trabajos, err := w.cola.ReclamarCorreos(ctx, loteCorreo)
	if err != nil {
		log.Printf("[!] Cola del correo Predilabor: no se pudo reclamar: %v", err)
		return time.Minute
	}
	for _, t := range trabajos {
		w.procesar(ctx, t)
	}
	if len(trabajos) >= loteCorreo {
		return 0
	}
	return 15 * time.Second
}

func (w *trabajadorCorreo) procesar(ctx context.Context, t almacen.TrabajoCorreo) {
	fin := context.WithoutCancel(ctx) // el resultado de un envío ya intentado siempre se anota
	anotar := func(err error) {
		if err != nil {
			log.Printf("[!] Cola del correo Predilabor: no se pudo anotar el resultado (postulación %s): %v", t.PostulacionID, err)
		}
	}
	if ctx.Err() != nil {
		anotar(w.cola.ReprogramarCorreo(fin, t, t.Intentos, w.ahora(), "")) // apagado: sin gastar un intento
		return
	}
	// El envío en curso no se corta al apagar: cortarlo dejaría sin saber si salió.
	envio, cancelar := context.WithTimeout(fin, plazoEnvioAdjunto)
	defer cancelar()
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("pánico: %v", r)
			}
		}()
		return w.enviar(envio, t.PostulacionID)
	}()
	switch {
	case err == nil:
		for i := 0; i < 3; i++ {
			if err = w.cola.ConfirmarCorreo(fin, t); err == nil {
				log.Printf("[auto] Correo Predilabor enviado (postulación %s)", t.PostulacionID)
				return
			}
		}
		// shortcut: si salió y no se pudo anotar, la fila queda 'enviando' y a los 30 min se reenvía una vez.
		anotar(err)
	case errors.Is(err, errSinPDFPsico):
		if w.ahora().Sub(t.CreadoEn) >= maxEsperaPDFPsico {
			log.Printf("[!] Correo Predilabor sin enviar (postulación %s): 7 días sin PDF psicosensométrico", t.PostulacionID)
			anotar(w.cola.FallarCorreo(fin, t, t.Intentos, "sin_pdf"))
			return
		}
		anotar(w.cola.ReprogramarCorreo(fin, t, t.Intentos, w.ahora().Add(esperaPDFPsico), "esperando_pdf"))
	default:
		intentos, motivo := t.Intentos+1, categoriaCorreo(err)
		log.Printf("[!] Correo Predilabor: falló el envío (postulación %s, intento %d, %s): %v", t.PostulacionID, intentos, motivo, err)
		if errors.Is(err, errPDFPsicoGrande) || intentos >= almacen.MaxIntentosExamenes {
			anotar(w.cola.FallarCorreo(fin, t, intentos, motivo))
			return
		}
		anotar(w.cola.ReprogramarCorreo(fin, t, intentos, w.ahora().Add(esperaExamenes[min(intentos, len(esperaExamenes))-1]), motivo))
	}
}

// IniciarColaCorreoPredilabor arranca el envío automático del correo a Predilabor; se detiene con el servidor.
func (c *ControladorRRHH) IniciarColaCorreoPredilabor() {
	if c.colaCorreo == nil {
		return
	}
	if c.cfg.ExamenesHost == "" || c.cfg.ExamenesDestinatario == "" {
		log.Printf("[auto] Cola del correo Predilabor apagada: falta configurar CORREO_EXAMANES_MEDICOS_SMTP_* (lo encolado se conserva)")
		return
	}
	log.Printf("[auto] Cola del correo Predilabor activa, destino: %s", c.cfg.ExamenesDestinatario)
	w := &trabajadorCorreo{cola: c.colaCorreo, ahora: time.Now, enviar: c.enviarCorreoCola, cadaBarrido: 10 * time.Minute}
	c.refrescos.Add(1) // Detener espera a que termine el envío en curso
	go func() {
		defer c.refrescos.Done()
		bucleCola(c.base, esperarReal, w.paso)
	}()
}

type estadoCorreoJSON struct {
	Estado    string  `json:"estado"`
	Intentos  int     `json:"intentos"`
	EnviadoEn *string `json:"enviado_en"`
	Error     string  `json:"error"`
}

func (c *ControladorRRHH) responderEstadoCorreo(w http.ResponseWriter, r *http.Request, id string) {
	e, err := c.colaCorreo.EstadoDelCorreo(r.Context(), id)
	switch {
	case errors.Is(err, almacen.ErrColaCorreoPendiente), errors.Is(err, almacen.ErrPostulacionNoEncontrada):
		codigo := http.StatusServiceUnavailable
		if errors.Is(err, almacen.ErrPostulacionNoEncontrada) {
			codigo = http.StatusNotFound
		}
		ResponderJSON(w, codigo, map[string]string{"error": err.Error()})
	case err != nil:
		log.Printf("[!] No se pudo leer el estado del correo Predilabor: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible leer el estado del correo"})
	default:
		j := estadoCorreoJSON{Estado: e.Estado, Intentos: e.Intentos, Error: e.Error}
		if e.EnviadoEn != nil {
			t := e.EnviadoEn.UTC().Format(time.RFC3339)
			j.EnviadoEn = &t
		}
		ResponderJSON(w, http.StatusOK, j)
	}
}

// ManejarEstadoCorreoPredilabor dice en qué va el correo automático de la persona.
// GET /api/postulaciones/{id}/correo-predilabor-estado
func (c *ControladorRRHH) ManejarEstadoCorreoPredilabor(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idColaCorreo(w, r)
	if !ok {
		return
	}
	c.responderEstadoCorreo(w, r, id)
}

// ManejarReintentarCorreoPredilabor pasa un envío 'fallido' a 'pendiente' (solo RRHH); 409 si no estaba fallido.
// POST /api/postulaciones/{id}/correo-predilabor-reintentar
func (c *ControladorRRHH) ManejarReintentarCorreoPredilabor(w http.ResponseWriter, r *http.Request) {
	id, ok := c.idColaCorreo(w, r)
	if !ok {
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	if u.Rol != almacen.RolRRHH {
		ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "Solo la cuenta de RRHH puede reintentar el envío"})
		return
	}
	cambio, err := c.colaCorreo.ReintentarCorreo(r.Context(), id)
	if err != nil {
		log.Printf("[!] No se pudo reintentar el correo Predilabor: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "No fue posible reintentar el envío"})
		return
	}
	if !cambio {
		ResponderJSON(w, http.StatusConflict, map[string]string{"error": "Solo se puede reintentar un envío fallido"})
		return
	}
	c.responderEstadoCorreo(w, r, id)
}

func (c *ControladorRRHH) idColaCorreo(w http.ResponseWriter, r *http.Request) (string, bool) {
	if c.colaCorreo == nil {
		ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "La cola del correo se guarda en la base de datos, que no está configurada"})
		return "", false
	}
	return r.PathValue("id"), true
}
