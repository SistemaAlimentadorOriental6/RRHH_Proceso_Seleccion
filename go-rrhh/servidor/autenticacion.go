package servidor

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"go-rrhh/almacen"
)

const cookieSesion = "rrhh_sesion"

// sesionesBase es lo que la autenticación necesita de la base de datos.
type sesionesBase interface {
	IniciarSesion(ctx context.Context, correo, clave string) (almacen.Usuario, string, error)
	UsuarioDeSesion(ctx context.Context, token string) (almacen.Usuario, bool, error)
	CerrarSesion(ctx context.Context, token string) error
}

// rutasPublicas son las rutas de /api/ que se atienden sin sesión: el estado del servicio, el
// propio inicio de sesión, la página que abre el candidato con su token de un solo uso y el webhook de Meta
// (sin sesión: cada aviso va firmado por Meta, o trae el token de verificación).
func rutaPublica(ruta string) bool {
	return ruta == "/api/salud" || ruta == "/api/auth/login" || ruta == "/api/auth/logout" || ruta == "/api/auth/yo" ||
		strings.HasPrefix(ruta, "/api/validar-datos/") || strings.HasPrefix(ruta, rutaDocumentosCandidato) || ruta == "/api/whatsapp/webhook"
}

// conSesion exige una sesión válida en toda la API salvo en las rutas públicas. Sin base de datos
// no hay con qué verificar usuarios, así que la API queda abierta como antes (se avisa al arrancar).
func (c *ControladorRRHH) conSesion(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c.sesiones == nil || !strings.HasPrefix(r.URL.Path, "/api/") || rutaPublica(r.URL.Path) {
			siguiente.ServeHTTP(w, r)
			return
		}
		u, ok := c.usuarioDe(r)
		if !ok {
			ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
			return
		}
		// La cuenta de un candidato solo abre sus rutas (rutasDeCandidato); el resto de la API le queda cerrado.
		if u.Rol == almacen.RolCandidato && !rutasDeCandidato[r.URL.Path] {
			ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "esta cuenta no tiene acceso a esta función"})
			return
		}
		_, esArea := seccionesDeArea[u.Rol]
		// Un rol desconocido (o mal escrito en la base) no hereda el acceso de RRHH.
		desconocido := !esArea && u.Rol != almacen.RolRRHH && u.Rol != almacen.RolCandidato
		if desconocido || (esArea && !rutaDeArea(u.Rol, r.Method, r.URL.Path)) {
			ResponderJSON(w, http.StatusForbidden, map[string]string{"error": "esta cuenta no tiene acceso a esta función"})
			return
		}
		// SIES24 y SST solo abren a quien ya completó y aprobó todo el proceso (habilitacion_area.go).
		if areaConFiltro(u.Rol) && !c.exigirProcesoAprobado(w, r, u.Rol) {
			return
		}
		siguiente.ServeHTTP(w, r)
	})
}

// seccionesDeArea son las pruebas de cada persona que abre cada cuenta de área (las de validación personal).
var seccionesDeArea = map[string][]string{
	almacen.RolPESV:           {"conocimiento", "tecnica"},
	almacen.RolFisioterapeuta: {"fisioterapeuta"},
	almacen.RolSIES24:         nil, // su estudio no es una sección de /validacion: se lee y guarda en rutaPropiaDeArea
	almacen.RolSST:            nil, // ídem: su validación va en rutaPropiaDeArea
}

// rutaPropiaDeArea es, por cuenta, el recurso de /api/postulaciones/{id}/... que lee y guarda (GET y PUT) su área.
var rutaPropiaDeArea = map[string]string{
	almacen.RolFisioterapeuta: "fisioterapeuta",
	almacen.RolSIES24:         "estudio-seguridad",
	almacen.RolSST:            "validacion-sst",
}

// rutaDeArea son las únicas rutas de la API que abre una cuenta de área (PESV, fisioterapeuta, SIES24 o SST): el listado de validación
// personal y, de cada persona, su cabecera y las pruebas de su área. Escribe solo el dictamen/valoración de esas pruebas
// y, la cuenta PESV, el formato de la prueba técnica de conducción.
func rutaDeArea(rol, metodo, ruta string) bool {
	secciones := seccionesDeArea[rol]
	if rol == almacen.RolPESV && ruta == "/api/pruebas-conduccion" {
		return metodo == http.MethodGet || metodo == http.MethodPost
	}
	if resto, ok := strings.CutPrefix(ruta, "/api/postulaciones/"); ok {
		p := strings.Split(resto, "/")
		// {id}/valoracion/{prueba} (PESV) y {id}/{recurso propio}: lo que se guarda bajo cada prueba.
		if (len(p) == 3 && p[1] == "valoracion" && rol == almacen.RolPESV && slices.Contains(secciones, p[2])) ||
			(len(p) == 2 && rutaPropiaDeArea[rol] != "" && p[1] == rutaPropiaDeArea[rol]) {
			return metodo == http.MethodGet || metodo == http.MethodPut
		}
		// El PDF de soporte: SST solo lo lee por esta ruta (se carga junto con la validación).
		if len(p) == 3 && rol == almacen.RolSST && p[1] == "validacion-sst" && p[2] == "pdf" {
			return metodo == http.MethodGet
		}
	}
	if metodo != http.MethodGet {
		return false
	}
	// asistencia/dia lista a todos los citados sin filtro: solo la usa PESV (prueba de conducción). La agenda (solo
	// lectura) son los días habilitados, sin datos de personas: el calendario de validación la necesita.
	if (ruta == "/api/citaciones/asistencia/dia" && rol == almacen.RolPESV) ||
		ruta == "/api/agenda-citaciones" ||
		ruta == "/api/validacion-personal/conteos" || strings.HasPrefix(ruta, "/api/validacion-personal/semanas/") {
		return true
	}
	// /api/postulaciones/{id}/validacion[/{sección del área}]
	resto, ok := strings.CutPrefix(ruta, "/api/postulaciones/")
	partes := strings.Split(resto, "/")
	if !ok || len(partes) < 2 || partes[1] != "validacion" {
		return false
	}
	return len(partes) == 2 || (len(partes) == 3 && slices.Contains(secciones, partes[2]))
}

func (c *ControladorRRHH) usuarioDe(r *http.Request) (almacen.Usuario, bool) {
	ck, err := r.Cookie(cookieSesion)
	if err != nil {
		return almacen.Usuario{}, false
	}
	if u, ok := c.sesionesVistas.buscar(ck.Value); ok {
		return u, true
	}
	u, ok, err := c.sesiones.UsuarioDeSesion(r.Context(), ck.Value)
	if err != nil {
		log.Printf("[!] Error validando la sesión: %v", err)
		return almacen.Usuario{}, false
	}
	if ok {
		c.sesionesVistas.guardar(ck.Value, u)
	}
	return u, ok
}

// vigenciaSesionVista es cuánto se confía en una sesión ya validada sin volver a la base. Cerrar sesión
// la borra al instante; vencida o desactivada en otra parte deja de valer como mucho en este tiempo.
const vigenciaSesionVista = 30 * time.Second

// sesionesVistas recuerda por unos segundos las sesiones válidas: cada petición de la API (y las
// pantallas hacen muchas) consultaba la base solo para esto.
type sesionesVistas struct {
	mu     sync.Mutex
	vistas map[string]sesionVista
}

type sesionVista struct {
	u     almacen.Usuario
	hasta time.Time
}

func (s *sesionesVistas) buscar(token string) (almacen.Usuario, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.vistas[token]
	if !ok || time.Now().After(v.hasta) {
		return almacen.Usuario{}, false
	}
	return v.u, true
}

func (s *sesionesVistas) guardar(token string, u almacen.Usuario) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ahora := time.Now()
	if s.vistas == nil || len(s.vistas) > 1000 {
		for k, v := range s.vistas { // no crece sin límite: se barren las vencidas
			if ahora.After(v.hasta) {
				delete(s.vistas, k)
			}
		}
		if s.vistas == nil {
			s.vistas = map[string]sesionVista{}
		}
	}
	s.vistas[token] = sesionVista{u: u, hasta: ahora.Add(vigenciaSesionVista)}
}

func (s *sesionesVistas) olvidar(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.vistas, token)
}

func ponerCookieSesion(w http.ResponseWriter, r *http.Request, token string, duracion time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieSesion,
		Value:    token,
		Path:     "/",
		MaxAge:   int(duracion.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}

func (c *ControladorRRHH) sinAutenticacion(w http.ResponseWriter) bool {
	if c.sesiones != nil {
		return false
	}
	ResponderJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "el inicio de sesión requiere la base de datos configurada (RRHH_MYSQL_*)"})
	return true
}

// ManejarLogin: POST /api/auth/login {correo, contrasena}.
func (c *ControladorRRHH) ManejarLogin(w http.ResponseWriter, r *http.Request) {
	if c.sinAutenticacion(w) {
		return
	}
	if !c.limiteLogin.permitir(ipDe(r)) {
		ResponderJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Demasiados intentos. Espera un minuto."})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var cuerpo struct {
		Correo     string `json:"correo"`
		Contrasena string `json:"contrasena"`
	}
	if err := json.NewDecoder(r.Body).Decode(&cuerpo); err != nil {
		ResponderJSON(w, http.StatusBadRequest, map[string]string{"error": "solicitud inválida"})
		return
	}
	// Un candidato entra solo con su cédula: lo escrito en el campo del correo son puros números.
	if cedula := strings.TrimSpace(cuerpo.Correo); cedula != "" && strings.Trim(cedula, "0123456789") == "" {
		cuerpo.Correo, cuerpo.Contrasena = almacen.CorreoDeCedula(cedula), cedula
	}
	u, token, err := c.sesiones.IniciarSesion(r.Context(), cuerpo.Correo, cuerpo.Contrasena)
	switch {
	case errors.Is(err, almacen.ErrCredenciales):
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "Correo o contraseña incorrectos."})
		return
	case errors.Is(err, almacen.ErrCuentaBloqueada):
		ResponderJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Cuenta bloqueada por intentos fallidos. Intenta de nuevo en 15 minutos."})
		return
	case err != nil:
		log.Printf("[!] Error iniciando sesión: %v", err)
		ResponderJSON(w, http.StatusInternalServerError, map[string]string{"error": "error interno al iniciar sesión"})
		return
	}
	ponerCookieSesion(w, r, token, almacen.DuracionSesion)
	ResponderJSON(w, http.StatusOK, u)
}

// ManejarSesionActual: GET /api/auth/yo devuelve el usuario de la sesión o 401.
func (c *ControladorRRHH) ManejarSesionActual(w http.ResponseWriter, r *http.Request) {
	if c.sinAutenticacion(w) {
		return
	}
	u, ok := c.usuarioDe(r)
	if !ok {
		ResponderJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesión no iniciada o vencida"})
		return
	}
	ResponderJSON(w, http.StatusOK, u)
}

// ManejarLogout: POST /api/auth/logout invalida la sesión y borra la cookie.
func (c *ControladorRRHH) ManejarLogout(w http.ResponseWriter, r *http.Request) {
	if c.sinAutenticacion(w) {
		return
	}
	if ck, err := r.Cookie(cookieSesion); err == nil {
		c.sesionesVistas.olvidar(ck.Value)
		if err := c.sesiones.CerrarSesion(r.Context(), ck.Value); err != nil {
			log.Printf("[!] Error cerrando la sesión: %v", err)
		}
	}
	ponerCookieSesion(w, r, "", -time.Second)
	ResponderJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
