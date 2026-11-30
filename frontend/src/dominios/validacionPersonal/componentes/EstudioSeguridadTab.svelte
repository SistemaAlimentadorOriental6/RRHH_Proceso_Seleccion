<script lang="ts">
  import { onMount } from "svelte";
  import toast from "svelte-french-toast";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import { guardiaSesion } from "../../../compartido/estado/guardiaSesion.svelte";
  import ModalEstudioSeguridad from "./ModalEstudioSeguridad.svelte";
  import { cargarEstudioSeguridad, type EstudioSeguridad } from "../servicios/estudioSeguridad";

  let { postulacionId, nombre }: { postulacionId: string; nombre: string } = $props();

  let estudio = $state<EstudioSeguridad | null>(null);
  const puedeRegistrar = $derived(guardiaSesion.usuarioActivo?.rol === "sies24");
  // Resultado ya escrito: solo lectura para todos (el backend lo escribe una sola vez).
  let conflicto = $state(false); // un 409 ya prueba que hay resultado, aunque falle la recarga
  const registrado = $derived(conflicto || !!estudio?.admisible);
  const fechaRegistro = $derived(estudio?.actualizado_en ? new Date(estudio.actualizado_en).toLocaleString() : "");
  let cargando = $state(true);
  let abierto = $state(false);
  // Botón pulsado: de él nace el modal y a él regresa al cerrar.
  let botonOrigen = $state<HTMLElement | null>(null);

  onMount(async () => {
    try {
      estudio = await cargarEstudioSeguridad(postulacionId);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer el estudio de seguridad");
    } finally {
      cargando = false;
    }
  });
</script>

<section class="estudio">
  {#if cargando}
    <div aria-busy="true" aria-label="Cargando el estudio de seguridad" class="esq">
      <Esqueleto ancho="140px" alto="22px" radio="999px" />
      <Esqueleto alto="64px" radio="14px" />
    </div>
  {:else if estudio}
    <div class="fila">
      {#if estudio.admisible}
        <span class="insignia" class:si={estudio.admisible === "si"} class:no={estudio.admisible === "no"}>
          {estudio.admisible === "si" ? "Admisible por el cliente" : "No admisible por el cliente"}
        </span>
      {:else}
        <span class="insignia">Sin registrar</span>
      {/if}
      {#if !registrado && puedeRegistrar}
        <button
          type="button"
          class="boton-premium registrar"
          onclick={(e) => {
            botonOrigen = e.currentTarget;
            abierto = true;
          }}
        >
          Registrar estudio
        </button>
      {/if}
    </div>
    {#if registrado}
      <p class="nota">Registrado el {fechaRegistro}. Este resultado no se puede modificar.</p>
    {:else if !puedeRegistrar}
      <p class="nota">Pendiente: lo registra la cuenta de SIES24</p>
    {/if}
    <div class="conclusiones">
      <span class="etiqueta">Conclusiones del estudio</span>
      <p>{estudio.conclusiones || "Todavía no hay conclusiones."}</p>
    </div>
  {/if}
</section>

{#if abierto && estudio}
  <ModalEstudioSeguridad
    {postulacionId}
    {nombre}
    inicial={estudio}
    origen={botonOrigen}
    alGuardar={(guardado) => {
      estudio = guardado;
      abierto = false;
      toast.success("Estudio de seguridad guardado");
    }}
    alCerrar={() => (abierto = false)}
    alConflicto={async () => {
      abierto = false;
      conflicto = true;
      try {
        estudio = await cargarEstudioSeguridad(postulacionId);
      } catch {
        // se conserva lo que había; el mensaje de solo lectura se muestra igual
      }
      toast.error("Este resultado ya fue registrado y no se puede modificar");
    }}
  />
{/if}

<style>
  .nota {
    margin: 0;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .estudio {
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 16px;
    border-radius: 22px;
    background: var(--color-fondo-soft);
  }

  .esq {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .fila {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
  }

  .insignia {
    padding: 4px 12px;
    border-radius: 999px;
    background: #ffffff;
    color: var(--color-texto-grey);
    font-size: 11px;
    font-weight: 700;
  }

  .insignia.si {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .insignia.no {
    background: rgba(239, 68, 68, 0.12);
    color: #d14343;
  }

  .registrar {
    padding: 10px 22px;
    font-size: 12.5px;
    font-weight: 700;
  }

  .conclusiones {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 12px 14px;
    border-radius: 14px;
    background: #ffffff;
  }

  .etiqueta {
    font-size: 11.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .conclusiones p {
    margin: 0;
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-dark);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
