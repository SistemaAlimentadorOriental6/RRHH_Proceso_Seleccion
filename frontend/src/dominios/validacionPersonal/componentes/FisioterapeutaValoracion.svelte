<script lang="ts">
  import { onMount } from "svelte";
  import toast from "svelte-french-toast";
  import SelectorDictamen from "./SelectorDictamen.svelte";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import {
    cargarValoracionFisioterapeuta,
    guardarValoracionFisioterapeuta,
    type DictamenFisioterapeuta,
  } from "../servicios/fisioterapeuta";

  let { postulacionId }: { postulacionId: string } = $props();

  let cargando = $state(true);
  let guardando = $state(false);
  let dictamen = $state<DictamenFisioterapeuta>("pendiente");
  let observacion = $state("");
  // Lo último que está en el servidor: el botón solo se activa si algo cambió.
  let guardado = $state({ dictamen: "pendiente" as DictamenFisioterapeuta, observacion: "" });
  const cambio = $derived(dictamen !== guardado.dictamen || observacion !== guardado.observacion);

  onMount(async () => {
    try {
      const v = await cargarValoracionFisioterapeuta(postulacionId);
      dictamen = v.dictamen;
      observacion = v.observacion;
      guardado = { dictamen: v.dictamen, observacion: v.observacion };
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer el dictamen");
    } finally {
      cargando = false;
    }
  });

  async function guardar(): Promise<void> {
    guardando = true;
    try {
      const v = await guardarValoracionFisioterapeuta(postulacionId, dictamen, observacion.trim());
      observacion = v.observacion;
      guardado = { dictamen: v.dictamen, observacion: v.observacion };
      toast.success("Dictamen guardado");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible guardar el dictamen");
    } finally {
      guardando = false;
    }
  }
</script>

{#if cargando}
  <div class="fila" aria-busy="true" aria-label="Cargando dictamen">
    <div class="columna-dictamen"><Esqueleto ancho="90px" alto="11px" /><Esqueleto alto="40px" radio="10px" /></div>
    <div class="columna-observacion"><Esqueleto ancho="90px" alto="11px" /><Esqueleto alto="84px" radio="10px" /></div>
  </div>
{:else}
  <div class="fila">
    <div class="columna-dictamen">
      <span class="etiqueta">Dictamen</span>
      <SelectorDictamen bind:valor={dictamen} />
    </div>
    <label class="columna-observacion">
      <span class="etiqueta">Observación</span>
      <textarea rows="3" maxlength="1000" placeholder="Escribe una observación (opcional)" bind:value={observacion}></textarea>
    </label>
  </div>
  <div class="acciones">
    <button type="button" class="boton-premium guardar" disabled={!cambio || guardando} onclick={guardar}>
      {guardando ? "Guardando…" : "Guardar"}
    </button>
  </div>
{/if}

<style>
  .fila {
    width: 100%;
    display: grid;
    grid-template-columns: minmax(200px, 240px) 1fr;
    gap: 18px;
    align-items: start;
  }

  .columna-dictamen,
  .columna-observacion {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }

  .etiqueta {
    font-size: 11.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  textarea {
    width: 100%;
    padding: 9px 12px;
    border-radius: 10px;
    border: 1.5px solid var(--color-fondo-soft);
    background: #ffffff;
    font: inherit;
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-dark);
    resize: vertical;
    transition:
      border-color 0.15s ease,
      box-shadow 0.15s ease;
  }

  textarea:focus {
    outline: none;
    border-color: var(--color-primario);
    box-shadow: 0 0 0 3px rgba(var(--vs-primary-raw), 0.15);
  }

  .acciones {
    width: 100%;
    display: flex;
    justify-content: flex-end;
    margin-top: 14px;
  }

  .guardar {
    padding: 10px 26px;
    font-weight: 700;
  }

  .guardar:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }

  @media (max-width: 640px) {
    .fila {
      grid-template-columns: 1fr;
    }
  }
</style>
