<script lang="ts">
  import { onMount } from "svelte";
  import toast from "svelte-french-toast";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import { guardiaSesion } from "../../../compartido/estado/guardiaSesion.svelte";
  import ModalEstudioSeguridad from "./ModalEstudioSeguridad.svelte";
  import { cargarValidacionSST, guardarValidacionSST, urlPdfValidacionSST, type EstudioSeguridad } from "../servicios/estudioSeguridad";

  let { postulacionId, nombre }: { postulacionId: string; nombre: string } = $props();

  let estudio = $state<EstudioSeguridad | null>(null);
  const puedeRegistrar = $derived(guardiaSesion.usuarioActivo?.rol === "sst");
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
      estudio = await cargarValidacionSST(postulacionId);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer la validación SST");
    } finally {
      cargando = false;
    }
  });
</script>

<section class="estudio">
  <span class="titulo">Validación SST</span>
  {#if cargando}
    <div aria-busy="true" aria-label="Cargando la validación SST" class="esq">
      <Esqueleto ancho="140px" alto="22px" radio="999px" />
      <Esqueleto alto="64px" radio="14px" />
    </div>
  {:else if estudio}
    <div class="fila">
      {#if estudio.admisible}
        <span class="insignia" class:si={estudio.admisible === "si"} class:no={estudio.admisible === "no"}>
          {estudio.admisible === "si" ? "SST aceptado" : "SST no aceptado"}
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
          Registrar validación
        </button>
      {/if}
    </div>
    {#if registrado}
      <p class="nota">Registrado el {fechaRegistro}. Este resultado no se puede modificar.</p>
    {:else if !puedeRegistrar}
      <p class="nota">Pendiente: lo registra la cuenta de SST</p>
    {/if}
    <div class="conclusiones">
      <span class="etiqueta">Observaciones</span>
      <p>{estudio.conclusiones || "Todavía no hay observaciones."}</p>
    </div>
    {#if estudio.pdf_cargado}
      <div class="soporte">
        <div class="cabecera-soporte">
          <span class="etiqueta">PDF de soporte</span>
          <a class="enlace-pdf" href={urlPdfValidacionSST(postulacionId)} target="_blank" rel="noopener">
            Abrir en otra pestaña
          </a>
        </div>
        <iframe class="visor" title="PDF de soporte de la validación SST" src={urlPdfValidacionSST(postulacionId)}></iframe>
      </div>
    {:else if estudio.admisible}
      <p class="nota">Esta validación se registró antes de exigir el PDF: no tiene soporte cargado.</p>
    {/if}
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
      toast.success("Validación SST guardada");
    }}
    alCerrar={() => (abierto = false)}
    alConflicto={async () => {
      abierto = false;
      conflicto = true;
      try {
        estudio = await cargarValidacionSST(postulacionId);
      } catch {
        // se conserva lo que había; el mensaje de solo lectura se muestra igual
      }
      toast.error("Este resultado ya fue registrado y no se puede modificar");
    }}
    guardarFn={guardarValidacionSST}
    pdfMaxMb={30}
    textos={{
      insignia: "Validación SST",
      pregunta: "La validación SST es aceptada",
      pistaSi: "SST aceptó a la persona.",
      pistaNo: "SST no aceptó a la persona.",
      campo: "Observaciones",
      marcador: "Escribe las observaciones de SST",
      sinElegir: "Indica si SST acepta a la persona.",
      falloGuardar: "No fue posible guardar la validación SST.",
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

  .titulo {
    font-size: 12px;
    font-weight: 700;
    color: var(--color-texto-dark);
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

  .soporte {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px 14px;
    border-radius: 14px;
    background: #ffffff;
  }

  .cabecera-soporte {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px;
  }

  .visor {
    display: block;
    width: 100%;
    height: 72vh;
    min-height: 420px;
    border: 0;
    border-radius: 14px;
    background: var(--color-fondo-soft);
  }

  .enlace-pdf {
    padding: 8px 16px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-primario);
    font-size: 12px;
    font-weight: 700;
    text-decoration: none;
  }

  .enlace-pdf:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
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
