<script lang="ts">
  import type { Snippet } from "svelte";
  import { HugeiconsIcon, type IconSvgElement } from "@hugeicons/svelte";
  import { Cancel01Icon } from "@hugeicons/core-free-icons";
  import {
    morphDesdeOrigen,
    type ParCompartido,
  } from "../../animaciones/morphDesdeOrigen";

  interface Propiedades {
    /** Texto del botón y título del panel. */
    etiqueta: string;
    subtitulo: string;
    /** Ayuda del botón al pasar el cursor. */
    titulo: string;
    icono: IconSvgElement;
    activo?: boolean;
    opciones: Snippet<[() => void]>;
  }

  let {
    etiqueta,
    subtitulo,
    titulo,
    icono,
    activo = false,
    opciones,
  }: Propiedades = $props();

  let abierto = $state(false);
  let botonRef = $state<HTMLButtonElement | null>(null);
  let iconoBotonRef = $state<HTMLSpanElement | null>(null);
  let textoBotonRef = $state<HTMLSpanElement | null>(null);

  // El botón se convierte en el panel; el icono y el título viajan de uno a otro.
  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => botonRef,
    ventana: ".ventana-morph-config",
    contenido: ".contenido-morph-config",
    compartidos: (nodo) => {
      const pares: ParCompartido[] = [];
      const svgOrigen = iconoBotonRef?.querySelector("svg") as HTMLElement | null;
      const svgDestino = nodo.querySelector('[data-shared="icono"] svg') as HTMLElement | null;
      if (svgOrigen && svgDestino) pares.push({ origen: svgOrigen, destino: svgDestino });
      const tituloDestino = nodo.querySelector('[data-shared="titulo"]') as HTMLElement | null;
      if (textoBotonRef && tituloDestino && textoBotonRef.getBoundingClientRect().width > 0) {
        pares.push({ origen: textoBotonRef, destino: tituloDestino });
      }
      return pares;
    },
  });

  function cerrar(): void {
    abierto = false;
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && abierto && cerrar()} />

<button
  bind:this={botonRef}
  type="button"
  class="boton-menu"
  class:activo
  onclick={() => (abierto = !abierto)}
  aria-expanded={abierto}
  aria-haspopup="dialog"
  aria-label={etiqueta}
  title={titulo}
>
  <span class="icono-origen-menu" bind:this={iconoBotonRef}>
    <HugeiconsIcon icon={icono} size={15} strokeWidth={2.1} />
  </span>
  <span class="texto-boton-menu" bind:this={textoBotonRef}>{etiqueta}</span>
</button>

{#if abierto}
  <div class="capa-morph-config" in:morphApertura out:morphCierre>
    <button
      type="button"
      class="tinte-fondo-morph"
      aria-label="Cerrar {etiqueta}"
      onclick={cerrar}
    ></button>

    <div
      class="ventana-morph-config"
      role="dialog"
      aria-modal="true"
      aria-label={etiqueta}
    >
      <div class="contenido-morph-config">
        <div class="cabecera-morph-config">
          <div class="identidad-morph-config">
            <span class="insignia-icono-morph" data-shared="icono">
              <HugeiconsIcon icon={icono} size={19} strokeWidth={2.1} />
            </span>
            <div class="textos-cabecera-morph">
              <span class="titulo-morph-config" data-shared="titulo">{etiqueta}</span>
              <span class="subtitulo-morph-config">{subtitulo}</span>
            </div>
          </div>

          <button
            type="button"
            class="boton-cerrar-morph"
            onclick={cerrar}
            aria-label="Cerrar panel de {etiqueta}"
          >
            <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
          </button>
        </div>

        <div class="lista-opciones-morph">
          {@render opciones(cerrar)}
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .boton-menu {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 7px 14px;
    border-radius: 999px;
    border: none;
    background-color: #f8fafc;
    font-size: 12px;
    font-weight: 700;
    color: var(--color-texto-dark);
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      border-color 0.2s ease,
      color 0.2s ease,
      box-shadow 0.2s ease,
      opacity 100ms ease;
  }

  .boton-menu:hover {
    background-color: #f1f5f9;
    box-shadow: 0 2px 8px rgba(15, 23, 42, 0.05);
  }

  .boton-menu.activo {
    background-color: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .icono-origen-menu {
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }

  .texto-boton-menu {
    display: inline-block;
    line-height: 1;
  }

  .capa-morph-config {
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
    /* Solo captura el clic fuera del panel; sin oscurecer el fondo. */
    background: transparent;
    border: none;
    cursor: default;
  }

  .ventana-morph-config {
    position: fixed;
    top: 10px;
    right: 14px;
    width: 348px;
    max-width: calc(100vw - 24px);
    background-color: #ffffff;
    border-radius: 30px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    transform-origin: 0 0;
    will-change: width, height, transform, border-radius;
    z-index: 910;
  }

  .contenido-morph-config {
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    box-sizing: border-box;
    transform-origin: top right;
    will-change: transform, opacity, filter;
  }

  .cabecera-morph-config {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 2px 4px;
  }

  .identidad-morph-config {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
  }

  .insignia-icono-morph {
    width: 38px;
    height: 38px;
    border-radius: 13px;
    background-color: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .textos-cabecera-morph {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .titulo-morph-config {
    font-size: 16px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: -0.02em;
    line-height: 1.1;
    display: inline-block;
    /* Sin esto el flex-column lo estira al ancho del subtítulo y el fantasma
       del morph se escala contra un ancho que no es el del texto. */
    align-self: flex-start;
  }

  .subtitulo-morph-config {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .boton-cerrar-morph {
    width: 32px;
    height: 32px;
    border-radius: 999px;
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

  :global(.lista-opciones-morph) {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  :global(.tarjeta-opcion-morph) {
    width: 100%;
    padding: 13px 14px;
    border-radius: 20px;
    background-color: #f8fafc;
    border: none;
    display: flex;
    align-items: center;
    gap: 12px;
    text-align: left;
    cursor: pointer;
    transition: background-color 0.2s ease;
  }

  /* Hover apenas perceptible: solo un tono más claro, sin elevar ni sombra. */
  :global(.tarjeta-opcion-morph:hover:not(.opcion-activa)) {
    background-color: #f3f6f9;
  }

  :global(.tarjeta-opcion-morph:focus-visible) {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  :global(.tarjeta-opcion-morph.opcion-activa) {
    background-color: rgba(var(--vs-primary-raw), 0.1);
  }

  :global(.icono-opcion-morph) {
    width: 38px;
    height: 38px;
    border-radius: 13px;
    background-color: #ffffff;
    color: #475569;
    box-shadow: 0 2px 6px rgba(15, 23, 42, 0.05);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  :global(.tarjeta-opcion-morph.opcion-activa .icono-opcion-morph) {
    background-color: var(--color-primario);
    color: #ffffff;
  }

  :global(.cuerpo-opcion-morph) {
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex: 1;
    min-width: 0;
  }

  :global(.etiqueta-opcion-morph) {
    font-size: 13px;
    font-weight: 700;
    color: var(--color-texto-dark);
    line-height: 1.25;
  }

  :global(.tarjeta-opcion-morph.opcion-activa .etiqueta-opcion-morph) {
    color: var(--color-primario);
  }

  :global(.descripcion-opcion-morph) {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
    line-height: 1.35;
  }

  :global(.flecha-opcion-morph) {
    color: #94a3b8;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  @media (max-width: 640px) {
    .texto-boton-menu {
      display: none;
    }

    .boton-menu {
      padding: 8px;
    }
  }
</style>
