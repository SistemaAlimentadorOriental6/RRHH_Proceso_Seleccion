<script lang="ts">
  import { flip } from "svelte/animate";
  import { fade, fly, slide } from "svelte/transition";
  import { cubicInOut, cubicOut } from "svelte/easing";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { ChevronLeftIcon, ChevronRightIcon } from "@hugeicons/core-free-icons";
  import type { CandidatoEnVivo } from "../contratos/modelosCandidatos";
  import { veredictoDe } from "../dominio/evaluacionEtapas";
  import { claveRutaCandidato } from "../dominio/identidadCandidato";
  import TarjetaCandidatoBase from "./TarjetaCandidatoBase.svelte";

  interface Propiedades {
    candidatosCola: CandidatoEnVivo[];
    idsVacantes: string[];
    ahora?: number;
    enCamino: Set<string>;
    esperaTurno: (c: CandidatoEnVivo) => boolean;
    enReposo: (c: CandidatoEnVivo) => boolean;
    animarReacomodo?: boolean;
    alAbrirFlujo: (candidato: CandidatoEnVivo) => void;
    alAbrirResultados: (candidato: CandidatoEnVivo) => void;
  }

  let {
    candidatosCola,
    ahora,
    idsVacantes,
    enCamino,
    esperaTurno,
    enReposo,
    animarReacomodo = true,
    alAbrirFlujo,
    alAbrirResultados,
  }: Propiedades = $props();

  let filaCola = $state<HTMLElement | null>(null);
  let hayIzquierda = $state(false);
  let hayDerecha = $state(false);

  const sinMovimiento = Boolean(
    typeof matchMedia !== "undefined" &&
      matchMedia("(prefers-reduced-motion: reduce)")?.matches,
  );

  function acomodar(
    nodo: Element,
    rects: { from: DOMRect; to: DOMRect },
    parametros?: Parameters<typeof flip>[2],
  ) {
    if (sinMovimiento || !animarReacomodo) return { duration: 0 };
    return flip(nodo, rects, parametros);
  }

  function controlScroll(nodo: HTMLElement) {
    const actualizar = () => {
      const izq = nodo.scrollLeft > 4;
      const der = nodo.scrollLeft + nodo.clientWidth < nodo.scrollWidth - 4;
      hayIzquierda = izq;
      hayDerecha = der;
      nodo.style.setProperty("--fi", izq ? "40px" : "0px");
      nodo.style.setProperty("--fd", der ? "40px" : "0px");
    };
    nodo.addEventListener("scroll", actualizar, { passive: true });
    const tamano = new ResizeObserver(actualizar);
    tamano.observe(nodo);
    const hijos = new MutationObserver(actualizar);
    hijos.observe(nodo, { childList: true });
    actualizar();
    return {
      destroy() {
        nodo.removeEventListener("scroll", actualizar);
        tamano.disconnect();
        hijos.disconnect();
      },
    };
  }

  function recorrerCola(sentido: -1 | 1): void {
    filaCola?.scrollBy?.({
      left: sentido * filaCola.clientWidth * 0.8,
      behavior: "smooth",
    });
  }

  $effect(() => {
    void candidatosCola[0]?.identidadEstable;
    filaCola?.scrollTo?.({ left: 0, behavior: "smooth" });
  });

  const esCompacta = (c: CandidatoEnVivo) =>
    c.fase === "en_cola" && !c.resultado;
</script>

{#if candidatosCola.length > 0}
  <section
    class="seccion-cola"
    in:slide={{ duration: 400 }}
    out:slide={{ delay: 900, duration: 350 }}
  >
    <div class="titulo-seccion">
      <h4>
        Por verificar
        <span class="contador-seccion">{candidatosCola.length}</span>
      </h4>
      <span class="ayuda-seccion">Al terminar pasan a Analizados</span>
    </div>
    <div class="cola-marco">
      <button
        type="button"
        class="flecha-cola flecha-izq"
        class:visible={hayIzquierda}
        aria-label="Ver anteriores"
        onclick={() => recorrerCola(-1)}
      >
        <HugeiconsIcon icon={ChevronLeftIcon} size={16} strokeWidth={2.4} />
      </button>
      <div class="fila-cola" bind:this={filaCola} use:controlScroll>
        {#each candidatosCola as candidato (candidato.identidadEstable)}
          {@const veredicto = veredictoDe(candidato)}
          <div
            data-identidad={candidato.identidadEstable}
            data-slug={claveRutaCandidato(candidato)}
            data-fase={candidato.fase}
            data-espera={esperaTurno(candidato)}
            class="tarjeta-persona"
            class:compacta={esCompacta(candidato)}
            class:oculta={enCamino.has(candidato.identidadEstable)}
            class:persona-activa={candidato.fase === "analizando"}
            class:recien-apto={enReposo(candidato) && veredicto === "apto"}
            class:recien-no-apto={enReposo(candidato) && veredicto === "no_apto"}
            class:recien-pendiente={enReposo(candidato) &&
              veredicto === "pendiente"}
            animate:acomodar={{ duration: 600, easing: cubicInOut }}
            in:fly={{ y: 24, duration: 350, easing: cubicOut }}
            out:fade={{ duration: 120 }}
          >
            <TarjetaCandidatoBase
              {ahora}
              {candidato}
              {idsVacantes}
              compacta={esCompacta(candidato)}
              alAbrirFlujo={() => alAbrirFlujo(candidato)}
              alAbrirResultados={() => alAbrirResultados(candidato)}
            />
          </div>
        {/each}
      </div>
      <button
        type="button"
        class="flecha-cola flecha-der"
        class:visible={hayDerecha}
        aria-label="Ver siguientes"
        onclick={() => recorrerCola(1)}
      >
        <HugeiconsIcon icon={ChevronRightIcon} size={16} strokeWidth={2.4} />
      </button>
    </div>
  </section>
{/if}

<style>
  .titulo-seccion {
    display: flex;
    align-items: baseline;
    gap: 12px;
    margin-bottom: 12px;
  }

  .titulo-seccion h4 {
    margin: 0;
    font-size: 14px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .contador-seccion {
    margin-left: 6px;
    padding: 2px 9px;
    border-radius: 999px;
    background: #ffffff;
    font-size: 11px;
    color: #6b7a89;
  }

  .ayuda-seccion {
    font-size: 11.5px;
    color: #8a97a4;
  }

  .cola-marco {
    position: relative;
  }

  .fila-cola {
    display: flex;
    align-items: flex-start;
    gap: 16px;
    padding: 56px 12px 18px;
    margin: -44px -12px 0;
    overflow-x: auto;
    scrollbar-width: thin;
    scrollbar-color: rgba(var(--vs-primary-raw), 0.45) transparent;
    scroll-snap-type: x proximity;
    scroll-padding-inline: 12px;
    overscroll-behavior-x: contain;
    --fi: 0px;
    --fd: 0px;
    mask-image: linear-gradient(
      to right,
      transparent 0,
      #000 var(--fi),
      #000 calc(100% - var(--fd)),
      transparent 100%
    );
  }

  .fila-cola::-webkit-scrollbar {
    height: 8px;
  }

  .fila-cola::-webkit-scrollbar-thumb {
    border-radius: 999px;
    background: rgba(var(--vs-primary-raw), 0.4);
  }

  .fila-cola::-webkit-scrollbar-track {
    background: transparent;
  }

  .flecha-cola {
    position: absolute;
    top: 50%;
    z-index: 5;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: #ffffff;
    color: var(--color-texto-dark);
    box-shadow: 0 8px 20px -6px rgba(44, 62, 80, 0.35);
    cursor: pointer;
    opacity: 0;
    pointer-events: none;
    transform: translateY(-50%) scale(0.8);
    transition:
      opacity 0.25s ease,
      transform 0.25s cubic-bezier(0.22, 1, 0.36, 1);
  }

  .flecha-izq {
    left: -6px;
  }

  .flecha-der {
    right: -6px;
  }

  .flecha-cola.visible {
    opacity: 1;
    pointer-events: auto;
    transform: translateY(-50%) scale(1);
  }

  .flecha-cola:hover {
    background: var(--color-primario);
    color: #ffffff;
  }

  .tarjeta-persona {
    scroll-snap-align: start;
    flex: 0 0 340px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 18px;
    border-radius: 22px;
    background: var(--color-fondo-soft);
    border: 2px solid transparent;
    transition:
      flex-basis 0.5s cubic-bezier(0.22, 1, 0.36, 1),
      var(--transicion-vuesax);
  }

  .tarjeta-persona.compacta {
    flex-basis: 230px;
    gap: 10px;
    padding: 14px;
  }

  .oculta {
    visibility: hidden;
  }

  .persona-activa {
    background: #ffffff;
    border-color: var(--color-primario);
    box-shadow: 0 10px 28px -10px rgba(var(--vs-primary-raw), 0.35);
    animation: latido-activa 1.8s ease-in-out infinite;
  }

  @keyframes latido-activa {
    50% {
      box-shadow: 0 14px 36px -8px rgba(var(--vs-primary-raw), 0.6);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .persona-activa {
      animation: none;
    }
  }

  .recien-apto,
  .recien-no-apto,
  .recien-pendiente {
    background: #ffffff;
    transition:
      var(--transicion-vuesax),
      box-shadow 0.4s ease;
  }

  .recien-apto {
    border-color: var(--color-primario);
    box-shadow: 0 0 0 4px rgba(var(--vs-primary-raw), 0.18);
  }

  .recien-no-apto {
    border-color: #e05555;
    box-shadow: 0 0 0 4px rgba(224, 85, 85, 0.16);
  }

  .recien-pendiente {
    border-color: #e0a030;
    box-shadow: 0 0 0 4px rgba(224, 160, 48, 0.16);
  }
</style>
