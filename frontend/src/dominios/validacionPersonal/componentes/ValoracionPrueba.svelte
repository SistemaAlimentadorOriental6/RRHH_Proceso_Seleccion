<script lang="ts">
  import { onMount } from "svelte";
  import toast from "svelte-french-toast";
  import SelectorDictamen from "./SelectorDictamen.svelte";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import { cargarValoracionPrueba, guardarValoracionPrueba, type PruebaValorable } from "../servicios/valoracionPrueba";

  // El dictamen lo manda el resultado de la prueba (aprobada = apto); la observación la escribe el usuario.
  let { postulacionId, prueba, dictamen }: { postulacionId: string; prueba: PruebaValorable; dictamen: "apto" | "no_apto" } = $props();

  let cargando = $state(true);
  let guardando = $state(false);
  let observacion = $state("");
  // Lo último guardado en el servidor: el botón solo se activa si algo cambió.
  let guardado = $state<{ dictamen: string; observacion: string }>({ dictamen: "", observacion: "" });
  const cambio = $derived(observacion !== guardado.observacion || dictamen !== guardado.dictamen);

  onMount(async () => {
    try {
      const v = await cargarValoracionPrueba(postulacionId, prueba);
      observacion = v.observacion;
      guardado = { dictamen: v.dictamen, observacion: v.observacion };
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer la observación");
    } finally {
      cargando = false;
    }
  });

  async function guardar(): Promise<void> {
    guardando = true;
    try {
      const v = await guardarValoracionPrueba(postulacionId, prueba, dictamen, observacion.trim());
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

<section class="valoracion">
  {#if cargando}
    <div class="fila" aria-busy="true" aria-label="Cargando dictamen">
      <div class="columna"><Esqueleto ancho="90px" alto="11px" /><Esqueleto alto="40px" radio="10px" /></div>
      <div class="columna"><Esqueleto ancho="90px" alto="11px" /><Esqueleto alto="84px" radio="10px" /></div>
    </div>
  {:else}
    <div class="fila">
      <div class="columna">
        <span class="etiqueta">Dictamen</span>
        <SelectorDictamen valor={dictamen} soloLectura />
      </div>
      <label class="columna">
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
</section>

<style>
  .valoracion {
    width: 100%;
    padding: 16px;
    border-radius: 22px;
    background: var(--color-fondo-soft);
  }

  .fila {
    display: grid;
    grid-template-columns: minmax(200px, 240px) 1fr;
    gap: 18px;
    align-items: start;
  }

  .columna {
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
    border: 1.5px solid transparent;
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
    display: flex;
    justify-content: flex-end;
    margin-top: 12px;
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
