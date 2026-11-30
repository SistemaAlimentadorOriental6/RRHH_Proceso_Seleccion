<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { ArrowLeft01Icon, ArrowRight01Icon, Calendar03Icon, ChevronDownIcon } from "@hugeicons/core-free-icons";
  import { fly } from "svelte/transition";
  import { cubicOut } from "svelte/easing";
  import { morphDesdeOrigen } from "../animaciones/morphDesdeOrigen";

  interface Propiedades {
    id: string;
    /** Fecha AAAA-MM-DD ('' si no hay); el mismo formato que un input date. */
    valor?: string;
    placeholder?: string;
    /** id del elemento que describe el campo (su etiqueta visible). */
    etiquetadoPor?: string;
    deshabilitado?: boolean;
    invalido?: boolean;
    variante?: "estandar" | "pildora";
  }

  let {
    id,
    valor = $bindable(),
    placeholder = "Selecciona una fecha",
    etiquetadoPor,
    deshabilitado = false,
    invalido = false,
    variante = "estandar",
  }: Propiedades = $props();

  const MESES = ["Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio", "Julio", "Agosto", "Septiembre", "Octubre", "Noviembre", "Diciembre"];
  const MESES_CORTOS = ["Ene", "Feb", "Mar", "Abr", "May", "Jun", "Jul", "Ago", "Sep", "Oct", "Nov", "Dic"];
  const DIAS = ["L", "M", "X", "J", "V", "S", "D"];
  const pad = (n: number) => String(n).padStart(2, "0");
  const iso = (a: number, m: number, d: number) => `${a}-${pad(m + 1)}-${pad(d)}`;
  const hoy = () => new Date().toLocaleDateString("sv-SE");

  let abierto = $state(false);
  let vista = $state<"dias" | "meses" | "anios">("dias");
  let anio = $state(new Date().getFullYear());
  let mes = $state(new Date().getMonth());
  let inicioAnios = $state(Math.floor(new Date().getFullYear() / 12) * 12);
  // 1 si se avanza, -1 si se retrocede: de ahí sale el lado por el que entra la cuadrícula.
  let sentido = $state(1);
  let raiz: HTMLDivElement | undefined = $state();
  let disparador: HTMLButtonElement | undefined = $state();

  const texto = $derived(valor ? valor.split("-").reverse().join("/") : "");
  const huecos = $derived((new Date(anio, mes, 1).getDay() + 6) % 7); // la semana empieza el lunes
  const diasDelMes = $derived(new Date(anio, mes + 1, 0).getDate());
  const aniosBloque = $derived(Array.from({ length: 12 }, (_, i) => inicioAnios + i));

  // El panel sale de detrás del campo (que sigue visible) y se pliega de vuelta en él.
  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => disparador ?? null,
    ventana: ".ventana-fecha",
    contenido: ".contenido-fecha",
    mantenerOrigen: true,
    duracionApertura: 360,
    duracionCierre: 260,
  });

  function abrir(): void {
    if (deshabilitado) return;
    const base = valor ? new Date(`${valor}T00:00:00`) : new Date();
    anio = base.getFullYear();
    mes = base.getMonth();
    inicioAnios = Math.floor(anio / 12) * 12;
    vista = "dias";
    abierto = true;
  }

  function cerrar(devolverFoco = true): void {
    abierto = false;
    if (devolverFoco) disparador?.focus();
  }

  function mover(delta: number): void {
    sentido = delta;
    if (vista === "anios") {
      inicioAnios += delta * 12;
      return;
    }
    if (vista === "meses") {
      anio += delta;
      return;
    }
    const f = new Date(anio, mes + delta, 1);
    anio = f.getFullYear();
    mes = f.getMonth();
  }

  function alternarMeses(): void {
    vista = vista === "meses" ? "dias" : "meses";
  }

  function alternarAnios(): void {
    inicioAnios = Math.floor(anio / 12) * 12;
    vista = vista === "anios" ? "dias" : "anios";
  }

  function elegirMes(m: number): void {
    mes = m;
    vista = "dias";
  }

  function elegirAnio(a: number): void {
    anio = a;
    vista = "dias";
  }

  function elegir(d: number): void {
    valor = iso(anio, mes, d);
    cerrar();
  }

  function irAHoy(): void {
    valor = hoy();
    cerrar();
  }

  $effect(() => {
    if (deshabilitado && abierto) abierto = false;
  });
</script>

<svelte:window
  onkeydown={(e) => e.key === "Escape" && abierto && cerrar()}
  onpointerdown={(e) => abierto && raiz && !raiz.contains(e.target as Node) && cerrar(false)}
/>

<div class="campo-fecha" class:abierto bind:this={raiz}>
  <button
    bind:this={disparador}
    type="button"
    {id}
    class="disparador"
    class:pildora={variante === "pildora"}
    class:seleccionado={Boolean(texto)}
    class:invalido
    class:abierto
    aria-haspopup="dialog"
    aria-expanded={abierto}
    aria-labelledby={etiquetadoPor}
    disabled={deshabilitado}
    onclick={() => (abierto ? cerrar(false) : abrir())}
  >
    <span class="icono"><HugeiconsIcon icon={Calendar03Icon} size={15} strokeWidth={2.1} /></span>
    <span class="texto" class:vacio={!texto}>{texto || placeholder}</span>
    <span class="flecha" class:girada={abierto} aria-hidden="true"><HugeiconsIcon icon={ChevronDownIcon} size={14} strokeWidth={2} /></span>
  </button>

  {#if abierto}
    <div class="capa" in:morphApertura out:morphCierre>
      <div class="ventana-fecha" role="dialog" aria-label="Elegir fecha">
        <div class="contenido-fecha">
          <div class="cabecera" data-cascada>
            <button type="button" class="paso" onclick={() => mover(-1)} aria-label={vista === "anios" ? "Años anteriores" : "Anterior"}>
              <HugeiconsIcon icon={ArrowLeft01Icon} size={15} strokeWidth={2.2} />
            </button>
            <div class="titulo-cabecera">
              <button type="button" class="boton-cabecera" class:activo={vista === "meses"} onclick={alternarMeses}>
                {MESES[mes]}
              </button>
              <button type="button" class="boton-cabecera" class:activo={vista === "anios"} onclick={alternarAnios}>
                {anio}
              </button>
            </div>
            <button type="button" class="paso" onclick={() => mover(1)} aria-label={vista === "anios" ? "Años siguientes" : "Siguiente"}>
              <HugeiconsIcon icon={ArrowRight01Icon} size={15} strokeWidth={2.2} />
            </button>
          </div>

          {#if vista === "dias"}
            <div class="semana" aria-hidden="true" data-cascada>
              {#each DIAS as d (d)}<span>{d}</span>{/each}
            </div>

            <div class="cuadro" data-cascada>
              {#key `${anio}-${mes}`}
                <div class="dias" in:fly={{ x: sentido * 22, duration: 240, easing: cubicOut }}>
                  {#each Array(huecos) as _, i (i)}<span></span>{/each}
                  {#each Array(diasDelMes) as _, i (i)}
                    {@const f = iso(anio, mes, i + 1)}
                    <button type="button" class="dia" class:elegido={f === valor} class:hoy={f === hoy()} onclick={() => elegir(i + 1)}>
                      {i + 1}
                    </button>
                  {/each}
                </div>
              {/key}
            </div>
          {:else if vista === "meses"}
            <div class="cuadro" data-cascada>
              {#key anio}
                <div class="rejilla-selector" in:fly={{ x: sentido * 22, duration: 220, easing: cubicOut }}>
                  {#each MESES_CORTOS as nombreMes, i (nombreMes)}
                    <button type="button" class="celda-selector" class:elegido={i === mes} onclick={() => elegirMes(i)}>
                      {nombreMes}
                    </button>
                  {/each}
                </div>
              {/key}
            </div>
          {:else}
            <div class="cuadro" data-cascada>
              {#key inicioAnios}
                <div class="rejilla-selector" in:fly={{ x: sentido * 22, duration: 220, easing: cubicOut }}>
                  {#each aniosBloque as a (a)}
                    <button type="button" class="celda-selector" class:elegido={a === anio} onclick={() => elegirAnio(a)}>
                      {a}
                    </button>
                  {/each}
                </div>
              {/key}
            </div>
          {/if}

          <div class="pie" data-cascada>
            <button type="button" class="enlace" onclick={irAHoy}>Hoy</button>
            {#if valor}<button type="button" class="enlace" onclick={() => { valor = ""; cerrar(); }}>Quitar</button>{/if}
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .campo-fecha {
    position: relative;
    min-width: 0;
    isolation: isolate;
  }

  .campo-fecha.abierto {
    z-index: 30;
  }

  .disparador {
    position: relative;
    z-index: 1;
    width: 100%;
    display: flex;
    align-items: center;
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
    opacity: 0.6;
    cursor: not-allowed;
  }

  .disparador.pildora {
    height: 38px;
    padding: 0 14px;
    border: none;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    font-size: 12.5px;
    font-weight: 800;
    letter-spacing: -0.02em;
    transition:
      background-color 0.2s ease,
      color 0.2s ease,
      box-shadow 0.15s ease;
  }

  .disparador.pildora:hover:not(:disabled) {
    background: #eef2f5;
  }

  .disparador.pildora.seleccionado {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .disparador.pildora.invalido {
    box-shadow: inset 0 0 0 1.5px #ef4444;
  }

  .disparador.pildora .icono {
    color: inherit;
  }

  .disparador.pildora .texto.vacio {
    font-weight: 700;
  }

  .icono {
    display: inline-flex;
    color: var(--color-primario);
  }

  .texto {
    flex: 1;
  }

  .vacio {
    color: var(--color-texto-grey);
  }

  .flecha {
    display: inline-flex;
    color: var(--color-texto-grey);
    transition: transform 0.2s ease;
  }

  .flecha.girada {
    transform: rotate(180deg);
  }

  .capa {
    display: contents;
  }

  .ventana-fecha {
    position: absolute;
    z-index: 0;
    top: calc(100% + 6px);
    left: 0;
    width: 292px;
    max-width: calc(100vw - 24px);
    background: #ffffff;
    border-radius: 22px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
  }

  .contenido-fecha {
    padding: 14px;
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
    gap: 8px;
  }

  .titulo-cabecera {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }

  .boton-cabecera {
    padding: 4px 8px;
    border-radius: 999px;
    font: inherit;
    font-size: 13.5px;
    font-weight: 800;
    letter-spacing: -0.01em;
    color: var(--color-texto-dark);
    cursor: pointer;
    transition:
      background-color 0.15s ease,
      color 0.15s ease;
  }

  .boton-cabecera:hover,
  .boton-cabecera.activo {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .paso {
    width: 32px;
    height: 32px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: #64748b;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .paso:hover {
    background: #e2e8f0;
    color: var(--color-texto-dark);
  }

  .semana,
  .dias {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 2px;
  }

  .semana span {
    text-align: center;
    font-size: 10.5px;
    font-weight: 700;
    color: var(--color-texto-grey);
  }

  /* Los días de un mes saliente no se superponen con los del entrante. */
  .cuadro {
    display: grid;
    overflow: hidden;
  }

  .dia {
    aspect-ratio: 1;
    border-radius: 12px;
    font: inherit;
    font-size: 12.5px;
    font-weight: 600;
    color: #475569;
    cursor: pointer;
    transition: background-color 0.2s ease;
  }

  .dia:hover:not(.elegido) {
    background: var(--color-fondo-soft);
  }

  .dia:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 1px;
  }

  .dia.hoy:not(.elegido) {
    color: var(--color-primario);
    background: rgba(var(--vs-primary-raw), 0.1);
  }

  .dia.elegido {
    background: var(--color-primario);
    color: #ffffff;
    font-weight: 700;
  }

  .rejilla-selector {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 6px;
    padding: 4px 0;
  }

  .celda-selector {
    padding: 10px 6px;
    border-radius: 14px;
    background: #f8fafc;
    font: inherit;
    font-size: 12.5px;
    font-weight: 700;
    color: #475569;
    cursor: pointer;
    transition:
      background-color 0.15s ease,
      color 0.15s ease;
  }

  .celda-selector:hover:not(.elegido) {
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
  }

  .celda-selector.elegido {
    background: var(--color-primario);
    color: #ffffff;
  }

  .pie {
    display: flex;
    justify-content: space-between;
    gap: 8px;
  }

  .enlace {
    font: inherit;
    font-size: 12px;
    font-weight: 700;
    color: var(--color-primario);
    padding: 6px 10px;
    border-radius: 12px;
    cursor: pointer;
    transition: background-color 0.2s ease;
  }

  .enlace:hover {
    background: rgba(var(--vs-primary-raw), 0.1);
  }
</style>
