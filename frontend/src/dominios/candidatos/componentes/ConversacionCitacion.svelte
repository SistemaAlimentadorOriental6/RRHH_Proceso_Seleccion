<script lang="ts">
  import { onDestroy } from 'svelte';
  import { morphDesdeOrigen } from '../../../compartido/animaciones/morphDesdeOrigen';
  import Esqueleto from '../../../compartido/componentes/Esqueleto.svelte';
  import type { MensajeConversacionApi } from '../contratos/modelosCandidatos';
  import { clienteCandidatosHttpPorDefecto } from '../infraestructura/clienteCandidatosHttp';

  interface Propiedades {
    postulacionId: string;
    nombre: string;
    detalle?: string;
    /** Botón del que nace el panel y al que se pliega al cerrar. */
    origen: () => HTMLElement | null;
    alCerrar: () => void;
  }

  let { postulacionId, nombre, detalle = '', origen, alCerrar }: Propiedades = $props();

  // Mismo morph que el panel de Configuración del encabezado: el botón se convierte en el panel.
  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => origen(),
    ventana: '.ventana-conversacion',
    contenido: '.contenido-conversacion',
    // Recorre mucho más espacio que el panel de Configuración (alto completo): necesita más tiempo para sentirse igual de fluido.
    duracionApertura: 580,
    duracionCierre: 440
  });

  let mensajes = $state<MensajeConversacionApi[]>([]);
  let error = $state('');
  let cargando = $state(true);
  let hilo = $state<HTMLElement | null>(null);

  const formatoDia = new Intl.DateTimeFormat('es-CO', { weekday: 'long', day: 'numeric', month: 'long' });
  const formatoHora = new Intl.DateTimeFormat('es-CO', { hour: '2-digit', minute: '2-digit' });

  // Se relee cada pocos segundos mientras el panel está abierto: las respuestas llegan cuando la persona contesta.
  // shortcut: sondeo cada 10 s en vez de avisos en vivo; migrar a SSE si el volumen crece.
  async function leer(): Promise<void> {
    try {
      mensajes = await clienteCandidatosHttpPorDefecto.obtenerConversacion(postulacionId);
      error = '';
    } catch (e) {
      error = e instanceof Error ? e.message : 'No se pudo leer la conversación';
    } finally {
      cargando = false;
    }
  }

  void leer();
  const sondeo = setInterval(leer, 10_000);
  onDestroy(() => clearInterval(sondeo));

  // Agrupa los mensajes por día, en el orden en que llegaron.
  const dias = $derived.by(() => {
    const grupos = new Map<string, { titulo: string; items: MensajeConversacionApi[] }>();
    for (const m of mensajes) {
      const fecha = new Date(m.creadoEn);
      const clave = fecha.toDateString();
      if (!grupos.has(clave)) grupos.set(clave, { titulo: formatoDia.format(fecha), items: [] });
      grupos.get(clave)!.items.push(m);
    }
    return [...grupos.values()];
  });

  // Mantiene visible el último mensaje cuando llega una respuesta nueva.
  $effect(() => {
    if (hilo && mensajes.length) hilo.scrollTop = hilo.scrollHeight;
  });

  // El panel vive en body para no quedar confinado a la barra con backdrop-filter.
  function enCuerpo(nodo: HTMLElement) {
    document.body.appendChild(nodo);
    return { destroy: () => nodo.remove() };
  }

  function etiquetaEmisor(m: MensajeConversacionApi): string {
    if (m.sentido === 'saliente') return m.tipo === 'plantilla' ? 'Plantilla enviada' : 'Mensaje enviado';
    return m.tipo === 'boton' ? 'Botón pulsado' : 'Respondió';
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && alCerrar()} />

<div class="capa-conversacion" use:enCuerpo in:morphApertura out:morphCierre>
  <button type="button" class="tinte-fondo" aria-label="Cerrar conversación" onclick={alCerrar}></button>

  <div class="ventana-conversacion" role="dialog" aria-modal="true" aria-label="Conversación de WhatsApp con {nombre}">
    <div class="contenido-conversacion">
      <header class="cabecera-panel" data-cascada>
        <div>
          <span class="insignia-panel">Conversación de WhatsApp</span>
          <h3>{nombre}</h3>
          {#if detalle}<p class="detalle-panel">{detalle}</p>{/if}
        </div>
        <button type="button" class="boton-cerrar" onclick={alCerrar} aria-label="Cerrar conversación">✕</button>
      </header>

      <div class="cuerpo-panel" bind:this={hilo} data-cascada>
        {#if cargando}
          <div class="esqueleto-hilo" aria-busy="true" aria-label="Cargando conversación">
            <Esqueleto ancho="120px" alto="12px" />
            {#each [70, 55, 80, 45] as ancho, i (i)}
              <div class="esqueleto-entrada">
                <div class="esqueleto-cabecera">
                  <Esqueleto ancho="90px" alto="10px" />
                  <Esqueleto ancho="36px" alto="10px" />
                </div>
                <Esqueleto ancho="{ancho}%" alto="12px" />
                <Esqueleto ancho="{ancho - 25}%" alto="12px" />
              </div>
            {/each}
          </div>
        {:else if error}
          <p class="estado error">{error}</p>
        {:else if mensajes.length === 0}
          <p class="estado">Todavía no hay mensajes en esta citación.</p>
        {:else}
          {#each dias as dia (dia.titulo)}
            <h4 class="titulo-dia">{dia.titulo}</h4>
            <ol class="linea-tiempo">
              {#each dia.items as m, i (i)}
                <li class="entrada" class:saliente={m.sentido === 'saliente'} class:entrante={m.sentido === 'entrante'}>
                  <div class="cabecera-entrada">
                    <span class="emisor">{etiquetaEmisor(m)}</span>
                    <time class="hora">{formatoHora.format(new Date(m.creadoEn))}</time>
                  </div>
                  <p class="texto">{m.texto}</p>
                </li>
              {/each}
            </ol>
          {/each}
        {/if}
      </div>
    </div>
  </div>
</div>

<style>
  .capa-conversacion {
    position: fixed;
    inset: 0;
    z-index: 900;
  }

  /* Solo captura el clic fuera del panel; sin oscurecer el fondo. */
  .tinte-fondo {
    position: fixed;
    inset: 0;
    width: 100%;
    height: 100%;
    background: transparent;
    border: none;
    cursor: default;
  }

  /* Alto fijo (ventana y contenido): el morph anima el tamaño de la ventana y el contenido no debe reacomodarse. */
  .ventana-conversacion {
    position: fixed;
    top: 10px;
    right: 14px;
    width: min(420px, calc(100vw - 24px));
    height: calc(100dvh - 20px);
    background: #ffffff;
    border-radius: 30px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    transform-origin: 0 0;
    will-change: width, height, transform, border-radius;
    z-index: 910;
  }

  .contenido-conversacion {
    height: calc(100dvh - 20px);
    display: flex;
    flex-direction: column;
    box-sizing: border-box;
    transform-origin: top right;
    will-change: transform, opacity;
  }

  .cabecera-panel {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding: 20px 20px 16px;
    border-bottom: 1px solid var(--color-fondo-soft);
  }

  .insignia-panel {
    font-size: 11px;
    font-weight: 600;
    color: var(--color-primario);
  }

  h3 {
    margin-top: 4px;
    font-size: 18px;
    font-weight: 800;
    color: var(--color-texto-dark);
  }

  .detalle-panel {
    margin-top: 4px;
    font-size: 12px;
    color: var(--color-texto-grey);
  }

  .boton-cerrar {
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: 999px;
    background-color: var(--color-fondo-soft);
    color: #64748b;
    font-size: 14px;
    font-weight: 700;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease,
      transform 0.2s ease;
  }

  .boton-cerrar:hover {
    background-color: #e2e8f0;
    color: var(--color-texto-dark);
    transform: scale(1.06);
  }

  .boton-cerrar:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .cuerpo-panel {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 8px 20px 24px;
  }

  .estado {
    font-size: 12px;
    color: var(--color-texto-grey);
    text-align: center;
    padding: 24px 0;
  }

  .estado.error {
    color: #ef4444;
  }

  .titulo-dia {
    margin: 18px 0 10px;
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--color-texto-grey);
  }

  .linea-tiempo {
    list-style: none;
    margin: 0;
    padding: 0 0 0 20px;
    position: relative;
  }

  .linea-tiempo::before {
    content: '';
    position: absolute;
    left: 4px;
    top: 6px;
    bottom: 6px;
    width: 2px;
    background-color: var(--color-fondo-soft);
  }

  .entrada {
    position: relative;
    padding-bottom: 14px;
  }

  .entrada::before {
    content: '';
    position: absolute;
    left: -20px;
    top: 6px;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background-color: var(--color-texto-grey);
  }

  .entrada.entrante::before {
    background-color: var(--color-primario);
  }

  .cabecera-entrada {
    display: flex;
    justify-content: space-between;
    gap: 8px;
  }

  .emisor {
    font-size: 11px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .hora {
    font-size: 10px;
    color: var(--color-texto-grey);
    white-space: nowrap;
  }

  .texto {
    margin-top: 4px;
    padding: 10px 12px;
    border-radius: 12px;
    font-size: 13px;
    line-height: 1.45;
    color: var(--color-texto-dark);
    background-color: var(--color-fondo-soft);
    white-space: pre-wrap;
  }

  .entrada.entrante .texto {
    background-color: rgba(var(--vs-primary-raw), 0.12);
  }

  .esqueleto-hilo {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .esqueleto-entrada {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 12px 14px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
  }

  .esqueleto-cabecera {
    display: flex;
    justify-content: space-between;
  }
</style>
