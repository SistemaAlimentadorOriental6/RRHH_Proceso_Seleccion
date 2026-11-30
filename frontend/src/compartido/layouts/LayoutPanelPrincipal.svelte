<script lang="ts">
  import type { Snippet } from 'svelte';
  import BarraLateral from '../componentes/navegacion/BarraLateral.svelte';
  import EncabezadoPrincipal from '../componentes/navegacion/EncabezadoPrincipal.svelte';
  import type { MigaDePan, RolArea, SubItemNavegacion } from '../configuracion/navegacion.config';

  interface Propiedades {
    rutaActiva: string;
    seccionActiva: string;
    tituloActivo: string;
    migasDePan?: MigaDePan[];
    nombreUsuario?: string;
    rolUsuario?: string;
    /** Cuenta de candidato: el menú solo muestra la prueba de conocimiento. */
    soloPrueba?: boolean;
    /** Cuenta de área (PESV, fisioterapeuta): el menú solo muestra lo suyo. */
    rolArea?: RolArea | null;
    estadoMotor?: string;
    totalEventosLog?: number;
    alCambiarRuta: (item: SubItemNavegacion) => void;
    alNavegarMiga?: (ruta: string) => void;
    alCerrarSesion: () => void;
    children: Snippet;
  }

  let {
    rutaActiva,
    seccionActiva,
    tituloActivo,
    migasDePan = [],
    nombreUsuario = 'Especialista Selección',
    rolUsuario = 'Administrador RRHH',
    soloPrueba = false,
    rolArea = null,
    estadoMotor = 'Motor Orquestador Activo',
    totalEventosLog = 0,
    alCambiarRuta,
    alNavegarMiga,
    alCerrarSesion,
    children
  }: Propiedades = $props();

  let menuMovilAbierto = $state(false);
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (menuMovilAbierto = false)} />

<div class="contenedor-layout">
  <BarraLateral
    {rutaActiva}
    {nombreUsuario}
    {rolUsuario}
    {soloPrueba}
    {rolArea}
    alSeleccionarRuta={alCambiarRuta}
    {alCerrarSesion}
    abiertaMovil={menuMovilAbierto}
    alCerrarMovil={() => (menuMovilAbierto = false)}
  />

  {#if menuMovilAbierto}
    <button
      type="button"
      class="fondo-menu-movil"
      aria-label="Cerrar menú"
      onclick={() => (menuMovilAbierto = false)}
    ></button>
  {/if}

  <div class="area-principal">
    <EncabezadoPrincipal
      {rutaActiva}
      seccion={seccionActiva}
      titulo={tituloActivo}
      {migasDePan}
      soloPrueba={soloPrueba || rolArea !== null}
      {estadoMotor}
      {totalEventosLog}
      {alNavegarMiga}
      alSeleccionarConfiguracion={alCambiarRuta}
      alAbrirMenu={() => (menuMovilAbierto = true)}
    />

    <main class="contenido-vista">
      {@render children()}
    </main>
  </div>
</div>

<style>
  .contenedor-layout {
    width: 100%;
    height: 100vh;
    display: flex;
    background-color: #ffffff;
    overflow: hidden;
  }

  .fondo-menu-movil {
    position: fixed;
    inset: 0;
    background: rgba(15, 23, 42, 0.4);
    z-index: 150;
  }

  @media (min-width: 768px) {
    .fondo-menu-movil {
      display: none;
    }
  }

  .area-principal {
    flex: 1;
    display: flex;
    flex-direction: column;
    height: 100%;
    background-color: var(--color-fondo-soft);
    overflow-y: auto;
    min-width: 0;
  }

  .contenido-vista {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
</style>
