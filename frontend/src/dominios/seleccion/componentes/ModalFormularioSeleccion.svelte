<script lang="ts">
  import { fade } from "svelte/transition";
  import { SECCIONES, camposVisibles } from "../modelos/formularioSeleccion";
  import type { FormularioRegistrado } from "../servicios/formularioSeleccion";

  interface Propiedades {
    formulario: FormularioRegistrado;
    alCerrar: () => void;
  }

  let { formulario, alCerrar }: Propiedades = $props();

  const respuestas = $derived(formulario.respuestas);
  const enviado = $derived(
    new Date(formulario.registrado_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" }),
  );

  const formatearValor = (valor: string, tipo: string) =>
    tipo === "fecha" && /^\d{4}-\d{2}-\d{2}$/.test(valor)
      ? new Date(`${valor}T00:00:00`).toLocaleDateString("es-CO", { day: "numeric", month: "long", year: "numeric" })
      : valor;
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && alCerrar()} />

<!-- svelte-ignore a11y_click_events_have_key_events -->
<div class="fondo-modal" transition:fade={{ duration: 180 }} onclick={alCerrar} role="presentation">
  <div
    class="ventana-modal"
    role="dialog"
    aria-modal="true"
    aria-labelledby="titulo-formulario"
    tabindex="-1"
    onclick={(e) => e.stopPropagation()}
  >
    <header>
      <div>
        <h3 id="titulo-formulario">{respuestas.nombres_completos}</h3>
        <span class="cedula">C.C. {respuestas.numero_identificacion} · Enviado el {enviado}</span>
      </div>
      <button type="button" class="boton-cerrar" onclick={alCerrar} aria-label="Cerrar">✕</button>
    </header>

    <div class="cuerpo">
      {#each SECCIONES as seccion (seccion.titulo)}
        <section>
          <h4>{seccion.titulo}</h4>
          <dl>
            {#each camposVisibles(seccion.campos, respuestas) as campo (campo.clave)}
              {#if respuestas[campo.clave]}
                <div>
                  <dt>{campo.etiqueta}</dt>
                  <dd>{formatearValor(respuestas[campo.clave], campo.tipo)}</dd>
                </div>
              {/if}
            {/each}
          </dl>
        </section>
      {/each}
    </div>
  </div>
</div>

<style>
  .fondo-modal {
    position: fixed;
    inset: 0;
    z-index: 210;
    background: rgba(0, 0, 0, 0.4);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px;
  }

  .ventana-modal {
    width: min(760px, 100%);
    max-height: 100%;
    background: #ffffff;
    border-radius: 28px;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    box-shadow:
      0 25px 50px -12px rgba(0, 0, 0, 0.25),
      0 15px 30px -5px rgba(0, 0, 0, 0.2);
    animation: modalIn 0.4s var(--curva-elastica);
  }

  header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding: 24px 24px 12px;
  }

  h3 {
    font-size: 18px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .cedula {
    font-size: 12px;
    color: var(--color-texto-grey);
  }

  .boton-cerrar {
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: 12px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 14px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-cerrar:hover {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .cuerpo {
    display: flex;
    flex-direction: column;
    gap: 22px;
    padding: 0 24px 24px;
    overflow-y: auto;
    scrollbar-width: thin;
  }

  h4 {
    font-size: 12px;
    font-weight: 700;
    color: var(--color-primario);
    margin-bottom: 8px;
  }

  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
    gap: 10px 22px;
    margin: 0;
  }

  dt {
    font-size: 11px;
    color: var(--color-texto-grey);
  }

  dd {
    margin: 2px 0 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--color-texto-dark);
    overflow-wrap: anywhere;
  }

  @media (max-width: 480px) {
    .fondo-modal {
      padding: 12px;
    }
  }
</style>
