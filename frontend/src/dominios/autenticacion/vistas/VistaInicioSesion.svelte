<script lang="ts">
  import FormularioInicioSesion from '../componentes/FormularioInicioSesion.svelte';
  import type { UsuarioAutenticado } from '../modelos/credenciales';

  interface Propiedades {
    alAutenticarExitosamente?: (usuario: UsuarioAutenticado) => void;
  }

  let { alAutenticarExitosamente }: Propiedades = $props();
</script>

<main class="disposicion-login">
  <section class="columna-acceso" aria-labelledby="titulo-bienvenida">
    <div class="contenedor-acceso">
      <header class="encabezado-acceso">
        <div class="fila-titulo">
          <!-- brightness(0) invert(1) vuelve blanco el SVG verde; el blanco necesita fondo de color -->
          <div class="insignia-logo">
            <img src="/LOGOSAO6.svg" alt="SAO6" />
          </div>
          <h1 id="titulo-bienvenida" class="titulo-bienvenida">Iniciar sesión</h1>
        </div>

        <p class="subtitulo-acceso">
          Ingresa tus credenciales para acceder al Proceso de Selección y Contratación
        </p>
      </header>

      <FormularioInicioSesion {alAutenticarExitosamente} />

      <footer class="pie-copyright">
        <p>© 2026 Proceso de Selección y Contratación • SAO6</p>
      </footer>
    </div>
  </section>
</main>

<style>
  .disposicion-login {
    min-height: 100vh;
    width: 100%;
    display: flex;
    background-color: #ffffff;
  }

  .columna-acceso {
    position: relative;
    width: 100%;
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    align-items: center;
    padding: 32px 24px;
    background-color: #ffffff;
    overflow: hidden;
  }

  /* Login plano: sin sombra en el botón (componente compartido) */
  .disposicion-login :global(.boton-premium),
  .disposicion-login :global(.boton-premium:hover:not(:disabled)) {
    box-shadow: none;
  }

  .insignia-logo {
    width: 52px;
    height: 52px;
    flex-shrink: 0;
    border-radius: 14px;
    background: var(--color-primario);
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .insignia-logo img {
    width: 28px;
    height: auto;
    filter: brightness(0) invert(1);
  }

  .contenedor-acceso {
    position: relative;
    z-index: 1;
    width: 100%;
    max-width: 400px;
    display: flex;
    flex-direction: column;
    margin: auto 0;
    padding: 24px 0;
  }

  .encabezado-acceso {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    margin-bottom: 32px;
  }

  .fila-titulo {
    display: flex;
    align-items: center;
    gap: 14px;
    margin-bottom: 12px;
  }

  .titulo-bienvenida {
    font-size: 26px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: -0.025em;
  }

  .subtitulo-acceso {
    font-size: 14px;
    font-weight: 400;
    color: var(--color-texto-grey);
    line-height: 1.6;
  }

  .pie-copyright {
    margin-top: 24px;
    text-align: center;
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }
</style>
