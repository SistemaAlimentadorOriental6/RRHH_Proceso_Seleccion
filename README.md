# Plataforma de Selección y Validación de Candidatos – RRHH (SAO6)

Sistema integral para **reclutamiento, validación automática en portales gubernamentales, calificación con Inteligencia Artificial y seguimiento del proceso de selección** de operadores y conductores.

La plataforma está dividida en dos aplicaciones principales:

- **Backend (`go-rrhh/`)**: Servicio en **Go** que consulta ofertas y hojas de vida (Computrabajo y correo electrónico), valida automáticamente a cada candidato en portales externos (ADRES, RUNT, SIMIT, Procuraduría, SARLAFT ONU, OFAC, Administremos y SIMA), califica con IA (Gemini u Ollama), gestiona citaciones por WhatsApp y guarda todo de forma segura en **MariaDB/MySQL**.
- **Frontend (`frontend/`)**: Aplicación web en **Svelte 5 + TypeScript + Vite** que muestra el análisis en vivo (incluyendo un diagrama interactivo paso a paso estilo n8n), permite gestionar vacantes, semillero, descartados, citaciones, pruebas de ingreso y validación personal.

---

## Documentación detallada

| Documento | Contenido |
|---|---|
| [Documentación Técnica – Backend](docs/BACKEND.md) | Cómo prende el backend, cómo realiza todas las consultas a páginas externas, cómo funciona el motor de análisis, API REST/SSE, base de datos, migraciones (`001`–`030`), seguridad y comandos. |
| [Documentación Técnica – Frontend](docs/FRONTEND.md) | Stack real (Vite + Svelte 5), estructura por dominios, rutas y roles, funcionamiento de los 7 módulos, estado reactivo, comunicación en tiempo real (SSE) y despliegue. |

---

## Panorama general del sistema

```mermaid
flowchart TB
    subgraph Usuarios["Usuarios"]
        RRHH["Equipo de RRHH / Evaluadores"]
        CAND["Candidatos (web y enlaces públicos)"]
    end

    subgraph App["Plataforma PruebaRRHH"]
        FE["Frontend Web (Svelte 5 + Vite)"]
        BE["Backend Go (go-rrhh API REST + SSE + Motor)"]
    end

    subgraph Datos["Almacenamiento"]
        DB["MariaDB / MySQL (31 migraciones SQL)"]
        S3["Amazon S3 o Disco local (PDFs y evidencias)"]
    end

    subgraph Externos["Portales y Servicios Externos"]
        FUENTES["Fuentes: Computrabajo (Chrome) y Correo (IMAP)"]
        GOB["Validaciones: ADRES, RUNT + OCR, SIMIT, Procuraduría, OFAC, SARLAFT, Administremos, SIMA"]
        IA["Inteligencia Artificial: Gemini o Ollama"]
        COM["Notificaciones: WhatsApp Cloud API (Meta) y Correo SMTP"]
    end

    RRHH --> FE
    CAND --> FE
    FE -->|"HTTP (cookie sesión) + SSE en vivo"| BE
    BE --> DB
    BE --> S3
    BE --> FUENTES
    BE --> GOB
    BE --> IA
    BE <-->|"Envíos y Webhook"| COM
```

---

## Ciclo de vida de un candidato (de punta a punta)

1. **Captación**: El backend entra a **Computrabajo** (con Google Chrome automatizado) y revisa el **buzón de correo (IMAP)** para traer nuevas hojas de vida.
2. **Lectura y extracción**: Descarga el perfil y la hoja de vida (PDF, Word o imagen escaneada) y busca la cédula, edad, género y datos de contacto.
   - Si no encuentra la cédula, **no descarta a la persona**: la deja en pausa y se le puede enviar un enlace seguro (`/validar-datos/<token>`) por correo y WhatsApp para que complete su información.
3. **Validaciones automáticas**: Consulta si cumple las reglas de negocio vigentes (edad, género, reintegro en Administremos, EPS en ADRES, licencia y antigüedad en RUNT con lector OCR de captchas, multas en SIMIT y antecedentes en Procuraduría, SARLAFT ONU y OFAC).
4. **Clasificación y calificación IA**: Clasifica a la persona en **Reclutado P1 (Apto)**, **Semillero**, **Descartado** o **Pendiente**, y si corresponde, la IA califica su hoja de vida de 0 a 100.
5. **Citación por WhatsApp**: Se envía invitación con botones (*Sí asistiré*, *No asistiré*, *Reagendar*). Cuando confirma asistencia, el backend crea automáticamente su acceso para las pruebas de ingreso.
6. **Pruebas y validación personal**: La persona ingresa con su cédula para presentar la prueba de conocimiento, llenar el formulario de selección y firmar el consentimiento informado. Luego el equipo de RRHH registra la prueba técnica de conducción (PESV), la psicosensométrica en SIMA, valoración de fisioterapia, estudio de seguridad (SIES24), carga de documentos PDF y validación SST.

---

## Inicio rápido (cómo prender todo en local)

### 1. Requisitos previos

- **Go** `1.26+`
- **Node.js** `20+` y **pnpm**
- **MariaDB** `10.2+` (recomendado por la sintaxis de las migraciones idempotentes)
- **Google Chrome** instalado (usado por el backend para consultar portales web)
- **Opcionales según uso**:
  - `bin/solve.exe` (Windows) o `bin/solve-linux` (Linux): ya incluidos en el repositorio para resolver captchas del RUNT.
  - **LibreOffice (`soffice`)**: para convertir el consentimiento informado a PDF.
  - **Ghostscript (`gs` / `gswin64c`)**: para comprimir PDFs subidos por candidatos.
  - **Python 3 + PyMuPDF + Tesseract**: mejora la lectura de PDFs complejos o escaneados.

### 2. Preparar la base de datos y migraciones

1. Crea una base de datos vacía en MariaDB (por ejemplo `rrhh_seleccion`).
2. Ejecuta los archivos SQL de `go-rrhh/almacen/migraciones/` en orden numérico del `001` al `030` (ver detalle completo en [docs/BACKEND.md](docs/BACKEND.md#10-base-de-datos-seguridad-y-migraciones)).
3. Configura `go-rrhh/.env` con los datos de conexión (`RRHH_MYSQL_*`) y las dos claves de privacidad (`RRHH_CLAVE_PSEUDONIMOS` y `RRHH_CLAVE_CIFRADO`, cada una de 64 caracteres hexadecimales distintos).

### 3. Crear tu primer usuario de RRHH y cargar municipios (DIVIPOLA)

```powershell
cd go-rrhh

# Cargar departamentos y municipios de Colombia (para el formulario de selección)
go run . -cargar-divipola

# Crear usuario de RRHH (la clave se pasa por variable de entorno para no dejarla en el historial)
$env:RRHH_NUEVA_CLAVE = "TuClaveSegura123"
go run . -crear-usuario -usuario-correo "admin@sao6.com.co" -usuario-nombre "NOMBRE COMPLETO" -usuario-cargo "ANALISTA RRHH"
Remove-Item Env:RRHH_NUEVA_CLAVE
```

### 4. Prender backend y frontend

**Opción A – Modo desarrollo (frontend con recarga en vivo + backend)**

```powershell
# Terminal 1: Backend en el puerto 3002 (el que espera el proxy de Vite)
cd go-rrhh
go run . -web -puerto 3002

# Terminal 2: Frontend en http://localhost:3001
cd frontend
pnpm install
pnpm dev
```

**Opción B – Modo producción / recomendado para máxima fluidez (todo desde Go)**

```powershell
# 1. Compilar el frontend
cd frontend
pnpm install
pnpm build

# 2. Compilar y prender el backend (sirve automáticamente ../frontend/dist en el mismo puerto)
cd ..\go-rrhh
go build -o rrhh.exe .
.\rrhh.exe -web -puerto 8080
```

Luego abre `http://localhost:8080` (o `http://localhost:3001` en modo desarrollo).
