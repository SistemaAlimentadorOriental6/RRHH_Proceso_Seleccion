<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { StopIcon, ReloadIcon, EyeIcon } from "@hugeicons/core-free-icons";
  import type { DatosCandidatoEscenario } from "../contratos/modelosFlujo";

  export interface OpcionCandidatoFlujo {
    slug: string;
    nombre: string;
    etiquetaDictamen: string;
  }

  interface Propiedades {
    candidato: DatosCandidatoEscenario;
    slugSeleccionado: string;
    opcionesCandidatos?: OpcionCandidatoFlujo[];
    totalCompletados: number;
    totalNodos: number;
    totalReintentosActivos: number;
    porcentajeProgreso: number;
    esDetenidoCritico: boolean;
    seguimientoCamaraActivo: boolean;
    analisisActivo: boolean;
    puedeReanalizar: boolean;
    cabeceraEl?: HTMLElement | null;
    vacanteTitulo?: string;
    alVolverAVacantes?: () => void;
    alAbrirFotoCandidato: () => void;
    alCambiarCandidato?: (nuevoSlug: string) => void;
    alAlternarSeguimiento: () => void;
    alDetenerAnalisis?: () => void;
    alReanalizar?: () => void;
  }

  let {
    candidato,
    slugSeleccionado,
    opcionesCandidatos = [],
    totalCompletados,
    totalNodos,
    totalReintentosActivos,
    porcentajeProgreso,
    esDetenidoCritico,
    seguimientoCamaraActivo,
    analisisActivo,
    puedeReanalizar,
    cabeceraEl = $bindable(null),
    vacanteTitulo = "",
    alVolverAVacantes,
    alAbrirFotoCandidato,
    alCambiarCandidato,
    alAlternarSeguimiento,
    alDetenerAnalisis,
    alReanalizar,
  }: Propiedades = $props();
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<header
  bind:this={cabeceraEl}
  class="barra-flotante-vuesax"
  onpointerdown={(e) => e.stopPropagation()}
>
  <div class="bloque-contexto">
    <button
      type="button"
      class="boton-avatar-candidato"
      onclick={alAbrirFotoCandidato}
      title="Ver foto y expediente de {candidato.nombre}"
    >
      <img src={candidato.fotoUrl} alt={candidato.nombre} />
    </button>

    <div class="textos">
      <div class="fila-insignia">
        {#if alVolverAVacantes}
          <button
            type="button"
            class="boton-volver-vacantes"
            onclick={alVolverAVacantes}
            title="Volver al listado de vacantes y personas evaluadas"
          >
            ← {vacanteTitulo || "Vacantes"}
          </button>
        {/if}
        <span class="cedula">CC {candidato.cedula}</span>
      </div>
      {#if opcionesCandidatos.length > 1}
        <select
          aria-label="Seleccionar persona evaluada en esta vacante"
          class="selector-escenario-vuesax"
          value={slugSeleccionado}
          onchange={(e) =>
            alCambiarCandidato?.((e.currentTarget as HTMLSelectElement).value)}
        >
          {#each opcionesCandidatos as cand (cand.slug)}
            <option value={cand.slug}>
              {cand.nombre.toUpperCase()} — {cand.etiquetaDictamen}
            </option>
          {/each}
        </select>
      {:else}
        <h2 class="titulo-seccion">{candidato.nombre}</h2>
      {/if}
    </div>
  </div>

  <div class="bloque-acciones">
    <div class="kpis">
      <div class="kpi" class:kpi-verde={!esDetenidoCritico && porcentajeProgreso === 100} class:kpi-rojo={esDetenidoCritico}>
        <span>Avance</span>
        <strong>{totalCompletados}/{totalNodos}</strong>
      </div>
      {#if totalReintentosActivos > 0}
        <div class="kpi kpi-ambar">
          <span>Reintentos</span>
          <strong>{totalReintentosActivos}</strong>
        </div>
      {/if}
    </div>

    <button
      type="button"
      class="boton-suave"
      onclick={alAbrirFotoCandidato}
    >
      <HugeiconsIcon icon={EyeIcon} size={14} strokeWidth={2} />
      <span>Expediente</span>
    </button>

    <button
      type="button"
      class="boton-suave"
      class:activo-primario={seguimientoCamaraActivo}
      onclick={alAlternarSeguimiento}
      title="Seguir automáticamente el nodo activo"
    >
      Auto-Foco
    </button>

    {#if analisisActivo}
      <button
        type="button"
        class="boton-detener-flujo"
        onclick={() => alDetenerAnalisis?.()}
        title="Detener el análisis de la vacante (lo ya analizado queda guardado)"
      >
        <HugeiconsIcon icon={StopIcon} size={14} strokeWidth={2.3} />
        <span>Detener</span>
      </button>
    {:else}
      <button
        type="button"
        class="boton-suave"
        disabled={!puedeReanalizar}
        onclick={() => alReanalizar?.()}
        title="Revalidar candidato con datos guardados (sin consultar Computrabajo)"
      >
        <HugeiconsIcon icon={ReloadIcon} size={14} strokeWidth={2} />
        <span>Reanalizar</span>
      </button>
    {/if}
  </div>

  <div class="pista-progreso" aria-hidden="true">
    <div
      class="relleno-progreso"
      class:relleno-error={esDetenidoCritico}
      style="width: {porcentajeProgreso}%;"
    ></div>
  </div>
</header>

<style>
  .barra-flotante-vuesax {
    position: absolute;
    top: 14px;
    left: 24px;
    right: 24px;
    z-index: 40;
    overflow: hidden;
    background: #ffffff;
    border-radius: 20px;
    padding: 14px 20px 18px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 14px;
    box-shadow: 0 12px 32px -12px rgba(44, 62, 80, 0.06);
    animation: flota-desde-arriba 0.5s cubic-bezier(0.32, 0.72, 0, 1) both;
  }

  @keyframes flota-desde-arriba {
    from {
      opacity: 0;
      translate: 0 -10px;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .barra-flotante-vuesax {
      animation: none;
    }
  }

  .bloque-contexto {
    display: flex;
    align-items: center;
    gap: 14px;
    min-width: 0;
  }

  .boton-avatar-candidato {
    width: 48px;
    height: 48px;
    border-radius: 50%;
    overflow: hidden;
    padding: 0;
    cursor: pointer;
    flex-shrink: 0;
    background: var(--color-fondo-soft);
  }

  .boton-avatar-candidato img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }

  .textos {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }

  .fila-insignia {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }

  .boton-volver-vacantes {
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-volver-vacantes:hover {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .cedula {
    font-size: 12px;
    color: var(--color-texto-grey);
  }

  .titulo-seccion {
    margin: 0;
    font-size: 17px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }

  .selector-escenario-vuesax {
    height: 36px;
    max-width: 340px;
    padding: 0 14px;
    border-radius: 999px;
    border: none;
    background: var(--color-fondo-soft);
    font: inherit;
    font-size: 13px;
    font-weight: 700;
    color: var(--color-texto-dark);
    cursor: pointer;
  }

  .bloque-acciones {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }

  .kpis {
    display: flex;
    gap: 8px;
  }

  .kpi {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 7px 12px;
    border-radius: 12px;
    background: var(--color-fondo-soft);
  }

  .kpi span {
    font-size: 10px;
    font-weight: 600;
    color: var(--color-texto-grey);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .kpi strong {
    font-size: 14px;
    font-weight: 700;
  }

  .kpi-verde {
    background: rgba(var(--vs-primary-raw), 0.12);
  }

  .kpi-verde strong {
    color: var(--color-primario);
  }

  .kpi-rojo {
    background: rgba(239, 68, 68, 0.1);
  }

  .kpi-rojo strong {
    color: #b42323;
  }

  .kpi-ambar {
    background: rgba(245, 158, 11, 0.12);
  }

  .kpi-ambar strong {
    color: #d97706;
  }

  .pista-progreso {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    height: 4px;
    background: var(--color-fondo-soft);
  }

  .relleno-progreso {
    height: 100%;
    background: var(--color-primario);
    transition: width 0.4s ease;
  }

  .relleno-progreso.relleno-error {
    background: #e05555;
  }

  .boton-suave,
  .boton-detener-flujo {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 9px 15px;
    border-radius: 14px;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-suave {
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
  }

  .boton-suave:hover:not(:disabled) {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .boton-suave:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .boton-suave.activo-primario {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .boton-detener-flujo {
    background: rgba(239, 68, 68, 0.1);
    color: #b42323;
  }

  .boton-detener-flujo:hover {
    background: #ef4444;
    color: #ffffff;
  }

  @media (max-width: 640px) {
    .barra-flotante-vuesax {
      left: 12px;
      right: 12px;
    }
  }
</style>
