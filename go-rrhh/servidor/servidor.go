package servidor

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go-rrhh/configuracion"
	"go-rrhh/orquestador"
)

// ServidorWeb encapsula el servicio HTTP (solo API REST) de selección de RRHH.
type ServidorWeb struct {
	puerto       int
	controlador  *ControladorRRHH
	servidorHTTP *http.Server
	// frontend es la carpeta con el frontend compilado (pnpm build → frontend/dist). Vacía: solo API.
	frontend string
}

// carpetaFrontend elige el frontend compilado a servir: RRHH_FRONTEND_DIR, o ../frontend/dist si existe
// (el servidor se suele arrancar desde go-rrhh/). Servirlo desde aquí evita el servidor de desarrollo de
// Vite, que pide decenas de módulos por recarga y comparte con ellos las 6 conexiones del navegador.
func carpetaFrontend() string {
	dir := strings.TrimSpace(os.Getenv("RRHH_FRONTEND_DIR"))
	if dir == "" {
		dir = filepath.Join("..", "frontend", "dist")
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		return ""
	}
	return dir
}

// NuevoServidorWeb crea e inicializa el servidor HTTP.
func NuevoServidorWeb(cfg *configuracion.Configuracion, puerto int, modeloIA string) *ServidorWeb {
	if puerto <= 0 {
		puerto = 8080
	}

	repo := NuevoRepositorioDisco(cfg.DirectorioDescargas)
	controlador := NuevoControladorRRHH(cfg, repo, modeloIA)

	return &ServidorWeb{
		puerto:      puerto,
		controlador: controlador,
		frontend:    carpetaFrontend(),
	}
}

// ConPersistencia activa el guardado de los análisis en la base de datos.
func (s *ServidorWeb) ConPersistencia(p orquestador.Persistencia) {
	s.controlador.ConPersistencia(p)
}

// ConBase activa la base de datos para guardar y para leer (reemplaza a los JSON en la API).
func (s *ServidorWeb) ConBase(b Base) {
	s.controlador.ConBase(b)
}

// rutas registra los endpoints. Los patrones con método (Go 1.22+) responden 405 solos y
// permiten parámetros de ruta (/api/vacantes/{slug}).
func (s *ServidorWeb) rutas() http.Handler {
	mux := http.NewServeMux()
	c := s.controlador

	// 1. API REST
	mux.HandleFunc("GET /api/salud", c.ManejarSalud)
	mux.HandleFunc("GET /api/conexiones", c.ManejarConexiones)

	// Inicio de sesión: el resto de /api/ exige la cookie de sesión (ver conSesion).
	mux.HandleFunc("POST /api/auth/login", c.ManejarLogin)
	mux.HandleFunc("POST /api/auth/logout", c.ManejarLogout)
	mux.HandleFunc("GET /api/auth/yo", c.ManejarSesionActual)

	// Endpoints por oferta (id de carpeta)
	mux.HandleFunc("/api/ofertas", c.ManejarOfertas)
	mux.HandleFunc("/api/candidatos", c.ManejarCandidatos)
	mux.HandleFunc("/api/ranking", c.ManejarRanking)
	mux.HandleFunc("/api/evaluar-ia", c.ManejarEvaluarIA)
	mux.HandleFunc("GET /api/evaluar-ia/estado", c.ManejarEstadoEvaluacion)
	mux.HandleFunc("/api/pdf", c.ManejarServirPDF)
	mux.HandleFunc("/api/captura", c.ManejarServirPDF) // capturas de las validaciones; misma validación de ruta
	mux.HandleFunc("/api/candidato/preguntar", c.ManejarPreguntaCandidato)

	// Vacantes de Computrabajo (lo leído en la última ventana programada) cruzadas con lo procesado en local
	mux.HandleFunc("GET /api/computrabajo/vacantes", c.ManejarVacantesComputrabajo)
	mux.HandleFunc("GET /api/aptos/exportar", c.ManejarExportarAptos)
	mux.HandleFunc("GET /api/candidatos/exportar", c.ManejarExportarCandidato)

	// Análisis en vivo de una vacante (Server-Sent Events) y sus jobs
	mux.HandleFunc("GET /api/computrabajo/vacantes/{id}/analizar", c.ManejarAnalizarVacante)
	mux.HandleFunc("GET /api/computrabajo/vacantes/{id}/candidatos", c.ManejarCandidatosGuardadosVacante)
	// Contacto del candidato (solo personas de prueba): detectar en la hoja de vida y pedirle sus datos por correo
	mux.HandleFunc("GET /api/computrabajo/vacantes/{id}/candidatos/{candidato}/contacto", c.ManejarContactoCandidato)
	mux.HandleFunc("POST /api/computrabajo/vacantes/{id}/candidatos/{candidato}/solicitar-datos", c.ManejarSolicitarDatosFaltantes)
	// Datos faltantes: página pública del candidato (se entra con un token de un solo uso, no con
	// datos en la URL) y herramientas del reclutador.
	mux.HandleFunc("POST /api/hojas-de-vida", c.ManejarCargarHojasVida)
	mux.HandleFunc("GET /api/validar-datos/{token}", c.ManejarVerSolicitudDatos)
	mux.HandleFunc("POST /api/validar-datos/{token}", c.ManejarEnviarDatosSolicitud)
	mux.HandleFunc("GET /api/postulaciones/{id}/historial", c.ManejarHistorialPostulacion)
	mux.HandleFunc("POST /api/postulaciones/{id}/solicitar-datos", c.ManejarSolicitarDatosPostulacion)
	mux.HandleFunc("GET /api/cambios", c.ManejarCambios)
	mux.HandleFunc("GET /api/prueba-conocimiento", c.ManejarPruebaConocimiento)
	mux.HandleFunc("POST /api/prueba-conocimiento", c.ManejarPruebaConocimiento)
	mux.HandleFunc("GET /api/prueba-conocimiento/resultados", c.ManejarResultadosPruebas)
	mux.HandleFunc("GET /api/pruebas-conduccion", c.ManejarPruebasConduccion)
	mux.HandleFunc("POST /api/pruebas-conduccion", c.ManejarPruebasConduccion)
	mux.HandleFunc("GET /api/pruebas-psicosensometricas", c.ManejarPsicosensometricasDelDia)
	mux.HandleFunc("POST /api/postulaciones/{id}/psicosensometrica", c.ManejarRealizarPsicosensometrica)
	mux.HandleFunc("GET /api/postulaciones/{id}/psicosensometrica/captura", c.ManejarCapturaPsicosensometrica)
	mux.HandleFunc("POST /api/postulaciones/{id}/psicosensometrica/informe", c.ManejarTraerInformePsicosensometrica)
	mux.HandleFunc("GET /api/postulaciones/{id}/psicosensometrica/informe", c.ManejarInformePsicosensometrica)
	mux.HandleFunc("POST /api/postulaciones/{id}/psicosensometrica/pdf", c.ManejarCargarPDFPsicosensometrica)
	mux.HandleFunc("GET /api/postulaciones/{id}/psicosensometrica/pdf", c.ManejarPDFPsicosensometrica)
	mux.HandleFunc("GET /api/validacion-personal/semanas/{fecha}", c.ManejarValidacionSemana)
	mux.HandleFunc("GET /api/validacion-personal/conteos", c.ManejarValidacionConteos)
	mux.HandleFunc("POST /api/validacion-personal/solicitar-atencion", c.ManejarSolicitudAtencion)
	mux.HandleFunc("POST /api/validacion-personal/enviar-sies24", c.ManejarSolicitudSIES24)
	mux.HandleFunc("GET /api/validacion-personal/sies24-lote", c.ManejarLoteSIES24Estado)
	mux.HandleFunc("POST /api/validacion-personal/sies24-lote", c.ManejarLoteSIES24Enviar)
	mux.HandleFunc("GET /api/postulaciones/{id}/validacion", c.ManejarValidacionPersona)
	mux.HandleFunc("GET /api/postulaciones/{id}/validacion/{seccion}", c.ManejarValidacionSeccion)
	mux.HandleFunc("GET /api/postulaciones/{id}/fisioterapeuta", c.ManejarValoracionFisioterapeuta)
	mux.HandleFunc("PUT /api/postulaciones/{id}/fisioterapeuta", c.ManejarGuardarValoracionFisioterapeuta)
	mux.HandleFunc("GET /api/postulaciones/{id}/valoracion/{prueba}", c.ManejarValoracionPrueba)
	mux.HandleFunc("PUT /api/postulaciones/{id}/valoracion/{prueba}", c.ManejarGuardarValoracionPrueba)
	mux.HandleFunc("GET /api/postulaciones/{id}/estudio-seguridad", c.ManejarEstudioSeguridad)
	mux.HandleFunc("PUT /api/postulaciones/{id}/estudio-seguridad", c.ManejarGuardarEstudioSeguridad)
	mux.HandleFunc("GET /api/postulaciones/{id}/validacion-sst", c.ManejarValidacionSST)
	mux.HandleFunc("PUT /api/postulaciones/{id}/validacion-sst", c.ManejarGuardarValidacionSST)
	mux.HandleFunc("GET /api/postulaciones/{id}/validacion-sst/pdf", c.ManejarPDFValidacionSST)
	mux.HandleFunc("POST /api/postulaciones/{id}/notificar-examenes", c.ManejarNotificarExamenes)
	mux.HandleFunc("GET /api/postulaciones/{id}/notificacion-examenes-estado", c.ManejarEstadoNotificacionExamenes)
	mux.HandleFunc("POST /api/postulaciones/{id}/notificacion-examenes-reintentar", c.ManejarReintentarNotificacionExamenes)
	mux.HandleFunc("GET /api/postulaciones/{id}/correo-predilabor-estado", c.ManejarEstadoCorreoPredilabor)
	mux.HandleFunc("POST /api/postulaciones/{id}/correo-predilabor-reintentar", c.ManejarReintentarCorreoPredilabor)
	mux.HandleFunc("GET /api/postulaciones/{id}/notificaciones-cola", c.ManejarEstadoNotificacionesCola)
	mux.HandleFunc("POST /api/postulaciones/{id}/notificaciones-cola/{tipo}/reintentar", c.ManejarReintentarNotificacionCola)
	mux.HandleFunc("POST /api/postulaciones/{id}/solicitar-documentos", c.ManejarSolicitarDocumentos)
	mux.HandleFunc("POST /api/postulaciones/{id}/notificar-firma-contrato", c.ManejarNotificarFirmaContrato)
	mux.HandleFunc("POST /api/postulaciones/{id}/documentos-candidato/copiar-historia-laboral", c.ManejarCopiarHistoriaLaboral)
	mux.HandleFunc("GET /api/documentos-candidato/{id}", c.ManejarDocumentosCandidato)
	mux.HandleFunc("POST /api/documentos-candidato/{id}", c.ManejarSubirDocumento)
	mux.HandleFunc("DELETE /api/documentos-candidato/{id}/{documento}", c.ManejarBorrarDocumento)
	mux.HandleFunc("GET /api/postulaciones/{id}/documentos-candidato/{documento}/archivo", c.ManejarArchivoDocumento)
	mux.HandleFunc("GET /api/candidato/datos-seleccion", c.ManejarDatosSeleccion)
	mux.HandleFunc("GET /api/formulario-seleccion", c.ManejarFormularioSeleccion)
	mux.HandleFunc("GET /api/formulario-seleccion/resultados", c.ManejarResultadosFormularioSeleccion)
	mux.HandleFunc("POST /api/formulario-seleccion", c.ManejarFormularioSeleccion)
	mux.HandleFunc("GET "+rutaConsentimiento, c.ManejarConsentimiento)
	mux.HandleFunc("POST "+rutaConsentimiento, c.ManejarConsentimiento)
	mux.HandleFunc("GET "+rutaConsentimiento+"/resultados", c.ManejarResultadosConsentimiento)
	mux.HandleFunc("GET "+rutaConsentimiento+"/{id}/pdf", c.ManejarPDFConsentimiento)
	mux.HandleFunc("GET /api/parametros-aceptacion", c.ManejarParametros)
	mux.HandleFunc("PUT /api/parametros-aceptacion", c.ManejarParametros)
	mux.HandleFunc("GET /api/parametros-aceptacion/versiones", c.ManejarVersionesParametros)
	mux.HandleFunc("GET /api/parametros-aceptacion/versiones/{version}", c.ManejarVersionParametros)
	mux.HandleFunc("GET /api/agenda-citaciones", c.ManejarAgenda)
	mux.HandleFunc("PUT /api/agenda-citaciones/{fecha}", c.ManejarDiaAgenda)
	mux.HandleFunc("GET /api/agenda-contratos", c.ManejarAgendaContratos)
	mux.HandleFunc("PUT /api/agenda-contratos/{fecha}", c.ManejarDiaAgendaContrato)
	mux.HandleFunc("GET /api/citaciones/asistencia", c.ManejarAsistencia)
	mux.HandleFunc("GET /api/citaciones/firma-contrato", c.ManejarCitadosContrato)
	mux.HandleFunc("GET /api/citaciones/asistencia/dia", c.ManejarAsistenciaDia)
	mux.HandleFunc("POST /api/postulaciones/{id}/citar", c.ManejarCitarPostulacion)
	mux.HandleFunc("GET /api/postulaciones/{id}/citacion", c.ManejarEstadoCitacion)
	mux.HandleFunc("GET /api/postulaciones/{id}/conversacion", c.ManejarConversacion)
	mux.HandleFunc("GET /api/whatsapp/webhook", c.ManejarWebhookWhatsApp)
	mux.HandleFunc("POST /api/whatsapp/webhook", c.ManejarWebhookWhatsApp)
	mux.HandleFunc("POST /api/descartados/reanalizar", c.ManejarReanalizarDescartados)
	mux.HandleFunc("GET /api/descartados/reanalisis", c.ManejarColaReanalisis)
	mux.HandleFunc("GET /api/postulaciones/{id}/solicitud", c.ManejarEstadoSolicitud)
	mux.HandleFunc("GET /api/jobs", c.ManejarListaJobs)
	mux.HandleFunc("GET /api/jobs/{id}", c.ManejarJob)
	mux.HandleFunc("GET /api/jobs/{id}/eventos", c.ManejarEventosJob)
	mux.HandleFunc("DELETE /api/jobs/{id}", c.ManejarCancelarJob)

	// Endpoints por vacante (slug, p. ej. operador-buses-alimentadores-metro-medellin)
	mux.HandleFunc("GET /api/vacantes", c.ManejarVacantes)
	mux.HandleFunc("GET /api/vacantes/{slug}", c.ManejarVacante)
	mux.HandleFunc("GET /api/vacantes/{slug}/candidatos", c.ManejarVacanteCandidatos)
	mux.HandleFunc("GET /api/vacantes/{slug}/candidatos/{candidato}", c.ManejarVacanteCandidato)
	mux.HandleFunc("GET /api/vacantes/{slug}/ranking", c.ManejarVacanteRanking)

	// Endpoints HTTP y SSE de la API v2 (arquitectura SOLID)
	v2 := c.v2()
	mux.HandleFunc("GET /api/v2/vacantes", v2.ManejarCatalogoVacantes)
	mux.HandleFunc("GET /api/v2/grupos/{slug}/resumen", v2.ManejarResumenGrupo)
	mux.HandleFunc("GET /api/v2/grupos/{slug}/kpis", v2.ManejarResumenGrupo)
	mux.HandleFunc("GET /api/v2/grupos/{slug}/candidatos", v2.ManejarCandidatosGrupo)
	mux.HandleFunc("GET /api/v2/vacantes/{id}/candidatos", v2.ManejarCandidatosVacante)
	mux.HandleFunc("GET /api/v2/candidatos", v2.ManejarCandidatosTransversales)
	mux.HandleFunc("PUT /api/personas/{id}/visto", c.ManejarMarcarVisto)
	mux.HandleFunc("DELETE /api/personas/{id}/visto", c.ManejarMarcarVisto)
	mux.HandleFunc("GET /api/v2/postulaciones/{id}", v2.ManejarPostulacionPorID)
	mux.HandleFunc("POST /api/v2/computrabajo/sincronizar", v2.ManejarSincronizarComputrabajo)
	mux.HandleFunc("GET /api/v2/computrabajo/sincronizacion/estado", v2.ManejarEstadoSincronizacion)
	mux.HandleFunc("GET /api/v2/computrabajo/corridas", c.ManejarCorridasProgramadas)
	mux.HandleFunc("GET /api/v2/computrabajo/cuentas", c.ManejarCuentasComputrabajo)
	mux.HandleFunc("POST /api/v2/computrabajo/cuentas/{cuenta}/habilitar", c.ManejarHabilitarCuentaComputrabajo)
	mux.HandleFunc("GET /api/v2/computrabajo/diagnostico", c.ManejarDiagnosticoComputrabajo)
	mux.HandleFunc("POST /api/v2/vacantes/{id}/analisis", v2.ManejarIniciarAnalisisVacante)
	mux.HandleFunc("POST /api/v2/grupos/{slug}/analisis", v2.ManejarIniciarAnalisisGrupo)
	mux.HandleFunc("GET /api/v2/jobs", v2.ManejarListarJobs)
	mux.HandleFunc("GET /api/v2/jobs/{id}", v2.ManejarObtenerJob)
	mux.HandleFunc("DELETE /api/v2/jobs/{id}", v2.ManejarCancelarJob)
	mux.HandleFunc("GET /api/v2/jobs/{id}/eventos", v2.ManejarEventosJob)
	mux.HandleFunc("GET /api/v2/cambios", c.ManejarCambios)

	// 2. Sin frontend: índice de la API en la raíz. Con frontend: la aplicación (rutas del SPA incluidas).
	// Una ruta desconocida de /api/ siempre responde 404 en JSON.
	noEncontrada := func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v2/") {
			responderErrorV2(w, http.StatusNotFound, "NO_ENCONTRADO", "ruta no encontrada", nil)
			return
		}
		ResponderJSON(w, http.StatusNotFound, map[string]string{"error": "ruta no encontrada"})
	}
	if s.frontend == "" {
		mux.HandleFunc("GET /{$}", c.ManejarIndice)
		mux.HandleFunc("/", noEncontrada)
	} else {
		app := servirFrontend(s.frontend)
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
				noEncontrada(w, r)
				return
			}
			app.ServeHTTP(w, r)
		})
	}

	return cadenaMiddleware(c.conSesion(mux))
}

// servirFrontend entrega los archivos del frontend compilado; cualquier ruta que no sea un archivo
// devuelve index.html (el SPA resuelve sus rutas). Los archivos de assets/ llevan hash en el nombre y se
// guardan en caché para siempre; index.html se revalida siempre para tomar cada versión nueva.
func servirFrontend(dir string) http.Handler {
	archivos := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limpia := path.Clean("/" + r.URL.Path)
		if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(limpia))); err != nil || info.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		if strings.HasPrefix(limpia, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		archivos.ServeHTTP(w, r)
	})
}

// Iniciar arranca el servidor HTTP y escucha conexiones entrantes.
func (s *ServidorWeb) Iniciar(ctx context.Context) error {
	s.servidorHTTP = &http.Server{
		Addr:    fmt.Sprintf(":%d", s.puerto),
		Handler: s.rutas(),
		// Plazos acotados contra clientes lentos. Los handlers que necesitan más (evaluación con IA,
		// pregunta a la IA, descarga de archivos) amplían su propio plazo con ResponseController.
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}

	// Manejo de apagado elegante (graceful shutdown)
	go func() {
		<-ctx.Done()
		s.controlador.Detener() // cancela evaluaciones de IA en segundo plano
		ctxApagado, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.servidorHTTP.Shutdown(ctxApagado)
	}()

	log.SetFlags(log.Ldate | log.Ltime)
	s.controlador.PrecalentarSiConfigurado() // con ventanas estrictas no abre Chrome
	s.controlador.IniciarAutomatico()        // correo 24/7
	s.controlador.IniciarPlanificadorVentanas()
	s.controlador.IniciarEnvioSIES24()
	s.controlador.IniciarColaExamenes()
	s.controlador.IniciarColaNotificaciones()
	s.controlador.IniciarColaCorreoPredilabor()
	fmt.Println("=================================================================")
	fmt.Printf("[★] SERVIDOR WEB RRHH INICIADO EXITOSAMENTE\n")
	esquema := "http"
	if os.Getenv("RRHH_TLS_CERT") != "" && os.Getenv("RRHH_TLS_KEY") != "" {
		esquema = "https (HTTP/2)"
	}
	if s.frontend != "" {
		fmt.Printf("[*] Aplicación y API en: %s://localhost:%d (frontend: %s)\n", esquema, s.puerto, s.frontend)
	} else {
		fmt.Printf("[*] API disponible en: %s://localhost:%d (índice en /; para servir la aplicación: pnpm build en frontend/)\n", esquema, s.puerto)
	}
	if s.controlador.sesiones == nil {
		fmt.Println("[!] SIN base de datos: no hay inicio de sesión y la API queda ABIERTA (configure RRHH_MYSQL_*)")
	}
	fmt.Printf("[*] CORS: %s (RRHH_CORS_ORIGINS para cambiarlos)\n", descripcionCORS())
	fmt.Printf("[*] Para detener el servidor presiona Ctrl + C\n")
	fmt.Println("=================================================================")

	// Con certificado se sirve por HTTPS, y entonces el navegador usa HTTP/2: todas las peticiones y
	// los streams en vivo viajan por una sola conexión, sin el límite de 6 por servidor de HTTP/1.1.
	cert, clave := os.Getenv("RRHH_TLS_CERT"), os.Getenv("RRHH_TLS_KEY")
	var err error
	if cert != "" && clave != "" {
		err = s.servidorHTTP.ListenAndServeTLS(cert, clave)
	} else {
		err = s.servidorHTTP.ListenAndServe()
	}
	if err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("error en servidor HTTP: %w", err)
	}

	return nil
}
