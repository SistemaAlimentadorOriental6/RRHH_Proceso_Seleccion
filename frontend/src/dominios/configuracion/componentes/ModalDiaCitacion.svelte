<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Calendar03Icon, Clock01Icon, UserGroupIcon } from "@hugeicons/core-free-icons";
  import { slide } from "svelte/transition";
  import CasillaPersonalizada from "../../../compartido/componentes/CasillaPersonalizada.svelte";
  import { morphDesdeOrigen } from "../../../compartido/animaciones/morphDesdeOrigen";
  import type { ConfiguracionDia } from "../modelos/agendaCitaciones";

  const MAX_CUPO = 30;

  interface Propiedades {
    fecha: string;
    configuracion: ConfiguracionDia;
    /** Muestra y valida el campo de participantes por fecha. */
    conCupo?: boolean;
    /** Celda del calendario de la que nace el modal y a la que regresa al cerrar. */
    origen: HTMLElement | null;
    alGuardar?: (configuracion: ConfiguracionDia) => Promise<void> | void;
    alCerrar: () => void;
  }

  let { fecha, configuracion, conCupo = true, origen, alGuardar, alCerrar }: Propiedades = $props();

  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => origen,
    ventana: ".ventana-modal",
    contenido: ".contenido-modal",
  });

  // Borrador local: nada cambia en la agenda hasta pulsar Guardar.
  // svelte-ignore state_referenced_locally
  let habilitado = $state(configuracion.habilitado);
  // svelte-ignore state_referenced_locally
  let hora = $state(configuracion.hora);
  // svelte-ignore state_referenced_locally
  let cupo = $state<number | null>(configuracion.cupo);
  let error = $state("");
  let guardando = $state(false);

  function intentarCerrar(): void {
    if (guardando) return;
    alCerrar();
  }

  async function guardar(): Promise<void> {
    if (guardando) return;
    if (habilitado && !hora) {
      error = "Indica la hora de llegada para este día.";
      return;
    }
    if (habilitado && conCupo && !(Number.isInteger(cupo) && cupo! >= 1 && cupo! <= MAX_CUPO)) {
      error = `Los participantes por fecha deben ser un número entero entre 1 y ${MAX_CUPO}.`;
      return;
    }
    error = "";
    guardando = true;
    try {
      await alGuardar?.({ habilitado, hora, cupo: cupo ?? MAX_CUPO });
    } catch (e) {
      error = e instanceof Error ? e.message : "No se pudo guardar el día en la base de datos.";
    } finally {
      guardando = false;
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && intentarCerrar()} />

<!-- svelte-ignore a11y_click_events_have_key_events -->
<div class="fondo-modal" in:morphApertura out:morphCierre onclick={intentarCerrar} role="presentation">
  <div
    class="ventana-modal"
    role="dialog"
    aria-modal="true"
    aria-labelledby="titulo-modal-dia"
    tabindex="-1"
    onclick={(e) => e.stopPropagation()}
  >
    <div class="contenido-modal">
      <header class="cabecera-modal" data-cascada>
        <div class="titulo-bloque">
          <span class="insignia-modal">
            <HugeiconsIcon icon={Calendar03Icon} size={13} strokeWidth={2.2} />
            <span>Citación</span>
          </span>
          <h3 id="titulo-modal-dia">{fecha}</h3>
        </div>
        <button type="button" class="boton-cerrar" disabled={guardando} onclick={intentarCerrar} aria-label="Cerrar">✕</button>
      </header>

      <label class="tarjeta-opcion" class:opcion-bloqueada={guardando} data-cascada>
        <CasillaPersonalizada bind:marcada={habilitado}>
          <span class="texto-opcion">
            <strong>Habilitar este día</strong>
            <small>Los candidatos podrán agendar su entrevista en esta fecha.</small>
          </span>
        </CasillaPersonalizada>
      </label>

      {#if habilitado}
        <div class="bloque-hora" transition:slide={{ duration: 200 }}>
          <label class="campo-hora input-premium">
            <span class="etiqueta-campo">
              <HugeiconsIcon icon={Clock01Icon} size={14} strokeWidth={2} />
              Hora de llegada
            </span>
            <input type="time" bind:value={hora} disabled={guardando} />
          </label>
          <p class="ayuda">Hora a la que deben presentarse las personas citadas.</p>

          {#if conCupo}
          <label class="campo-hora input-premium">
            <span class="etiqueta-campo">
              <HugeiconsIcon icon={UserGroupIcon} size={14} strokeWidth={2} />
              Participantes por fecha
            </span>
            <input type="number" min="1" max={MAX_CUPO} step="1" bind:value={cupo} disabled={guardando} />
          </label>
          <p class="ayuda">Máximo {MAX_CUPO}; puedes indicar ese número o uno menor.</p>
          {/if}
        </div>
      {/if}

      {#if error}
        <p class="mensaje-error" role="alert">{error}</p>
      {/if}

      <footer class="acciones-modal" data-cascada>
        <button type="button" class="boton-secundario" disabled={guardando} onclick={intentarCerrar}>Cancelar</button>
        <button
          type="button"
          class="boton-premium boton-guardar"
          disabled={guardando}
          aria-busy={guardando}
          onclick={guardar}
        >
          {guardando ? "Guardando…" : "Guardar"}
        </button>
      </footer>
    </div>
  </div>
</div>

<style>
  .fondo-modal {
    position: fixed;
    inset: 0;
    z-index: 210;
    /* Solo captura el clic fuera del modal; sin oscurecer el fondo. */
    background: transparent;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px;
  }

  .ventana-modal {
    width: min(420px, 100%);
    background-color: #ffffff;
    border-radius: var(--radio-modal);
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
  }

  .contenido-modal {
    padding: 24px;
    display: flex;
    flex-direction: column;
    gap: 18px;
    box-sizing: border-box;
    will-change: transform, opacity;
  }

  .cabecera-modal {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }

  .titulo-bloque {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }

  .insignia-modal {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    align-self: flex-start;
    padding: 4px 11px;
    border-radius: 999px;
    background-color: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-size: 11px;
    font-weight: 600;
  }

  h3 {
    font-size: 18px;
    font-weight: 800;
    color: var(--color-texto-dark);
    text-transform: capitalize;
  }

  .boton-cerrar {
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: 12px;
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 14px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .tarjeta-opcion {
    display: flex;
    align-items: flex-start;
    padding: 14px 16px;
    border-radius: 18px;
    background-color: var(--color-fondo-soft);
    cursor: pointer;
    transition: opacity 0.2s ease;
  }

  .tarjeta-opcion.opcion-bloqueada {
    pointer-events: none;
    opacity: 0.7;
  }

  .texto-opcion {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .texto-opcion strong {
    font-size: 13px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .texto-opcion small {
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .bloque-hora {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .campo-hora {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 12px 14px;
    cursor: text;
  }

  .etiqueta-campo {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .campo-hora input {
    width: 100%;
    background: transparent;
    font-size: 16px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .ayuda {
    font-size: 11px;
    color: var(--color-texto-grey);
    padding: 0 4px;
  }

  .mensaje-error {
    font-size: 12px;
    font-weight: 600;
    color: #ef4444;
  }

  .acciones-modal {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    margin-top: 2px;
  }

  .boton-secundario {
    padding: 11px 18px;
    border-radius: var(--radio-boton);
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-guardar {
    padding: 11px 22px;
    font-size: 13px;
    font-weight: 700;
  }

  .boton-cerrar:disabled,
  .boton-secundario:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  .boton-cerrar:focus-visible,
  .boton-secundario:focus-visible,
  .boton-guardar:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  @media (max-width: 480px) {
    .fondo-modal {
      padding: 16px;
    }

    .contenido-modal {
      padding: 20px;
    }
  }
</style>
