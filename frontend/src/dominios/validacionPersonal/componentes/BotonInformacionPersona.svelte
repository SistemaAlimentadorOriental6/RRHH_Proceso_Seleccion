<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Cancel01Icon, IdentityCardIcon, InformationCircleIcon, UserIcon } from "@hugeicons/core-free-icons";
  import { morphDesdeOrigen, type ParCompartido } from "../../../compartido/animaciones/morphDesdeOrigen";

  let { nombre, cedula }: { nombre: string; cedula: string } = $props();

  const DATOS = $derived([
    { etiqueta: "Nombre", valor: nombre, icono: UserIcon },
    { etiqueta: "Cédula", valor: cedula, icono: IdentityCardIcon },
  ]);

  let abierto = $state(false);
  let raiz: HTMLDivElement | undefined = $state();
  let disparador: HTMLButtonElement | undefined = $state();
  let iconoRef: HTMLSpanElement | undefined = $state();
  let textoRef: HTMLSpanElement | undefined = $state();

  // Igual que "Configuración" en el encabezado: el botón se convierte en el panel y vuelve a plegarse en él.
  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => disparador ?? null,
    ventana: ".ventana-info",
    contenido: ".contenido-info",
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
</script>

<svelte:window
  onkeydown={(e) => e.key === "Escape" && abierto && cerrar()}
  onpointerdown={(e) => abierto && raiz && !raiz.contains(e.target as Node) && cerrar(false)}
/>

<div class="info" class:info-abierto={abierto} bind:this={raiz}>
  <button
    bind:this={disparador}
    type="button"
    class="disparador"
    class:abierto
    aria-haspopup="dialog"
    aria-expanded={abierto}
    onclick={() => (abierto ? cerrar(false) : (abierto = true))}
  >
    <span class="icono-origen" bind:this={iconoRef}>
      <HugeiconsIcon icon={InformationCircleIcon} size={16} strokeWidth={2.1} />
    </span>
    <span class="texto" bind:this={textoRef}>Información</span>
  </button>

  {#if abierto}
    <div class="capa" in:morphApertura out:morphCierre>
      <div class="ventana-info" role="dialog" aria-label="Información de la persona">
        <div class="contenido-info">
          <div class="cabecera">
            <div class="identidad">
              <span class="insignia-icono" data-shared="icono">
                <HugeiconsIcon icon={InformationCircleIcon} size={16} strokeWidth={2.1} />
              </span>
              <div class="textos-cabecera">
                <span class="titulo" data-shared="titulo">Información</span>
                <span class="subtitulo">Datos de la persona</span>
              </div>
            </div>
            <button type="button" class="boton-cerrar" onclick={() => cerrar()} aria-label="Cerrar">
              <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
            </button>
          </div>

          <div class="lista">
            {#each DATOS as dato (dato.etiqueta)}
              <div class="tarjeta-dato" data-cascada>
                <span class="icono-dato"><HugeiconsIcon icon={dato.icono} size={16} strokeWidth={1.9} /></span>
                <span class="cuerpo">
                  <span class="etiqueta">{dato.etiqueta}</span>
                  <span class="valor">{dato.valor || "—"}</span>
                </span>
              </div>
            {/each}
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .info {
    position: relative;
    isolation: isolate;
  }

  .info.info-abierto {
    z-index: 30;
  }

  .disparador {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    padding: 0 14px;
    height: 38px;
    border-radius: 999px;
    background: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
    font: inherit;
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .disparador:hover,
  .disparador.abierto {
    background: rgba(var(--vs-primary-raw), 0.16);
  }

  .disparador:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .icono-origen {
    display: inline-flex;
  }

  /* Ancho propio del texto: el morph escala el título contra este ancho. */
  .texto {
    line-height: 1;
    font-weight: 800;
    letter-spacing: -0.02em;
    white-space: nowrap;
  }

  .capa {
    display: contents;
  }

  /* El panel nace en el sitio del botón y crece hacia abajo y a la derecha. */
  .ventana-info {
    position: absolute;
    z-index: 2;
    top: 0;
    left: 0;
    width: 300px;
    max-width: calc(100vw - 24px);
    background: #ffffff;
    border-radius: 24px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    transform-origin: top left;
    will-change: width, height, transform, border-radius;
  }

  .contenido-info {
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

  .tarjeta-dato {
    padding: 9px 10px;
    border-radius: 16px;
    background-color: #f8fafc;
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .icono-dato {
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
  }

  .cuerpo {
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex: 1;
    min-width: 0;
  }

  .etiqueta {
    font-size: 10.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
    line-height: 1.35;
  }

  .valor {
    font-size: 12.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
</style>
