package configuracion

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// VentanasComputrabajo son los horarios del barrido automático en Computrabajo (L-V 08:00, 12:00 y 17:00).
// Si PermiteManual está activo (RRHH_CT_PERMITE_MANUAL, por defecto true), RRHH también puede disparar un
// análisis puntual desde la pantalla cuando lo necesite; el correo y los validadores externos operan 24/7.
type VentanasComputrabajo struct {
	Horarios    []string       // RRHH_VENTANAS_COMPUTRABAJO: "HH:MM" en ZonaHoraria (08:00, 12:00 y 17:00)
	Dias        []time.Weekday // RRHH_VENTANAS_DIAS: 0=domingo..6=sábado (lunes a viernes)
	ZonaHoraria string         // RRHH_ZONA_HORARIA (America/Bogota)
	// TimeoutCorrida (RRHH_CT_TIMEOUT_CORRIDA_MIN, 210 min) es lo maximo que dura una corrida: siempre menos de
	// 4 h, la separación mínima entre ventanas, para que no se solapen.
	TimeoutCorrida time.Duration
	// PermiteManual (RRHH_CT_PERMITE_MANUAL, defecto true) habilita el botón de análisis bajo demanda en la web.
	PermiteManual bool
}

// RangoPausa es una espera aleatoria entre Min y Max.
type RangoPausa struct{ Min, Max time.Duration }

// RitmoComputrabajo son las pausas con que se recorre el portal para no parecer un robot (RRHH_CT_*).
type RitmoComputrabajo struct {
	PausaPagina, PausaFicha, PausaVacante RangoPausa
	// PausaCarga (RRHH_CT_PAUSA_CARGA): entre cargas incrementales ("cargar más") de un mismo listado.
	PausaCarga RangoPausa
	// UmbralConocidos: candidatos ya conocidos seguidos tras los que se deja de paginar una vacante.
	UmbralConocidos int
	// CategoriasCF (RRHH_CT_CATEGORIAS_CF, opcional): categorías "cf" del portal a recorrer; vacía, solo la de la URL guardada (Recibidos); "todas", todas.
	CategoriasCF []string
	// Enfriamiento (RRHH_CT_ENFRIAMIENTO_MIN, 30): tras un captcha o restricción, cuánto queda detenida la cuenta
	// aunque se pida un análisis manual o empiece una ventana.
	Enfriamiento time.Duration
	// PausaCambioCuenta (RRHH_CT_PAUSA_CAMBIO_CUENTA_SEG, 180): espera al pasar de una cuenta a otra seguidas.
	PausaCambioCuenta time.Duration
	// EsperaVerificacion (RRHH_CT_VERIFICACION_ESPERA_MIN, 5): cuánto se espera a que una persona complete la
	// casilla "No soy un robot" en la ventana de Chrome antes de detener la cuenta.
	EsperaVerificacion time.Duration
	// CaptchaAutomatico (RRHH_CT_CAPTCHA_AUTO, true): intenta marcar la casilla de reCAPTCHA y pulsar
	// «Aceptar» sin ayuda humana antes de caer al flujo manual. Si Google muestra el reto de imágenes,
	// se conserva el flujo manual de siempre.
	CaptchaAutomatico bool
	// ReanudacionAutomatica (RRHH_CT_REANUDACION_AUTOMATICA, true): al cumplirse el enfriamiento se relanza solo
	// el análisis del grupo operador-conductor, como máximo ReanudacionMax (RRHH_CT_REANUDACION_MAX, 2) veces
	// seguidas sin éxito; después la cuenta queda en requiere_atencion hasta que alguien pulse Reanudar.
	ReanudacionAutomatica bool
	ReanudacionMax        int
	// AlertaCorreo (RRHH_CT_ALERTA_CORREO, opcional): a quién se le avisa por correo cuando el portal pide
	// verificación o detiene una cuenta.
	AlertaCorreo []string
}

// Configuracion centralizada del sistema de automatizacion RRHH en Go.
type Configuracion struct {
	URLBase             string
	URLLogin            string
	URLOfertas          string
	UsuarioComputrabajo string
	ClaveComputrabajo   string
	// ComputrabajoDesactivado (RRHH_COMPUTRABAJO_ACTIVO=false) deja solo el correo. En negativo para que el valor cero sea "activo".
	ComputrabajoDesactivado bool
	Ventanas                VentanasComputrabajo
	RitmoCT                 RitmoComputrabajo

	URLProcuraduria string
	URLSarlaftONU   string
	URLOfac         string
	URLAdres        string
	URLRuntAPI      string
	URLSimit        string

	DirectorioRaiz        string
	DirectorioDescargas   string
	DirectorioPerfilCP    string
	DirectorioPerfilAdres string
	DirectorioPerfilSima  string

	// SIMA (sima.agxproducts.com): cuenta con la que se registra la prueba psicosensométrica.
	SimaUsuario, SimaClave string

	// RutaLibreOffice es el ejecutable soffice que convierte los formatos Word a PDF (RRHH_SOFFICE). Vacía: se busca
	// en el PATH y en la carpeta habitual de Windows.
	RutaLibreOffice string

	// CarpetaHistoriaLaboral es donde se copian los documentos de cada persona (RRHH_CARPETA_HISTORIA_LABORAL).
	// Vacía: no se copia.
	CarpetaHistoriaLaboral string

	ArchivoSarlaftONU string

	EPSAutorizadas   []string
	OfertasExcluidas []string
	// OfertasIncluidas son las palabras que debe tener el título de una vacante para listarla y
	// analizarla: solo conductor u operador. Las demás ni se cuentan. RRHH_OFERTAS_INCLUIDAS
	// (separadas por coma) la cambia; "todas" quita el filtro.
	OfertasIncluidas []string

	// Correo saliente (SMTP) y plataforma a la que se invita al candidato a completar sus datos.
	SMTPHost, SMTPPuerto, SMTPUsuario, SMTPClave, SMTPRemitente string
	URLPlataformaValidacion                                     string
	// Correo de exámenes médicos: cuenta SMTP propia y destinatario de la solicitud de atención (validación personal).
	ExamenesHost, ExamenesPuerto, ExamenesUsuario, ExamenesClave, ExamenesDestinatario string
	ExamenesCopias                                                                     []string
	// SIES24Destinatario recibe el resultado del estudio de seguridad (CORREO_SIES24_SMTP_RECIPIENT); sale por la cuenta SMTP de exámenes.
	SIES24Destinatario string
	SIES24Copias       []string

	// WhatsApp (API de nube de Meta): URL del número emisor, token y plantilla aprobada.
	WhatsAppURL, WhatsAppToken, WhatsAppPlantilla string

	// Base de datos MySQL/MariaDB. Si MySQLHost está vacío la base queda desactivada y todo sigue
	// guardándose solo en archivos JSON, como antes.
	MySQLHost, MySQLPuerto, MySQLBase, MySQLUsuario, MySQLClave string
	// Claves de privacidad (64 caracteres hexadecimales cada una, distintas entre sí): la primera
	// pseudonimiza cédulas para buscarlas (HMAC-SHA256) y la segunda las cifra (AES-256-GCM).
	ClavePseudonimos, ClaveCifrado string

	// Buzón de correo (IMAP) donde la gente envía su hoja de vida. Es otra cuenta distinta del SMTP
	// de salida. Sin CORREO_USUARIO y CORREO_CLAVE la lectura del buzón queda apagada.
	CorreoHost, CorreoPuerto, CorreoUsuario, CorreoClave string

	// Administremos (servicio web SOAP de SIGMA): de ahí sale la validación de reintegro, que mira si la
	// cédula ya figura como empleado. Sin URL y credenciales la validación se omite.
	AdministremosURL, AdministremosUsuario, AdministremosClave, AdministremosKey, AdministremosToken string
	AdministremosIDEmpresa                                                                           int

	// IA (Gemini): clave y modelo de la calificación de hojas de vida. Sin clave no hay calificación.
	APIKeyIA, ModeloIA string
	// ProveedorIA elige dónde está la clave: "vertex" (Vertex AI, claves AQ.…), "aistudio" (Google AI Studio)
	// o vacío (por defecto): se prueba el más probable según la clave y, si no tiene acceso, el otro.
	// "ollama" usa un modelo local (OLLAMA_URL); no necesita clave.
	ProveedorIA string
	// OllamaURL es la dirección del servidor Ollama, sin / final (p. ej. http://192.168.90.25:11434).
	OllamaURL string
	// OllamaContexto es la ventana de contexto (tokens) que se pide al modelo local (OLLAMA_CONTEXTO).
	OllamaContexto int
	// ModeloRapidoIA es el modelo local para tareas cortas (género por nombre, desempate de interés en conducir):
	// IA_MODEL_RAPIDO, p. ej. deepseek-r1:1.5b. Se llama sin razonamiento. Vacío: se usa el modelo principal.
	ModeloRapidoIA string
	// OllamaTimeoutSeg es cuánto espera cada respuesta del modelo local (OLLAMA_TIMEOUT_SEG). Un modelo en CPU
	// tarda mucho más que la nube.
	OllamaTimeoutSeg int

	// Datos faltantes: cuando no se puede leer la cédula de un candidato se le pide con un enlace
	// de un solo uso (token).
	//   - SolicitudVigenciaDias: cuántos días sirve el enlace (7).
	//   - SolicitudAutomatica: si el sistema envía solo el mensaje al pausar a un candidato. Por
	//     defecto NO: el envío es manual desde la interfaz, para no escribirle a nadie por sorpresa.
	//   - SolicitudSoloPrueba: mientras sea verdadero, los mensajes solo salen hacia las personas de
	//     prueba reconocidas en el código (servidor.esPersonaPrueba).
	//   - EdadMinima: edad mínima para continuar el proceso, validada con la fecha de nacimiento (18).
	//   - PoliticaVersion: identifica la política de datos personales que acepta el candidato.
	SolicitudVigenciaDias  int
	SolicitudAutomatica    bool
	SolicitudSoloPrueba    bool
	EdadMinima             int
	EdadMinimaContratacion int
	EdadMaximaContratacion int
	PoliticaVersion        string

	// Citaciones por WhatsApp (migración 012). Go envía las plantillas y recibe las respuestas de Meta.
	//   - WhatsAppVerifyToken: el que se escribe en Meta al configurar el webhook (GET de verificación).
	//   - WhatsAppAppSecret: secreto de la app de Meta; firma cada aviso del webhook. Sin él no se aceptan respuestas.
	//   - CitacionAutomatica: si el sistema cita solo a quien queda reclutado_p1 con la calificación de la IA.
	//     Por defecto NO. Con RRHH_SOLICITUD_SOLO_PRUEBA activo y sin CitacionDestinoPrueba solo se cita a las
	//     personas de prueba.
	//   - CitacionDestinoPrueba: si se llena, las citaciones van a este número (con indicativo, ej.
	//     573002473899) en vez del de la persona, y se puede citar a cualquiera aunque esté el modo de solo prueba.
	//   - CitacionSalario: texto del salario que lleva la plantilla de invitación.
	WhatsAppVerifyToken, WhatsAppAppSecret string
	// WhatsAppBusinessAccountID (WABA) de donde Meta devuelve las definiciones de las plantillas.
	WhatsAppBusinessAccountID string
	// NotificacionExamenesAPersona (NOTIFICACION_EXAMENES_ENVIAR_A_PERSONA=1): la cola automática de exámenes médicos
	// escribe al celular real de la persona. Sin ella (por defecto) todo sale al número de pruebas.
	NotificacionExamenesAPersona bool
	CitacionAutomatica           bool
	CitacionDestinoPrueba        string
	CitacionSalario              string

	// Bucket de S3 donde se guardan los documentos que carga cada persona (AWS_*). Sin los cuatro, se guardan en disco.
	AWSAccessKeyID, AWSSecretAccessKey, AWSRegion, AWSBucket string
	// S3BorrarLocal (S3_BORRAR_LOCAL=1): tras subir un archivo del candidato a S3 y guardar su clave en la base, se borra
	// la copia de descargas/ (que queda como caché y se vuelve a bajar al leerla). Por defecto NO se borra: sin el 1
	// explícito el disco conserva todo, aunque haya bucket.
	S3BorrarLocal bool
}

// entero lee un entero de una variable de entorno; si falta o no está en [min, max] usa porDefecto.
func entero(nombre string, porDefecto, min, max int) int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(nombre)))
	if err != nil || n < min || n > max {
		return porDefecto
	}
	return n
}

// urlPlataforma devuelve la base de los enlaces enviados a candidatos según RRHH_ENTORNO
// ("produccion" o "desarrollo", por defecto desarrollo).
func urlPlataforma() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("RRHH_ENTORNO"))) {
	case "produccion", "producción", "prod":
		return "https://proceso-seleccion.sao6.com.co"
	}
	return "http://localhost:5173"
}

// booleano lee una variable de entorno verdadero/falso; si falta usa porDefecto.
func booleano(nombre string, porDefecto bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(nombre))) {
	case "1", "true", "si", "sí":
		return true
	case "0", "false", "no":
		return false
	}
	return porDefecto
}

// computrabajoDesactivado interpreta RRHH_COMPUTRABAJO_ACTIVO. Sin valor queda activo; un valor que no se
// reconoce lo apaga, para que un error de escritura no termine abriendo el portal.
func computrabajoDesactivado(valor string) bool {
	switch strings.ToLower(strings.TrimSpace(valor)) {
	case "", "1", "true", "si", "sí":
		return false
	case "0", "false", "no":
	default:
		log.Printf("[!] RRHH_COMPUTRABAJO_ACTIVO=%q no se reconoce (use true o false): Computrabajo queda desactivado", valor)
	}
	return true
}

func copiasDesdeEntorno(prefijo string, cantidad int) []string {
	var copias []string
	for i := 1; i <= cantidad; i++ {
		correo := strings.TrimSpace(os.Getenv(prefijo + strconv.Itoa(i)))
		if correo != "" {
			copias = append(copias, correo)
		}
	}
	return copias
}

// lista parte una variable separada por comas y descarta los elementos vacíos.
func lista(valor string) []string {
	var res []string
	for _, p := range strings.Split(valor, ",") {
		if p = strings.TrimSpace(p); p != "" {
			res = append(res, p)
		}
	}
	return res
}

var (
	horariosPorDefecto = []string{"08:00", "12:00", "17:00"}
	diasPorDefecto     = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}
)

// horariosVentanas interpreta RRHH_VENTANAS_COMPUTRABAJO ("HH:MM,HH:MM"). Un valor mal escrito no abre el portal
// a horas no acordadas: se vuelve a los horarios por defecto.
func horariosVentanas(valor string) []string {
	var res []string
	for _, h := range lista(valor) {
		t, err := time.Parse("15:04", h)
		if err != nil {
			log.Printf("[!] RRHH_VENTANAS_COMPUTRABAJO=%q no se reconoce (use HH:MM separadas por coma): se usan %v", valor, horariosPorDefecto)
			return slices.Clone(horariosPorDefecto)
		}
		if h = t.Format("15:04"); !slices.Contains(res, h) {
			res = append(res, h)
		}
	}
	if len(res) == 0 {
		return slices.Clone(horariosPorDefecto)
	}
	slices.Sort(res)
	return res
}

// diasVentanas interpreta RRHH_VENTANAS_DIAS (0=domingo..6=sábado); si no se reconoce, lunes a viernes.
func diasVentanas(valor string) []time.Weekday {
	var res []time.Weekday
	for _, d := range lista(valor) {
		n, err := strconv.Atoi(d)
		if err != nil || n < 0 || n > 6 {
			log.Printf("[!] RRHH_VENTANAS_DIAS=%q no se reconoce (use números de 0=domingo a 6=sábado): se usa lunes a viernes", valor)
			return slices.Clone(diasPorDefecto)
		}
		if !slices.Contains(res, time.Weekday(n)) {
			res = append(res, time.Weekday(n))
		}
	}
	if len(res) == 0 {
		return slices.Clone(diasPorDefecto)
	}
	slices.Sort(res)
	return res
}

// rangoPausa lee un par MIN/MAX en milisegundos; si el maximo queda por debajo del minimo, se iguala a él.
func rangoPausa(prefijo string, minDefecto, maxDefecto int) RangoPausa {
	const tope = 10 * 60 * 1000
	minimo := entero(prefijo+"_MIN_MS", minDefecto, 0, tope)
	maximo := max(entero(prefijo+"_MAX_MS", maxDefecto, 0, tope), minimo)
	return RangoPausa{Min: time.Duration(minimo) * time.Millisecond, Max: time.Duration(maximo) * time.Millisecond}
}

func booleanoDefecto(clave string, defecto bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(clave)))
	switch v {
	case "":
		return defecto
	case "false", "0", "no", "off":
		return false
	case "true", "1", "si", "sí", "on":
		return true
	default:
		return defecto
	}
}

func ventanasComputrabajo() VentanasComputrabajo {
	zona := strings.TrimSpace(os.Getenv("RRHH_ZONA_HORARIA"))
	if zona == "" {
		zona = "America/Bogota"
	}
	return VentanasComputrabajo{
		Horarios:    horariosVentanas(os.Getenv("RRHH_VENTANAS_COMPUTRABAJO")),
		Dias:        diasVentanas(os.Getenv("RRHH_VENTANAS_DIAS")),
		ZonaHoraria: zona,
		// Tope 239: estrictamente menos de 4 h.
		TimeoutCorrida: time.Duration(entero("RRHH_CT_TIMEOUT_CORRIDA_MIN", 210, 1, 239)) * time.Minute,
		PermiteManual:  booleanoDefecto("RRHH_CT_PERMITE_MANUAL", true),
	}
}

func ritmoComputrabajo() RitmoComputrabajo {
	return RitmoComputrabajo{
		PausaPagina:     rangoPausa("RRHH_CT_PAUSA_PAGINA", 2000, 4500),
		PausaFicha:      rangoPausa("RRHH_CT_PAUSA_FICHA", 3000, 6500),
		PausaVacante:    rangoPausa("RRHH_CT_PAUSA_VACANTE", 6000, 12000),
		PausaCarga:      rangoPausa("RRHH_CT_PAUSA_CARGA", 900, 2200),
		UmbralConocidos: entero("RRHH_CT_UMBRAL_CONOCIDOS", 15, 1, 1000),
		CategoriasCF:    lista(os.Getenv("RRHH_CT_CATEGORIAS_CF")),
		// Mínimo 1 min: el enfriamiento no se puede apagar desde el .env.
		Enfriamiento:          time.Duration(entero("RRHH_CT_ENFRIAMIENTO_MIN", 30, 1, 1440)) * time.Minute,
		PausaCambioCuenta:     time.Duration(entero("RRHH_CT_PAUSA_CAMBIO_CUENTA_SEG", 180, 0, 3600)) * time.Second,
		EsperaVerificacion:    time.Duration(entero("RRHH_CT_VERIFICACION_ESPERA_MIN", 5, 1, 60)) * time.Minute,
		CaptchaAutomatico:     booleanoDefecto("RRHH_CT_CAPTCHA_AUTO", false),
		ReanudacionAutomatica: booleanoDefecto("RRHH_CT_REANUDACION_AUTOMATICA", true),
		ReanudacionMax:        entero("RRHH_CT_REANUDACION_MAX", 2, 0, 10),
		AlertaCorreo:          lista(os.Getenv("RRHH_CT_ALERTA_CORREO")),
	}
}

// MySQLActivo indica si hay una base de datos configurada.
func (c *Configuracion) MySQLActivo() bool {
	return strings.TrimSpace(c.MySQLHost) != ""
}

// Cargar inicializa la configuracion leyendo variables de entorno y definiendo rutas.
func Cargar() (*Configuracion, error) {
	// Intentar cargar .env desde el directorio actual o el directorio padre
	_ = godotenv.Load(".env")
	_ = godotenv.Load("../.env")

	dirRaiz, err := os.Getwd()
	if err != nil {
		dirRaiz = "."
	}

	dirDescargas := filepath.Join(dirRaiz, "descargas")
	_ = os.MkdirAll(dirDescargas, 0755)

	urlBase := "https://empresa.co.computrabajo.com"

	cfg := &Configuracion{
		URLBase:             urlBase,
		URLLogin:            urlBase + "/Login",
		URLOfertas:          urlBase + "/Company/Offers",
		UsuarioComputrabajo: os.Getenv("COMPUTRABAJO_USUARIO"),
		ClaveComputrabajo:   os.Getenv("COMPUTRABAJO_CONTRASENA"),

		ComputrabajoDesactivado: computrabajoDesactivado(os.Getenv("RRHH_COMPUTRABAJO_ACTIVO")),
		Ventanas:                ventanasComputrabajo(),
		RitmoCT:                 ritmoComputrabajo(),

		URLProcuraduria: "https://apps.procuraduria.gov.co/webcert/inicio.aspx?tpo=1",
		URLSarlaftONU:   "https://scsanctions.un.org/consolidated-sp/",
		URLOfac:         "https://sanctionssearch.ofac.treas.gov/Default.aspx",
		URLAdres: func() string {
			if u := os.Getenv("URL_ADRES"); strings.TrimSpace(u) != "" {
				return strings.TrimSpace(u)
			}
			return "https://aplicaciones.adres.gov.co/BDUA_Internet/Pages/ConsultarAfiliadoWeb_2.aspx"
		}(),
		URLRuntAPI: "https://runtproapi.runt.gov.co/CYRConsultaCiudadanoMS",
		URLSimit:   "https://www.fcm.org.co/simit/#/estado-cuenta",

		DirectorioRaiz:        dirRaiz,
		DirectorioDescargas:   dirDescargas,
		DirectorioPerfilCP:    filepath.Join(dirRaiz, "perfil_computrabajo"),
		DirectorioPerfilAdres: filepath.Join(dirRaiz, "perfil_adres"),
		DirectorioPerfilSima:  filepath.Join(dirRaiz, "perfil_sima"),
		SimaUsuario:           strings.TrimSpace(os.Getenv("SIMA_USUARIO")),
		SimaClave:             os.Getenv("SIMA_CLAVE"),
		RutaLibreOffice:       strings.TrimSpace(os.Getenv("RRHH_SOFFICE")),

		CarpetaHistoriaLaboral: strings.TrimSpace(os.Getenv("RRHH_CARPETA_HISTORIA_LABORAL")),

		ArchivoSarlaftONU: filepath.Join(dirDescargas, "sarlaft_onu.html"),

		SMTPHost:                strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPuerto:              strings.TrimSpace(os.Getenv("SMTP_PUERTO")),
		SMTPUsuario:             strings.TrimSpace(os.Getenv("SMTP_USUARIO")),
		SMTPClave:               os.Getenv("SMTP_CLAVE"),
		SMTPRemitente:           strings.TrimSpace(os.Getenv("SMTP_REMITENTE")),
		URLPlataformaValidacion: urlPlataforma(),
		ExamenesHost:            strings.TrimSpace(os.Getenv("CORREO_EXAMANES_MEDICOS_SMTP_HOST")),
		ExamenesPuerto:          strings.TrimSpace(os.Getenv("CORREO_EXAMANES_MEDICOS_SMTP_PORT")),
		ExamenesUsuario:         strings.TrimSpace(os.Getenv("CORREO_EXAMANES_MEDICOS_SMTP_USER")),
		ExamenesClave:           os.Getenv("CORREO_EXAMANES_MEDICOS_SMTP_PASSWORD"),
		ExamenesDestinatario:    strings.TrimSpace(os.Getenv("CORREO_EXAMANES_MEDICOS_SMTP_RECIPIENT")),
		ExamenesCopias:          copiasDesdeEntorno("CORREO_EXAMANES_MEDICOS_SMTP_CC_", 4),
		SIES24Destinatario:      strings.TrimSpace(os.Getenv("CORREO_SIES24_SMTP_RECIPIENT")),
		SIES24Copias:            copiasDesdeEntorno("CORREO_SIES24_SMTP_CC_", 1),
		WhatsAppURL:             strings.TrimSpace(os.Getenv("WHATSAPP_API_URL")),
		WhatsAppToken:           strings.TrimSpace(os.Getenv("ACCESS_TOKEN_WHATSAPP")),
		WhatsAppPlantilla: func() string {
			if p := strings.TrimSpace(os.Getenv("WHATSAPP_PLANTILLA")); p != "" {
				return p
			}
			return "plantilla_validar_datos_seleccion_2"
		}(),

		MySQLHost:        strings.TrimSpace(os.Getenv("RRHH_MYSQL_HOST")),
		MySQLPuerto:      strings.TrimSpace(os.Getenv("RRHH_MYSQL_PUERTO")),
		MySQLBase:        strings.TrimSpace(os.Getenv("RRHH_MYSQL_BASE")),
		MySQLUsuario:     strings.TrimSpace(os.Getenv("RRHH_MYSQL_USUARIO")),
		MySQLClave:       os.Getenv("RRHH_MYSQL_CLAVE"),
		ClavePseudonimos: strings.TrimSpace(os.Getenv("RRHH_CLAVE_PSEUDONIMOS")),
		ClaveCifrado:     strings.TrimSpace(os.Getenv("RRHH_CLAVE_CIFRADO")),

		CorreoHost: func() string {
			if h := strings.TrimSpace(os.Getenv("CORREO_IMAP_HOST")); h != "" {
				return h
			}
			return strings.TrimSpace(os.Getenv("SMTP_HOST")) // mismo servidor de correo
		}(),
		CorreoPuerto: func() string {
			if p := strings.TrimSpace(os.Getenv("CORREO_IMAP_PUERTO")); p != "" {
				return p
			}
			return "993"
		}(),
		CorreoUsuario: strings.TrimSpace(os.Getenv("CORREO_USUARIO")),
		CorreoClave:   os.Getenv("CORREO_CLAVE"),

		AdministremosURL:       strings.TrimSpace(os.Getenv("ADMINISTREMOS_URL")),
		AdministremosUsuario:   strings.TrimSpace(os.Getenv("ADMINISTREMOS_USUARIO")),
		AdministremosClave:     os.Getenv("ADMINISTREMOS_CLAVE"),
		AdministremosKey:       os.Getenv("ADMINISTREMOS_KEY"),
		AdministremosToken:     strings.TrimSpace(os.Getenv("ADMINISTREMOS_TOKEN")),
		AdministremosIDEmpresa: entero("ADMINISTREMOS_ID_EMPRESA", 1, 1, 1_000_000),

		APIKeyIA:       strings.TrimSpace(os.Getenv("APIKEY_IA")),
		ProveedorIA:    strings.ToLower(strings.TrimSpace(os.Getenv("IA_PROVEEDOR"))),
		OllamaURL:      strings.TrimRight(strings.TrimSpace(os.Getenv("OLLAMA_URL")), "/"),
		OllamaContexto: entero("OLLAMA_CONTEXTO", 16384, 2048, 131072),
		ModeloRapidoIA: func() string {
			if m := strings.TrimSpace(os.Getenv("IA_MODEL_RAPIDO")); m != "" {
				return m
			}
			if strings.EqualFold(strings.TrimSpace(os.Getenv("IA_PROVEEDOR")), "ollama") {
				return "deepseek-r1:1.5b"
			}
			return ""
		}(),
		OllamaTimeoutSeg: entero("OLLAMA_TIMEOUT_SEG", 900, 30, 3600),
		ModeloIA: func() string {
			if m := strings.TrimSpace(os.Getenv("IA_MODEL")); m != "" {
				return m
			}
			if strings.EqualFold(strings.TrimSpace(os.Getenv("IA_PROVEEDOR")), "ollama") {
				return "gemma2:2b"
			}
			return "gemini-2.5-flash-lite"
		}(),

		SolicitudVigenciaDias: entero("RRHH_SOLICITUD_VIGENCIA_DIAS", 7, 1, 60),
		SolicitudAutomatica:   booleano("RRHH_SOLICITUD_AUTOMATICA", false),
		SolicitudSoloPrueba:   booleano("RRHH_SOLICITUD_SOLO_PRUEBA", true),
		EdadMinima:            entero("RRHH_EDAD_MINIMA", 18, 14, 70),
		// Regla de contratación: mayor de 21 y menor de 50 (22 a 49 años cumplidos).
		EdadMinimaContratacion: entero("RRHH_EDAD_MIN_CONTRATACION", 22, 14, 70),
		EdadMaximaContratacion: entero("RRHH_EDAD_MAX_CONTRATACION", 49, 18, 99),
		PoliticaVersion: func() string {
			if v := strings.TrimSpace(os.Getenv("RRHH_POLITICA_VERSION")); v != "" {
				return v
			}
			return "sao6-politica-datos-v1"
		}(),

		WhatsAppVerifyToken:          strings.TrimSpace(os.Getenv("WHATSAPP_VERIFY_TOKEN")),
		WhatsAppAppSecret:            strings.TrimSpace(os.Getenv("WHATSAPP_APP_SECRET")),
		WhatsAppBusinessAccountID:    strings.TrimSpace(os.Getenv("WHATSAPP_BUSINESS_ACCOUNT_ID")),
		NotificacionExamenesAPersona: strings.TrimSpace(os.Getenv("NOTIFICACION_EXAMENES_ENVIAR_A_PERSONA")) == "1",
		AWSAccessKeyID:               strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		AWSSecretAccessKey:           strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		AWSRegion:                    strings.TrimSpace(os.Getenv("AWS_REGION")),
		AWSBucket:                    strings.TrimSpace(os.Getenv("AWS_BUCKET")),
		S3BorrarLocal:                booleano("S3_BORRAR_LOCAL", false),
		CitacionAutomatica:           booleano("RRHH_CITACION_AUTOMATICA", false),
		CitacionDestinoPrueba:        strings.TrimSpace(os.Getenv("RRHH_CITACION_DESTINO_PRUEBA")),
		CitacionSalario: func() string {
			if s := strings.TrimSpace(os.Getenv("RRHH_CITACION_SALARIO")); s != "" {
				return s
			}
			return "$2.100.000"
		}(),

		EPSAutorizadas: []string{
			"SURA", "SURAMERICANA", "NUEVA", "NUEVA EPS", "SAVIA", "SAVIA SALUD", "SANITAS",
		},
		OfertasIncluidas: ofertasIncluidas(),
		OfertasExcluidas: []string{
			"técnico mecánico", "tecnico mecanico", "vehículos pesados", "vehiculos pesados",
		},
	}

	return cfg, nil
}

// CuentasComputrabajo devuelve una configuración por cuenta de Computrabajo: la principal y las
// extra COMPUTRABAJO_USUARIO_2/CONTRASENA_2, _3… (se corta en la primera que falte). Cada cuenta
// tiene su propio perfil de Chrome (perfil_computrabajo_2…) para que las sesiones no se mezclen.
func (c *Configuracion) CuentasComputrabajo() []*Configuracion {
	cuentas := []*Configuracion{c}
	for n := 2; ; n++ {
		sufijo := "_" + strconv.Itoa(n)
		usuario := strings.TrimSpace(os.Getenv("COMPUTRABAJO_USUARIO" + sufijo))
		clave := os.Getenv("COMPUTRABAJO_CONTRASENA" + sufijo)
		if usuario == "" || strings.TrimSpace(clave) == "" {
			return cuentas
		}
		extra := *c
		extra.UsuarioComputrabajo, extra.ClaveComputrabajo = usuario, clave
		extra.DirectorioPerfilCP = c.DirectorioPerfilCP + sufijo
		cuentas = append(cuentas, &extra)
	}
}

// ofertasIncluidas lee RRHH_OFERTAS_INCLUIDAS; por defecto solo conductor y operador.
func ofertasIncluidas() []string {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("RRHH_OFERTAS_INCLUIDAS")))
	switch v {
	case "":
		return []string{"conductor", "operador"}
	case "todas":
		return nil
	}
	var lista []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			lista = append(lista, p)
		}
	}
	return lista
}

// OfertaIncluida dice si el título de la vacante tiene alguna de las palabras de OfertasIncluidas
// (sin lista, todas entran).
func (c *Configuracion) OfertaIncluida(titulo string) bool {
	if len(c.OfertasIncluidas) == 0 {
		return true
	}
	bajo := strings.ToLower(titulo)
	for _, p := range c.OfertasIncluidas {
		if strings.Contains(bajo, p) {
			return true
		}
	}
	return false
}

// CorreoActivo indica si hay un buzón configurado para leer hojas de vida.
func (c *Configuracion) CorreoActivo() bool {
	return c.CorreoHost != "" && c.CorreoUsuario != "" && c.CorreoClave != ""
}

// AdministremosActivo dice si hay con qué consultar el servicio web de Administremos.
func (c *Configuracion) AdministremosActivo() bool {
	return c.AdministremosURL != "" && c.AdministremosUsuario != "" && c.AdministremosClave != "" &&
		c.AdministremosKey != "" && c.AdministremosToken != ""
}

// ValidarCredenciales verifica que las credenciales obligatorias de Computrabajo existan.
// Con Computrabajo desactivado es siempre falso: así no arranca ningún recorrido ni inicio de sesión.
func (c *Configuracion) ValidarCredenciales() bool {
	if c.ComputrabajoDesactivado {
		return false
	}
	return strings.TrimSpace(c.UsuarioComputrabajo) != "" && strings.TrimSpace(c.ClaveComputrabajo) != ""
}
