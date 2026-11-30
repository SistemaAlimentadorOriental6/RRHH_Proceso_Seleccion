<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { ChevronDownIcon, Tick02Icon } from "@hugeicons/core-free-icons";
  import { morphDesdeOrigen } from "../animaciones/morphDesdeOrigen";

  interface Opcion {
    valor: string;
    etiqueta: string;
  }

  interface Propiedades {
    id: string;
    valor?: string;
    opciones: Opcion[];
    placeholder?: string;
    /** id del elemento que describe el selector (su etiqueta visible). */
    etiquetadoPor?: string;
    deshabilitado?: boolean;
    invalido?: boolean;
  }

  let {
    id,
    valor = $bindable(),
    opciones,
    placeholder = "Selecciona",
    etiquetadoPor,
    deshabilitado = false,
    invalido = false,
  }: Propiedades = $props();

  let abierto = $state(false);
  let activo = $state(0);
  let raiz: HTMLDivElement | undefined = $state();
  let disparador: HTMLButtonElement | undefined = $state();
  let lista: HTMLUListElement | undefined = $state();

  const seleccionada = $derived(opciones.find((o) => o.valor === valor));

  // La lista sale de detrás del disparador (que sigue visible) y se pliega de vuelta en él.
  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => disparador ?? null,
    ventana: ".ventana-lista",
    contenido: ".lista",
    mantenerOrigen: true,
    duracionApertura: 360,
    duracionCierre: 260,
  });

  function abrir(): void {
    if (deshabilitado || opciones.length === 0) return;
    const i = opciones.findIndex((o) => o.valor === valor);
    activo = i >= 0 ? i : 0;
    abierto = true;
  }

  function cerrar(devolverFoco = true): void {
    abierto = false;
    if (devolverFoco) disparador?.focus();
  }

  function elegir(i: number): void {
    const opcion = opciones[i];
    if (!opcion) return;
    valor = opcion.valor;
    cerrar();
  }

  function teclaDisparador(e: KeyboardEvent): void {
    if (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      abrir();
    }
  }

  function teclaLista(e: KeyboardEvent): void {
    switch (e.key) {
      case "ArrowDown":
        e.preventDefault();
        activo = Math.min(activo + 1, opciones.length - 1);
        break;
      case "ArrowUp":
        e.preventDefault();
        activo = Math.max(activo - 1, 0);
        break;
      case "Home":
        e.preventDefault();
        activo = 0;
        break;
      case "End":
        e.preventDefault();
        activo = opciones.length - 1;
        break;
      case "Enter":
      case " ":
        e.preventDefault();
        elegir(activo);
        break;
      case "Escape":
        e.preventDefault();
        cerrar();
        break;
      case "Tab":
        cerrar(false);
        break;
    }
  }

  function alPresionarFuera(e: PointerEvent): void {
    if (abierto && raiz && !raiz.contains(e.target as Node)) cerrar(false);
  }

  // La lista toma el foco al abrirse para que las flechas funcionen de inmediato.
  $effect(() => {
    if (abierto) lista?.focus({ preventScroll: true });
  });

  // Mantiene visible la opción activa cuando se navega con el teclado.
  $effect(() => {
    if (abierto) document.getElementById(`${id}-op-${activo}`)?.scrollIntoView({ block: "nearest" });
  });

  $effect(() => {
    if (deshabilitado && abierto) abierto = false;
  });
</script>

<svelte:window onpointerdown={alPresionarFuera} />

<div class="selector" class:selector-abierto={abierto} bind:this={raiz}>
  <button
    bind:this={disparador}
    type="button"
    {id}
    class="disparador"
    class:invalido
    class:abierto
    aria-haspopup="listbox"
    aria-expanded={abierto}
    aria-labelledby={etiquetadoPor}
    disabled={deshabilitado}
    onclick={() => (abierto ? cerrar(false) : abrir())}
    onkeydown={teclaDisparador}
  >
    <span class:vacio={!seleccionada}>{seleccionada?.etiqueta ?? placeholder}</span>
    <span class="flecha" class:girada={abierto} aria-hidden="true">
      <HugeiconsIcon icon={ChevronDownIcon} size={14} strokeWidth={2} />
    </span>
  </button>

  {#if abierto}
    <div class="capa-lista" in:morphApertura out:morphCierre>
      <div class="ventana-lista">
        <ul
          bind:this={lista}
          class="lista"
          class:larga={opciones.length > 40}
          role="listbox"
          tabindex="-1"
          aria-labelledby={id}
          aria-activedescendant={`${id}-op-${activo}`}
          onkeydown={teclaLista}
        >
          {#each opciones as opcion, i (opcion.valor)}
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <li
              id={`${id}-op-${i}`}
              role="option"
              aria-selected={opcion.valor === valor}
              class:activa={i === activo}
              class:elegida={opcion.valor === valor}
              data-cascada={i < 8 ? "" : undefined}
              onpointerenter={() => (activo = i)}
              onclick={() => elegir(i)}
            >
              <span>{opcion.etiqueta}</span>
              {#if opcion.valor === valor}
                <HugeiconsIcon icon={Tick02Icon} size={13} strokeWidth={3} />
              {/if}
            </li>
          {/each}
        </ul>
      </div>
    </div>
  {/if}
</div>

<style>
  .selector {
    position: relative;
    min-width: 0;
    /* Contexto propio: la lista (z 0) queda bajo el disparador (z 1) sin mezclarse con otros campos. */
    isolation: isolate;
  }

  .selector.selector-abierto {
    z-index: 30;
  }

  .disparador {
    position: relative;
    z-index: 1;
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 9px 12px;
    border-radius: 10px;
    border: 1.5px solid var(--color-fondo-soft);
    background: #ffffff;
    font: inherit;
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-dark);
    text-align: left;
    cursor: pointer;
    transition:
      border-color 0.15s ease,
      box-shadow 0.15s ease;
  }

  .disparador span:first-child {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .disparador.abierto,
  .disparador:focus-visible {
    outline: none;
    border-color: var(--color-primario);
    box-shadow: 0 0 0 3px rgba(var(--vs-primary-raw), 0.15);
  }

  .disparador.invalido {
    border-color: #ef4444;
  }

  .disparador:disabled {
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    cursor: not-allowed;
  }

  .vacio {
    color: var(--color-texto-grey);
  }

  .flecha {
    display: inline-flex;
    flex-shrink: 0;
    color: var(--color-texto-grey);
    transition: transform 0.2s ease;
  }

  .flecha.girada {
    transform: rotate(180deg);
  }

  /* Solo agrupa la transición; no genera caja propia. */
  .capa-lista {
    display: contents;
  }

  .ventana-lista {
    position: absolute;
    z-index: 0;
    top: calc(100% + 6px);
    left: 0;
    right: 0;
    background: #ffffff;
    border-radius: 14px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
  }

  .lista {
    max-height: 260px;
    overflow-y: auto;
    margin: 0;
    padding: 6px;
    list-style: none;
    box-sizing: border-box;
    outline: none;
    scrollbar-width: thin;
    will-change: transform, opacity;
  }

  /* Listas largas (municipios): las filas fuera de vista no se miden ni pintan. Solo en
     listas largas: su altura ya está limitada por max-height, y en las cortas la estimación
     de altura de las filas aún no pintadas falsearía el tamaño final que mide el morph. */
  .lista.larga li {
    content-visibility: auto;
    contain-intrinsic-size: auto 17px;
  }

  .lista li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 8px 10px;
    border-radius: 10px;
    font-size: 13px;
    color: #475569;
    cursor: pointer;
  }

  .lista li.activa {
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
  }

  .lista li.elegida {
    color: var(--color-primario);
    font-weight: 700;
  }
</style>
