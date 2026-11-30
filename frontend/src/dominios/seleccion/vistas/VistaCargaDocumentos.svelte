<script lang="ts">
  import { onMount } from "svelte";
  import { flip } from "svelte/animate";
  import { fly, slide } from "svelte/transition";
  import { cubicOut } from "svelte/easing";
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Cancel01Icon, CheckmarkCircle02Icon, Delete02Icon, Pdf01Icon, Upload04Icon } from "@hugeicons/core-free-icons";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import { morphDesdeOrigen, type ParCompartido } from "../../../compartido/animaciones/morphDesdeOrigen";
  import {
    SECCIONES_DOCUMENTOS,
    errorDeArchivo,
    formatearBytes,
    type DocumentoCargado
  } from "../modelos/documentosCandidato";
  import { borrarDocumento, cargarDocumentos, subirDocumento } from "../servicios/documentosCandidato";

  // Página pública que abre la persona desde WhatsApp: /usuario/carga-documentos?usuario=<id de la postulación>.
  const usuario = new URLSearchParams(window.location.search).get("usuario") ?? "";

  type Fase = "cargando" | "listo" | "invalido" | "sin_conexion";
  let fase = $state<Fase>("cargando");
  let mensajeFase = $state("");
  let nombre = $state("");
  let maxPorTipo = $state(10);
  /** Lo que ya está guardado en el servidor. */
  let documentos = $state<DocumentoCargado[]>([]);

  /** Un PDF elegido que aún no se envió: vive solo en este navegador hasta pulsar "Enviar documentos". */
  interface Preparado {
    clave: string;
    tipo: string;
    archivo: File;
    estado: "listo" | "en_cola" | "subiendo" | "error";
    progreso: number;
    error: string;
  }
  let preparados = $state<Preparado[]>([]);
  let enviando = $state(false);
  let totalLote = $state(0);
  let hechosLote = $state(0);
  let errores = $state<Record<string, string>>({});
  let quitando = $state<Record<string, boolean>>({});
  let arrastrando = $state("");

  type ConfirmacionEliminar =
    | { clase: "enviado"; doc: DocumentoCargado; nombre: string }
    | { clase: "preparado"; clave: string; nombre: string };

  let confirmacionPendiente = $state<ConfirmacionEliminar | null>(null);
  let botonOrigenEliminarRef = $state<HTMLButtonElement | null>(null);
  let posicionPanelEliminar = $state<{ top: number; right: number }>({ top: 16, right: 16 });

  const { apertura: morphAperturaEliminar, cierre: morphCierreEliminar } = morphDesdeOrigen({
    origen: () => botonOrigenEliminarRef,
    ventana: ".ventana-morph-eliminar",
    contenido: ".contenido-morph-eliminar",
    duracionApertura: 360,
    duracionCierre: 260,
    compartidos: (nodo) => {
      const pares: ParCompartido[] = [];
      const svgOrigen = botonOrigenEliminarRef?.querySelector("svg") as HTMLElement | null;
      const svgDestino = nodo.querySelector('[data-shared="icono"] svg') as HTMLElement | null;
      if (svgOrigen && svgDestino) pares.push({ origen: svgOrigen, destino: svgDestino });
      return pares;
    },
  });

  const primerNombre = $derived(nombre.trim().split(/\s+/)[0] ?? "");
  const obligatorias = SECCIONES_DOCUMENTOS.filter((s) => !s.opcional);
  const completas = $derived(obligatorias.filter((s) => documentos.some((d) => d.tipo === s.tipo)).length);
  const porcentaje = $derived(Math.round((completas / obligatorias.length) * 100));
  const documentosDe = (tipo: string) => documentos.filter((d) => d.tipo === tipo);
  const preparadosDe = (tipo: string) => preparados.filter((p) => p.tipo === tipo);
  const hayFallos = $derived(preparados.some((p) => p.estado === "error"));

  onMount(() => {
    void cargar();
  });

  async function cargar(): Promise<void> {
    fase = "cargando";
    if (!usuario) {
      fase = "invalido";
      mensajeFase = "Este enlace no es válido. Abre el enlace que te enviamos por WhatsApp.";
      return;
    }
    try {
      const estado = await cargarDocumentos(usuario);
      nombre = estado.nombre;
      maxPorTipo = estado.max_por_tipo;
      documentos = estado.documentos;
      fase = "listo";
    } catch (error) {
      const codigo = (error as { codigo?: number }).codigo;
      if (codigo === 404 || codigo === 400) {
        fase = "invalido";
        mensajeFase = "Este enlace no es válido. Abre el enlace que te enviamos por WhatsApp.";
      } else {
        fase = "sin_conexion";
        mensajeFase = error instanceof Error ? error.message : "No pudimos cargar la página.";
      }
    }
  }

  /** Elegir archivos solo los prepara: se validan aquí y se envían todos juntos con el botón. */
  function elegir(tipo: string, archivos: FileList | File[] | null): void {
    if (!archivos || archivos.length === 0 || enviando) return;
    if (documentosDe(tipo).length + preparadosDe(tipo).length > 0) return;
    const seccion = SECCIONES_DOCUMENTOS.find((s) => s.tipo === tipo);
    if (!seccion) return;
    errores = { ...errores, [tipo]: "" };
    let nuevos = Array.from(archivos);
    for (const archivo of nuevos) {
      const problema = errorDeArchivo(archivo);
      if (problema) {
        errores = { ...errores, [tipo]: `${archivo.name}: ${problema}` };
        return;
      }
    }
    if (seccion.multiple) {
      const yaElegidos = preparadosDe(tipo);
      nuevos = nuevos.filter((a) => !yaElegidos.some((p) => p.archivo.name === a.name && p.archivo.size === a.size));
      const cupo = maxPorTipo - documentosDe(tipo).length - yaElegidos.length;
      if (nuevos.length > cupo) {
        errores = { ...errores, [tipo]: `Solo puedes tener ${maxPorTipo} archivos en este documento.` };
        nuevos = nuevos.slice(0, Math.max(cupo, 0));
      }
      if (nuevos.length === 0) return;
    } else {
      // Una sección de un solo archivo: el nuevo reemplaza al que estaba elegido (y, al enviar, al ya guardado).
      nuevos = nuevos.slice(0, 1);
      preparados = preparados.filter((p) => p.tipo !== tipo);
    }
    preparados = [
      ...preparados,
      ...nuevos.map((archivo) => ({ clave: crypto.randomUUID(), tipo, archivo, estado: "listo" as const, progreso: 0, error: "" }))
    ];
  }

  function descartar(clave: string): void {
    if (enviando) return;
    preparados = preparados.filter((p) => p.clave !== clave);
  }

  function actualizar(clave: string, cambios: Partial<Preparado>): void {
    preparados = preparados.map((p) => (p.clave === clave ? { ...p, ...cambios } : p));
  }

  /** Envía todo lo preparado, un archivo a la vez (en paralelo se repartirían el mismo internet y todos tardarían más). */
  async function enviarTodo(): Promise<void> {
    if (enviando || preparados.length === 0) return;
    enviando = true;
    errores = {};
    const lote = preparados.map((p) => p.clave);
    totalLote = lote.length;
    hechosLote = 0;
    preparados = preparados.map((p) => ({ ...p, estado: "en_cola", progreso: 0, error: "" }));
    let fallidos = 0;
    for (const clave of lote) {
      const p = preparados.find((x) => x.clave === clave);
      if (!p) continue;
      actualizar(clave, { estado: "subiendo" });
      try {
        const guardado = await subirDocumento(usuario, p.tipo, p.archivo, (n) => actualizar(clave, { progreso: n }));
        const multiple = SECCIONES_DOCUMENTOS.find((s) => s.tipo === p.tipo)?.multiple;
        documentos = [...(multiple ? documentos : documentos.filter((d) => d.tipo !== p.tipo)), guardado];
        preparados = preparados.filter((x) => x.clave !== clave);
      } catch (error) {
        fallidos++;
        actualizar(clave, { estado: "error", error: error instanceof Error ? error.message : "No fue posible enviar el archivo." });
      }
      hechosLote++;
    }
    enviando = false;
    if (fallidos === 0) toast.success("¡Listo! Enviamos tus documentos.");
    else toast.error(`${fallidos === 1 ? "Un documento no se pudo enviar" : `${fallidos} documentos no se pudieron enviar`}. Pulsa "Reintentar" para volver a enviarlos.`);
  }

  async function quitar(doc: DocumentoCargado): Promise<void> {
    if (quitando[doc.id] || enviando) return;
    quitando = { ...quitando, [doc.id]: true };
    errores = { ...errores, [doc.tipo]: "" };
    try {
      await borrarDocumento(usuario, doc.id);
      documentos = documentos.filter((d) => d.id !== doc.id);
    } catch (error) {
      errores = { ...errores, [doc.tipo]: error instanceof Error ? error.message : "No fue posible quitar el archivo." };
    } finally {
      const { [doc.id]: _omitido, ...resto } = quitando;
      quitando = resto;
    }
  }

  function alSoltar(e: DragEvent, tipo: string): void {
    e.preventDefault();
    arrastrando = "";
    elegir(tipo, e.dataTransfer?.files ?? null);
  }

  /** Avisa antes de cerrar la página si hay archivos elegidos sin enviar: se perderían. */
  function alSalir(e: BeforeUnloadEvent): void {
    if (preparados.length > 0) e.preventDefault();
  }

  function abrirConfirmacionEliminar(item: ConfirmacionEliminar, evento: MouseEvent): void {
    if (enviando) return;
    const boton = evento.currentTarget as HTMLButtonElement | null;
    if (boton) {
      botonOrigenEliminarRef = boton;
      const rect = boton.getBoundingClientRect();
      const altoEstimado = 210;
      const top = Math.min(Math.max(12, rect.top - 12), Math.max(12, window.innerHeight - altoEstimado));
      const right = Math.max(12, window.innerWidth - rect.right - 8);
      posicionPanelEliminar = { top, right };
    }
    confirmacionPendiente = item;
  }

  function cerrarConfirmacionEliminar(): void {
    confirmacionPendiente = null;
  }

  function confirmarEliminacion(): void {
    const pendiente = confirmacionPendiente;
    if (!pendiente) return;
    confirmacionPendiente = null;
    if (pendiente.clase === "enviado") {
      void quitar(pendiente.doc);
    } else {
      // Deja que el panel termine de plegarse sobre el botón antes de contraer la fila.
      setTimeout(() => descartar(pendiente.clave), 200);
    }
  }

  const textoEstado = (p: Preparado) =>
    p.estado === "listo" ? "Sin enviar" : p.estado === "en_cola" ? "En espera" : p.estado === "error" ? "No se envió" : p.progreso < 100 ? `${p.progreso}%` : "Guardando…";
</script>

<svelte:head>
  <title>Carga de documentos · SAO6</title>
</svelte:head>

<svelte:window
  onbeforeunload={alSalir}
  onkeydown={(e) => e.key === "Escape" && confirmacionPendiente && cerrarConfirmacionEliminar()}
/>

<main class="pagina">
  <header class="encabezado">
    <span class="marca">Sistema Alimentador Oriental · SAO6</span>
    <h1>Carga tus documentos</h1>
    {#if fase === "listo"}
      <p>
        {primerNombre ? `Hola, ${primerNombre}. ` : ""}Elige cada documento en <strong>PDF</strong> (máximo <strong>40 MB</strong> por archivo) y, al terminar, envíalos todos con el botón de abajo.
      </p>
      <div class="progreso" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={porcentaje} aria-label="Avance de carga">
        <div class="barra"><span style:width="{porcentaje}%"></span></div>
        <span class="progreso-texto">{completas} de {obligatorias.length} documentos obligatorios enviados</span>
      </div>
    {/if}
  </header>

  {#if fase === "cargando"}
    <div class="lista" aria-busy="true" aria-label="Cargando">
      {#each Array(4) as _}
        <div class="tarjeta"><Esqueleto ancho="55%" alto="16px" /><Esqueleto alto="12px" /><Esqueleto alto="76px" radio="16px" /></div>
      {/each}
    </div>
  {:else if fase !== "listo"}
    <div class="aviso" role="alert">
      <p>{mensajeFase}</p>
      {#if fase === "sin_conexion"}<button type="button" class="boton-premium" onclick={cargar}>Reintentar</button>{/if}
    </div>
  {:else}
    <ol class="lista">
      {#each SECCIONES_DOCUMENTOS as seccion, i (seccion.tipo)}
        {@const enviadosSeccion = documentosDe(seccion.tipo)}
        {@const elegidos = preparadosDe(seccion.tipo)}
        {@const completa = enviadosSeccion.length > 0}
        <li class="tarjeta" class:completa in:fly={{ y: 10, duration: 260, delay: Math.min(i, 6) * 40, easing: cubicOut }}>
          <div class="cabecera-tarjeta">
            <span class="numero" class:hecho={completa}>
              {#if completa}<HugeiconsIcon icon={CheckmarkCircle02Icon} size={18} strokeWidth={2.2} />{:else}{i + 1}{/if}
            </span>
            <div class="titulo-bloque">
              <h2>{seccion.titulo}{#if seccion.opcional}<span class="etiqueta-opcional">Opcional</span>{/if}</h2>
              <p>{seccion.ayuda}</p>
            </div>
          </div>

          {#if enviadosSeccion.length > 0 || elegidos.length > 0}
            <ul class="archivos">
              {#each enviadosSeccion as doc (doc.id)}
                <li
                  class="archivo"
                  class:quitando={quitando[doc.id]}
                  animate:flip={{ duration: 220 }}
                  transition:slide={{ duration: 220, easing: cubicOut }}
                >
                  <HugeiconsIcon icon={Pdf01Icon} size={18} strokeWidth={1.8} />
                  <span class="nombre-archivo">{doc.nombre}</span>
                  <span class="peso">{formatearBytes(doc.bytes)}</span>
                  <span class="estado" class:enviado={!quitando[doc.id]} class:quitando-estado={quitando[doc.id]}>
                    {quitando[doc.id] ? "Quitando…" : "Enviado"}
                  </span>
                  <button
                    type="button"
                    class="quitar"
                    aria-label="Quitar {doc.nombre}"
                    disabled={quitando[doc.id] || enviando}
                    onclick={(e) => abrirConfirmacionEliminar({ clase: "enviado", doc, nombre: doc.nombre }, e)}
                  >
                    <HugeiconsIcon icon={Delete02Icon} size={16} strokeWidth={1.9} />
                  </button>
                </li>
              {/each}
              {#each elegidos as p (p.clave)}
                <li class="archivo" animate:flip={{ duration: 220 }} transition:slide={{ duration: 220, easing: cubicOut }}>
                  <HugeiconsIcon icon={Pdf01Icon} size={18} strokeWidth={1.8} />
                  <span class="nombre-archivo">{p.archivo.name}</span>
                  <span class="peso">{formatearBytes(p.archivo.size)}</span>
                  <span class="estado" class:fallo={p.estado === "error"}>{textoEstado(p)}</span>
                  <button
                    type="button"
                    class="quitar"
                    aria-label="Quitar {p.archivo.name}"
                    disabled={enviando}
                    onclick={(e) => abrirConfirmacionEliminar({ clase: "preparado", clave: p.clave, nombre: p.archivo.name }, e)}
                  >
                    <HugeiconsIcon icon={Delete02Icon} size={16} strokeWidth={1.9} />
                  </button>
                  {#if p.estado === "subiendo"}
                    <span class="barra-subida fila"><span style:width="{p.progreso}%"></span></span>
                  {/if}
                  {#if p.estado === "error"}
                    <span class="error fila" role="alert">{p.error}</span>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}

          {#if enviadosSeccion.length + elegidos.length === 0}
            <label
              class="zona"
              class:arrastrando={arrastrando === seccion.tipo}
              class:ocupada={enviando}
              transition:slide={{ duration: 220, easing: cubicOut }}
              ondragover={(e) => {
                e.preventDefault();
                arrastrando = seccion.tipo;
              }}
              ondragleave={() => (arrastrando = "")}
              ondrop={(e) => alSoltar(e, seccion.tipo)}
            >
              <input
                type="file"
                accept="application/pdf,.pdf"
                multiple={seccion.multiple}
                disabled={enviando}
                onchange={(e) => {
                  elegir(seccion.tipo, e.currentTarget.files);
                  e.currentTarget.value = "";
                }}
              />
              <HugeiconsIcon icon={Upload04Icon} size={20} strokeWidth={1.9} />
              <span class="zona-texto">
                Elegir PDF
                <small>o arrástralo aquí</small>
              </span>
            </label>
          {/if}

          {#if errores[seccion.tipo]}
            <p class="error" role="alert" transition:slide={{ duration: 180 }}>{errores[seccion.tipo]}</p>
          {/if}
        </li>
      {/each}
    </ol>
    <p class="pie">Lo que ya enviaste queda guardado: puedes cerrar la página y volver con el mismo enlace.</p>
  {/if}
</main>

{#if fase === "listo" && preparados.length > 0}
  <div class="barra-envio" transition:fly={{ y: 24, duration: 240, easing: cubicOut }}>
    <div class="barra-envio-contenido">
      <span class="barra-envio-texto">
        {#if enviando}
          Enviando {Math.min(hechosLote + 1, totalLote)} de {totalLote}… no cierres esta página
        {:else}
          {preparados.length} {preparados.length === 1 ? "documento listo" : "documentos listos"} para enviar
        {/if}
      </span>
      <button type="button" class="boton-premium boton-enviar" disabled={enviando} aria-busy={enviando} onclick={enviarTodo}>
        {enviando ? "Enviando…" : hayFallos ? "Reintentar" : "Enviar documentos"}
      </button>
    </div>
  </div>
{/if}

{#if confirmacionPendiente}
  <div
    class="capa-morph-eliminar"
    style:--morph-top="{posicionPanelEliminar.top}px"
    style:--morph-right="{posicionPanelEliminar.right}px"
    in:morphAperturaEliminar
    out:morphCierreEliminar
  >
    <button
      type="button"
      class="tinte-fondo-morph"
      aria-label="Cancelar eliminación"
      onclick={cerrarConfirmacionEliminar}
    ></button>

    <div
      class="ventana-morph-eliminar"
      role="dialog"
      aria-modal="true"
      aria-label="Confirmar eliminación de documento"
    >
      <div class="contenido-morph-eliminar">
        <div class="cabecera-morph-eliminar">
          <div class="identidad-morph-eliminar">
            <span class="insignia-icono-morph peligro" data-shared="icono">
              <HugeiconsIcon icon={Delete02Icon} size={18} strokeWidth={2.1} />
            </span>
            <div class="textos-cabecera-morph">
              <span class="titulo-morph-eliminar">¿Eliminar documento?</span>
              <span class="subtitulo-morph-eliminar" title={confirmacionPendiente.nombre}>
                {confirmacionPendiente.nombre}
              </span>
            </div>
          </div>

          <button
            type="button"
            class="boton-cerrar-morph"
            onclick={cerrarConfirmacionEliminar}
            aria-label="Cerrar confirmación"
          >
            <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
          </button>
        </div>

        <p class="descripcion-morph-eliminar" data-cascada style="--indice-item: 0">
          {confirmacionPendiente.clase === "enviado"
            ? "Se borrará este archivo y tendrás que elegir uno nuevo si deseas cargarlo."
            : "Se quitará este archivo de tu lista por enviar."}
        </p>

        <div class="acciones-morph-eliminar" data-cascada style="--indice-item: 1">
          <button type="button" class="boton-morph-cancelar" onclick={cerrarConfirmacionEliminar}>
            Cancelar
          </button>
          <button type="button" class="boton-morph-eliminar" onclick={confirmarEliminacion}>
            Sí, eliminar
          </button>
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  :global(body) {
    background: var(--color-fondo-soft);
  }

  .pagina {
    max-width: 720px;
    margin: 0 auto;
    padding: 32px 16px 56px;
    display: flex;
    flex-direction: column;
    gap: 20px;
    font-family: Poppins, sans-serif;
    color: var(--color-texto-dark);
  }

  .encabezado {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .marca {
    align-self: flex-start;
    padding: 4px 12px;
    border-radius: 999px;
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-size: 11px;
    font-weight: 600;
  }

  h1 {
    margin: 0;
    font-size: 26px;
    font-weight: 800;
    letter-spacing: -0.02em;
  }

  .encabezado p {
    margin: 0;
    font-size: 14px;
    color: var(--color-texto-grey);
  }

  .progreso {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: 6px;
  }

  .barra,
  .barra-subida {
    display: block;
    height: 8px;
    border-radius: 999px;
    background: #e6ece8;
    overflow: hidden;
  }

  .barra > span,
  .barra-subida > span {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--color-primario);
    transition: width 0.4s cubic-bezier(0.32, 0.72, 0, 1);
  }

  .progreso-texto {
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-dark);
  }

  .lista {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .tarjeta {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 18px;
    border-radius: 22px;
    background: #ffffff;
    box-shadow: 0 8px 24px -18px rgba(15, 23, 42, 0.25);
  }

  .cabecera-tarjeta {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }

  .numero {
    flex-shrink: 0;
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: 12px;
    background: var(--color-fondo-soft);
    font-size: 13px;
    font-weight: 700;
    transition: var(--transicion-vuesax);
  }

  .numero.hecho {
    background: var(--color-primario);
    color: #ffffff;
  }

  .titulo-bloque {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  h2 {
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: 14.5px;
    font-weight: 700;
  }

  .etiqueta-opcional {
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font-size: 10.5px;
    font-weight: 600;
  }

  .titulo-bloque p {
    margin: 0;
    font-size: 12.5px;
    line-height: 1.45;
    color: var(--color-texto-grey);
  }

  .archivos {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .archivo {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 0;
    color: var(--color-primario);
    font-size: 13px;
  }

  .nombre-archivo {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    color: var(--color-texto-dark);
  }

  .peso {
    flex-shrink: 0;
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .quitar {
    flex-shrink: 0;
    width: 30px;
    height: 30px;
    display: grid;
    place-items: center;
    border-radius: 10px;
    background: transparent;
    color: var(--color-texto-grey);
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .quitar:hover:not(:disabled) {
    background: rgba(239, 68, 68, 0.1);
    color: #d14343;
  }

  .quitar:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .zona {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    flex-wrap: wrap;
    gap: 10px;
    padding: 14px 16px;
    border-radius: 16px;
    background: rgba(var(--vs-primary-raw), 0.08);
    color: var(--color-primario);
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .zona:hover,
  .zona.arrastrando {
    background: rgba(var(--vs-primary-raw), 0.16);
  }

  .zona.ocupada {
    cursor: progress;
    flex-direction: column;
    align-items: stretch;
  }

  .zona input {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    opacity: 0;
    cursor: inherit;
  }

  .zona-texto {
    display: flex;
    flex-direction: column;
    font-size: 13px;
    font-weight: 700;
  }

  .zona-texto small {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }


  .error {
    margin: 0;
    font-size: 12px;
    font-weight: 600;
    color: #d14343;
  }

  .aviso {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
    padding: 20px;
    border-radius: 22px;
    background: #ffffff;
  }

  .aviso p {
    margin: 0;
    font-size: 14px;
  }

  .pie {
    margin: 0;
    text-align: center;
    font-size: 12px;
    color: var(--color-texto-grey);
  }

  @media (prefers-reduced-motion: reduce) {
    .barra > span,
    .barra-subida > span {
      transition: none;
    }
  }

  .estado {
    flex-shrink: 0;
    padding: 2px 9px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font-size: 11px;
    font-weight: 600;
  }

  .estado.enviado {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .estado.fallo {
    background: rgba(239, 68, 68, 0.1);
    color: #d14343;
  }

  .archivo {
    flex-wrap: wrap;
  }

  .fila {
    flex-basis: 100%;
  }

  .barra-envio {
    position: sticky;
    bottom: 0;
    z-index: 20;
    padding: 12px 16px calc(12px + env(safe-area-inset-bottom));
    background: rgba(255, 255, 255, 0.92);
    backdrop-filter: blur(10px);
    box-shadow: 0 -10px 30px -18px rgba(15, 23, 42, 0.3);
  }

  .barra-envio-contenido {
    max-width: 720px;
    margin: 0 auto;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
    flex-wrap: wrap;
  }

  .barra-envio-texto {
    font-size: 13px;
    font-weight: 600;
    color: var(--color-texto-dark);
  }

  .boton-enviar {
    padding: 11px 24px;
    font-size: 13px;
    font-weight: 700;
  }

  .boton-enviar:disabled {
    opacity: 0.6;
    cursor: progress;
  }

  .capa-morph-eliminar {
    position: fixed;
    inset: 0;
    z-index: 900;
    pointer-events: auto;
  }

  .tinte-fondo-morph {
    position: fixed;
    inset: 0;
    width: 100%;
    height: 100%;
    background: transparent;
    border: none;
    cursor: default;
  }

  .ventana-morph-eliminar {
    position: fixed;
    top: var(--morph-top, 16px);
    right: var(--morph-right, 16px);
    width: 320px;
    max-width: calc(100vw - 24px);
    background-color: #ffffff;
    border: 1px solid rgba(15, 23, 42, 0.06);
    border-radius: 24px;
    box-shadow: 0 20px 44px -12px rgba(15, 23, 42, 0.24);
    overflow: hidden;
    contain: layout paint;
    transform-origin: 0 0;
    will-change: width, height, transform, border-radius;
    z-index: 910;
  }

  .contenido-morph-eliminar {
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    box-sizing: border-box;
    transform-origin: top right;
    will-change: transform, opacity, filter;
  }

  .cabecera-morph-eliminar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }

  .identidad-morph-eliminar {
    display: flex;
    align-items: center;
    gap: 10px;
    flex: 1;
    min-width: 0;
  }

  .insignia-icono-morph.peligro {
    width: 34px;
    height: 34px;
    border-radius: 11px;
    background-color: rgba(239, 68, 68, 0.12);
    color: #dc2626;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .textos-cabecera-morph {
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex: 1;
    min-width: 0;
  }

  .titulo-morph-eliminar {
    font-size: 14px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: -0.02em;
    line-height: 1.15;
  }

  .subtitulo-morph-eliminar {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .boton-cerrar-morph {
    width: 30px;
    height: 30px;
    border-radius: 999px;
    border: none;
    background-color: var(--color-fondo-soft);
    color: #64748b;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    flex-shrink: 0;
    transition:
      background-color 0.2s ease,
      color 0.2s ease,
      transform 0.2s ease;
  }

  .boton-cerrar-morph:hover {
    background-color: #e2e8f0;
    color: var(--color-texto-dark);
    transform: scale(1.06);
  }

  .descripcion-morph-eliminar {
    margin: 0;
    font-size: 12px;
    line-height: 1.45;
    color: var(--color-texto-grey);
  }

  .acciones-morph-eliminar {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .boton-morph-cancelar,
  .boton-morph-eliminar {
    padding: 8px 14px;
    border-radius: 12px;
    border: none;
    font-family: inherit;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    transition:
      background-color 0.18s ease,
      transform 0.18s ease;
  }

  .boton-morph-cancelar {
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
  }

  .boton-morph-cancelar:hover {
    background: #e2e8f0;
  }

  .boton-morph-eliminar {
    background: #dc2626;
    color: #ffffff;
  }

  .boton-morph-eliminar:hover {
    background: #b91c1c;
    transform: translateY(-1px);
  }

  .boton-morph-cancelar:active,
  .boton-morph-eliminar:active,
  .boton-cerrar-morph:active {
    transform: scale(0.96);
  }

  .archivo.quitando {
    opacity: 0.55;
    transition: opacity 0.2s ease;
  }

  .estado.quitando-estado {
    background: rgba(239, 68, 68, 0.1);
    color: #dc2626;
  }
</style>
