# Documentación Técnica – Backend

Servicio backend para la **automatización del reclutamiento, validación de candidatos y gestión del proceso de selección** (`go-rrhh`). Desarrollado en **Go 1.26**, diseñado bajo **arquitectura modular con principios SOLID** basada en agentes especializados, orquestador concurrente con eventos en tiempo real (**SSE**), API REST (v1 y v2) y persistencia cifrada en **MariaDB/MySQL**.

---

## Índice

1. [Stack y herramientas auxiliares](#1-stack-y-herramientas-auxiliares)
2. [Arquitectura](#2-arquitectura)
3. [Estructura de carpetas](#3-estructura-de-carpetas)
4. [Principios SOLID y diseño modular](#4-principios-solid-y-diseño-modular)
5. [Cómo prende el backend (paso a paso)](#5-cómo-prende-el-backend-paso-a-paso)
6. [Cómo obtiene los candidatos (Computrabajo y Correo)](#6-cómo-obtiene-los-candidatos-computrabajo-y-correo)
7. [Cómo funcionan las consultas a páginas y servicios externos](#7-cómo-funcionan-las-consultas-a-páginas-y-servicios-externos)
8. [Cómo trabaja el motor de análisis (Orquestador)](#8-cómo-trabaja-el-motor-de-análisis-orquestador)
9. [API REST y comunicación en tiempo real (SSE)](#9-api-rest-y-comunicación-en-tiempo-real-sse)
10. [Base de datos, seguridad y migraciones](#10-base-de-datos-seguridad-y-migraciones)
11. [Autenticación y control de acceso](#11-autenticación-y-control-de-acceso)
12. [Variables de entorno](#12-variables-de-entorno)
13. [Comandos útiles](#13-comandos-útiles)
14. [Despliegue y rendimiento](#14-despliegue-y-rendimiento)

---

## 1. Stack y herramientas auxiliares

| Tecnología / Herramienta | Versión / Origen | Uso en el backend |
|---|---|---|
| Go | `1.26.0` | Lenguaje principal, servidor HTTP estándar (`net/http`), concurrencia con goroutines y canales |
| `chromedp` / `cdproto` | `v0.16.0` | Automatización de Google Chrome para consultar portales web (Computrabajo, ADRES, SIMIT, Procuraduría, OFAC, SIMA) y tomar capturas |
| `go-sql-driver/mysql` | `v1.10.1` | Conexión a MariaDB/MySQL con pool de conexiones y transacciones |
| `aws-sdk-go-v2` (S3) | `v1.48.0` | Almacenamiento opcional en la nube (Amazon S3) para documentos PDF de candidatos |
| `go-imap` + `go-message` | `v1.2.1` / `v0.18.2` | Lectura del buzón de correo entrante (IMAP) con hojas de vida |
| `ledongthuc/pdf` + PyMuPDF | Go + Python opcional | Extracción de texto de hojas de vida en PDF (y OCR con Tesseract en escaneos) |
| `google/uuid` | `v1.6.0` | Generación de identificadores **UUID v7** binarios ordenables por fecha |
| `joho/godotenv` | `v1.5.1` | Carga automática del archivo `.env` al arrancar |
| `bin/solve.exe` / `solve-linux` | Binario local en `../bin/` | Microservicio OCR local (puerto `9095`) que resuelve los captchas de 5 caracteres del RUNT |
| LibreOffice (`soffice`) | Opcional en el sistema | Convierte el formato Word de consentimiento informado (`FT-RH-04`) a PDF |
| Ghostscript (`gs` / `gswin64c`) | Opcional en el sistema | Comprime los PDFs pesados (hasta 40 MB) subidos por candidatos antes de guardarlos |

---

## 2. Arquitectura

```mermaid
flowchart TB
    CLI["Arranque: main.go (modo -web o comandos CLI)"] --> CFG["configuracion (carga .env y reglas base)"]
    CLI --> SRV["servidor (HTTP REST + SSE + Frontend dist)"]
    SRV --> MW["Middlewares (Log, Recovery, CORS, Gzip, Sesión)"]
    MW --> CTRL["ControladorRRHH + Servicios v2"]
    CTRL --> ORQ["orquestador (Analizador / MotorOrquestador)"]
    CTRL --> BG["Trabajadores en segundo plano (Automático + Reanudador)"]

    ORQ --> AG["agentes (Computrabajo, Correo, ADRES, RUNT, SIMIT, Procuraduría, SARLAFT, OFAC, Reintegro, IA, Clasificador)"]
    CTRL --> SIMA["agentes/agente_sima (SIMA) + documentos (Word a PDF)"]
    CTRL --> NOTIF["notificaciones (Correo SMTP y WhatsApp Meta)"]

    ORQ --> ALM["almacen (MariaDB/MySQL cifrado)"]
    CTRL --> ALM
    CTRL --> S3["almacenamiento (Amazon S3 o disco local)"]
```

### Flujo de capas (explicado simple)

1. **Entrada (`main.go`)**: Lee las banderas de consola (`-web`, `-crear-usuario`, `-cargar-divipola`, etc.), carga el `.env`, conecta la base de datos y enciende el modo solicitado.
2. **Servidor (`servidor/`)**: Recibe las peticiones del frontend, verifica la cookie de sesión, responde datos desde MySQL (o archivos JSON si no hay BD) y transmite el avance de los análisis en tiempo real por **SSE**.
3. **Orquestador (`orquestador/`)**: Es el "director de orquesta". Decide en qué orden consultar a cada candidato, evita repetir consultas que ya están vigentes, pausa si falta la cédula y coordina la clasificación final.
4. **Agentes (`agentes/`)**: Cada agente sabe hablar con **un único sitio externo** (uno solo para Computrabajo, uno para ADRES, uno para RUNT, etc.). Si mañana cambia una página web, solo se toca su agente.
5. **Almacén (`almacen/`) y Archivos (`almacenamiento/`)**: Guardan resultados en MariaDB/MySQL protegiendo los datos sensibles (cédulas y fechas cifradas) y almacenan documentos en S3 o en la carpeta `descargas/`.

---

## 3. Estructura de carpetas

```text
go-rrhh/
├── main.go                       # Punto de entrada: banderas CLI, arranque web y consultas directas
├── importar.go                   # Conexión inicial a BD (abrirAlmacen) e importación de JSON antiguos
├── divipola.go                   # Descarga departamentos y municipios de Colombia desde datos.gov.co
├── configuracion/
│   └── configuracion.go          # Lectura de variables .env, rutas, múltiples cuentas y valores por defecto
├── modelos/                      # Estructuras de datos (Candidato, Oferta, Reglas, EvaluacionIA, Reintegro)
├── agentes/                      # Un especialista por cada portal o servicio externo
│   ├── interfaz.go               # Contrato común AgenteValidador
│   ├── comun.go / captura.go     # Utilidades compartidas de Chrome, reintentos y capturas JPEG
│   ├── agente_computrabajo.go    # Extracción de vacantes, postulados, fichas y hojas de vida
│   ├── agente_correo.go          # Lectura del buzón IMAP, adjuntos y enlaces de CVs
│   ├── agente_adres.go / eps.go  # Consulta BDUA ADRES (EPS) y homologación de nombres de EPS
│   ├── agente_runt.go            # Consulta API REST del RUNT + resolución de captcha
│   ├── agente_simit.go           # Consulta multas/comparendos en SIMIT (Angular)
│   ├── agente_procuraduria.go    # Consulta antecedentes SIRI resolviendo preguntas reto
│   ├── agente_sarlaft.go         # Descarga y cruce en memoria contra lista ONU
│   ├── agente_ofac.go            # Consulta en Lista Clinton / SDN (EE. UU.)
│   ├── agente_reintegro.go       # Consulta SOAP a Administremos (SIGMA) para detectar ex-empleados
│   ├── agente_sima.go            # Registro y descarga de informes psicosensométricos en SIMA
│   ├── agente_clasificador.go    # Aplica reglas de negocio (apto / semillero / descartado)
│   └── agente_ia.go              # Evaluación, ranking y preguntas con Gemini (Vertex/AI Studio) u Ollama
├── ocr/
│   └── ocr.go                    # Cliente del solucionador local de captchas del RUNT (puerto 9095)
├── orquestador/                  # Motor de ejecución, descarte temprano, reuso, pausas y segunda oportunidad
├── servidor/                     # Servidor HTTP, middlewares, API v1 y v2, SSE, workers y selección
├── almacen/                      # Capa MariaDB/MySQL, cifrado, repositorios y migraciones SQL
│   ├── almacen.go / claves.go    # Pool MySQL, verificación de migraciones y criptografía HMAC/AES-GCM
│   └── migraciones/              # 31 scripts SQL manuales (001_inicial.sql hasta 030_validaciones_sst.sql)
├── almacenamiento/
│   └── s3.go                     # Cliente Amazon S3 para PDFs de candidatos
├── documentos/                   # Relleno del Word FT-RH-04 y conversión a PDF con LibreOffice
├── notificaciones/               # Envío de correos SMTP y mensajes/plantillas por WhatsApp Cloud API
└── utilidades/                   # Extractores PDF/DOCX/OCR, fechas, experiencia, contacto y escritura segura
```

---

## 4. Principios SOLID y diseño modular

| Principio | Aplicación en el backend |
|---|---|
| **S** (Responsabilidad única) | Cada agente en `agentes/` atiende una sola fuente externa; en `servidor/` se separan los servicios de vacantes (`ServicioVacantes`), sincronización (`ServicioSincronizacion`), candidatos (`ServicioCandidatos`) y análisis (`ServicioAnalisis`). |
| **O** (Abierto/Cerrado) | La interfaz `AgenteValidador` (`agentes/interfaz.go`) y `FuenteCandidatos` (`orquestador/`) permiten agregar nuevos portales de validación o nuevas fuentes de hojas de vida (como se hizo con el correo IMAP) sin reescribir el orquestador. |
| **L** (Sustitución de Liskov) | Tanto `AgenteComputrabajo` como `AgenteCorreo` implementan `FuenteCandidatos`, por lo que el orquestador analiza a cualquier candidato exactamente igual sin importar de dónde llegó. |
| **I** (Segregación de interfaces) | En lugar de una interfaz gigante de base de datos, `servidor/` define contratos pequeños por módulo (`sesionesBase`, `citacionesBase`, `documentosBase`, `CatalogoVacantesDB`, `AlmacenTrabajosAnalisisDB`, etc.) que `*almacen.Almacen` implementa. |
| **D** (Inversión de dependencias) | Los controladores y el orquestador dependen de interfaces (`RepositorioCandidatos`, `Notificador`, `Persistencia`, `FuenteOfertas`), lo que permite alternar entre disco/MySQL o S3/local e inyectar dobles en las pruebas unitarias. |

---

## 5. Cómo prende el backend (paso a paso)

Cuando ejecutas `go run . -web -puerto 8080` (o el binario compilado `.\rrhh.exe -web`), el sistema sigue esta secuencia exacta:

```mermaid
flowchart LR
    P1["1. Leer banderas y .env"] --> P2["2. Conectar MariaDB y validar esquema"]
    P2 --> P3["3. Crear controlador, S3 y servicios v2"]
    P3 --> P4["4. Recuperar jobs interrumpidos"]
    P4 --> P5["5. Encender trabajadores de fondo"]
    P5 --> P6["6. Escuchar HTTP o HTTPS"]
```

1. **Carga de configuración (`configuracion.Cargar`)**: Lee las variables desde `.env` (o `../.env`), prepara la carpeta `descargas/` y arma la lista de cuentas de Computrabajo configuradas.
2. **Conexión y verificación de base de datos (`almacen.Abrir`)**:
   - Si `RRHH_MYSQL_HOST` está configurado, valida las dos claves de privacidad (`RRHH_CLAVE_PSEUDONIMOS` y `RRHH_CLAVE_CIFRADO`), abre un pool de **20 conexiones**, hace `PING`, verifica que la base esté al menos en la **versión 26** de migraciones y comprueba que existan las 38 columnas obligatorias y la tabla `postulacion_fichas`.
   - **Importante**: Si la base está configurada pero falla o le faltan migraciones, el servidor **se detiene inmediatamente** con un mensaje claro en consola para no trabajar "a medias".
   - Si `RRHH_MYSQL_HOST` está vacío, arranca en **modo legado con archivos JSON** (sin inicio de sesión; avisa en consola que la API queda abierta).
3. **Preparación del servidor (`NuevoServidorWeb` y `ConBase`)**:
   - Revisa si existe el frontend compilado (`RRHH_FRONTEND_DIR` o `../frontend/dist/index.html`). Si existe, Go sirve tanto la API como la página web en el mismo puerto.
   - Si están las 4 variables `AWS_*`, conecta y verifica el bucket de **Amazon S3** para documentos de candidatos; si no, guarda los PDFs en disco local.
   - Limpia cualquier trabajo de análisis que haya quedado a medias por un reinicio anterior (`RecuperarTrabajosAnalisisInterrumpidos`).
4. **Arranque de procesos automáticos en segundo plano**:
   - **Precalentamiento (opcional)**: Si `RRHH_PRECALENTAR_COMPUTRABAJO=true`, abre Chrome e inicia sesión en Computrabajo para que la primera consulta sea rápida.
   - **Trabajador de reanudaciones y citaciones (`bucleSegundoPlano`, cada 15 segundos)**:
     - Marca como vencidos los enlaces de solicitud de datos caducados.
     - Envía solicitudes de datos pendientes (si está habilitado) y procesa/envía citaciones por WhatsApp.
     - Reanuda análisis de candidatos que ya llenaron su formulario de datos faltantes o fueron enviados a segunda oportunidad.
   - **Proceso automático de reclutamiento (`IniciarAutomatico`, activo salvo `RRHH_AUTOMATICO=false`)**:
     - En paralelo vigila el buzón de correo IMAP cada `RRHH_CORREO_CADA_MIN` (1 minuto por defecto).
     - Recorre todas las vacantes activas de Computrabajo (en todas las cuentas configuradas), cuenta inscritos y analiza una tras otra (con hasta 3 reintentos si falla la red).
     - Al terminar, sigue vigilando periódicamente si llegan nuevos inscritos o si hay candidatos pendientes por fallas técnicas para reintentarlos (cada 10 minutos por defecto).
5. **Escucha de peticiones y apagado seguro**:
   - Abre el puerto configurado en **HTTP** (o **HTTPS con HTTP/2** si se configuran `RRHH_TLS_CERT` y `RRHH_TLS_KEY`).
   - Al presionar `Ctrl + C` (`SIGINT`/`SIGTERM`), cancela tareas en curso, cierra Google Chrome limpiamente y apaga el servidor en máximo 10 segundos.

---

## 6. Cómo obtiene los candidatos (Computrabajo y Correo)

El backend puede recibir personas desde dos fuentes que alimentan exactamente el mismo flujo de análisis:

### 6.1 Computrabajo (`agentes/agente_computrabajo.go`)
- **Navegador con sesión guardada**: Abre Google Chrome controlado por `chromedp` usando una carpeta de perfil propia (`perfil_computrabajo/`). Antes de abrirlo, limpia procesos `chrome.exe` huérfanos y archivos de bloqueo (`SingletonLock`) para evitar fallos en Windows.
- **Múltiples cuentas**: Si en el `.env` defines `COMPUTRABAJO_USUARIO_2` / `COMPUTRABAJO_CONTRASENA_2` (y `_3`, etc.), cada cuenta usa su propio perfil (`perfil_computrabajo_2/`) para no mezclar sesiones. El servidor usa un **semáforo único (`semCT`)** para que nunca choquen dos procesos usando Chrome al mismo tiempo.
- **Vacantes y filtrado**: Lee las ofertas activas y, por defecto, solo toma las que contengan `"conductor"` u `"operador"` en el título (`RRHH_OFERTAS_INCLUIDAS`), excluyendo títulos configurados como mecánicos.
- **Recorrido en streaming**: Navega por la paginación y botones "cargar más", descarta a quienes abandonaron el proceso y va entregando cada candidato al orquestador apenas aparece en pantalla.
- **Descarga de ficha y hoja de vida**: Abre cada candidato en una pestaña independiente, toma captura JPEG de la ficha, imprime la ficha a PDF y descarga el CV original (PDF o Word) usando las cookies de sesión.
- **Búsqueda de cédula en 5 intentos**: Para no perder candidatos por falta de documento, busca la cédula en este orden:
  1. Campo de identificación en el HTML de la ficha.
  2. Texto extraído del PDF de la hoja de vida.
  3. Texto extraído si la hoja de vida es Word (`.docx`).
  4. Texto del PDF impreso del perfil de Computrabajo.
  5. Texto plano capturado de la pantalla.

### 6.2 Buzón de correo IMAP (`agentes/agente_correo.go` y `fuente_correo.go`)
- Se conecta en **solo lectura** (`BODY.PEEK`, no marca como leídos ni borra correos) y guarda su avance en `descargas/correo/estado.json`.
- Lee adjuntos PDF/Word/texto, documentos embebidos e incluso descarga hojas de vida enviadas como enlace web desde formularios (con protección SSRF para bloquear direcciones IP privadas).
- Distingue automáticamente entre la hoja de vida principal y documentos de soporte (fotos de cédula, licencias, certificados EPS) para no enviar documentos personales innecesarios a la IA.
- Si un PDF viene escaneado o llega como imagen, lo transcribe usando **Gemini** (o **OCR local** con PyMuPDF + Tesseract si usas Ollama).
- Filtra correos que realmente muestren interés en conducir (usando señales de texto y un desempate con modelo rápido de IA si es dudoso) y agrupa todo como una vacante virtual llamada `CORREOHOJASDEVIDA`.

---

## 7. Cómo funcionan las consultas a páginas y servicios externos

Esta es la "magia" detrás del montón de validaciones automáticas que hace el backend por cada persona. Cada consulta tiene su propio especialista en `agentes/` y guarda una **captura de evidencia visual (`.jpg`)** para que RRHH pueda auditarla en la pantalla:

| Fuente / Agente | Cómo se conecta | Qué retos o trucos resuelve | Qué información obtiene |
|---|---|---|---|
| **ADRES (BDUA EPS)** (`agente_adres.go`) | Abre Chrome (en modo **ventana real oculta fuera de pantalla** en Windows para pasar seguridad) | Supera **reCAPTCHA Enterprise** simulando clic real del ratón (`MouseClickXY`) y ocultando `navigator.webdriver`; maneja si la respuesta abre en pestaña nueva o en la misma; detecta la página de mantenimiento **CortinaWeb** para no descartar por error; homologa nombres de EPS (ej. *Suramericana* = *Sura*, *Alianza Medellín* = *Savia Salud*). | Nombres y apellidos oficiales, EPS actual, régimen, estado de afiliación, departamento/municipio y si la EPS está autorizada. |
| **RUNT + OCR** (`agente_runt.go`, `ocr/ocr.go`) | **API REST directa** (sin abrir navegador, muy rápido) + microservicio local `solve.exe` en puerto `9095` | Resuelve el **LibreCaptcha de 5 letras** enviando la imagen al solver OCR local (hasta 30 intentos en máx. 90 s). Deduce inteligentemente el **primer apellido** probando primero los apellidos oficiales de ADRES y luego combinaciones de apellidos compuestos (`DE LA`, `DEL`). Consulta licencias y multas en paralelo. | Si está inscrito, fecha de inscripción (antigüedad), estado del conductor, categorías de licencia (A1–C3), vigencias, restricciones y paz y salvo. Genera tarjeta visual `runt.jpg`. |
| **SIMIT** (`agente_simit.go`) | Chrome headless en tamaño escritorio (`1366×900`) | SIMIT es una app Angular que a veces se queda colgada en "Espera un momento". El agente inyecta un interceptor en `XMLHttpRequest` para capturar la respuesta JSON directamente al vuelo, espera al botón antibot `#wehatecaptchas` y tiene un **cortacircuito de 90 s** si el portal se cae para no frenar toda la fila. | Si está a paz y salvo, cantidad de comparendos, multas, acuerdos de pago y monto total de deuda. |
| **Procuraduría (SIRI)** (`agente_procuraduria.go`) | Chrome headless sobre formulario ASP.NET | Resuelve automáticamente las **preguntas reto** del portal: operaciones matemáticas, capitales de los 32 departamentos de Colombia, dígitos de la cédula y letras del nombre del candidato. Si aparece una pregunta desconocida, pide otra pregunta hasta 15 veces. | Si registra antecedentes disciplinarios, si no está registrado o si la cédula figura cancelada. |
| **SARLAFT ONU** (`agente_sarlaft.go`) | **Descarga local en disco y cruce en memoria** (instantáneo) | Descarga la lista consolidada de sanciones de la ONU una vez cada **24 horas** (`descargas/sarlaft_onu.html`). Cruza por 4 niveles: documento, nombre exacto, alias y similitud de palabras. Si no hay lista disponible, marca alerta en lugar de dar un falso "limpio". | Coincidencia o no con sanciones internacionales ONU, ID y detalle. Genera tarjeta visual `sarlaft.jpg`. |
| **OFAC (Lista Clinton)** (`agente_ofac.go`) | Chrome headless sobre formulario ASP.NET | Busca por número de documento y espera de forma segura el postback de la tabla de resultados con hasta 3 reintentos. | Total de coincidencias, programa y detalle de registros sancionados. |
| **Reintegro / Administremos (SIGMA)** (`agente_reintegro.go`) | **Servicio web SOAP XML** con caché en memoria (10 min) | Como el servicio de SIGMA solo entrega páginas completas de empleados, descarga todo una vez cada 10 minutos, repara caracteres con codificación rota (Latin-1/UTF-8) y construye un índice por cédula en memoria para responder al instante. | Si la cédula pertenece a un empleado activo o ex-empleado, cargo, fechas de ingreso/retiro y sanciones. |
| **SIMA (Psicosensométrica)** (`agente_sima.go`) | Chrome headless con perfil persistente (`perfil_sima/`) | Se usa después de que el candidato confirma cita. Inicia sesión en Drupal, acepta el modal, llena campos y desplegables jQuery/Chosen con datos del formulario de selección y luego puede volver a entrar a `/mis_historias` para **descargar el PDF oficial** del informe psicosensométrico. | Confirmación y captura del registro en SIMA + PDF del informe final. |
| **Inteligencia Artificial** (`agente_ia.go`, `estabilidad.go`) | API REST a **Google Gemini** (Vertex AI / AI Studio) o **Ollama local** | Usa `temperature: 0.1` y `seed: 7` para dar calificaciones consistentes; protege contra intentos de *prompt injection* ocultos en hojas de vida; quita referencias personales antes de analizar; y **recalcula la estabilidad laboral en Go** con fechas reales para evitar errores matemáticos de la IA. | Puntaje de 0 a 100 (Experiencia 30, Conducción/Normativo 30, Estabilidad 20, Afinidad 20), dictamen, fortalezas, alertas, meses de experiencia en conducción, ranking y chat sobre el candidato. |
| **Notificaciones** (`notificaciones/`) | **Correo SMTP** + **WhatsApp Cloud API (Meta)** | Envía enlaces de datos faltantes, citaciones interactivas con 3 botones (*Sí*, *No*, *Reagendar*), recordatorios de exámenes médicos y enlaces de carga de documentos. Recibe respuestas por **Webhook firmado con HMAC-SHA256**. | Confirmación de asistencia, reagendamiento automático, creación de cuenta de candidato e historial de conversación. |

---

## 8. Cómo trabaja el motor de análisis (Orquestador)

El corazón del backend está en `orquestador/analisis.go`. Cuando se analiza una vacante (ya sea automáticamente o desde el botón en pantalla), el flujo sigue este camino:

```mermaid
flowchart TB
    INICIO["Candidato descubierto (Computrabajo o Correo)"] --> CACHE{"¿Ya fue analizado antes?"}
    CACHE -->|"Resultado vigente"| REUSO["Reutiliza dictamen al instante (cola rápida)"]
    CACHE -->|"Falló antes y sigue en espera"| SKIP["Omite temporalmente (backoff 10m -> 1h -> 6h)"]
    CACHE -->|"Nuevo o toca reintentar"| PERFIL["1. Extraer perfil, CV y buscar cédula (5 métodos)"]

    PERFIL --> GEN{"2. ¿Género aceptado?"}
    GEN -->|"No"| DESC["Descartado (sin gastar consultas)"]
    GEN -->|"Sí"| CED{"3. ¿Se encontró cédula?"}

    CED -->|"No (ni en postulaciones previas)"| PAUSA["Pausa: esperando_datos o sin_contacto"]
    PAUSA -->|"Candidato llena /validar-datos/token"| REAN["Worker reanuda desde ADRES validando identidad"]

    CED -->|"Sí"| EDAD{"4. ¿Edad dentro del tope?"}
    EDAD -->|"Mayor al máximo"| DESC
    EDAD -->|"OK o menor al mínimo (semillero)"| CROSS["5. Revisar validaciones vigentes en otras vacantes"]

    CROSS --> REINT{"6. Reintegro (Administremos)"}
    REINT -->|"No aceptado"| DESC
    REINT -->|"OK"| NUCLEO["7. Núcleo en orden: ADRES -> RUNT -> SIMIT"]

    NUCLEO -->|"Fallo técnico de portal"| PEND["Pendiente (se reintenta luego con backoff)"]
    NUCLEO -->|"SIMIT > $2.000.000"| DESC
    NUCLEO -->|"OK o observación de semillero"| INFO["8. En paralelo: Procuraduría + SARLAFT + OFAC"]

    INFO --> CLAS["9. Clasificador aplica reglas vigentes"]
    CLAS -->|"Apto (reclutado_p1) o Semillero"| IA["10. Calificación con IA (0-100)"]
    CLAS -->|"Alerta en antecedentes / listas"| DESC
    IA --> FIN["Guardar en MySQL + emitir evento SSE"]
```

### Detalles importantes del motor

- **Descarte temprano vs Modo completo**: Por defecto usa **descarte temprano** (si falla género, edad máxima, reintegro o SIMIT > $2M se detiene ahí para ahorrar tiempo y captchas). Con `?completo=1` ejecuta todas las consultas en paralelo sin detenerse.
- **Cola rápida para ya analizados**: Las personas que ya tienen resultado guardado se confirman en una fila aparte (`colaPrevios`) para aparecer al instante en pantalla sin hacer fila detrás de candidatos nuevos.
- **Reuso entre vacantes (ahorro de consultas)**: Si una misma cédula se postula a dos vacantes, el backend reutiliza sus validaciones vigentes de otra vacante (**7 días** de vigencia para ADRES, RUNT, Procuraduría, OFAC, SARLAFT y Reintegro; **72 horas** para SIMIT).
- **Reintentos inteligentes (Backoff)**: Si un portal gubernamental se cae, el candidato queda en `pendiente` y se reintenta hasta **3 veces** con esperas crecientes de **10 minutos → 1 hora → 6 horas**, repitiendo solo la etapa que falló.
- **Pausa cuando falta la cédula**: Nunca se descarta a alguien solo porque no se leyó su cédula. Queda pausado (`esperando_datos` o `sin_contacto`), se le puede enviar un enlace de un solo uso (`/validar-datos/<token>`) y al responder, el trabajador en segundo plano reanuda su análisis verificando que el nombre devuelto por ADRES coincida con su perfil (si no coincide, pasa a `identidad_en_revision`).
- **Segunda oportunidad para descartados**: Cuando RRHH flexibiliza los parámetros de aceptación (por ejemplo, cambia la edad máxima o acepta una nueva EPS), el botón de reanálisis revisa en memoria quién podría aprobar ahora **sin gastar consultas externas** y encola únicamente a esos candidatos.
- **Clasificaciones finales**:
  - `reclutado_p1` (**Apto**): cumple todas las reglas y no tiene alertas.
  - `semillero`: sin descartes firmes ni alertas, pero no cumple edad mínima, EPS, RUNT o tiene SIMIT ≤ $2.000.000 fuera de paz y salvo/acuerdo ≤ $1M.
  - `descartado` (**No apto**): incumple género, edad máxima, reintegro, SIMIT > $2.000.000 o tiene alertas en Procuraduría, SARLAFT u OFAC.
  - `pendiente` / en pausa: faltan datos o un portal falló temporalmente.

---

## 9. API REST y comunicación en tiempo real (SSE)

El backend expone rutas **v1** (operación general, selección y compatibilidad) y **v2** (catálogo de vacantes, candidatos paginados y análisis desacoplado en MySQL).

### Principales grupos de endpoints

| Módulo | Endpoints principales | Función |
|---|---|---|
| **Salud y sesión** | `GET /api/salud`, `POST /api/auth/login`, `GET /api/auth/yo`, `POST /api/auth/logout` | Estado del servicio y manejo de cookie de sesión `rrhh_sesion` |
| **Catálogo y análisis (v2)** | `GET /api/v2/vacantes`, `POST /api/v2/computrabajo/sincronizar`, `POST /api/v2/vacantes/{id}/analisis`, `POST /api/v2/grupos/{slug}/analisis`, `GET /api/v2/jobs/{id}/eventos` (SSE), `DELETE /api/v2/jobs/{id}` | Lectura rápida desde MySQL con `ETag`/`304`, sincronización en segundo plano y análisis en vivo |
| **Candidatos y detalle (v2)** | `GET /api/v2/vacantes/{id}/candidatos`, `GET /api/v2/grupos/{slug}/candidatos`, `GET /api/v2/candidatos`, `GET /api/v2/postulaciones/{id}` | Listados paginados, búsqueda, deduplicación por persona y detalle con CV |
| **Eventos globales (SSE)** | `GET /api/v2/cambios` (y `/api/cambios`) | Avisa en tiempo real a todas las pantallas abiertas cuando hay cambios, jobs nuevos o reanudaciones |
| **Datos faltantes y reanálisis** | `GET/POST /api/validar-datos/{token}` *(pública)*, `POST /api/postulaciones/{id}/solicitar-datos`, `GET /api/postulaciones/{id}/historial`, `POST /api/descartados/reanalizar` | Flujo de recuperación de cédula y segunda oportunidad para descartados |
| **IA y exportación** | `POST /api/evaluar-ia`, `POST /api/candidato/preguntar`, `GET /api/aptos/exportar`, `GET /api/candidatos/exportar`, `GET /api/pdf`, `GET /api/captura` | Ranking IA, chat sobre candidato, descarga de ZIP/CSV y visor de evidencias |
| **Parámetros y agenda** | `GET/PUT /api/parametros-aceptacion`, `GET /api/parametros-aceptacion/versiones/{v}`, `GET /api/agenda-citaciones`, `PUT /api/agenda-citaciones/{fecha}` | Reglas de negocio versionadas y calendario hábil de citaciones |
| **Citaciones y WhatsApp** | `POST /api/postulaciones/{id}/citar`, `GET /api/postulaciones/{id}/conversacion`, `GET /api/citaciones/asistencia`, `GET/POST /api/whatsapp/webhook` *(pública firmada)* | Invitaciones por WhatsApp, recepción de respuestas de Meta y calendario de asistencia |
| **Pruebas de ingreso** | `GET/POST /api/prueba-conocimiento`, `GET/POST /api/formulario-seleccion`, `GET/POST /api/consentimiento-informado`, `GET /api/consentimiento-informado/{id}/pdf`, `GET/POST /api/pruebas-conduccion` | Formatos presentados por candidatos y prueba técnica PESV en pista |
| **Validación personal** | `GET /api/validacion-personal/semanas/{fecha}`, `GET /api/postulaciones/{id}/validacion/{seccion}`, `POST /api/postulaciones/{id}/psicosensometrica`, `PUT /api/postulaciones/{id}/fisioterapeuta`, `PUT /api/postulaciones/{id}/valoracion/{prueba}`, `PUT /api/postulaciones/{id}/estudio-seguridad`, `PUT /api/postulaciones/{id}/validacion-sst`, `POST /api/postulaciones/{id}/notificar-examenes` | Expediente semanal de confirmados, SIMA, fisioterapia, SIES24, exámenes médicos y SST |
| **Documentos del candidato** | `GET/POST/DELETE /api/documentos-candidato/{id}` *(pública por UUID)*, `POST /api/postulaciones/{id}/solicitar-documentos` | Carga de PDFs del candidato (hasta 40 MB) hacia S3 o disco local |

**Estudio de seguridad (SIES24) y validación SST: escritura única.** `PUT /api/postulaciones/{id}/estudio-seguridad` solo lo acepta la cuenta `sies24` y `PUT .../validacion-sst` solo la cuenta `sst` (otro rol: 403; sin sesión: 401; el rol se vuelve a validar dentro del handler además del middleware). El resultado se guarda con un `INSERT` simple: la clave primaria `postulacion_id` hace atómico el "una sola vez" (error MySQL 1062 -> `almacen.ErrYaRegistrado` -> **409** `Este resultado ya fue registrado y no se puede modificar`; con dos PUT simultáneos gana uno). Nadie, tampoco RRHH, puede modificarlo ni borrarlo por la API; los registros previos quedan inmutables desde ahora. La cola de WhatsApp solo se toca cuando el PUT se registró (200). La postulación inexistente da 404 (FK 1452). Los `GET` no cambian.

---

## 10. Base de datos, seguridad y migraciones

### 10.1 ¿Cómo funcionan las migraciones?

El proyecto **no usa una herramienta automática de migraciones** (como Flyway o Goose): las migraciones son **31 archivos SQL** ubicados en `go-rrhh/almacen/migraciones/` (`001_inicial.sql` hasta `030_validaciones_sst.sql`, incluyendo dos archivos `005`: `005_reintegro.sql` y `005_usuarios.sql`).

- **Motor recomendado: MariaDB 10.2+**. Los scripts `002` a `030` usan sintaxis `ADD COLUMN IF NOT EXISTS` / `CREATE INDEX IF NOT EXISTS` propia de MariaDB para que puedas re-ejecutarlos sin miedo si algo quedó a medias.
- **Cómo aplicarlas paso a paso** (en una base nueva o al actualizar):

```powershell
# Ejemplo ejecutando todas las migraciones en orden desde PowerShell (con el cliente mysql/mariadb)
Get-ChildItem .\go-rrhh\almacen\migraciones\*.sql | Sort-Object Name | ForEach-Object {
    Write-Host "Aplicando $($_.Name)..."
    Get-Content $_.FullName -Raw | mysql -h 127.0.0.1 -P 3306 -u root -p rrhh_seleccion
}
```

> **Cuidados importantes al ejecutar migraciones:**
> 1. **`001_inicial.sql`** solo se ejecuta en una base vacía (crea todas las tablas iniciales y registra versión 1).
> 2. **`019_formulario_seleccion_nombres.sql`** es la única migración posterior que **solo debe ejecutarse una vez** (elimina llaves foráneas para guardar nombres legibles de departamentos/municipios).
> 3. **Qué revisa el backend al prender**: `almacen.Abrir()` exige que `schema_migraciones` esté al menos en la **versión 26** (`versionEsquema = 26`) y valida 38 columnas clave más la tabla `postulacion_fichas`.
> 4. **Migraciones `027` a `030`**: Son módulos nuevos que no bloquean el arranque si faltan, pero **debes aplicarlas** si vas a usar Estudio de Seguridad (`027`), Carga de Documentos (`028` + `029`, **siempre juntas** porque el código usa `clave_almacen`) o Validación SST (`030`).

### 10.2 Resumen de las migraciones (`001` a `030`)

| Rango / Archivo | Qué agrega al sistema | ¿Segura de repetir? |
|---|---|---|
| `001_inicial.sql` | Esquema base completo: ofertas, fuentes, reglas, trabajos, personas, postulaciones, perfiles, archivos, validaciones (`val_adres`, `val_runt`, `val_simit`, `val_procuraduria`, `val_ofac`, `val_sarlaft`), evaluaciones de idoneidad e IA, notificaciones y `schema_migraciones`. | No (solo base vacía) |
| `002` – `003` | Columnas de lectura API (`slug_persona`, `url_foto`, `etapa`, `validaciones.datos` JSON) y baja lógica (`postulaciones.activa`). | Sí |
| `004_solicitud_datos.sql` | Tablas `solicitudes_datos`, `datos_declarados` y `postulacion_historial` para el flujo de cédula faltante. | Sí |
| `005_reintegro.sql` y `005_usuarios.sql` | Registra la fuente opcional `reintegro` (Administremos) y crea las tablas `usuarios` y `sesiones`. | Sí |
| `006` – `007` | Agrega `perfiles.edad` e índice de rendimiento `ix_postulacion_oferta_activa`. | Sí |
| `008` – `010` | Parámetros configurables de aceptación (edad, género, reintegros, meses de experiencia/RUNT) y clasificación `reclutado_p1` / `semillero` / `descartado`. | Sí |
| `011` – `013` | Calendario `agenda_citaciones` (solo lunes a viernes), tabla `citaciones` e historial cifrado `mensajes_citacion`. | Sí |
| `014` – `016` | Experiencia de conducción en IA, roles de usuario (`rrhh`/`candidato`), vínculo `postulacion_id` y tabla `pruebas_conocimiento`. | Sí |
| `017` | Prueba técnica de conducción PESV (`pruebas_tecnicas_conduccion` + 19 criterios y 8 estados emocionales). | Sí |
| `018` – `019` | Formulario de selección y catálogos (`departamentos`, `municipios`, cargos, EPS, fondos). La `019` convierte ubicaciones de códigos a nombres. | `018`: Sí / **`019`: No** |
| `020` – `024` | Pruebas psicosensométricas e informes PDF de SIMA, consentimientos informados con firma PNG, valoraciones de fisioterapeuta y dictámenes de pruebas. | Sí |
| `025` – `026` | Índice de citaciones por fecha y **estabilización v2**: catálogo persistido de `ofertas`, `postulacion_fichas` (anti-duplicados), backoff técnico, `trabajos` idempotentes y trazabilidad de reuso (`origen_reuso_id`). | Sí |
| `027` – `030` | Extensiones opcionales: `estudios_seguridad` (SIES24), `documentos_candidato` + `clave_almacen` S3 (`028` y `029` juntas) y `validaciones_sst`. | Sí |
| `037` | `cola_notificacion_examenes`: cola persistente de la notificación de exámenes médicos que sale sola al guardar el SIES24 con admisible = si. Sin ella no se encola ni se envía solo. | Sí |
| `038` | `cola_notificaciones`: cola persistente (PK `postulacion_id`+`tipo`) de la cadena automática que arranca con la validación SST en `si`: solicitud de documentos y, solo tras enviarse, citación a firma de contrato. Incluye el índice `ix_validaciones_sst_aceptado` del barrido. Sin ella no se encola ni se envía solo. | Sí |
| `036` | `envios_sies24`: a quién ya se le envió el correo diario a SIES24 (una sola vez por persona). Sin ella el envío no corre. | Sí |

### 10.3 Privacidad y cifrado de datos sensibles (`almacen/claves.go`)

El backend nunca guarda cédulas, fechas de nacimiento ni mensajes personales en texto plano en la base de datos:

| Dato | Técnica aplicada | Por qué se hace así |
|---|---|---|
| **Identificadores (PK)** | **UUID v7 binario (`BINARY(16)`)** | Ordenable por fecha (mejor rendimiento en MySQL) y difícil de adivinar en URLs. |
| **Búsqueda de cédulas / teléfonos / IPs** | **HMAC-SHA256** (`RRHH_CLAVE_PSEUDONIMOS`) | Permite buscar o deduplicar una cédula en la BD sin revelar el número real ni permitir adivinarlo por fuerza bruta. |
| **Cédulas, fechas de nacimiento, contactos y chats** | **AES-256-GCM** (`RRHH_CLAVE_CIFRADO`) | Cifrado autenticado con nonce aleatorio de 12 bytes por registro; permite recuperar el dato solo en el backend y detecta cualquier alteración. |
| **Contraseñas de usuarios** | **PBKDF2-HMAC-SHA256** (600.000 iteraciones + sal) | Estándar OWASP; bloquea la cuenta 15 minutos tras 5 intentos fallidos seguidos. |
| **Tokens de sesión y enlaces públicos** | **SHA-256** | En la base de datos solo se guarda la huella del token; nunca el token original. |

### 10.4 Almacenamiento de archivos (S3 vs Disco)

- **Evidencias del análisis** (hojas de vida, perfiles PDF, capturas `.jpg` de portales): se guardan en disco bajo `descargas/` y se referencian en la tabla `archivos`.
- **Firmas, capturas e informes SIMA**: se guardan como `MEDIUMBLOB` dentro de MariaDB.
- **Documentos PDF cargados por candidatos**: se comprimen con Ghostscript (si está instalado) y se suben a **Amazon S3** bajo `<cedula>/documentos-personales/<tipo>.pdf` si están configuradas las variables `AWS_*`; si no, quedan en `descargas/documentos/<postulacion_id>/`.

---

## 11. Autenticación y control de acceso

1. **Inicio de sesión (`POST /api/auth/login`)**:
   - **Equipo RRHH**: ingresa con correo y contraseña (`rol = 'rrhh'`).
   - **Candidatos**: ingresan escribiendo **solo su número de cédula** en el campo principal (`rol = 'candidato'`). Su cuenta se crea automáticamente cuando confirman asistencia por WhatsApp.
2. **Sesión con cookie segura**: El backend emite la cookie `rrhh_sesion` (`HttpOnly`, `SameSite=Strict`, `Secure` en HTTPS) válida por **12 horas**, con una caché en memoria de **30 segundos** para no consultar la BD en cada petición.
3. **Middleware `conSesion` (`servidor/middleware.go` y `autenticacion.go`)**:
   - **Rutas públicas** (sin sesión): `/api/salud`, `/api/auth/*`, `/api/validar-datos/{token}`, `/api/documentos-candidato/{id}` y `/api/whatsapp/webhook` (protegida por firma de Meta).
   - **Restricción para candidatos**: Una cuenta con `rol = 'candidato'` **solo** puede consumir 4 rutas de la API (`/api/prueba-conocimiento`, `/api/candidato/datos-seleccion`, `/api/formulario-seleccion`, `/api/consentimiento-informado`); cualquier otra ruta responde `403 Forbidden`.
   - **Protección contra abusos**: Límite por IP de **10 intentos/minuto** en login y **60 req/minuto** en rutas públicas.

---

## 12. Variables de entorno

Archivo `go-rrhh/.env` (cargado automáticamente al arrancar):

| Grupo | Variables principales | Uso / Defecto |
|---|---|---|
| **Base de datos y cifrado** | `RRHH_MYSQL_HOST`, `RRHH_MYSQL_PUERTO` (`3306`), `RRHH_MYSQL_BASE`, `RRHH_MYSQL_USUARIO`, `RRHH_MYSQL_CLAVE`, `RRHH_CLAVE_PSEUDONIMOS`, `RRHH_CLAVE_CIFRADO` | Conexión a MariaDB/MySQL y claves de 64 hex distintas para HMAC y AES-GCM. Sin `HOST`, opera en modo JSON. |
| **Computrabajo** | `RRHH_COMPUTRABAJO_ACTIVO` (`true`; con `false` solo se busca en el correo), `COMPUTRABAJO_USUARIO`, `COMPUTRABAJO_CONTRASENA` (y `_2`, `_3`…), `RRHH_OFERTAS_INCLUIDAS` (`conductor,operador` o `todas`), `RRHH_PRECALENTAR_COMPUTRABAJO` (`false`) | Credenciales de una o más cuentas y filtro de títulos de ofertas. |
| **Correo entrante (IMAP)** | `CORREO_IMAP_HOST`, `CORREO_IMAP_PUERTO` (`993`), `CORREO_USUARIO`, `CORREO_CLAVE`, `RRHH_CORREO_CADA_MIN` (`1`), `RRHH_CORREO_ULTIMAS` (`20`) | Lectura automática del buzón de hojas de vida. |
| **Correo saliente (SMTP)** | `SMTP_HOST`, `SMTP_PUERTO`, `SMTP_USUARIO`, `SMTP_CLAVE`, `SMTP_REMITENTE` | Envío de enlaces para completar datos faltantes. |
| **WhatsApp Cloud API (Meta)** | `WHATSAPP_API_URL`, `ACCESS_TOKEN_WHATSAPP`, `WHATSAPP_PLANTILLA`, `WHATSAPP_VERIFY_TOKEN`, `WHATSAPP_APP_SECRET`, `WHATSAPP_BUSINESS_ACCOUNT_ID`, `RRHH_CITACION_AUTOMATICA` (`false`), `RRHH_CITACION_DESTINO_PRUEBA`, `RRHH_CITACION_SALARIO` (`$2.100.000`), `NOTIFICACION_EXAMENES_ENVIAR_A_PERSONA` (`0`) | Envío de plantillas, citaciones interactivas y verificación del webhook de respuestas. |
| **Inteligencia Artificial** | `IA_PROVEEDOR` (`vertex` / `aistudio` / `ollama`), `APIKEY_IA`, `IA_MODEL` (`gemini-2.5-flash-lite` o `gemma2:2b`), `IA_MODEL_RAPIDO` (`deepseek-r1:1.5b`), `OLLAMA_URL`, `OLLAMA_CONTEXTO` (`16384`), `OLLAMA_TIMEOUT_SEG` (`900`), `OLLAMA_CONCURRENCIA` (`2`) | Calificación de hojas de vida, ranking, desempate de correo y preguntas del reclutador. |
| **Integraciones externas** | `URL_ADRES`, `ADMINISTREMOS_URL`, `ADMINISTREMOS_USUARIO`, `ADMINISTREMOS_CLAVE`, `ADMINISTREMOS_KEY`, `ADMINISTREMOS_TOKEN`, `ADMINISTREMOS_ID_EMPRESA` (`1`), `SIMA_USUARIO`, `SIMA_CLAVE`, `SARLAFT_TLS_INSECURE` | Consultas de reintegro (SIGMA), prueba psicosensométrica (SIMA) y ajustes de portales. |
| **Reglas y solicitudes** | `RRHH_ENTORNO` (`desarrollo` → `localhost:5173` / `produccion` → `https://proceso-seleccion.sao6.com.co`), `RRHH_SOLICITUD_AUTOMATICA` (`false`), `RRHH_SOLICITUD_SOLO_PRUEBA` (`true`), `RRHH_SOLICITUD_VIGENCIA_DIAS` (`7`), `RRHH_EDAD_MINIMA` (`18`), `RRHH_EDAD_MIN_CONTRATACION` (`22`), `RRHH_EDAD_MAX_CONTRATACION` (`49`), `RRHH_POLITICA_VERSION` | Control de enlaces públicos, modo seguro de pruebas y topes base de edad. |
| **Servidor, archivos y TLS** | `RRHH_AUTOMATICO` (`true`), `RRHH_FRONTEND_DIR` (`../frontend/dist`), `RRHH_CORS_ORIGINS`, `RRHH_TLS_CERT`, `RRHH_TLS_KEY`, `RRHH_SOFFICE`, `RRHH_CARPETA_HISTORIA_LABORAL` (carpeta donde se copian los documentos de cada persona; vacía: no se copia), `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_REGION`, `AWS_BUCKET` | Comportamiento del servidor web, HTTPS/HTTP2, ruta de LibreOffice y bucket S3. |

---

**Verificación «No soy un robot» de Computrabajo** (`agentes/verificacion_computrabajo.go`, `servidor/estado_cuentas.go`): el captcha de `/AccesControl` no se resuelve de forma automática; lo completa una persona. Con `RRHH_CHROME_VISIBLE=true` el análisis espera `RRHH_CT_VERIFICACION_ESPERA_MIN` (`5`, 1-60) a que alguien marque la casilla en la ventana y, si lo hace, continúa solo. Si no, la cuenta se detiene `RRHH_CT_ENFRIAMIENTO_MIN` (`30`) y, al cumplirse, el análisis de `grupo-operador-conductor` se relanza solo (`RRHH_CT_REANUDACION_AUTOMATICA`, `true`) hasta `RRHH_CT_REANUDACION_MAX` (`2`) veces por incidente; después queda en `requiere_atencion`. Cada cambio se registra en el log con su motivo, se emite por SSE (`cuenta_portal`) y se envía por correo a `RRHH_CT_ALERTA_CORREO` (lista separada por comas; vacía: sin correo; usa la cuenta `SMTP_*`). `GET /api/v2/computrabajo/cuentas` → `{"cuentas":[{cuenta,usuario,estado,motivo,hasta,reintentos,reintentos_max,grupo}]}` (`estado`: `activo|resolviendo_captcha|en_enfriamiento|requiere_atencion`) y `POST /api/v2/computrabajo/cuentas/{n}/habilitar` (alguien confirma que ya verificó: cierra el cortacircuitos sin esperar; `409` mientras se espera la casilla).

**Cadena automática tras la validación SST** (`servidor/cola_notificaciones.go`, `almacen/cola_notificaciones.go`, migración `038`): al guardar la validación SST con `aceptado = si` se encola `solicitar_documentos` (plantilla de carga de documentos con el botón `?usuario={id}`); con `no` se cancela lo que siga `pendiente`. Solo cuando documentos queda `enviado` se encola `firma_contrato` (nunca antes; si documentos falla definitivamente no se encola), con un mínimo de 1 min de separación. La firma calcula al enviar el siguiente día habilitado de la agenda de firma de contrato **desde mañana** (Colombia) y su hora, envía la plantilla de firma y registra la citación en el calendario (`RegistrarCitacionContrato`); si no hay día habilitado se reprograma 1 h después sin gastar intento ni quedar `fallido` (`ultimo_error = sin_dia_agenda`). Antes de cada envío se relee que la validación siga en `si` (si no, `fallido`/`cancelado` sin enviar; si vuelve a `si` se reactiva) y, para la firma, que documentos esté `enviado`. El worker reutiliza el de exámenes (ventana 7:00-20:00, ≥1 s entre mensajes por cola, 2 envíos a la vez, espera 1/5/15/60 min, máx. 5 intentos, reclamo atómico con marca, cierre solo con `estado='enviando' AND reclamo=?`). Un barrido cada 10 min encola documentos para validaciones `si` de los últimos 60 días sin fila y firma para documentos enviados sin fila. **Destino:** igual que exámenes (número de pruebas salvo `NOTIFICACION_EXAMENES_ENVIAR_A_PERSONA=1`; sin celular válido queda `fallido`/`sin_celular`). Los botones manuales (`solicitar-documentos`, `notificar-firma-contrato`) no se anotan en la cola. `ultimo_error` guarda solo una categoría (`telefono_invalido`, `meta_4xx`, `meta_5xx`, `red`, `sin_celular`, `sin_dia_agenda`, `cancelado`, `interno`). Sin la migración 038 la cadena queda apagada y nada más cambia. `GET /api/postulaciones/{id}/notificaciones-cola` → `{"solicitar_documentos":{estado,intentos,enviado_en,fecha,hora,error,modo_prueba},"firma_contrato":{...}}` (`estado`: `sin_cola|pendiente|enviando|enviado|fallido`) y `POST /api/postulaciones/{id}/notificaciones-cola/{tipo}/reintentar` (solo RRHH; `409` si no está `fallido` o si la validación ya no es `si` / en firma documentos no está `enviado`; deja `intentos` en 4 y responde el mismo JSON del GET).

**Notificación automática de exámenes médicos** (`servidor/cola_examenes.go`, migración `037`): al guardar el estudio SIES24 con `admisible = si` la persona se encola; un worker en segundo plano (7:00-20:00 Colombia, 2 envíos a la vez, ≥1 s entre mensajes) envía la plantilla de exámenes con el siguiente día hábil calculado al enviar. Reintenta con espera 1, 5, 15 y 60 min (máx. 5 intentos); un error permanente (número inválido, plantilla rechazada, 4xx salvo 401/403/408/429) pasa directo a `fallido`. Un barrido cada 10 min encola estudios `si` de los últimos 60 días sin fila. **Destino:** por defecto el número de pruebas; solo con `NOTIFICACION_EXAMENES_ENVIAR_A_PERSONA=1` escribe al celular real (sin celular válido queda `fallido`). El envío manual (`notificar-examenes`) siempre va al número de pruebas y no se anota en la cola. El reintento manual da un solo intento nuevo y exige que el estudio siga en `si`; `ultimo_error` guarda solo una categoría (`telefono_invalido`, `meta_4xx`, `meta_5xx`, `red`, `sin_celular`, `cancelado`, `interno`). `GET /api/postulaciones/{id}/notificacion-examenes-estado` y `POST .../notificacion-examenes-reintentar` (RRHH, solo para `fallido`).

**Envío diario a SIES24** (`servidor/lote_sies24.go`): `CORREO_SIES24_SMTP_RECIPIENT` (más la cuenta `CORREO_EXAMANES_MEDICOS_SMTP_*`) es el destino. A las 17:00 de Colombia, de lunes a viernes, envía una tabla CEDULA / NOMBRE / CARGO (OPERADOR) / EMPRESA (SAO6) con las personas con `ProcesoAprobado()` (citas de los últimos 60 días) que aún no se enviaron; reintenta 1, 5 y 15 min y luego cada 30 min hasta medianoche. Requiere la migración `036`. RRHH: `GET/POST /api/validacion-personal/sies24-lote` (estado / enviar ahora).

## 13. Comandos útiles

Todos los comandos se ejecutan dentro de `go-rrhh/`:

```powershell
# Compilar ejecutable autónomo
go build -o rrhh.exe .

# Iniciar servidor web (API + frontend compilado si existe ../frontend/dist)
.\rrhh.exe -web -puerto 8080

# Iniciar en puerto 3002 (coincide con el proxy de Vite en desarrollo)
go run . -web -puerto 3002

# Crear o actualizar usuario de RRHH (y desbloquear si estaba bloqueado)
$env:RRHH_NUEVA_CLAVE = "ClaveSegura123"
go run . -crear-usuario -usuario-correo "usuario@sao6.com.co" -usuario-nombre "NOMBRE COMPLETO" -usuario-cargo "CARGO"
Remove-Item Env:RRHH_NUEVA_CLAVE

# Cargar departamentos y municipios de Colombia (DIVIPOLA) en MariaDB
go run . -cargar-divipola

# Importar a MariaDB candidatos antiguos guardados en descargas/*/candidatos.json
go run . -importar-json

# Procesamiento masivo por consola (sin servidor web)
.\rrhh.exe -antecedentes -sarlaft -ofac -adres -runt -simit -ia -concurrencia 20

# Leer correo una vez o vigilarlo cada 5 minutos
.\rrhh.exe -correo -correo-cada 5m

# Pruebas directas de un solo agente para depuración rápida
.\rrhh.exe -validar-adres "1012345678"
.\rrhh.exe -validar-runt "1012345678" -apellido "PEREZ"
.\rrhh.exe -validar-simit "1012345678"
.\rrhh.exe -validar-cedula "1012345678"        # Procuraduría
.\rrhh.exe -validar-sarlaft "Juan Perez"
.\rrhh.exe -validar-ofac "1012345678"

# Ejecutar pruebas automatizadas de Go
go test ./...
```

---

## 14. Despliegue y rendimiento

1. **Servir el frontend desde Go (muy recomendado)**: Ejecuta `pnpm build` en `frontend/` y arranca `rrhh.exe -web`. Go servirá `../frontend/dist` directamente en el mismo puerto con caché inmutable para `assets/`. Esto evita usar el servidor dev de Vite, que abre decenas de conexiones por recarga y compite con los streams SSE.
2. **Usar HTTPS / HTTP/2 en producción**: Configura `RRHH_TLS_CERT` y `RRHH_TLS_KEY` (o pon un proxy inverso HTTPS como Nginx/Caddy delante). HTTP/2 elimina el límite de 6 conexiones simultáneas del navegador con HTTP/1.1, permitiendo tener múltiples pestañas abiertas con streams SSE sin bloqueos.
3. **Webhook de WhatsApp**: Meta exige una URL pública con **HTTPS** apuntando a `https://<tu-dominio>/api/whatsapp/webhook` suscrita al campo `messages` con el mismo `WHATSAPP_VERIFY_TOKEN` del `.env`. En pruebas locales puedes usar un túnel (`cloudflared` o `ngrok`).
4. **Entorno gráfico para ADRES**: En Windows el agente de ADRES abre Chrome en modo visible fuera de pantalla (`-2000,-2000`) para superar reCAPTCHA Enterprise. Si se despliega en servidor Linux, conviene tener un servidor virtual de pantalla (`xvfb-run` / `DISPLAY`) para mantener la misma tasa de éxito.
5. **Control del proceso automático**: En entornos donde solo quieras lanzar análisis manualmente desde la interfaz web, define `RRHH_AUTOMATICO=false` en el `.env`.
