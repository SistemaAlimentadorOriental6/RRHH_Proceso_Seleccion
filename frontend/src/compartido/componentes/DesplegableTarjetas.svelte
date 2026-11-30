<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Cancel01Icon, ChevronDownIcon } from "@hugeicons/core-free-icons";
  import { morphDesdeOrigen, type ParCompartido } from "../animaciones/morphDesdeOrigen";

  type Icono = typeof Cancel01Icon;
  interface Opcion {
    valor: string;
    etiqueta: string;
    descripcion: string;
    icono: Icono;
  }

  /** Desplegable en tarjetas: el botón se convierte en el panel, como "Configuración" en el encabezado. */
  let { valor = $bindable(), opciones, subtitulo, ariaLabel }: { valor: string; opciones: Opcion[]; subtitulo: string; ariaLabel: string } = $props();

  let abierto = $state(false);
  let raiz: HTMLDivElement | undefined = $state();
  let disparador: HTMLButtonElement | undefined = $state();
  let iconoRef: HTMLSpanElement | undefined = $state();
  let textoRef: HTMLSpanElement | undefined = $state();

  const elegida = $derived(opciones.find((o) => o.valor === valor) ?? opciones[0]);

  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => disparador ?? null,
    ventana: ".ventana-desplegable",
    contenido: ".contenido-desplegable",
    compartidos: (nodo) => {
      const pares: ParCompartido[] = [];
      const svgOrigen = iconoRef?.querySelector("svg") as HTMLElement | null;
      const svgDestino = nodo.querySelector('[data-shared="icono"] svg') as HTMLElement | null;
      if (svgOrigen && svgDestino) pares.push({ origen: svgOrigen, destino: svgDestino });
      const tituloDestino = nodo.querySelector('[data-shared="titulo"]') as HTMLElement | null;
      if (textoRef && tituloDestino) pares.push({ origen: textoRef, destino: tituloDestino });
      return pares;
    },
    duracionApertura: 380,
    duracionCierre: 280,
  });

  function cerrar(devolverFoco = true): void {
    abierto = false;
    if (devolverFoco) disparador?.focus();
  }

  function elegir(v: string): void {
    valor = v;
    cerrar();
  }
</script>

<svelte:window
  onkeydown={(e) => e.key === "Escape" && abierto && cerrar()}
  onpointerdown={(e) => abierto && raiz && !raiz.contains(e.target as Node) && cerrar(false)}
/>

<div class="selector" class:selector-abierto={abierto} bind:this={raiz}>
  <button
    bind:this={disparador}
    type="button"
    class="disparador"
    class:abierto
    aria-haspopup="dialog"
    aria-expanded={abierto}
    aria-label={ariaLabel}
    title={ariaLabel}
    onclick={() => (abierto ? cerrar(false) : (abierto = true))}
  >
    <span class="icono-origen" bind:this={iconoRef}><HugeiconsIcon icon={elegida.icono} size={15} strokeWidth={2.1} /></span>
    <span class="texto" bind:this={textoRef}>{elegida.etiqueta}</span>
    <span class="flecha" class:girada={abierto} aria-hidden="true"><HugeiconsIcon icon={ChevronDownIcon} size={14} strokeWidth={2} /></span>
  </button>

  {#if abierto}
    <div class="capa" in:morphApertura out:morphCierre>
      <div class="ventana-desplegable" role="dialog" aria-label={ariaLabel}>
        <div class="contenido-desplegable">
          <div class="cabecera">
            <div class="identidad">
              <span class="insignia-icono" data-shared="icono"><HugeiconsIcon icon={elegida.icono} size={16} strokeWidth={2.1} /></span>
              <div class="textos-cabecera">
                <span class="titulo" data-shared="titulo">{elegida.etiqueta}</span>
                <span class="subtitulo">{subtitulo}</span>
              </div>
            </div>
            <button type="button" class="boton-cerrar" onclick={() => cerrar()} aria-label="Cerrar">
              <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
            </button>
          </div>

          <div class="lista">
            {#each opciones as opcion (opcion.valor)}
              {@const activa = opcion.valor === valor}
              <button type="button" class="tarjeta-opcion" class:activa aria-pressed={activa} data-cascada onclick={() => elegir(opcion.valor)}>
                <span class="icono-opcion"><HugeiconsIcon icon={opcion.icono} size={16} strokeWidth={activa ? 2.2 : 1.9} /></span>
                <span class="cuerpo">
                  <span class="etiqueta">{opcion.etiqueta}</span>
                  <span class="descripcion">{opcion.descripcion}</span>
                </span>
              </button>
            {/each}
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .selector {
    position: relative;
    isolation: isolate;
  }

  .selector.selector-abierto {
    z-index: 30;
  }

  .disparador {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 0 14px;
    height: 40px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font: inherit;
    font-size: 12.5px;
    font-weight: 700;
    white-space: nowrap;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .disparador:hover,
  .disparador.abierto {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .disparador:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .icono-origen {
    display: inline-flex;
  }

  /* Ancho propio del texto y mismo peso/tracking que el título del panel: así el morph lo escala sin deformarlo. */
  .texto {
    line-height: 1;
    color: var(--color-texto-dark);
    font-weight: 800;
    letter-spacing: -0.02em;
  }

  .flecha {
    display: inline-flex;
    transition: transform 0.2s ease;
  }

  .flecha.girada {
    transform: rotate(180deg);
  }

  .capa {
    display: contents;
  }

  .ventana-desplegable {
    position: absolute;
    z-index: 2;
    top: 0;
    left: 0;
    width: 280px;
    max-width: calc(100vw - 24px);
    background: #ffffff;
    border-radius: 24px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    will-change: width, height, transform, border-radius;
  }

  .contenido-desplegable {
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 10px;
    box-sizing: border-box;
    will-change: transform, opacity;
  }

  .cabecera {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 2px 4px;
  }

  .identidad {
    display: flex;
    align-items: center;
    gap: 9px;
    min-width: 0;
  }

  .insignia-icono {
    width: 32px;
    height: 32px;
    border-radius: 11px;
    background-color: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .textos-cabecera {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .titulo {
    font-size: 14px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: -0.02em;
    line-height: 1.1;
    display: inline-block;
    white-space: nowrap;
    /* Sin esto el fantasma del título se escala contra el ancho del subtítulo. */
    align-self: flex-start;
  }

  .subtitulo {
    font-size: 10.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .boton-cerrar {
    width: 28px;
    height: 28px;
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
      color 0.2s ease;
  }

  .boton-cerrar:hover {
    background-color: #e2e8f0;
    color: var(--color-texto-dark);
  }

  .lista {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .tarjeta-opcion {
    width: 100%;
    padding: 9px 10px;
    border-radius: 16px;
    background-color: #f8fafc;
    display: flex;
    align-items: center;
    gap: 10px;
    text-align: left;
    cursor: pointer;
    transition: background-color 0.2s ease;
  }

  /* Hover apenas perceptible, igual que en el encabezado. */
  .tarjeta-opcion:hover:not(.activa) {
    background-color: #f3f6f9;
  }

  .tarjeta-opcion:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .tarjeta-opcion.activa {
    background-color: rgba(var(--vs-primary-raw), 0.1);
  }

  .icono-opcion {
    width: 32px;
    height: 32px;
    border-radius: 11px;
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

  .tarjeta-opcion.activa .icono-opcion {
    background-color: var(--color-primario);
    color: #ffffff;
  }

  .cuerpo {
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex: 1;
    min-width: 0;
  }

  .etiqueta {
    font-size: 12.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
    line-height: 1.25;
  }

  .tarjeta-opcion.activa .etiqueta {
    color: var(--color-primario);
  }

  .descripcion {
    font-size: 10.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
    line-height: 1.35;
  }
</style>
