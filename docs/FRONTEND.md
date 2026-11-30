# Documentación Técnica – Frontend

Aplicación web (**SPA**) para la **gestión de reclutamiento, monitoreo en vivo de validaciones y seguimiento del proceso de selección** (`rrhh-frontend`). Desarrollada con **Svelte 5** (modo *runes*), **TypeScript**, **Vite 6** y **CSS nativo modular** (estética minimalista estilo Vuesax), organizada bajo una **arquitectura orientada a dominios** (`src/dominios/`) y conectada al backend en Go mediante **API REST + Server-Sent Events (SSE)**.

---

## Índice

1. [Stack](#1-stack)
2. [Arquitectura](#2-arquitectura)
3. [Estructura de carpetas](#3-estructura-de-carpetas)
4. [Principios SOLID y diseño modular](#4-principios-solid-y-diseño-modular)
5. [Rutas y navegación](#5-rutas-y-navegación)
6. [Dominios y módulos](#6-dominios-y-módulos)
7. [Estado reactivo y comunicación con API](#7-estado-reactivo-y-comunicación-con-api)
8. [Autenticación y control de acceso](#8-autenticación-y-control-de-acceso)
9. [Variables de entorno y proxy](#9-variables-de-entorno-y-proxy)
10. [Comandos y pruebas](#10-comandos-y-pruebas)
11. [Despliegue](#11-despliegue)

---

## 1. Stack

| Tecnología | Versión | Uso |
|---|---|---|
| Svelte | `^5.0.0` (runas nativas) | UI reactiva con `$state`, `$derived`, `$effect`, `$props` y `SvelteMap`/`SvelteSet` |
| TypeScript | `^5.7.0` (`strict: true`) | Tipado estático estricto en modelos, contratos, almacenes y vistas |
| Vite | `^6.0.0` (`@sveltejs/vite-plugin-svelte`) | Bundler, servidor de desarrollo (puerto `3001`) y proxy `/api` |
| CSS nativo (sin Tailwind) | Estándar CSS3 (`src/app.css` + `<style>`) | Tokens globales estilo Vuesax (`--vs-primary-raw`), estilos encapsulados por componente y animaciones fluidas |
| `@hugeicons/svelte` + `core-free-icons` | `^1.1.5` / `^4.3.5` | Sistema completo de iconografía |
| `valibot` | `^1.5.0` | Validación de formularios y esquemas en pruebas de conocimiento y conducción |
| `svelte-french-toast` | `^1.2.0` | Notificaciones tipo *toast* |
| `@bible-strong/avatar-web` | `^0.1.0` | Avatar interactivo **"Adi"** que acompaña y anima el análisis en vivo |
| Vitest + Testing Library + jsdom | `3.2.4` / `5.2.8` / `26.1.0` | Pruebas unitarias de lógica, almacenes, adaptadores HTTP/SSE y vistas |

> **Nota importante**: Este frontend es una **SPA pura con Vite + Svelte 5** (montada en `src/main.ts`), **no usa SvelteKit ni Tailwind CSS**. El enrutamiento se maneja con una clase propia ligera sobre la History API del navegador (`enrutadorPanel.svelte.ts`).

---

## 2. Arquitectura

```mermaid
flowchart TB
    U["Usuario / Navegador (RRHH o Candidato)"] --> APP["App.svelte + EnrutadorPanel (History API)"]
    APP --> GS["GuardiaSesion (verifica cookie HttpOnly y rol)"]
    GS -->|"Públicas (sin login)"| PUB["Validación de datos (/validar-datos) y Carga de PDFs"]
    GS -->|"Panel protegido (/dashboard/*)"| LAY["LayoutPanelPrincipal (BarraLateral + EncabezadoPrincipal)"]
    LAY --> DOM["Vistas y Componentes de los 7 Dominios"]
    DOM --> EST["Almacenes Reactivos (.svelte.ts con Runes)"]
    EST --> INF["Infraestructura: clienteHttp + clienteAnalisisSse"]
    INF -->|"HTTP + Cookie HttpOnly + ETag/304"| BE["Backend Go (/api/* y /api/v2/*)"]
    INF -->|"SSE en tiempo real"| SSE["Streams Go (/api/v2/cambios y /api/v2/jobs/:id/eventos)"]
```

### Flujo de capas

1. **Entrada y enrutamiento (`App.svelte`, `compartido/estado/`)**: `EnrutadorPanel` interpreta la URL del navegador y calcula el módulo activo, las migas de pan y el título; `GuardiaSesion` comprueba la sesión antes de habilitar cualquier carga del panel.
2. **Capa compartida (`src/compartido/`)**: Reúne el layout principal, navegación, cliente HTTP centralizado (`clienteHttp.ts`), transiciones/animaciones (`transicionPagina.ts`, `morphDesdeOrigen.ts`) y componentes de formulario reutilizables.
3. **Dominios (`src/dominios/`)**: Agrupa la aplicación en **7 áreas funcionales** (`autenticacion`, `candidatos`, `configuracion`, `pruebas`, `reclutamiento`, `seleccion`, `validacionPersonal`). El dominio núcleo (`candidatos`) aplica además arquitectura limpia/hexagonal separando `contratos/`, `dominio/`, `estado/`, `infraestructura/` y `vistas/`.

---

## 3. Estructura de carpetas

```text
frontend/
├── index.html                           # Plantilla HTML (fuentes Poppins/Inter/Outfit y no-referrer)
├── vite.config.ts                       # Puerto dev 3001 y proxy /api -> http://localhost:3002
├── vitest.config.ts                     # Configuración de pruebas unitarias (jsdom + Svelte 5)
├── public/                              # Logos, fondos y señales viales usadas en la prueba de conocimiento
└── src/
    ├── main.ts                          # Montaje raíz de Svelte 5
    ├── app.css                          # Paleta Vuesax, sombras, inputs y modales globales
    ├── App.svelte                       # Orquestador de vistas, transiciones y guardia de rutas
    ├── kirby.avatar.json                # Definición del avatar animado "Adi"
    ├── compartido/
    │   ├── configuracion/
    │   │   └── navegacion.config.ts     # Menú lateral, rutas base y menú de Configuración
    │   ├── estado/
    │   │   ├── enrutadorPanel.svelte.ts # Enrutador SPA sobre History API y migas de pan
    │   │   └── guardiaSesion.svelte.ts  # Verificación de sesión, roles y limpieza en 401/logout
    │   ├── servicios/
    │   │   └── clienteHttp.ts           # Fetch con cookies, ETag/304, errores v1/v2 y blobs
    │   ├── layouts/
    │   │   └── LayoutPanelPrincipal.svelte
    │   ├── animaciones/                 # transicionPagina.ts y morphDesdeOrigen.ts
    │   └── componentes/                 # BarraLateral, EncabezadoPrincipal, selectores, fechas, esqueletos
    └── dominios/
        ├── autenticacion/               # Login (RRHH por correo/clave o candidato por cédula)
        ├── candidatos/                  # Núcleo en vivo: vacantes, lienzo n8n, resultados, descartados, asistencia
        │   ├── contratos/               # Interfaces y puertos (RepositorioVacantes, MonitorAnalisisEnVivo)
        │   ├── dominio/                 # Lógica pura: KPIs, evaluación de etapas, identidad y grafo n8n
        │   ├── estado/                  # Almacenes reactivos (.svelte.ts) para vacantes, candidatos y jobs
        │   ├── infraestructura/         # Adaptadores HTTP, SSE, descargas y cola de concurrencia
        │   ├── servicios/               # Asistencia, reanálisis, animación de descarte y sonidos de Adi
        │   ├── componentes/             # LienzoFlujoN8n, NodoFlujoN8n, AvatarAnalisis, modales y tarjetas
        │   └── vistas/                  # 6 vistas principales (incluye /validar-datos/:token pública)
        ├── configuracion/               # Parámetros de aceptación versionados y calendario de citaciones
        ├── pruebas/                     # Prueba de conocimiento, consentimiento con firma y prueba PESV
        ├── seleccion/                   # Formulario de selección (entrevista) y carga pública de PDFs
        ├── validacionPersonal/          # Expediente semanal de confirmados con 10 pestañas
        └── reclutamiento/               # Maqueta local de vacantes/ranking (sin conexión a backend)
```

---

## 4. Principios SOLID y diseño modular

| Principio | Aplicación en el frontend |
|---|---|
| **S** (Responsabilidad única) | Separación clara entre lógica pura (`dominio/`), estado reactivo (`estado/*.svelte.ts`), llamadas de red (`infraestructura/`), navegación (`enrutadorPanel`), seguridad (`guardiaSesion`) y presentación (`vistas/` y `componentes/`). |
| **O** (Abierto/Cerrado) | Nuevos módulos del panel se agregan como un nuevo dominio en `src/dominios/` y se registran en `navegacion.config.ts` y `enrutadorPanel.svelte.ts` sin alterar el cliente HTTP ni otros dominios. |
| **L / I** (Sustitución / Segregación) | Contratos pequeños y específicos en `candidatos/contratos/` (`RepositorioVacantes`, `RepositorioCandidatos`, `MonitorAnalisisEnVivo`, `IServicioAutenticacion`) que permiten sustituir implementaciones reales por mocks en Vitest. |
| **D** (Inversión de dependencias) | Todos los almacenes principales (`AlmacenVacantes`, `AlmacenCandidatosVacante`, `AlmacenEjecucionAnalisis`, `GuardiaSesion`, `EnrutadorPanel`) reciben sus dependencias por constructor con valores por defecto, desacoplándose del navegador y de `fetch`. |

---

## 5. Rutas y navegación

El enrutador clasifica todas las rutas en tres grupos:

| Grupo / Ruta | Acceso permitido | Vista y comportamiento |
|---|---|---|
| `/validar-datos/:token` | **Público** (enlace único) | `VistaValidacionDatosCandidato`: permite al candidato sin cédula completar documento, fecha de nacimiento y política de datos. |
| `/usuario/carga-documentos?usuario=<id>` | **Público** (enlace WhatsApp) | `VistaCargaDocumentos`: carga por lotes de hasta 10 tipos de PDFs (máx. 40 MB por archivo) con barra de progreso y reintentos. |
| `/login` | Público | `VistaInicioSesion`: si se escribe correo + clave entra como RRHH; si se escriben solo dígitos (6–12) entra como candidato con su cédula. |
| `/dashboard/candidatos/validacion-logs` (`/:idVacante`, `/:slug`, `/resultados`) | Equipo RRHH | `VistaVacantesEnVivo`, `VistaValidacionCandidatosLogs` (lienzo n8n) y `VistaResultadosCandidato`. |
| `/dashboard/semillero`, `/dashboard/pendientes`, `/dashboard/descartados` | Equipo RRHH | `VistaDescartados` (reutilizada para las 3 bandejas transversales, con herramienta de reanálisis masivo). |
| `/dashboard/calendario-asistencia` | Equipo RRHH | `VistaCalendarioAsistencia`: vista semanal de personas que confirmaron cita por WhatsApp. |
| `/dashboard/pruebas/conocimiento` | **RRHH y Candidatos** | `VistaPruebaConocimiento`: evaluación teórica de seguridad vial y tránsito. |
| `/dashboard/pruebas/formulario-seleccion` | **RRHH y Candidatos** | `VistaFormularioSeleccion`: entrevista multipaso con municipios de Colombia (DIVIPOLA). |
| `/dashboard/pruebas/consentimiento-informado` | **RRHH y Candidatos** | `VistaConsentimientoInformado`: autorización legal con firma digital en `<canvas>`. |
| `/dashboard/validacion-personal` (`/:fecha/:postulacionId/:seccion`) | Equipo RRHH | `VistaValidacionPersonal` y `VistaDetallePersonaValidacion` (expediente con 10 pestañas). |
| `/dashboard/pruebas-pesv/tecnica-conduccion` | Equipo RRHH | `VistaPruebaTecnicaConduccion`: formato PESV de pista (trenza / zig-zag). |
| `/dashboard/configuracion/parametros` y `.../parametros-citaciones` | Equipo RRHH | Accesibles desde el botón **Configuración** del encabezado (`VistaParametrosAceptacion` y `VistaCalendarioCitaciones`). |
| `/dashboard/pruebas/resultados-*` | Equipo RRHH | Vistas de tabla de resultados de conocimiento, formulario y consentimiento (rutas activas en el enrutador). |

---

## 6. Dominios y módulos

- **`autenticacion`**: Pantalla de ingreso, validación dual (correo/contraseña vs cédula numérica) y comunicación con `/api/auth/*`.
- **`candidatos`** *(módulo principal)*:
  - **Vacantes en vivo**: lista de vacantes y grupos (como Operador/Conductor), sincronización con Computrabajo, carril de cola en tiempo real y el avatar animado **Adi** (`AvatarAnalisis.svelte` + `descarteAnimado.svelte.ts`) que reacciona y transporta visualmente las tarjetas terminadas a su bandeja.
  - **Lienzo interactivo estilo n8n** (`LienzoFlujoN8n.svelte` + `constructorNodosFlujo.ts`): dibuja el recorrido completo de un candidato (las 10 etapas + nodos condicionales de cédula, edad, recuperación de contacto y citación WhatsApp) con cables SVG animados, pan/zoom, arrastre de nodos y modal de inspección con pestañas de **datos**, **captura visual del portal** y **JSON crudo**.
  - **Resultados, bandejas y asistencia**: ficha de puntuación IA en 4 ejes, versión exacta de reglas aplicadas (`TarjetaReglasAplicadas`), bandejas de semillero/pendientes/descartados con simulación de reanálisis y calendario semanal de asistencia.
- **`configuracion`**: Editor de parámetros de aceptación versionados (`v1`, `v2`…) y calendario mensual (`VistaCalendarioCitaciones`) para habilitar días hábiles y horas de citación.
- **`pruebas`**: Prueba teórica de conocimiento (validada con `valibot`), consentimiento informado con lienzo táctil/mouse de firma PNG (descargable en formato oficial `FT-RH-04` PDF) y formato de prueba técnica de conducción PESV.
- **`seleccion`**: Formulario de selección de varios pasos (consulta DIVIPOLA para departamentos/municipios y precarga datos del candidato) y portal público de carga de documentos PDF con `XMLHttpRequest` para mostrar porcentaje real de subida.
- **`validacionPersonal`**: Seguimiento semanal de personas confirmadas y expediente con **10 pestañas sincronizadas con la URL** y carga bajo demanda (*lazy*): *Resumen*, *Entrevista*, *Psicosensométrica (registro + informe PDF de SIMA)*, *Psicotécnica*, *Consentimiento*, *Prueba de conocimiento*, *Prueba técnica*, *Fisioterapeuta*, *SIES24 (Estudio de seguridad)* y *Notificación exámenes / Validación SST*.
- **`reclutamiento`**: Maqueta estática local de vacantes y ranking IA (sin conexión al backend; oculta del menú lateral actual).

---

## 7. Estado reactivo y comunicación con API

### Estado reactivo (Svelte 5 Runes)
En lugar de stores tradicionales de Svelte 4, el estado vive en clases reactivas dentro de archivos `.svelte.ts`:
- `almacenVacantes.svelte.ts`: catálogo de vacantes y grupos con caché `ETag`/`304`, `AbortController` y sincronización con Computrabajo.
- `almacenContadoresNavegacion.svelte.ts`: deriva automáticamente los contadores numéricos de la barra lateral.
- `almacenCandidatosVacante.svelte.ts`: indexa candidatos en un `SvelteMap` por `identidadEstable`, maneja paginación y aplica parches en vivo sin sobrescribir candidatos que están analizándose.
- `almacenEjecucionAnalisis.svelte.ts`: controla jobs de análisis v2, conflictos `409` si ya hay otro análisis corriendo y la cola de reanálisis.
- `servicioFlujoEnVivo.svelte.ts`: carga estado de solicitud de datos y citación WhatsApp para el candidato abierto en el lienzo.

### Cliente HTTP (`src/compartido/servicios/clienteHttp.ts`)
- Usa `fetch` nativo apuntando a `BASE_API` (`VITE_API_URL`, vacío por defecto para usar el mismo origen o el proxy de Vite).
- Envía siempre `credentials: 'include'` en rutas protegidas para adjuntar la cookie `HttpOnly` de sesión.
- Soporta **`304 Not Modified`** (cuando nada cambió en el servidor, no vuelve a procesar JSON) e interpreta errores tanto de API v1 como v2 en `ErrorApi`.
- Ante cualquier `401 Unauthorized` (fuera de `/api/auth/*`), dispara el evento global `rrhh:sesion-expirada` para que `GuardiaSesion` limpie la app y vuelva a `/login`.
- Incluye `colaConcurrencia.ts` para limitar peticiones simultáneas y no saturar el tope de 6 conexiones HTTP/1.1 del navegador.

### Dos canales en tiempo real (SSE – `clienteAnalisisSse.ts`)
1. **Canal global (`GET /api/v2/cambios`)**: permanece abierto mientras el usuario RRHH está en el panel. Recibe avisos de cambios en BD, vacantes actualizadas, reanudaciones completadas y jobs iniciados por otros usuarios (a los que se une automáticamente). Si cae, reconecta a los 3 segundos.
2. **Canal de análisis (`POST /api/v2/vacantes/:id/analisis` → `GET /api/v2/jobs/:id/eventos?desde=N`)**: primero crea o recupera el job de forma idempotente y luego abre un stream de solo lectura que entrega eventos etapa por etapa (`candidato.descubierto`, `candidato.etapa`, `candidato.completo`, `candidato.guardado`, `resumen`, `job.completado`, etc.).
3. **Ahorro de conexiones**: si el usuario cambia de pestaña por más de **15 segundos** (`visibilitychange`), el frontend pausa temporalmente ambos streams SSE y al volver reconecta exactamente desde el último evento recibido (`?desde=N`).

---

## 8. Autenticación y control de acceso

1. El frontend **nunca guarda tokens en `localStorage` ni `sessionStorage`**: la sesión vive únicamente en la cookie `HttpOnly` (`rrhh_sesion`) administrada por el backend.
2. Al abrir la app, `GuardiaSesion.verificarSesion()` consulta `GET /api/auth/yo` (excepto en las dos rutas públicas `/validar-datos/*` y `/usuario/carga-documentos`).
3. El control de acceso en frontend distingue **dos roles**:
   - **`candidato`** (`usuario.rol === 'candidato'`): solo puede entrar a las 3 vistas de *Prueba nuevos* (Prueba de conocimiento, Formulario de selección y Consentimiento informado). Cualquier otra URL `/dashboard/*` redirige automáticamente a `/dashboard/pruebas/conocimiento`. Se ocultan el resto del menú lateral y el botón de Configuración, y sus datos de identidad vienen precargados y bloqueados.
   - **Equipo RRHH** (`usuario.rol !== 'candidato'`, por defecto `'rrhh'`): accede al panel completo de reclutamiento, validación personal, pruebas PESV y configuración. El campo `cargo` solo se muestra de forma informativa en la tarjeta de perfil de la barra lateral.

---

## 9. Variables de entorno y proxy

| Variable / Configuración | Uso | Defecto |
|---|---|---|
| `VITE_API_URL` | URL base del backend (opcional; si se deja vacía usa el mismo origen o el proxy de Vite) | `""` (mismo origen) |
| Proxy en `vite.config.ts` | Redirige `/api/*` en desarrollo hacia el backend local | `http://localhost:3002` |
| Puerto de desarrollo (`vite.config.ts`) | Puerto del servidor `pnpm dev` | `3001` |

> **Tip para desarrollo local**: Como el proxy de Vite apunta a `http://localhost:3002`, al trabajar con `pnpm dev` recuerda prender el backend en ese mismo puerto (`go run . -web -puerto 3002`), o define `VITE_API_URL=http://localhost:8080`.

---

## 10. Comandos y pruebas

Todos los comandos se ejecutan dentro de `frontend/`:

```powershell
# Instalar dependencias
pnpm install

# Servidor de desarrollo (http://localhost:3001 con proxy /api -> :3002)
pnpm dev

# Verificación de tipos TypeScript y Svelte
pnpm check

# Compilar para producción (genera frontend/dist/)
pnpm build

# Previsualizar el build compilado
pnpm preview

# Ejecutar los 23 archivos de pruebas unitarias (Vitest)
pnpm test

# Ejecutar pruebas en modo observador
pnpm test:watch
```

Las pruebas actuales (`vitest`) cubren toda la capa compartida (`BarraLateral`, `enrutadorPanel`, `guardiaSesion`, `clienteHttp`) y las 5 capas del dominio `candidatos` (dominio, estado, infraestructura, componentes y vistas).

---

## 11. Despliegue

El despliegue recomendado **no requiere un servidor web separado para el frontend**:

1. Compila la aplicación dentro de `frontend/`:
   ```powershell
   pnpm install
   pnpm build
   ```
2. Esto genera la carpeta `frontend/dist/` con `index.html` y los archivos de `assets/` con hash de versión.
3. Al encender el backend en `go-rrhh/` (`.\rrhh.exe -web`), Go detecta automáticamente `../frontend/dist` (o la ruta que pongas en `RRHH_FRONTEND_DIR`) y sirve:
   - Todos los archivos estáticos de `assets/` con caché larga inmutable (`max-age=31536000, immutable`).
   - `index.html` con `no-cache` para cualquier ruta del SPA (`/dashboard/*`, `/validar-datos/*`, etc.).
   - Toda la API `/api/*` en el mismo origen, evitando problemas de CORS y simplificando cookies `SameSite=Strict`.
