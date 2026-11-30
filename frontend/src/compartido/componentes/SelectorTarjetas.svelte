<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import {
    Cancel01Icon,
    CheckmarkCircle02Icon,
    ChevronDownIcon,
    Search01Icon,
    Task01Icon,
    Tick02Icon,
  } from "@hugeicons/core-free-icons";
  import { morphDesdeOrigen, type ParCompartido } from "../animaciones/morphDesdeOrigen";

  interface Opcion {
    valor: string;
    etiqueta: string;
    descripcion?: string;
  }

  interface Propiedades {
    id: string;
    valor?: string;
    opciones: Opcion[];
    placeholder?: string;
    /** Subtítulo mostrado en la cabecera del panel desplegable (ej. nombre del campo). */
    subtitulo?: string;
    etiquetadoPor?: string;
    deshabilitado?: boolean;
    invalido?: boolean;
  }

  let {
    id,
    valor = $bindable(),
    opciones,
    placeholder = "Selecciona",
    subtitulo = "Elige una opción",
    etiquetadoPor,
    deshabilitado = false,
    invalido = false,
  }: Propiedades = $props();

  let abierto = $state(false);
  let busqueda = $state("");
  let raiz: HTMLDivElement | undefined = $state();
  let disparador: HTMLButtonElement | undefined = $state();
  let iconoRef: HTMLSpanElement | undefined = $state();
  let campoBusqueda: HTMLInputElement | undefined = $state();

  const seleccionada = $derived(opciones.find((o) => o.valor === valor));
  const conBuscador = $derived(opciones.length > 10);
  const opcionesFiltradas = $derived.by(() => {
    const q = busqueda.trim().toLowerCase();
    if (!q) return opciones;
    return opciones.filter((o) => o.etiqueta.toLowerCase().includes(q));
  });

  // El botón se transforma en el panel de tarjetas y vuelve a plegarse en él al cerrar.
  // Solo compartimos el icono para evitar que textos largos o truncados (p. ej. departamentos/cargos)
  // se escalen con distinto ancho entre el botón y la cabecera.
  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => disparador ?? null,
    ventana: ".ventana-tarjetas",
    contenido: ".contenido-tarjetas",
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

  function abrir(): void {
    if (deshabilitado || opciones.length === 0) return;
    busqueda = "";
    abierto = true;
  }

  function cerrar(devolverFoco = true): void {
    abierto = false;
    busqueda = "";
    if (devolverFoco) disparador?.focus();
  }

  function elegir(v: string): void {
    valor = v;
    cerrar();
  }

  $effect(() => {
    if (deshabilitado && abierto) abierto = false;
  });

  $effect(() => {
    if (abierto && conBuscador) {
      queueMicrotask(() => campoBusqueda?.focus({ preventScroll: true }));
    }
  });
</script>

<svelte:window
  onkeydown={(e) => e.key === "Escape" && abierto && cerrar()}
  onpointerdown={(e) => abierto && raiz && !raiz.contains(e.target as Node) && cerrar(false)}
/>

<div class="selector" class:selector-abierto={abierto} bind:this={raiz}>
  <button
    bind:this={disparador}
    type="button"
    {id}
    class="disparador"
    class:seleccionado={Boolean(seleccionada)}
    class:invalido
    class:abierto
    aria-haspopup="dialog"
    aria-expanded={abierto}
    aria-labelledby={etiquetadoPor}
    disabled={deshabilitado}
    onclick={() => (abierto ? cerrar(false) : abrir())}
  >
    <span class="icono-origen" bind:this={iconoRef}>
      <HugeiconsIcon icon={seleccionada ? CheckmarkCircle02Icon : Task01Icon} size={16} strokeWidth={2.1} />
    </span>
    <span class="texto" class:vacio={!seleccionada}>
      {seleccionada?.etiqueta ?? placeholder}
    </span>
    <span class="flecha" class:girada={abierto} aria-hidden="true">
      <HugeiconsIcon icon={ChevronDownIcon} size={14} strokeWidth={2} />
    </span>
  </button>

  {#if abierto}
    <div class="capa" in:morphApertura out:morphCierre>
      <div class="ventana-tarjetas" role="dialog" aria-labelledby={etiquetadoPor}>
        <div class="contenido-tarjetas">
          <div class="cabecera">
            <div class="identidad">
              <span class="insignia-icono" data-shared="icono">
                <HugeiconsIcon icon={seleccionada ? CheckmarkCircle02Icon : Task01Icon} size={16} strokeWidth={2.1} />
              </span>
              <div class="textos-cabecera">
                <span class="titulo" data-shared="titulo">{seleccionada?.etiqueta ?? placeholder}</span>
                <span class="subtitulo">{subtitulo}</span>
              </div>
            </div>
            <button type="button" class="boton-cerrar" onclick={() => cerrar()} aria-label="Cerrar">
              <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
            </button>
          </div>

          {#if conBuscador}
            <div class="buscador">
              <span class="icono-buscador" aria-hidden="true">
                <HugeiconsIcon icon={Search01Icon} size={14} strokeWidth={2.1} />
              </span>
              <input
                bind:this={campoBusqueda}
                type="search"
                class="entrada-buscador"
                placeholder="Buscar opción…"
                bind:value={busqueda}
              />
            </div>
          {/if}

          <div class="lista" role="listbox" aria-labelledby={etiquetadoPor}>
            {#each opcionesFiltradas as opcion, i (opcion.valor)}
              {@const activa = opcion.valor === valor}
              <button
                type="button"
                role="option"
                aria-selected={activa}
                class="tarjeta-opcion"
                class:activa
                data-cascada={i < 8 ? "" : undefined}
                onclick={() => elegir(opcion.valor)}
              >
                <span class="icono-opcion">
                  <HugeiconsIcon icon={activa ? Tick02Icon : Task01Icon} size={15} strokeWidth={activa ? 2.6 : 1.9} />
                </span>
                <span class="cuerpo">
                  <span class="etiqueta">{opcion.etiqueta}</span>
                  {#if opcion.descripcion}
                    <span class="descripcion">{opcion.descripcion}</span>
                  {/if}
                </span>
              </button>
            {:else}
              <p class="sin-resultados">Sin coincidencias</p>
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
    min-width: 0;
    isolation: isolate;
  }

  .selector.selector-abierto {
    z-index: 30;
  }

  .disparador {
    width: 100%;
    display: inline-flex;
    align-items: center;
    gap: 9px;
    padding: 0 14px;
    height: 38px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font: inherit;
    font-size: 12.5px;
    font-weight: 700;
    text-align: left;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease,
      box-shadow 0.15s ease;
  }

  .disparador:hover:not(:disabled) {
    background: #eef2f5;
  }

  .disparador.seleccionado {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .disparador.invalido {
    box-shadow: inset 0 0 0 1.5px #ef4444;
  }

  .disparador:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .disparador:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .icono-origen {
    display: inline-flex;
    flex-shrink: 0;
  }

  .texto {
    line-height: 1.1;
    font-weight: 800;
    letter-spacing: -0.02em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  .texto.vacio {
    color: var(--color-texto-grey);
    font-weight: 700;
  }

  .flecha {
    margin-left: auto;
    display: inline-flex;
    flex-shrink: 0;
    transition: transform 0.2s ease;
  }

  .flecha.girada {
    transform: rotate(180deg);
  }

  .capa {
    display: contents;
  }

  .ventana-tarjetas {
    position: absolute;
    z-index: 2;
    top: 0;
    left: 0;
    width: 100%;
    min-width: min(272px, calc(100vw - 24px));
    max-width: calc(100vw - 24px);
    background: #ffffff;
    border-radius: 24px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    will-change: width, height, transform, border-radius;
  }

  .contenido-tarjetas {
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
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 100%;
    align-self: flex-start;
  }

  .subtitulo {
    font-size: 10.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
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

  .buscador {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 12px;
    height: 34px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
  }

  .icono-buscador {
    display: inline-flex;
    color: var(--color-texto-grey);
    flex-shrink: 0;
  }

  .entrada-buscador {
    width: 100%;
    border: none;
    background: transparent;
    font: inherit;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-dark);
    outline: none;
    min-width: 0;
  }

  .entrada-buscador::placeholder {
    color: var(--color-texto-grey);
  }

  .lista {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-height: 252px;
    overflow-y: auto;
    padding-right: 2px;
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

  .sin-resultados {
    margin: 4px 0;
    padding: 10px;
    text-align: center;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }
</style>
