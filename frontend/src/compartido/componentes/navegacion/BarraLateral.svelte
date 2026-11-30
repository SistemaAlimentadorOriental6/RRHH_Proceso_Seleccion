<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import {
    ChevronDownIcon,
    ChevronUpIcon,
    ChevronRightIcon,
    ChevronLeftIcon,
    UserGroupIcon,
    Briefcase01Icon,
    SparklesIcon,
    Logout01Icon,
    ArrowUpRight01Icon,
    WorkflowSquare10Icon,
    Calendar03Icon,
    TaskDone01Icon,
    Task01Icon,
    File01Icon,
  } from "@hugeicons/core-free-icons";
  import {
    GRUPOS_NAVEGACION_SIDEBAR,
    type RolArea,
    type SubItemNavegacion,
  } from "../../configuracion/navegacion.config";
  import { morphDesdeOrigen } from "../../animaciones/morphDesdeOrigen";
  import {
    almacenContadoresNavegacion,
    type AlmacenContadoresNavegacion,
  } from "../../../dominios/candidatos/estado/almacenContadoresNavegacion.svelte";

  interface Propiedades {
    rutaActiva: string;
    nombreUsuario?: string;
    rolUsuario?: string;
    soloPrueba?: boolean;
    rolArea?: RolArea | null;
    alSeleccionarRuta: (item: SubItemNavegacion) => void;
    alCerrarSesion: () => void;
    /** Solo móvil: el menú es un cajón que se abre con la hamburguesa. */
    abiertaMovil?: boolean;
    alCerrarMovil?: () => void;
    contadores?: Pick<AlmacenContadoresNavegacion, "conteos" | "cargando">;
  }

  let {
    rutaActiva,
    nombreUsuario = "Rosa Melano",
    rolUsuario = "jajajajajajaj",
    soloPrueba = false,
    rolArea = null,
    alSeleccionarRuta,
    alCerrarSesion,
    abiertaMovil = false,
    alCerrarMovil,
    contadores = almacenContadoresNavegacion,
  }: Propiedades = $props();

  let estaContraido = $state(false);

  // El cajón móvil siempre se ve expandido, aunque en escritorio estuviera contraído.
  $effect(() => {
    if (abiertaMovil) estaContraido = false;
  });

  let gruposAbiertos = $state<Record<string, boolean>>({
    candidatos: true,
    calendario: true,
    reclutamiento: true,
    pruebas: true,
    "pruebas-pesv": true,
  });
  let menuUsuarioAbierto = $state(false);
  let tarjetaUsuarioRef = $state<HTMLButtonElement | null>(null);

  const iniciales = $derived(
    nombreUsuario
      .split(" ")
      .filter(Boolean)
      .slice(0, 2)
      .map((parte) => parte[0])
      .join("")
      .toUpperCase() || "?",
  );

  // De la tarjeta del usuario sale hacia la derecha la opción de cerrar sesión; la tarjeta no se mueve.
  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => tarjetaUsuarioRef,
    ventana: ".ventana-usuario",
    contenido: ".contenido-usuario",
    mantenerOrigen: true, // la tarjeta (nombre y rol) se queda; solo sale la opción de cerrar sesión
  });

  // La cuenta de candidato no usa la API de RRHH: solo ve la prueba de conocimiento.
  // Una cuenta de área ve solo los ítems que la nombran en visiblePara.
  const grupos = $derived(
    soloPrueba
      ? GRUPOS_NAVEGACION_SIDEBAR.filter((g) => g.id === "pruebas").map((g) => ({
          ...g,
          subItems: g.subItems.filter((s) => s.visibleParaCandidato),
        }))
      : rolArea
        ? GRUPOS_NAVEGACION_SIDEBAR.map((g) => ({
            ...g,
            subItems: g.subItems.filter((s) => s.visiblePara?.includes(rolArea)),
          })).filter((g) => g.subItems.length > 0)
        : GRUPOS_NAVEGACION_SIDEBAR,
  );

  // Contadores autoritativos derivados únicamente desde almacenContadoresNavegacion (sin precarga duplicada).
  const conteos = $derived<Record<string, number>>({
    ...contadores.conteos,
  });

  function obtenerIconoGrupo(clave: string) {
    if (clave === "calendario") return Calendar03Icon;
    if (clave === "pruebas") return TaskDone01Icon;
    if (clave === "pruebas-pesv") return Task01Icon;
    return clave === "reclutamiento" ? Briefcase01Icon : UserGroupIcon;
  }

  function obtenerIconoSubItem(clave?: string) {
    if (clave === "calendario") return Calendar03Icon;
    if (clave === "prueba") return File01Icon;
    if (clave === "resultados") return Task01Icon;
    return clave === "ia" ? SparklesIcon : WorkflowSquare10Icon;
  }

  // Agrupa los ítems consecutivos que comparten subgrupo, para mostrar su título como subsección.
  function bloquesDeSubItems(items: SubItemNavegacion[]): { titulo?: string; items: SubItemNavegacion[] }[] {
    const bloques: { titulo?: string; items: SubItemNavegacion[] }[] = [];
    for (const item of items) {
      const ultimo = bloques[bloques.length - 1];
      if (ultimo && ultimo.titulo === item.subgrupo) ultimo.items.push(item);
      else bloques.push({ titulo: item.subgrupo, items: [item] });
    }
    return bloques;
  }

  function alternarBarraLateral(): void {
    estaContraido = !estaContraido;
  }

  function alternarGrupo(idGrupo: string): void {
    if (estaContraido) {
      estaContraido = false;
      gruposAbiertos = { [idGrupo]: true };
      return;
    }
    gruposAbiertos = {
      ...gruposAbiertos,
      [idGrupo]: !gruposAbiertos[idGrupo],
    };
  }
</script>

<svelte:window
  onkeydown={(e) => e.key === "Escape" && (menuUsuarioAbierto = false)}
/>

<aside
  class="barra-lateral"
  class:contraida={estaContraido}
  class:abierta-movil={abiertaMovil}
  aria-label="Menú principal de navegación"
>
  <button
    type="button"
    class="boton-colapsar"
    onclick={alternarBarraLateral}
    title={estaContraido ? "Expandir menú lateral" : "Contraer menú lateral"}
  >
    <HugeiconsIcon
      icon={estaContraido ? ChevronRightIcon : ChevronLeftIcon}
      size={13}
      strokeWidth={2.2}
    />
  </button>

  <div class="contenedor-superior">
    <div class="tarjeta-marca" class:marca-contraida={estaContraido}>
      <div class="marca-izquierda">
        <div class="insignia-marca">
          <img src="/LOGOSAO6.svg" alt="Logo SAO6" class="logo-marca" />
        </div>
        {#if !estaContraido}
          <div class="textos-marca">
            <span class="titulo-sistema">SAO6</span>
            <span class="subtitulo-sistema">Selección y Contratación</span>
          </div>
        {/if}
      </div>
    </div>

    <nav class="navegacion-grupos">
      {#each grupos as grupo (grupo.id)}
        <div class="bloque-grupo">
          <button
            type="button"
            class="cabecera-grupo"
            class:activo={Boolean(gruposAbiertos[grupo.id])}
            class:centrado={estaContraido}
            onclick={() => alternarGrupo(grupo.id)}
            title={estaContraido ? grupo.titulo : ""}
          >
            <div class="grupo-etiqueta-icono">
              <span class="icono-grupo">
                <HugeiconsIcon
                  icon={obtenerIconoGrupo(grupo.icono)}
                  size={17}
                  strokeWidth={1.9}
                />
              </span>
              {#if !estaContraido}
                <span class="texto-grupo">{grupo.titulo}</span>
              {/if}
            </div>

            {#if !estaContraido}
              <span class="icono-chevron">
                <HugeiconsIcon
                  icon={gruposAbiertos[grupo.id]
                    ? ChevronUpIcon
                    : ChevronDownIcon}
                  size={13}
                  strokeWidth={2}
                />
              </span>
            {/if}
          </button>

          {#if gruposAbiertos[grupo.id] && !estaContraido}
            <div class="contenedor-submenu">
              {#each bloquesDeSubItems(grupo.subItems) as bloque (bloque.titulo ?? bloque.items[0].id)}
                {#if bloque.titulo}
                  <span class="titulo-subgrupo">{bloque.titulo}</span>
                {/if}
                {#each bloque.items as subItem (subItem.id)}
                  {@const esActivo =
                    rutaActiva === subItem.ruta ||
                    rutaActiva.startsWith(`${subItem.ruta}/`)}
                  <button
                    type="button"
                    class="item-submenu"
                    data-nav={subItem.id}
                    class:item-activo={esActivo}
                    onclick={() => {
                      alSeleccionarRuta(subItem);
                      alCerrarMovil?.();
                    }}
                  >
                    <span class="icono-subitem">
                      <HugeiconsIcon
                        icon={obtenerIconoSubItem(subItem.icono)}
                        size={14}
                        strokeWidth={esActivo ? 2.2 : 1.8}
                      />
                    </span>
                    <span class="texto-subitem">{subItem.etiqueta}</span>
                    {#if subItem.id in conteos}
                      <span class="contador-subitem">{conteos[subItem.id]}</span>
                    {/if}
                  </button>
                {/each}
              {/each}
            </div>
          {/if}
        </div>
      {/each}
    </nav>
  </div>

  <div class="contenedor-inferior">
    <hr class="divisor-inferior" />

    <div class="envoltorio-usuario">
      <button
        bind:this={tarjetaUsuarioRef}
        type="button"
        class="tarjeta-usuario"
        class:usuario-contraido={estaContraido}
        class:abierto={menuUsuarioAbierto}
        aria-haspopup="dialog"
        aria-expanded={menuUsuarioAbierto}
        title={estaContraido ? `${nombreUsuario} · ${rolUsuario}` : ""}
        onclick={() => (menuUsuarioAbierto = !menuUsuarioAbierto)}
      >
        <span class="avatar-usuario" aria-hidden="true">{iniciales}</span>

        {#if !estaContraido}
          <span class="datos-usuario">
            <span class="nombre-usuario">{nombreUsuario}</span>
            <span class="rol-usuario">{rolUsuario}</span>
          </span>
          <span class="icono-chevron chevron-usuario">
            <HugeiconsIcon icon={ChevronRightIcon} size={13} strokeWidth={2} />
          </span>
        {/if}
      </button>
    </div>

    {#if menuUsuarioAbierto}
      <div class="capa-usuario" class:capa-contraida={estaContraido} in:morphApertura out:morphCierre>
        <button
          type="button"
          class="tinte-usuario"
          aria-label="Cerrar el menú de la cuenta"
          onclick={() => (menuUsuarioAbierto = false)}
        ></button>

        <div class="ventana-usuario" role="dialog" aria-modal="true" aria-label="Cuenta">
          <div class="contenido-usuario">
            <button
              type="button"
              class="opcion-cerrar-sesion"
              data-cascada
              onclick={() => {
                menuUsuarioAbierto = false;
                alCerrarSesion();
              }}
            >
              <span class="icono-cerrar-sesion"><HugeiconsIcon icon={Logout01Icon} size={17} strokeWidth={2} /></span>
              <span class="cuerpo-cerrar-sesion">
                <span class="etiqueta-cerrar-sesion">Cerrar sesión</span>
                <span class="descripcion-cerrar-sesion">Salir de tu cuenta en este equipo</span>
              </span>
              <span class="flecha-cerrar-sesion"><HugeiconsIcon icon={ArrowUpRight01Icon} size={15} strokeWidth={2} /></span>
            </button>
          </div>
        </div>
      </div>
    {/if}
  </div>
</aside>

<style>
  .barra-lateral {
    position: relative;
    width: 268px;
    height: 100vh;
    height: 100dvh;
    max-height: 100dvh;
    background-color: #ffffff;
    border-right: 1px solid var(--color-fondo-soft);
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    padding: 14px;
    user-select: none;
    flex-shrink: 0;
    transition:
      width 0.3s cubic-bezier(0.4, 0, 0.2, 1),
      padding 0.3s cubic-bezier(0.4, 0, 0.2, 1);
    z-index: 110;
  }

  .barra-lateral.contraida {
    width: 68px;
    padding: 14px 8px;
  }

  @media (max-width: 767px) {
    .barra-lateral {
      position: fixed;
      inset: 0 auto 0 0;
      width: 280px;
      max-width: 85vw;
      transform: translateX(-100%);
      transition: transform 0.28s cubic-bezier(0.4, 0, 0.2, 1);
      z-index: 200;
      /* En celulares con barra inferior (gestos / iPhone) el usuario no queda tapado. */
      padding-bottom: calc(14px + 62px + env(safe-area-inset-bottom, 0px));
    }

    .barra-lateral.abierta-movil {
      transform: translateX(0);
    }

    .barra-lateral .boton-colapsar {
      display: none;
    }
  }

  .boton-colapsar {
    position: absolute;
    top: 24px;
    right: -12px;
    width: 24px;
    height: 24px;
    border-radius: 999px;
    background: #ffffff;
    border: 1px solid #e2e8f0;
    box-shadow: 0 2px 8px rgba(15, 23, 42, 0.06);
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--color-texto-grey);
    cursor: pointer;
    transition: var(--transicion-vuesax);
    z-index: 50;
  }

  .boton-colapsar:hover {
    border-color: var(--color-primario);
    color: var(--color-primario);
    transform: scale(1.06);
  }

  .contenedor-superior {
    display: flex;
    flex-direction: column;
    gap: 12px;
    flex: 1;
    min-height: 0;
  }

  .tarjeta-marca {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 4px 6px;
    height: 44px;
    transition: var(--transicion-vuesax);
  }

  .tarjeta-marca.marca-contraida {
    justify-content: center;
    background-color: transparent;
    padding: 8px;
  }

  .marca-izquierda {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }

  .insignia-marca {
    width: 32px;
    height: 32px;
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .logo-marca {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }

  .textos-marca {
    display: flex;
    flex-direction: column;
    line-height: 1.2;
    overflow: hidden;
  }

  .titulo-sistema {
    font-size: 13px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: 0.03em;
    white-space: nowrap;
  }

  .subtitulo-sistema {
    font-size: 10px;
    font-weight: 600;
    color: var(--color-texto-grey);
    margin-top: 2px;
    white-space: nowrap;
  }

  .navegacion-grupos {
    display: flex;
    flex-direction: column;
    gap: 4px;
    flex: 1;
    overflow-y: auto;
    padding-right: 4px;
    margin-right: -4px;
    scroll-behavior: smooth;
    overscroll-behavior: contain;
    scrollbar-width: thin;
    scrollbar-color: rgba(var(--vs-primary-raw), 0.35) transparent;
  }

  .navegacion-grupos::-webkit-scrollbar {
    width: 5px;
  }

  .navegacion-grupos::-webkit-scrollbar-track {
    background: transparent;
  }

  .navegacion-grupos::-webkit-scrollbar-thumb {
    border-radius: 999px;
    background: rgba(148, 163, 184, 0.35);
    transition: background-color 0.2s ease;
  }

  .navegacion-grupos:hover::-webkit-scrollbar-thumb {
    background: rgba(var(--vs-primary-raw), 0.45);
  }

  .navegacion-grupos::-webkit-scrollbar-thumb:hover {
    background: var(--color-primario);
  }

  .bloque-grupo {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .cabecera-grupo {
    width: 100%;
    min-height: 36px;
    padding: 7px 10px;
    border-radius: 11px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    font-size: 12px;
    font-weight: 600;
    color: #64748b;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .cabecera-grupo.centrado {
    justify-content: center;
    padding: 7px 0;
  }

  .cabecera-grupo:hover {
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
  }

  .cabecera-grupo.activo {
    background-color: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
    font-weight: 700;
  }

  .grupo-etiqueta-icono {
    display: flex;
    align-items: center;
    gap: 9px;
    min-width: 0;
  }

  .icono-grupo,
  .icono-chevron {
    display: inline-flex;
    align-items: center;
    flex-shrink: 0;
  }

  .texto-grupo {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .contenedor-submenu {
    margin-left: 15px;
    padding-left: 10px;
    border-left: 1.5px solid #e2e8f0;
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding-top: 4px;
    padding-bottom: 4px;
  }

  .item-submenu {
    width: 100%;
    padding: 6px 9px;
    border-radius: 9px;
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 11px;
    font-weight: 500;
    color: #64748b;
    text-align: left;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .item-submenu:hover {
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
  }

  .item-submenu.item-activo {
    background-color: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-weight: 700;
  }

  .icono-subitem {
    display: inline-flex;
    align-items: center;
    flex-shrink: 0;
  }

  .titulo-subgrupo {
    margin-top: 6px;
    padding: 0 9px;
    font-size: 10px;
    font-weight: 800;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--color-texto-grey);
  }

  .texto-subitem {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .contador-subitem {
    margin-left: auto;
    min-width: 20px;
    padding: 1px 6px;
    border-radius: 999px;
    background-color: var(--color-fondo-soft);
    font-size: 10px;
    font-weight: 700;
    text-align: center;
    font-variant-numeric: tabular-nums;
  }

  .item-submenu.item-activo .contador-subitem {
    background-color: var(--color-primario);
    color: #ffffff;
  }

  .contenedor-inferior {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding-top: 8px;
    flex-shrink: 0;
  }

  .divisor-inferior {
    border: none;
    border-top: 1px solid var(--color-fondo-soft);
  }

  .envoltorio-usuario {
    position: relative;
  }

  .tarjeta-usuario {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 10px;
    border-radius: 16px;
    background-color: #f8fafc;
    text-align: left;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .tarjeta-usuario.usuario-contraido {
    justify-content: center;
    padding: 6px;
    background-color: transparent;
  }

  .tarjeta-usuario:hover,
  .tarjeta-usuario.abierto {
    background-color: var(--color-fondo-soft);
  }

  .tarjeta-usuario:focus-visible,
  .opcion-cerrar-sesion:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .avatar-usuario {
    width: 34px;
    height: 34px;
    border-radius: 12px;
    background-color: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
    font-size: 12px;
    font-weight: 800;
    letter-spacing: 0.02em;
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .datos-usuario {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    line-height: 1.2;
  }

  .nombre-usuario,
  .rol-usuario {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .nombre-usuario {
    font-size: 12px;
    font-weight: 800;
    color: var(--color-texto-dark);
  }

  .rol-usuario {
    font-size: 10px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .chevron-usuario {
    color: #94a3b8;
  }

  /* Panel de la cuenta: nace de la tarjeta y se abre hacia la derecha de la barra. */
  .capa-usuario {
    position: fixed;
    inset: 0;
    z-index: 900;
  }

  .tinte-usuario {
    position: fixed;
    inset: 0;
    width: 100%;
    height: 100%;
    background: transparent;
    border: none;
    cursor: default;
  }

  .ventana-usuario {
    position: fixed;
    left: 282px;
    bottom: 14px;
    width: 252px;
    background-color: #ffffff;
    border-radius: 24px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    transform-origin: 0 0;
    will-change: width, height, transform, border-radius;
    z-index: 910;
  }

  .capa-contraida .ventana-usuario {
    left: 80px;
  }

  @media (max-width: 767px) {
    /* En el cajón móvil no hay espacio a la derecha: la opción se abre justo encima de la tarjeta, que se queda a la vista. */
    .ventana-usuario,
    .capa-contraida .ventana-usuario {
      left: 14px;
      right: 14px;
      width: auto;
      bottom: calc(14px + 62px + env(safe-area-inset-bottom, 0px));
    }
  }

  .contenido-usuario {
    padding: 8px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    box-sizing: border-box;
    transform-origin: left center;
    will-change: transform, opacity, filter;
  }

  .opcion-cerrar-sesion {
    width: 100%;
    padding: 12px 13px;
    border-radius: 20px;
    background-color: #fef2f2;
    display: flex;
    align-items: center;
    gap: 12px;
    text-align: left;
    cursor: pointer;
    transition: background-color 0.2s ease;
  }

  .opcion-cerrar-sesion:hover {
    background-color: #fee9e9;
  }

  .icono-cerrar-sesion {
    width: 38px;
    height: 38px;
    border-radius: 13px;
    background-color: #ffffff;
    color: #ef4444;
    box-shadow: 0 2px 6px rgba(239, 68, 68, 0.12);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .cuerpo-cerrar-sesion {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .etiqueta-cerrar-sesion {
    font-size: 13px;
    font-weight: 700;
    color: #dc2626;
  }

  .descripcion-cerrar-sesion {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .flecha-cerrar-sesion {
    color: #f87171;
    display: inline-flex;
    flex-shrink: 0;
  }
</style>
