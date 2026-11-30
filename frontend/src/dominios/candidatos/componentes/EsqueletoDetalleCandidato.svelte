<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Alert02Icon, ReloadIcon } from "@hugeicons/core-free-icons";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";

  interface Propiedades {
    cargando?: boolean;
    error?: string | null;
    slugCandidato?: string | null;
    alReintentar?: () => void;
    alVolver?: () => void;
  }

  let {
    cargando = true,
    error = null,
    slugCandidato = null,
    alReintentar,
    alVolver,
  }: Propiedades = $props();
</script>

{#if cargando}
  <section
    class="esqueleto-flujo-candidato"
    aria-busy="true"
    aria-label="Cargando flujo de validación del candidato"
  >
    <header class="barra-superior-esqueleto" aria-hidden="true">
      <div class="bloque-izq-esqueleto">
        <Esqueleto ancho="96px" alto="34px" radio="12px" />
        <Esqueleto ancho="38px" alto="38px" radio="12px" />
        <Esqueleto ancho="240px" alto="36px" radio="12px" />
        <Esqueleto ancho="104px" alto="34px" radio="12px" />
      </div>
      <div class="bloque-der-esqueleto">
        <Esqueleto ancho="140px" alto="28px" radio="10px" />
        <Esqueleto ancho="88px" alto="34px" radio="12px" />
        <Esqueleto ancho="108px" alto="34px" radio="12px" />
      </div>
    </header>

    <div class="rejilla-nodos-esqueleto" aria-hidden="true">
      {#each Array(10) as _, idx (idx)}
        <div class="nodo-esqueleto">
          <div class="fila-nodo-esqueleto">
            <Esqueleto ancho="90px" alto="18px" radio="8px" />
            <Esqueleto ancho="72px" alto="20px" radio="999px" />
          </div>
          <div class="cuerpo-nodo-esqueleto">
            <Esqueleto ancho="42px" alto="42px" radio="14px" />
            <div class="textos-nodo-esqueleto">
              <Esqueleto ancho="75%" alto="14px" />
              <Esqueleto ancho="92%" alto="10px" />
            </div>
          </div>
          <Esqueleto ancho="100%" alto="48px" radio="14px" />
          <Esqueleto ancho="100%" alto="34px" radio="12px" />
        </div>
      {/each}
    </div>
  </section>
{:else}
  <section class="panel-error-detalle" role="alert">
    <div class="tarjeta-error-detalle">
      <span class="icono-error-detalle">
        <HugeiconsIcon icon={Alert02Icon} size={24} strokeWidth={2} />
      </span>
      <h3>No se pudo abrir el flujo del candidato</h3>
      <p>
        {error ??
          (slugCandidato
            ? `No encontramos al candidato «${slugCandidato}» en esta vacante.`
            : "No se encontró el expediente solicitado.")}
      </p>
      <div class="acciones-error-detalle">
        {#if alReintentar}
          <button type="button" class="boton-premium boton-accion" onclick={alReintentar}>
            <HugeiconsIcon icon={ReloadIcon} size={14} strokeWidth={2.2} />
            <span>Reintentar</span>
          </button>
        {/if}
        {#if alVolver}
          <button type="button" class="boton-secundario" onclick={alVolver}>
            Volver a la vacante
          </button>
        {/if}
      </div>
    </div>
  </section>
{/if}

<style>
  .esqueleto-flujo-candidato {
    flex: 1;
    width: 100%;
    min-height: calc(100vh - 76px);
    padding: 20px 24px;
    background-color: var(--color-fondo-soft);
    display: flex;
    flex-direction: column;
    gap: 28px;
    overflow: hidden;
  }

  .barra-superior-esqueleto {
    background: #ffffff;
    border-radius: 18px;
    padding: 10px 16px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
    box-shadow: 0 12px 28px -12px rgba(44, 62, 80, 0.08);
  }

  .bloque-izq-esqueleto,
  .bloque-der-esqueleto {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }

  .rejilla-nodos-esqueleto {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
    gap: 20px;
    align-items: start;
  }

  .nodo-esqueleto {
    background: #ffffff;
    border-radius: 26px;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    box-shadow: 0 12px 32px -10px rgba(44, 62, 80, 0.08);
  }

  .fila-nodo-esqueleto {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .cuerpo-nodo-esqueleto {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .textos-nodo-esqueleto {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .panel-error-detalle {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 36px 24px;
    background-color: var(--color-fondo-soft);
  }

  .tarjeta-error-detalle {
    max-width: 440px;
    width: 100%;
    background: #ffffff;
    border-radius: 24px;
    padding: 28px 24px;
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    gap: 12px;
    box-shadow: 0 12px 32px -12px rgba(44, 62, 80, 0.08);
  }

  .icono-error-detalle {
    width: 48px;
    height: 48px;
    border-radius: 16px;
    background: rgba(239, 68, 68, 0.1);
    color: #d14343;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .tarjeta-error-detalle h3 {
    font-size: 16px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .tarjeta-error-detalle p {
    font-size: 13px;
    color: var(--color-texto-grey);
    line-height: 1.5;
  }

  .acciones-error-detalle {
    display: flex;
    align-items: center;
    justify-content: center;
    flex-wrap: wrap;
    gap: 10px;
    margin-top: 6px;
  }

  .boton-accion {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 9px 16px;
    font-size: 12.5px;
    font-weight: 700;
  }

  .boton-secundario {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 9px 15px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-secundario:hover {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }
</style>
