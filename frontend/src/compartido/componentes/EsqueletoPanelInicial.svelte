<script lang="ts">
  import Esqueleto from "./Esqueleto.svelte";

  interface Propiedades {
    esDashboard?: boolean;
  }

  let { esDashboard = true }: Propiedades = $props();
</script>

{#if esDashboard}
  <div class="esqueleto-layout" aria-busy="true" aria-label="Cargando panel">
    <aside class="esqueleto-barra" aria-hidden="true">
      <div class="esqueleto-marca">
        <Esqueleto ancho="32px" alto="32px" radio="10px" />
        <div class="esqueleto-marca-textos">
          <Esqueleto ancho="64px" alto="12px" />
          <Esqueleto ancho="124px" alto="9px" />
        </div>
      </div>

      <div class="esqueleto-grupos">
        {#each Array(4) as _, i (i)}
          <div class="esqueleto-grupo">
            <Esqueleto ancho="100%" alto="34px" radio="11px" />
            {#if i < 2}
              <div class="esqueleto-subitems">
                <Esqueleto ancho="82%" alto="24px" radio="9px" />
                <Esqueleto ancho="68%" alto="24px" radio="9px" />
              </div>
            {/if}
          </div>
        {/each}
      </div>

      <div class="esqueleto-usuario">
        <Esqueleto ancho="32px" alto="32px" radio="999px" />
        <div class="esqueleto-marca-textos">
          <Esqueleto ancho="110px" alto="10px" />
          <Esqueleto ancho="80px" alto="8px" />
        </div>
      </div>
    </aside>

    <div class="esqueleto-principal">
      <header class="esqueleto-encabezado" aria-hidden="true">
        <div class="esqueleto-titulo-encabezado">
          <Esqueleto ancho="160px" alto="8px" />
          <Esqueleto ancho="210px" alto="16px" />
        </div>
        <Esqueleto ancho="124px" alto="36px" radio="12px" />
      </header>

      <main class="esqueleto-contenido">
        <div class="esqueleto-cuerpo">
          <div class="esqueleto-cabecera-vista">
            <Esqueleto ancho="96px" alto="22px" radio="999px" />
            <Esqueleto ancho="230px" alto="22px" />
            <Esqueleto ancho="300px" alto="12px" />
          </div>
          <section class="esqueleto-tarjeta">
            <div class="esqueleto-barra-tarjeta">
              <Esqueleto ancho="38px" alto="38px" radio="14px" />
              <div class="esqueleto-centro-tarjeta">
                <Esqueleto ancho="150px" alto="18px" />
                <Esqueleto ancho="115px" alto="12px" radio="999px" />
              </div>
              <Esqueleto ancho="38px" alto="38px" radio="14px" />
            </div>
            <div class="esqueleto-rejilla">
              {#each Array(14) as _, idx (idx)}
                <Esqueleto ancho="100%" alto="84px" radio="16px" />
              {/each}
            </div>
          </section>
        </div>
      </main>
    </div>
  </div>
{:else}
  <main class="esqueleto-acceso" aria-busy="true" aria-label="Verificando sesión">
    <div class="esqueleto-acceso-caja" aria-hidden="true">
      <div class="esqueleto-acceso-cabecera">
        <Esqueleto ancho="52px" alto="52px" radio="14px" />
        <Esqueleto ancho="180px" alto="24px" />
      </div>
      <Esqueleto ancho="88%" alto="13px" />
      <Esqueleto ancho="100%" alto="46px" radio="14px" />
      <Esqueleto ancho="100%" alto="46px" radio="14px" />
      <Esqueleto ancho="100%" alto="46px" radio="14px" />
    </div>
  </main>
{/if}

<style>
  .esqueleto-layout {
    width: 100%;
    height: 100vh;
    display: flex;
    background-color: #ffffff;
    overflow: hidden;
  }

  .esqueleto-barra {
    width: 268px;
    height: 100vh;
    background-color: #ffffff;
    border-right: 1px solid var(--color-fondo-soft);
    padding: 14px;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    flex-shrink: 0;
  }

  @media (max-width: 767px) {
    .esqueleto-barra {
      display: none;
    }
  }

  .esqueleto-marca {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px;
    height: 44px;
  }

  .esqueleto-marca-textos {
    display: flex;
    flex-direction: column;
    gap: 6px;
    flex: 1;
    min-width: 0;
  }

  .esqueleto-grupos {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin-top: 16px;
  }

  .esqueleto-grupo {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .esqueleto-subitems {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding-left: 22px;
  }

  .esqueleto-usuario {
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 10px 8px 4px;
    border-top: 1px solid var(--color-fondo-soft);
  }

  .esqueleto-principal {
    flex: 1;
    display: flex;
    flex-direction: column;
    height: 100%;
    background-color: var(--color-fondo-soft);
    min-width: 0;
    overflow: hidden;
  }

  .esqueleto-encabezado {
    width: 100%;
    height: 56px;
    background-color: #ffffff;
    border-bottom: 1px solid var(--color-fondo-soft);
    padding: 0 20px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-shrink: 0;
  }

  .esqueleto-titulo-encabezado {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .esqueleto-contenido {
    flex: 1;
    padding: 20px;
    overflow: hidden;
  }

  .esqueleto-cuerpo {
    display: flex;
    flex-direction: column;
    gap: 20px;
    width: 100%;
    max-width: 960px;
    margin: 0 auto;
    padding: 4px;
  }

  .esqueleto-cabecera-vista {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
  }

  .esqueleto-tarjeta {
    background: #ffffff;
    border: 1px solid var(--color-fondo-soft);
    border-radius: 24px;
    padding: 24px;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .esqueleto-barra-tarjeta {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .esqueleto-centro-tarjeta {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
  }

  .esqueleto-rejilla {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 8px;
  }

  .esqueleto-acceso {
    min-height: 100vh;
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 32px 24px;
    background-color: #ffffff;
  }

  .esqueleto-acceso-caja {
    width: 100%;
    max-width: 400px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 16px;
  }

  .esqueleto-acceso-cabecera {
    display: flex;
    align-items: center;
    gap: 14px;
    margin-bottom: 6px;
  }

  @media (max-width: 640px) {
    .esqueleto-tarjeta {
      padding: 16px;
      border-radius: 20px;
    }

    .esqueleto-rejilla {
      gap: 5px;
    }
  }
</style>
