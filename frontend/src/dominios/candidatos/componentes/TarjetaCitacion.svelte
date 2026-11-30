<script lang="ts">
  import type { CitacionApi } from '../contratos/modelosCandidatos';
  import ConversacionCitacion from './ConversacionCitacion.svelte';

  interface Propiedades {
    postulacionId: string;
    nombre: string;
    citacion: CitacionApi;
  }

  let { postulacionId, nombre, citacion }: Propiedades = $props();

  let conversacionAbierta = $state(false);
  let botonConversacion = $state<HTMLButtonElement | null>(null);

  const ETIQUETAS: Record<string, string> = {
    pendiente_envio: 'Pendiente de envío',
    invitada: 'Invitada',
    confirmada: 'Confirmó asistencia',
    rechazada: 'No asistirá',
    esperando_opcion: 'Reagendando',
    sin_disponibilidad: 'Sin fechas para reagendar',
    error_envio: 'Error al enviar',
    cerrada: 'Conversación cerrada'
  };

  // shortcut: la vista desmonta la tarjeta al perder la citación; mientras tanto Svelte puede releer con undefined.
  const etiqueta = $derived(ETIQUETAS[citacion?.estado] ?? citacion?.estado);
  const detalle = $derived(`${etiqueta} · ${citacion?.fechaTexto}, ${citacion?.horaTexto}`);
</script>

<!-- Flota sobre el lienzo, encima de los controles de zoom; el pointerdown no debe arrastrar el mundo 2D. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="tarjeta-citacion" onpointerdown={(e) => e.stopPropagation()}>
  <div class="texto-citacion">
    <span class="etiqueta-citacion">Citación por WhatsApp</span>
    <strong class="estado-citacion">{etiqueta}</strong>
    {#if citacion.estado === 'pendiente_envio' && citacion.motivoBloqueo}
      <span class="cuando-citacion motivo-citacion">{citacion.motivoBloqueo}</span>
    {/if}
    <span class="cuando-citacion">{citacion.fechaTexto} · {citacion.horaTexto}</span>
  </div>
  <button type="button" class="boton-conversacion" bind:this={botonConversacion} onclick={() => (conversacionAbierta = true)}>Ver conversación</button>
</div>

{#if conversacionAbierta}
  <ConversacionCitacion {postulacionId} {nombre} {detalle} origen={() => botonConversacion} alCerrar={() => (conversacionAbierta = false)} />
{/if}

<style>
  .tarjeta-citacion {
    position: absolute;
    right: 24px;
    bottom: 84px;
    z-index: 5;
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 12px 14px 12px 18px;
    border-radius: 16px;
    background-color: #ffffff;
    box-shadow: 0 10px 30px -12px rgba(0, 0, 0, 0.25);
    border: 1px solid var(--color-fondo-soft);
    white-space: nowrap;
  }

  .texto-citacion {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .etiqueta-citacion {
    font-size: 10.5px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--color-texto-grey);
  }

  .estado-citacion {
    font-size: 13px;
    color: var(--color-primario);
  }

  .cuando-citacion {
    font-size: 11.5px;
    color: var(--color-texto-dark);
  }

  .motivo-citacion {
    max-width: 26ch;
    white-space: normal;
  }

  .boton-conversacion {
    padding: 9px 16px;
    border-radius: 12px;
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 12px;
    font-weight: 700;
    white-space: nowrap;
    cursor: pointer;
  }

  .boton-conversacion:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }
</style>
