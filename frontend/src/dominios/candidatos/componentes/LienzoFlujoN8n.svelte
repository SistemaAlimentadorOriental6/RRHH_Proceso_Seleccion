<script lang="ts">
  import type { Snippet } from "svelte";
  import { untrack } from "svelte";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import {
    CheckmarkCircle02Icon,
    Alert02Icon,
    Cancel01Icon,
    SparklesIcon,
    EyeIcon,
  } from "@hugeicons/core-free-icons";
  import type { CitacionApi } from "../contratos/modelosCandidatos";
  import type {
    DatosCandidatoEscenario,
    DefinicionNodoValidacion,
  } from "../contratos/modelosFlujo";
  import NodoFlujoN8n from "./NodoFlujoN8n.svelte";
  import TarjetaCitacion from "./TarjetaCitacion.svelte";

  export type DictamenPipeline =
    | "en_espera"
    | "ejecutando"
    | "apto_aprobado"
    | "detenido_critico";

  interface Propiedades {
    nodos: DefinicionNodoValidacion[];
    candidato: DatosCandidatoEscenario;
    idNodoSeleccionado: string;
    idNodoActivoEjecucion: string | null;
    ejecucionEnCurso: boolean;
    seguimientoCamaraActivo: boolean;
    dictamenPipeline: DictamenPipeline;
    totalCompletados: number;
    totalNodosFlujo: number;
    postulacionId?: string | null;
    nombreCandidatoCitacion?: string;
    citacionLista?: CitacionApi | null;
    alturaCabecera?: number;
    obtenerAccionNodo?: (
      nodo: DefinicionNodoValidacion,
    ) =>
      | { etiqueta: string; deshabilitada: boolean; alPulsar: () => void }
      | undefined;
    alSeleccionarNodo: (nodo: DefinicionNodoValidacion) => void;
    alMoverNodo: (idNodo: string, x: number, y: number) => void;
    alOrganizarNodos: () => void;
    alAbrirDetalleNodo: (
      nodo: DefinicionNodoValidacion,
      pestana: "datos" | "evidencia",
    ) => void;
    alAbrirFotoCandidato: () => void;
    barraSuperior?: Snippet;
  }

  let {
    nodos,
    candidato,
    idNodoSeleccionado,
    idNodoActivoEjecucion,
    ejecucionEnCurso,
    seguimientoCamaraActivo,
    dictamenPipeline,
    totalCompletados,
    totalNodosFlujo,
    postulacionId = null,
    nombreCandidatoCitacion = "",
    citacionLista = null,
    alturaCabecera = 60,
    obtenerAccionNodo,
    alSeleccionarNodo,
    alMoverNodo,
    alOrganizarNodos,
    alAbrirDetalleNodo,
    alAbrirFotoCandidato,
    barraSuperior,
  }: Propiedades = $props();

  const ANCHO_NODO = 282;
  const Y_PUERTO = 71;
  const ALTO_ESTIMADO_NODO = 300;
  const ZOOM_MIN = 0.3;
  const ZOOM_MAX = 1.35;

  let contenedorLienzoRef = $state<HTMLDivElement | null>(null);
  let panX = $state<number>(36);
  let panY = $state<number>(34);
  let escalaZoom = $state<number>(0.6);
  let transicionCamaraSuave = $state<boolean>(false);

  let arrastrandoLienzo = $state<boolean>(false);
  let inicioPanPunteroX = 0;
  let inicioPanPunteroY = 0;
  let panInicialX = 0;
  let panInicialY = 0;

  let idNodoArrastrando = $state<string | null>(null);
  let inicioNodoPunteroX = 0;
  let inicioNodoPunteroY = 0;
  let nodoPosInicialX = 0;
  let nodoPosInicialY = 0;

  type EstadoConexion =
    | "inactiva"
    | "fluyendo"
    | "reintentando"
    | "completada"
    | "cortada";

  const nodosFlujo = $derived(nodos.filter((n) => !n.esRama));

  const nodoEnFoco = $derived(
    nodos.find((n) => n.id === (idNodoActivoEjecucion ?? idNodoSeleccionado)) ??
      nodos[0],
  );

  function construirRutaCable(
    x1: number,
    y1: number,
    x2: number,
    y2: number,
    destinoY: number,
  ): string {
    const deltaX = x2 - x1;
    const deltaY = y2 - y1;

    if (deltaX >= 40) {
      const tensor = Math.max(60, Math.abs(deltaX) * 0.5);
      return `M ${x1} ${y1} C ${x1 + tensor} ${y1}, ${x2 - tensor} ${y2}, ${x2} ${y2}`;
    }

    const r = 22;
    if (deltaY < 2 * r + 20) {
      return `M ${x1} ${y1} C ${x1 + 120} ${y1}, ${x2 - 120} ${y2}, ${x2} ${y2}`;
    }

    const xa = x1 + 36;
    const xb = x2 - 36;
    const yPasillo = Math.max(y1 + 2 * r + 4, destinoY - 52);
    const sentido = xb < xa ? -1 : 1;
    return [
      `M ${x1} ${y1}`,
      `L ${xa - r} ${y1}`,
      `Q ${xa} ${y1} ${xa} ${y1 + r}`,
      `L ${xa} ${yPasillo - r}`,
      `Q ${xa} ${yPasillo} ${xa + sentido * r} ${yPasillo}`,
      `L ${xb - sentido * r} ${yPasillo}`,
      `Q ${xb} ${yPasillo} ${xb} ${yPasillo + r}`,
      `L ${xb} ${y2 - r}`,
      `Q ${xb} ${y2} ${xb + r} ${y2}`,
      `L ${x2} ${y2}`,
    ].join(" ");
  }

  const aristas = $derived.by(() => {
    const lista: {
      origen: DefinicionNodoValidacion;
      destino: DefinicionNodoValidacion;
      etiqueta?: "Sí" | "No";
      tomada: boolean;
    }[] = [];
    const porId = new Map(nodos.map((n) => [n.id, n]));
    const condCedula = porId.get("cond-cedula");
    const sinCedula =
      condCedula?.estado === "completado" &&
      condCedula.payloadSalidaExito.tieneCedula === false;
    const ramaContacto =
      condCedula?.estado === "completado" &&
      condCedula.payloadSalidaExito.ramaContacto === true;

    for (let i = 0; i < nodosFlujo.length - 1; i++) {
      const origen = nodosFlujo[i];
      const esSi = origen.id === "cumplimiento-edad";
      lista.push({
        origen,
        destino: nodosFlujo[i + 1],
        etiqueta: esSi ? "Sí" : undefined,
        tomada: !(esSi && sinCedula),
      });
    }

    const condContacto = porId.get("cond-contacto");
    const obtener = porId.get("obtener-contacto");
    const notificar = porId.get("notificar-contacto");
    const whatsapp = porId.get("notificar-whatsapp");
    const edadNodo = porId.get("cumplimiento-edad");
    if (edadNodo && condContacto && obtener && notificar) {
      lista.push(
        {
          origen: edadNodo,
          destino: condContacto,
          etiqueta: "No",
          tomada: ramaContacto,
        },
        {
          origen: condContacto,
          destino: obtener,
          etiqueta: "Sí",
          tomada: ramaContacto,
        },
        { origen: obtener, destino: notificar, tomada: ramaContacto },
      );
      if (whatsapp) {
        lista.push({
          origen: obtener,
          destino: whatsapp,
          tomada: ramaContacto,
        });
      }

      const formulario = porId.get("completar-formulario");
      if (formulario) {
        lista.push({
          origen: notificar,
          destino: formulario,
          tomada: ramaContacto,
        });
        if (whatsapp) {
          lista.push({
            origen: whatsapp,
            destino: formulario,
            tomada: ramaContacto,
          });
        }
        lista.push({
          origen: formulario,
          destino: edadNodo,
          tomada: ramaContacto,
        });
      }
    }
    return lista;
  });

  const idsConSalida = $derived(new Set(aristas.map((a) => a.origen.id)));

  const conexionesBezier = $derived.by(() => {
    return aristas.map(({ origen, destino, etiqueta, tomada }) => {
      const x1 = origen.posicionX + ANCHO_NODO;
      const y1 = origen.posicionY + Y_PUERTO;
      const x2 = destino.posicionX;
      const y2 = destino.posicionY + Y_PUERTO;

      let estadoConexion: EstadoConexion = "inactiva";
      const paso = (e: string) => e === "completado" || e === "semillero";

      if (!tomada) {
        estadoConexion = "inactiva";
      } else if (
        destino.id === "cond-cedula" &&
        destino.estado === "completado"
      ) {
        estadoConexion = "completada";
      } else if (
        origen.estado === "detenido_error" ||
        destino.estado === "omitido"
      ) {
        estadoConexion = "cortada";
      } else if (
        paso(origen.estado) &&
        (destino.estado === "ejecutando" || destino.estado === "reintentando")
      ) {
        estadoConexion =
          destino.estado === "reintentando" ? "reintentando" : "fluyendo";
      } else if (paso(origen.estado) && paso(destino.estado)) {
        estadoConexion = "completada";
      } else if (paso(origen.estado)) {
        estadoConexion = "fluyendo";
      }

      return {
        id: `cable-${origen.id}-${destino.id}`,
        origen,
        destino,
        etiqueta,
        tomada,
        rutaSvg: construirRutaCable(x1, y1, x2, y2, destino.posicionY),
        puntoMedioX: (x1 + x2) / 2,
        puntoMedioY: (y1 + y2) / 2,
        estadoConexion,
      };
    });
  });

  function limitarZoom(valor: number): number {
    return Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, Number(valor.toFixed(3))));
  }

  export function enfocarNodoEnCamara(nodo: DefinicionNodoValidacion): void {
    if (!contenedorLienzoRef || !seguimientoCamaraActivo) return;
    const rect = contenedorLienzoRef.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;
    const escala = limitarZoom(Math.max(escalaZoom, 0.85));

    const nodoCentroX = nodo.posicionX + ANCHO_NODO / 2;
    const nodoCentroY = nodo.posicionY + ALTO_ESTIMADO_NODO / 2;

    transicionCamaraSuave = true;
    escalaZoom = escala;
    panX = Math.round(rect.width / 2 - nodoCentroX * escala);
    panY = Math.round(rect.height / 2 + 30 - nodoCentroY * escala);
  }

  export function encuadrarTodoElFlujo(): void {
    if (!contenedorLienzoRef || nodos.length === 0) return;
    const rect = contenedorLienzoRef.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;

    const margenIzquierdo = 40;
    const margenDerecho = 40;
    const margenSuperior = Math.max(96, alturaCabecera + 36);
    const margenInferior = 84;

    const minX = Math.min(...nodos.map((n) => n.posicionX));
    const maxX = Math.max(...nodos.map((n) => n.posicionX + ANCHO_NODO));
    const minY = Math.min(...nodos.map((n) => n.posicionY));
    const maxY = Math.max(
      ...nodos.map((n) => n.posicionY + ALTO_ESTIMADO_NODO),
    );

    const anchoGrafo = Math.max(1, maxX - minX);
    const altoGrafo = Math.max(1, maxY - minY);
    const anchoDisponible = Math.max(
      200,
      rect.width - margenIzquierdo - margenDerecho,
    );
    const altoDisponible = Math.max(
      200,
      rect.height - margenSuperior - margenInferior,
    );

    const escala = limitarZoom(
      Math.min(anchoDisponible / anchoGrafo, altoDisponible / altoGrafo, 1),
    );

    transicionCamaraSuave = true;
    escalaZoom = escala;
    panX = Math.round(
      margenIzquierdo +
        (anchoDisponible - anchoGrafo * escala) / 2 -
        minX * escala,
    );
    panY = Math.round(
      margenSuperior +
        (altoDisponible - altoGrafo * escala) / 2 -
        minY * escala,
    );
  }

  $effect(() => {
    if (!contenedorLienzoRef) return;
    untrack(() => {
      encuadrarTodoElFlujo();
      transicionCamaraSuave = false;
    });
  });

  function zoomHaciaPunto(
    nuevaEscala: number,
    puntoX: number,
    puntoY: number,
  ): void {
    const escala = limitarZoom(nuevaEscala);
    const mundoX = (puntoX - panX) / escalaZoom;
    const mundoY = (puntoY - panY) / escalaZoom;
    escalaZoom = escala;
    panX = Math.round(puntoX - mundoX * escala);
    panY = Math.round(puntoY - mundoY * escala);
  }

  function ajustarZoom(factor: number): void {
    if (!contenedorLienzoRef) return;
    const rect = contenedorLienzoRef.getBoundingClientRect();
    transicionCamaraSuave = true;
    zoomHaciaPunto(escalaZoom * factor, rect.width / 2, rect.height / 2);
  }

  function manejarRuedaLienzo(evento: WheelEvent): void {
    evento.preventDefault();
    if (!contenedorLienzoRef) return;
    transicionCamaraSuave = false;
    const rect = contenedorLienzoRef.getBoundingClientRect();
    zoomHaciaPunto(
      escalaZoom * Math.exp(-evento.deltaY * 0.0015),
      evento.clientX - rect.left,
      evento.clientY - rect.top,
    );
  }

  function iniciarArrastreLienzo(evento: PointerEvent): void {
    if (idNodoArrastrando) return;
    transicionCamaraSuave = false;
    arrastrandoLienzo = true;
    inicioPanPunteroX = evento.clientX;
    inicioPanPunteroY = evento.clientY;
    panInicialX = panX;
    panInicialY = panY;
  }

  function iniciarArrastreNodo(idNodo: string, evento: PointerEvent): void {
    const nodoObj = nodos.find((n) => n.id === idNodo);
    if (!nodoObj) return;
    transicionCamaraSuave = false;
    idNodoArrastrando = idNodo;
    inicioNodoPunteroX = evento.clientX;
    inicioNodoPunteroY = evento.clientY;
    nodoPosInicialX = nodoObj.posicionX;
    nodoPosInicialY = nodoObj.posicionY;
  }

  let fotogramaPendiente = 0;
  let ultimoPuntero: PointerEvent | null = null;

  function manejarMovimientoPunteroGlobal(evento: PointerEvent): void {
    if (!idNodoArrastrando && !arrastrandoLienzo) return;
    ultimoPuntero = evento;
    if (fotogramaPendiente) return;
    fotogramaPendiente = requestAnimationFrame(() => {
      fotogramaPendiente = 0;
      if (ultimoPuntero) moverConPuntero(ultimoPuntero);
    });
  }

  function moverConPuntero(evento: PointerEvent): void {
    if (idNodoArrastrando) {
      const dx = (evento.clientX - inicioNodoPunteroX) / escalaZoom;
      const dy = (evento.clientY - inicioNodoPunteroY) / escalaZoom;
      alMoverNodo(
        idNodoArrastrando,
        Math.round(nodoPosInicialX + dx),
        Math.round(nodoPosInicialY + dy),
      );
      return;
    }

    if (arrastrandoLienzo) {
      const dx = evento.clientX - inicioPanPunteroX;
      const dy = evento.clientY - inicioPanPunteroY;
      panX = Math.round(panInicialX + dx);
      panY = Math.round(panInicialY + dy);
    }
  }

  function finalizarArrastreGlobal(): void {
    if (fotogramaPendiente) cancelAnimationFrame(fotogramaPendiente);
    fotogramaPendiente = 0;
    idNodoArrastrando = null;
    arrastrandoLienzo = false;
  }
</script>

<svelte:window
  onpointermove={manejarMovimientoPunteroGlobal}
  onpointerup={finalizarArrastreGlobal}
/>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  bind:this={contenedorLienzoRef}
  class="viewport-lienzo"
  class:arrastrando-fondo={arrastrandoLienzo}
  onpointerdown={iniciarArrastreLienzo}
  onwheel={manejarRuedaLienzo}
>
  <div
    class="rejilla-suave"
    style="
      background-position: {panX}px {panY}px;
      background-size: {26 * escalaZoom}px {26 * escalaZoom}px;
    "
  ></div>

  {#if barraSuperior}
    {@render barraSuperior()}
  {/if}

  <div
    class="mundo-2d"
    class:transicion-suave={transicionCamaraSuave}
    style="transform: translate3d({panX}px, {panY}px, 0) scale({escalaZoom});"
  >
    <svg class="capa-cables" width="2350" height="1200" viewBox="0 0 2350 1200">
      {#each conexionesBezier as cable (cable.id)}
        <path
          id={cable.id}
          d={cable.rutaSvg}
          class="cable-base cable-{cable.estadoConexion}"
          fill="none"
          stroke-width="3"
          stroke-linecap="round"
          stroke-linejoin="round"
        />

        {#if cable.estadoConexion === "fluyendo"}
          <path
            d={cable.rutaSvg}
            class="cable-activo-ok"
            fill="none"
            stroke-width="3"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
          <circle r="5" class="particula particula-ok">
            <animateMotion
              dur="0.9s"
              repeatCount="indefinite"
              path={cable.rutaSvg}
            />
          </circle>
        {:else if cable.estadoConexion === "reintentando"}
          <path
            d={cable.rutaSvg}
            class="cable-activo-reintento"
            fill="none"
            stroke-width="2.6"
            stroke-linecap="round"
          />
          <circle r="5" class="particula particula-reintento">
            <animateMotion
              dur="0.7s"
              repeatCount="indefinite"
              path={cable.rutaSvg}
            />
          </circle>
        {/if}

        {#if cable.etiqueta}
          <g transform="translate({cable.puntoMedioX}, {cable.puntoMedioY})">
            <rect
              x="-15"
              y="-10"
              width="30"
              height="20"
              rx="10"
              fill={cable.tomada ? "#4cc253" : "#e3e9ed"}
            />
            <text
              x="0"
              y="3.5"
              text-anchor="middle"
              fill={cable.tomada ? "#ffffff" : "#7b8a97"}
              font-size="10"
              font-weight="700"
            >
              {cable.etiqueta}
            </text>
          </g>
        {:else if cable.origen.estado === "detenido_error"}
          <g transform="translate({cable.puntoMedioX}, {cable.puntoMedioY})">
            <rect
              x="-34"
              y="-10"
              width="68"
              height="20"
              rx="10"
              fill="#ef4444"
            />
            <text
              x="0"
              y="3.5"
              text-anchor="middle"
              fill="#ffffff"
              font-size="9"
              font-weight="700"
            >
              Detenido
            </text>
          </g>
        {/if}
      {/each}
    </svg>

    {#each nodos as nodo (nodo.id)}
      <NodoFlujoN8n
        {nodo}
        {candidato}
        seleccionado={idNodoSeleccionado === nodo.id}
        esUltimo={!idsConSalida.has(nodo.id)}
        {ejecucionEnCurso}
        alSeleccionar={alSeleccionarNodo}
        alCambiarModo={() => {}}
        alIniciarArrastre={iniciarArrastreNodo}
        alAbrirDetalle={alAbrirDetalleNodo}
        {alAbrirFotoCandidato}
        modoEnVivo={true}
        accionPrincipal={obtenerAccionNodo?.(nodo)}
      />
    {/each}
  </div>

  {#if nodoEnFoco}
    <div
      class="pildora-estado-inferior"
      onpointerdown={(e) => e.stopPropagation()}
    >
      {#if dictamenPipeline === "apto_aprobado"}
        <span class="indicador-color ok">
          <HugeiconsIcon
            icon={CheckmarkCircle02Icon}
            size={15}
            strokeWidth={2.2}
          />
        </span>
        <strong class="titulo-pildora">
          Flujo completado ({totalCompletados}/{totalNodosFlujo}):
        </strong>
        <span class="detalle-pildora">Candidato apto para contratación</span>
      {:else if dictamenPipeline === "detenido_critico"}
        <span class="indicador-color error">
          <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
        </span>
        <strong class="titulo-pildora">
          Detenido en #{nodoEnFoco.orden} {nodoEnFoco.titulo}:
        </strong>
        <span class="detalle-pildora">{nodoEnFoco.resumenSalida}</span>
      {:else if ejecucionEnCurso}
        <span class="indicador-color ok">
          <HugeiconsIcon icon={SparklesIcon} size={15} strokeWidth={2.2} />
        </span>
        <strong class="titulo-pildora">
          Validando #{nodoEnFoco.orden} {nodoEnFoco.titulo}:
        </strong>
        <span class="detalle-pildora">{nodoEnFoco.resumenSalida}</span>
      {:else}
        <span class="indicador-color neutro">
          <HugeiconsIcon icon={Alert02Icon} size={15} strokeWidth={2} />
        </span>
        <strong class="titulo-pildora">
          #{nodoEnFoco.orden} {nodoEnFoco.titulo}:
        </strong>
        <span class="detalle-pildora">{nodoEnFoco.subtitulo}</span>
      {/if}

      <button
        type="button"
        class="btn-abrir-detalle-pildora"
        onclick={() => alAbrirDetalleNodo(nodoEnFoco, "datos")}
      >
        <HugeiconsIcon icon={EyeIcon} size={13} strokeWidth={2.1} />
        <span>Ver info y captura</span>
      </button>
    </div>
  {/if}

  <div
    class="controles-camara-vuesax"
    onpointerdown={(e) => e.stopPropagation()}
  >
    <button
      type="button"
      class="btn-zoom"
      onclick={() => ajustarZoom(1 / 1.2)}
      title="Alejar"
    >
      −
    </button>
    <span class="porcentaje-zoom">{Math.round(escalaZoom * 100)}%</span>
    <button
      type="button"
      class="btn-zoom"
      onclick={() => ajustarZoom(1.2)}
      title="Acercar"
    >
      +
    </button>
    <button
      type="button"
      class="btn-accion-camara"
      onclick={encuadrarTodoElFlujo}
    >
      Encuadrar
    </button>
    <button
      type="button"
      class="btn-accion-camara"
      onclick={alOrganizarNodos}
    >
      Organizar
    </button>
  </div>

  {#if postulacionId && citacionLista}
    <TarjetaCitacion
      {postulacionId}
      nombre={nombreCandidatoCitacion}
      citacion={citacionLista}
    />
  {/if}
</div>

<style>
  .viewport-lienzo {
    position: relative;
    flex: 1;
    width: 100%;
    height: 100%;
    overflow: hidden;
    cursor: grab;
    user-select: none;
    background-color: var(--color-fondo-soft);
  }

  .viewport-lienzo.arrastrando-fondo {
    cursor: grabbing;
  }

  .rejilla-suave {
    position: absolute;
    inset: 0;
    pointer-events: none;
    background-image: radial-gradient(
      rgba(44, 62, 80, 0.14) 1.2px,
      transparent 1.2px
    );
  }

  .mundo-2d {
    position: absolute;
    top: 0;
    left: 0;
    width: 2350px;
    height: 1200px;
    transform-origin: 0 0;
    will-change: transform;
  }

  .mundo-2d.transicion-suave {
    transition: transform 0.5s cubic-bezier(0.22, 1, 0.36, 1);
  }

  .capa-cables {
    position: absolute;
    top: 0;
    left: 0;
    width: 2350px;
    height: 1200px;
    pointer-events: none;
    overflow: visible;
    z-index: 2;
    animation: aparecer 0.6s 0.25s ease both;
  }

  @keyframes aparecer {
    from {
      opacity: 0;
    }
  }

  @keyframes flota-desde-abajo {
    from {
      opacity: 0;
      translate: 0 10px;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .pildora-estado-inferior,
    .controles-camara-vuesax,
    .capa-cables {
      animation: none;
    }
  }

  .cable-base {
    stroke: #d3dce2;
    transition: stroke 0.25s ease;
  }

  .particula {
    transition: opacity 0.25s ease;
  }

  .particula-ok {
    fill: var(--color-primario);
  }

  .particula-reintento {
    fill: #f59e0b;
  }

  .cable-base.cable-completada {
    stroke: rgba(var(--vs-primary-raw), 0.55);
  }

  .cable-base.cable-fluyendo {
    stroke: rgba(var(--vs-primary-raw), 0.35);
  }

  .cable-base.cable-reintentando {
    stroke: rgba(245, 158, 11, 0.45);
  }

  .cable-base.cable-cortada {
    stroke: rgba(239, 68, 68, 0.35);
    stroke-dasharray: 5 5;
  }

  .cable-activo-ok {
    stroke: var(--color-primario);
    stroke-dasharray: 8 7;
    animation: fluirTrazo 0.6s linear infinite;
  }

  .cable-activo-reintento {
    stroke: #f59e0b;
    stroke-dasharray: 7 6;
    animation: fluirTrazo 0.45s linear infinite;
  }

  @keyframes fluirTrazo {
    to {
      stroke-dashoffset: -15;
    }
  }

  .pildora-estado-inferior {
    position: absolute;
    bottom: 22px;
    left: 24px;
    z-index: 40;
    background: #ffffff;
    padding: 8px 10px 8px 14px;
    border-radius: 999px;
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 11.5px;
    box-shadow: 0 12px 30px -10px rgba(44, 62, 80, 0.1);
    max-width: 66%;
    animation: flota-desde-abajo 0.5s 0.2s cubic-bezier(0.32, 0.72, 0, 1) both;
  }

  .indicador-color {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .indicador-color.ok {
    background-color: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .indicador-color.error {
    background-color: rgba(239, 68, 68, 0.14);
    color: #ef4444;
  }

  .indicador-color.neutro {
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-grey);
  }

  .titulo-pildora {
    font-weight: 700;
    color: var(--color-texto-dark);
    white-space: nowrap;
  }

  .detalle-pildora {
    font-weight: 500;
    color: var(--color-texto-grey);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .btn-abrir-detalle-pildora {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 5px 11px;
    border-radius: 999px;
    background-color: var(--color-fondo-soft);
    color: var(--color-primario);
    font-size: 11px;
    font-weight: 700;
    cursor: pointer;
    flex-shrink: 0;
    transition: all 0.25s ease;
  }

  .btn-abrir-detalle-pildora:hover {
    background-color: var(--color-primario);
    color: #ffffff;
  }

  .controles-camara-vuesax {
    position: absolute;
    bottom: 22px;
    right: 24px;
    z-index: 40;
    background: #ffffff;
    padding: 6px 8px;
    border-radius: 16px;
    display: flex;
    align-items: center;
    gap: 6px;
    box-shadow: 0 12px 30px -10px rgba(44, 62, 80, 0.1);
    animation: flota-desde-abajo 0.5s 0.25s cubic-bezier(0.32, 0.72, 0, 1) both;
  }

  .btn-zoom {
    width: 30px;
    height: 30px;
    border-radius: 10px;
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 15px;
    font-weight: 700;
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
    transition: all 0.2s ease;
  }

  .btn-zoom:hover {
    background-color: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .porcentaje-zoom {
    font-size: 11px;
    font-weight: 700;
    color: var(--color-texto-dark);
    min-width: 38px;
    text-align: center;
  }

  .btn-accion-camara {
    padding: 6px 11px;
    border-radius: 10px;
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    transition: all 0.2s ease;
  }

  .btn-accion-camara:hover {
    color: var(--color-texto-dark);
    background-color: #e6eef2;
  }
</style>
