<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import {
    Menu01Icon,
    Settings02Icon,
    Calendar03Icon,
    ArrowUpRight01Icon,
    File01Icon,
  } from "@hugeicons/core-free-icons";
  import {
    ITEMS_CONFIGURACION_ENCABEZADO,
    type MigaDePan,
    type SubItemNavegacion,
  } from "../../configuracion/navegacion.config";
  import MenuMorph from "./MenuMorph.svelte";
  import EstadoConexiones from "./EstadoConexiones.svelte";

  interface Propiedades {
    rutaActiva?: string;
    seccion?: string;
    titulo?: string;
    migasDePan?: MigaDePan[];
    soloPrueba?: boolean;
    estadoMotor?: string;
    totalEventosLog?: number;
    alNavegarMiga?: (ruta: string) => void;
    alSeleccionarConfiguracion?: (item: SubItemNavegacion) => void;
    alAbrirMenu?: () => void;
  }

  let {
    rutaActiva = "",
    seccion = "Candidatos",
    titulo = "Validación de Candidatos / Logs",
    migasDePan = [],
    soloPrueba = false,
    alNavegarMiga,
    alSeleccionarConfiguracion,
    alAbrirMenu,
  }: Propiedades = $props();

  const esRutaConfiguracionActiva = $derived(
    ITEMS_CONFIGURACION_ENCABEZADO.some(
      (item) =>
        rutaActiva === item.ruta || rutaActiva.startsWith(`${item.ruta}/`),
    ),
  );
</script>

<header class="encabezado-global">
  <button
    type="button"
    class="boton-hamburguesa"
    onclick={alAbrirMenu}
    aria-label="Abrir menú"
  >
    <HugeiconsIcon icon={Menu01Icon} size={20} strokeWidth={2} />
  </button>

  <!-- Migas de Pan Interactivas (Breadcrumbs con Slugs) y Título Dinámico -->
  <div class="bloque-breadcrumbs">
    <nav class="migas-de-pan" aria-label="Migas de pan">
      {#if migasDePan.length > 0}
        {#each migasDePan as miga, indice (indice)}
          {@const esUltima = indice === migasDePan.length - 1}
          {#if indice > 0}
            <span class="separador-miga" aria-hidden="true">/</span>
          {/if}

          {#if miga.ruta && !esUltima}
            <button
              type="button"
              class="miga-enlace"
              onclick={() => miga.ruta && alNavegarMiga?.(miga.ruta)}
            >
              {miga.etiqueta}
            </button>
          {:else}
            <span
              class="miga-texto"
              class:miga-actual={esUltima}
              aria-current={esUltima ? "page" : undefined}
            >
              {miga.etiqueta}
            </span>
          {/if}
        {/each}
      {:else}
        <span class="miga-texto">DASHBOARD</span>
        <span class="separador-miga" aria-hidden="true">/</span>
        <span class="miga-texto">{seccion}</span>
        <span class="separador-miga" aria-hidden="true">/</span>
        <span class="miga-actual" aria-current="page">{titulo}</span>
      {/if}
    </nav>

    <div class="fila-titulo">
      <h1 class="titulo-pagina">{titulo}</h1>
    </div>
  </div>

  {#if !soloPrueba}
    <div class="acciones-encabezado">
      <EstadoConexiones />

      <MenuMorph
        etiqueta="Configuración"
        subtitulo="Parámetros y citaciones del sistema"
        titulo="Configuración de parámetros"
        icono={Settings02Icon}
        activo={esRutaConfiguracionActiva}
      >
        {#snippet opciones(cerrar)}
          {#each ITEMS_CONFIGURACION_ENCABEZADO as item, indice (item.id)}
            {@const esActivo =
              rutaActiva === item.ruta ||
              rutaActiva.startsWith(`${item.ruta}/`)}
            <button
              type="button"
              class="tarjeta-opcion-morph"
              data-cascada
              class:opcion-activa={esActivo}
              style="--indice-item: {indice}"
              data-nav={item.id}
              onclick={() => {
                cerrar();
                alSeleccionarConfiguracion?.(item);
              }}
            >
              <span class="icono-opcion-morph">
                <HugeiconsIcon
                  icon={item.id === "parametros-citaciones"
                    ? Calendar03Icon
                    : item.id === "firmar-contrato"
                      ? File01Icon
                      : Settings02Icon}
                  size={18}
                  strokeWidth={esActivo ? 2.2 : 1.9}
                />
              </span>

              <div class="cuerpo-opcion-morph">
                <span class="etiqueta-opcion-morph">{item.etiqueta}</span>
                <span class="descripcion-opcion-morph">{item.descripcion}</span>
              </div>

              <span class="flecha-opcion-morph">
                <HugeiconsIcon icon={ArrowUpRight01Icon} size={15} strokeWidth={2} />
              </span>
            </button>
          {/each}
        {/snippet}
      </MenuMorph>
    </div>
  {/if}
</header>

<style>
  .encabezado-global {
    width: 100%;
    height: 56px;
    background-color: #ffffff;
    border-bottom: 1px solid var(--color-fondo-soft);
    padding: 0 20px;
    display: flex;
    align-items: center;
    gap: 10px;
    flex-shrink: 0;
    position: sticky;
    top: 0;
    z-index: 100;
    box-shadow: 0 1px 3px rgba(15, 23, 42, 0.02);
  }

  .boton-hamburguesa {
    display: none;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: 10px;
    color: var(--color-texto-dark);
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-hamburguesa:hover {
    background-color: var(--color-fondo-soft);
  }

  @media (max-width: 767px) {
    .encabezado-global {
      padding: 0 12px;
    }

    .boton-hamburguesa {
      display: inline-flex;
    }
  }

  .bloque-breadcrumbs {
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 1px;
    min-width: 0;
  }

  .migas-de-pan {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    font-size: 8.5px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--color-texto-grey);
  }

  .miga-texto {
    color: var(--color-texto-grey);
  }

  .miga-enlace {
    padding: 0;
    background: transparent;
    color: var(--color-texto-grey);
    font-size: 8.5px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    cursor: pointer;
    transition: color 0.2s ease;
  }

  .miga-enlace:hover {
    color: var(--color-primario);
  }

  .separador-miga {
    color: #cbd5e1;
  }

  .miga-actual {
    color: var(--color-primario);
    font-weight: 800;
  }

  .fila-titulo {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .titulo-pagina {
    font-size: 14px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: -0.02em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .acciones-encabezado {
    margin-left: auto;
    position: relative;
    display: flex;
    align-items: center;
    gap: 10px;
    flex-shrink: 0;
  }
</style>
