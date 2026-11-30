<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Cancel01Icon } from "@hugeicons/core-free-icons";
  import { morphDesdeOrigen, type ParCompartido } from "../animaciones/morphDesdeOrigen";

  type Icono = typeof Cancel01Icon;

  interface Propiedades {
    /** Texto del botón que abre la confirmación. */
    etiqueta: string;
    icono: Icono;
    /** Título del panel. */
    titulo: string;
    /** Qué va a pasar, en una frase. */
    descripcion: string;
    /** Cuántas personas (o cosas) alcanza la acción. */
    cantidad: number;
    /** Palabra de lo contado: "personas". */
    unidad?: string;
    textoConfirmar?: string;
    deshabilitado?: boolean;
    ayuda?: string;
    alConfirmar: () => void;
  }

  let { etiqueta, icono, titulo, descripcion, cantidad, unidad = "personas", textoConfirmar = "Confirmar", deshabilitado = false, ayuda, alConfirmar }: Propiedades = $props();

  let abierto = $state(false);
  let raiz: HTMLDivElement | undefined = $state();
  let disparador: HTMLButtonElement | undefined = $state();
  let iconoRef: HTMLSpanElement | undefined = $state();

  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => disparador ?? null,
    ventana: ".ventana-confirmar",
    contenido: ".contenido-confirmar",
    compartidos: (nodo) => {
      const pares: ParCompartido[] = [];
      const svgOrigen = iconoRef?.querySelector("svg") as HTMLElement | null;
      const svgDestino = nodo.querySelector('[data-shared="icono"] svg') as HTMLElement | null;
      if (svgOrigen && svgDestino) pares.push({ origen: svgOrigen, destino: svgDestino });
      return pares;
    },
    duracionApertura: 380,
    duracionCierre: 280,
  });

  function cerrar(devolverFoco = true): void {
    abierto = false;
    if (devolverFoco) disparador?.focus();
  }

  function confirmar(): void {
    cerrar();
    alConfirmar();
  }
</script>

<svelte:window
  onkeydown={(e) => e.key === "Escape" && abierto && cerrar()}
  onpointerdown={(e) => abierto && raiz && !raiz.contains(e.target as Node) && cerrar(false)}
/>

<div class="raiz" class:raiz-abierta={abierto} bind:this={raiz}>
  <button
    bind:this={disparador}
    type="button"
    class="boton"
    disabled={deshabilitado}
    aria-haspopup="dialog"
    aria-expanded={abierto}
    title={ayuda}
    onclick={() => (abierto ? cerrar(false) : (abierto = true))}
  >
    <span class="icono-origen" bind:this={iconoRef}><HugeiconsIcon icon={icono} size={14} strokeWidth={2} /></span>
    <span>{etiqueta}</span>
  </button>

  {#if abierto}
    <div class="capa" in:morphApertura out:morphCierre>
      <div class="ventana-confirmar" role="alertdialog" aria-label={titulo}>
        <div class="contenido-confirmar">
          <div class="cabecera">
            <div class="identidad">
              <span class="insignia-icono" data-shared="icono"><HugeiconsIcon icon={icono} size={16} strokeWidth={2.1} /></span>
              <div class="textos-cabecera">
                <span class="titulo">{titulo}</span>
                <span class="subtitulo">Confirma para continuar</span>
              </div>
            </div>
            <button type="button" class="boton-cerrar" onclick={() => cerrar()} aria-label="Cerrar">
              <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
            </button>
          </div>

          <div class="resumen" data-cascada>
            <strong>{cantidad}</strong>
            <span>{cantidad === 1 && unidad.endsWith("s") ? unidad.slice(0, -1) : unidad}</span>
          </div>
          <p class="descripcion" data-cascada>{descripcion}</p>

          <div class="acciones" data-cascada>
            <button type="button" class="cancelar" onclick={() => cerrar()}>Cancelar</button>
            <button type="button" class="confirmar" disabled={cantidad === 0} onclick={confirmar}>{textoConfirmar}</button>
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .raiz {
    position: relative;
    isolation: isolate;
    display: inline-flex;
  }

  .raiz.raiz-abierta {
    z-index: 30;
  }

  .boton {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 9px 15px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font: inherit;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .boton:hover:not(:disabled) {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .boton:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .boton:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .icono-origen {
    display: inline-flex;
  }

  .capa {
    display: contents;
  }

  /* El panel nace en el botón y crece hacia abajo. */
  .ventana-confirmar {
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

  .contenido-confirmar {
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

  .resumen {
    display: flex;
    align-items: baseline;
    gap: 8px;
    padding: 12px 14px;
    border-radius: 16px;
    background: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
  }

  .resumen strong {
    font-size: 26px;
    font-weight: 800;
    letter-spacing: -0.02em;
    line-height: 1;
  }

  .resumen span {
    font-size: 12px;
    font-weight: 700;
  }

  .descripcion {
    margin: 0;
    padding: 0 4px;
    font-size: 11.5px;
    line-height: 1.5;
    color: var(--color-texto-grey);
  }

  .acciones {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }

  .cancelar,
  .confirmar {
    font: inherit;
    font-size: 12px;
    font-weight: 700;
    padding: 9px 18px;
    border-radius: 999px;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      opacity 0.2s ease;
  }

  .cancelar {
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
  }

  .cancelar:hover {
    background: #e2e8f0;
  }

  .confirmar {
    background: var(--color-primario);
    color: #ffffff;
  }

  .confirmar:hover:not(:disabled) {
    opacity: 0.9;
  }

  .confirmar:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
</style>
