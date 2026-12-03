<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import {
    Clock01Icon,
    ReloadIcon,
    CheckmarkCircle02Icon,
    Cancel01Icon,
    ArrowUp01Icon,
    ArrowDown01Icon,
    Search01Icon,
  } from "@hugeicons/core-free-icons";
  import type { Snippet } from "svelte";
  import DesplegableTarjetas from "../../../compartido/componentes/DesplegableTarjetas.svelte";
  import type {
    FiltroVisto,
    FiltroComunicado,
    OrdenCandidatos,
    ResumenKpis,
  } from "../contratos/modelosCandidatos";
  import {
    normalizarResumenKpis,
    type TotalesGlobalesCatalogo,
  } from "../dominio/calculoKpis";
  import {
    HORARIOS_POR_DEFECTO,
    describirHorarioProgramado,
    etiquetaCortes,
    formatearProximaVentana,
    formatearUltimaSincronizacion,
  } from "../dominio/formatoVentanasComputrabajo";

  interface Propiedades {
    titulo: string;
    conexion: "conectando" | "en_vivo" | "reconectando" | "pausada";
    ultimaSincronizacionEn: number | null;
    /** Próximo corte programado de Computrabajo (ms epoch); null si el servidor no lo informa. */
    proximaVentanaEn?: number | null;
    enVentana?: boolean;
    ventanaActual?: string | null;
    horarios?: readonly string[];
    diasHabiles?: readonly string[];
    sincronizando?: boolean;
    cargandoCatalogo?: boolean;
    totalVacantes: number;
    totalesGlobales: TotalesGlobalesCatalogo;
    /** KPIs autoritativos de la vacante o grupo activo desde el backend (nunca contados desde una página parcial). */
    kpisAlcance?: ResumenKpis | null;
    idVacanteFiltrada?: string | null;
    textoBusqueda?: string;
    orden?: OrdenCandidatos;
    comunicado?: FiltroComunicado;
    alCambiarComunicado?: (valor: FiltroComunicado) => void;
    visto?: FiltroVisto;
    alCambiarVisto?: (visto: FiltroVisto) => void;
    alActualizarCatalogo: () => void;
    alVerTodasLasVacantes?: () => void;
    alCambiarBusqueda?: (valor: string) => void;
    alCambiarOrden?: (orden: OrdenCandidatos) => void;
    /** Botones extra de la barra (p. ej. cargar hojas de vida). */
    acciones?: Snippet;
  }

  let {
    titulo,
    conexion,
    ultimaSincronizacionEn,
    proximaVentanaEn = null,
    enVentana = false,
    ventanaActual = null,
    horarios = HORARIOS_POR_DEFECTO,
    diasHabiles,
    sincronizando = false,
    cargandoCatalogo = false,
    totalVacantes,
    totalesGlobales,
    kpisAlcance = null,
    idVacanteFiltrada = null,
    textoBusqueda = $bindable(""),
    orden = $bindable<OrdenCandidatos>("ultimo_analisis"),
    comunicado = "todos",
    alCambiarComunicado,
    visto = "todos",
    alCambiarVisto,
    alActualizarCatalogo,
    alVerTodasLasVacantes,
    alCambiarBusqueda,
    alCambiarOrden,
    acciones,
  }: Propiedades = $props();

  const ETIQUETA_CONEXION = {
    conectando: "Conectando…",
    en_vivo: "En vivo",
    reconectando: "Reconectando…",
    pausada: "En pausa",
  } as const;

  const OPCIONES_ORDEN = [
    {
      valor: "defecto",
      etiqueta: "Aptos primero",
      descripcion: "Primero quienes cumplen todo",
      icono: CheckmarkCircle02Icon,
    },
    {
      valor: "ultimo_analisis",
      etiqueta: "Recién analizados",
      descripcion: "Del análisis más reciente al más antiguo",
      icono: Clock01Icon,
    },
    {
      valor: "mayor_score",
      etiqueta: "Mayor puntuación",
      descripcion: "El mejor score de la IA arriba",
      icono: ArrowUp01Icon,
    },
    {
      valor: "menor_score",
      etiqueta: "Menor puntuación",
      descripcion: "El score más bajo arriba",
      icono: ArrowDown01Icon,
    },
  ];

  const OPCIONES_COMUNICADO: { valor: FiltroComunicado; etiqueta: string }[] = [
    { valor: "todos", etiqueta: "Todos" },
    { valor: "comunicados", etiqueta: "Citados" },
    { valor: "sin_comunicar", etiqueta: "Sin citar" },
  ];

  const OPCIONES_VISTO: { valor: FiltroVisto; etiqueta: string }[] = [
    { valor: "no_vistos", etiqueta: "Sin ver" },
    { valor: "vistos", etiqueta: "Vistos" },
    { valor: "todos", etiqueta: "Todos" },
  ];

  let ahora = $state(Date.now());
  $effect(() => {
    const t = setInterval(() => (ahora = Date.now()), 30_000);
    return () => clearInterval(t);
  });

  function capitalizar(texto: string): string {
    return texto.charAt(0).toUpperCase() + texto.slice(1);
  }

  const horarioProgramado = $derived(
    describirHorarioProgramado(horarios, diasHabiles),
  );
  const textoUltima = $derived(
    formatearUltimaSincronizacion(ultimaSincronizacionEn, ahora),
  );
  // Sin dato del servidor se muestra el horario fijo: la próxima ventana nunca queda en blanco.
  const textoProxima = $derived(
    formatearProximaVentana(proximaVentanaEn, ahora) ??
      capitalizar(horarioProgramado),
  );

  const kpisNormalizados = $derived(
    kpisAlcance ? normalizarResumenKpis(kpisAlcance) : null,
  );
</script>

<section class="panel-superior">
  <div class="textos">
    {#if idVacanteFiltrada && alVerTodasLasVacantes}
      <button type="button" class="boton-volver" onclick={alVerTodasLasVacantes}>
        ← Ver todas las vacantes ({totalVacantes})
      </button>
    {/if}
    <h2 class="titulo-seccion">{titulo}</h2>
    <dl
      class="ventanas-computrabajo"
      aria-label="Sincronización programada con Computrabajo"
      title="Computrabajo se sincroniza solo de {horarioProgramado} (hora Colombia){horarios.length > 0 ? ' · ' + etiquetaCortes(horarios) : ''}"
    >
      <span
        class="estado-conexion conexion-{conexion}"
        role="status"
        title="Conexión con el servidor: los cambios llegan solos mientras diga «En vivo»"
      >
        <span class="punto-conexion" aria-hidden="true"></span>
        {ETIQUETA_CONEXION[conexion]}
      </span>
      {#if sincronizando}
        <span class="sincronizando">Sincronizando ventana…</span>
      {/if}
      <div class="dato-ventana">
        <dt>Última sincronización</dt>
        <dd>{textoUltima}</dd>
      </div>
      <div class="dato-ventana">
        <dt>Próxima ventana</dt>
        <dd>{textoProxima}</dd>
      </div>
      {#if enVentana}
        <div class="dato-ventana ventana-en-curso">
          <dt>Ventana en curso</dt>
          <dd>{ventanaActual ?? "Ahora"}</dd>
        </div>
      {/if}
      <button
        type="button"
        class="boton-actualizar"
        disabled={cargandoCatalogo}
        title="Actualizar vista desde la base de datos"
        onclick={alActualizarCatalogo}
      >
        <HugeiconsIcon icon={ReloadIcon} size={12} strokeWidth={2.2} />
        <span>Actualizar</span>
      </button>
    </dl>
  </div>

  <div class="bloque-busqueda">
    <div class="kpis">
      {#if !idVacanteFiltrada}
        <div class="kpi">
          <span>Vacantes</span>
          <strong>{totalVacantes}</strong>
        </div>
      {/if}
      {#if !idVacanteFiltrada && totalesGlobales.personasTotal > 0}
        <div
          class="kpi"
          title="{totalesGlobales.computrabajo} inscritos en Computrabajo + {totalesGlobales.correo} hojas de vida por correo{totalesGlobales.conteoParcial ? ' (conteo parcial)' : ''}"
        >
          <span>Personas en total</span>
          <strong>
            {totalesGlobales.personasTotal}{totalesGlobales.conteoParcial
              ? "+"
              : ""}
          </strong>
        </div>
      {/if}
      {#if idVacanteFiltrada && kpisNormalizados}
        <div class="kpi kpi-verde">
          <span>Aptos</span>
          <strong>{kpisNormalizados.aptos}</strong>
        </div>
        {#if kpisNormalizados.semilleros > 0}
          <div class="kpi kpi-azul">
            <span>Semillero</span>
            <strong>{kpisNormalizados.semilleros}</strong>
          </div>
        {/if}
        <div class="kpi">
          <span>Personas</span>
          <strong>{kpisNormalizados.postulados}</strong>
        </div>
      {/if}
    </div>

    {#if idVacanteFiltrada}
      <DesplegableTarjetas
        bind:valor={
          () => orden,
          (nuevo) => {
            const v = nuevo as OrdenCandidatos;
            orden = v;
            alCambiarOrden?.(v);
          }
        }
        opciones={OPCIONES_ORDEN}
        subtitulo="Ordenar candidatos"
        ariaLabel="Ordenar candidatos"
      />
    {/if}

    {#if idVacanteFiltrada && alCambiarComunicado}
      <div class="filtro-visto" role="group" aria-label="Filtrar por citación comunicada">
        {#each OPCIONES_COMUNICADO as o (o.valor)}
          <button
            type="button"
            class:activo={comunicado === o.valor}
            aria-pressed={comunicado === o.valor}
            onclick={() => alCambiarComunicado(o.valor)}
          >
            {o.etiqueta}
          </button>
        {/each}
      </div>
    {/if}

    {#if idVacanteFiltrada && alCambiarVisto}
      <div class="filtro-visto" role="group" aria-label="Filtrar por vistos">
        {#each OPCIONES_VISTO as o (o.valor)}
          <button
            type="button"
            class:activo={visto === o.valor}
            aria-pressed={visto === o.valor}
            onclick={() => alCambiarVisto(o.valor)}
          >
            {o.etiqueta}
          </button>
        {/each}
      </div>
    {/if}

    {@render acciones?.()}

    <label class="campo-busqueda">
      <span class="icono-busqueda">
        <HugeiconsIcon icon={Search01Icon} size={15} strokeWidth={2.1} />
      </span>
      <input
        type="search"
        class="buscador"
        placeholder={idVacanteFiltrada ? "Buscar candidato…" : "Buscar vacante…"}
        aria-label={idVacanteFiltrada ? "Buscar candidato" : "Buscar vacante"}
        value={textoBusqueda}
        oninput={(e) => {
          const val = (e.currentTarget as HTMLInputElement).value;
          textoBusqueda = val;
          alCambiarBusqueda?.(val);
        }}
      />
      {#if textoBusqueda}
        <button
          type="button"
          class="limpiar-busqueda"
          aria-label="Limpiar búsqueda"
          onclick={() => {
            textoBusqueda = "";
            alCambiarBusqueda?.("");
          }}
        >
          <HugeiconsIcon icon={Cancel01Icon} size={12} strokeWidth={2.4} />
        </button>
      {/if}
    </label>
  </div>
</section>

<style>
  .panel-superior {
    background: #ffffff;
    border-radius: 20px;
    padding: 14px 20px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 14px;
    box-shadow: 0 12px 32px -12px rgba(44, 62, 80, 0.06);
  }

  .textos {
    display: flex;
    flex-direction: column;
    gap: 4px;
    max-width: 580px;
  }

  .fila-insignia {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }

  .ventanas-computrabajo {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 16px;
    margin: 2px 0 0;
    font-size: 12px;
    color: #5c6b7a;
  }

  .dato-ventana {
    display: inline-flex;
    align-items: baseline;
    gap: 5px;
  }

  .dato-ventana dt {
    font-weight: 600;
  }

  .dato-ventana dt::after {
    content: ":";
  }

  .dato-ventana dd {
    margin: 0;
    font-weight: 700;
    color: #2c3e50;
  }

  .ventana-en-curso dd {
    color: var(--color-primario);
  }

  .estado-conexion,
  .boton-actualizar {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: #5c6b7a;
  }

  .estado-conexion {
    padding: 3px 10px;
    border-radius: 999px;
    background: #f1f4f7;
    font-weight: 600;
  }

  .punto-conexion {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #9aa5b1;
  }

  .conexion-en_vivo {
    background: #e8f8ea;
    color: #1f7a2e;
  }

  .conexion-en_vivo .punto-conexion {
    background: #2fb344;
    box-shadow: 0 0 0 3px rgba(47, 179, 68, 0.2);
  }

  .conexion-reconectando {
    background: #fff4e0;
    color: #8a5a00;
  }

  .conexion-reconectando .punto-conexion {
    background: #f0a020;
  }

  .boton-actualizar {
    border: none;
    background: none;
    padding: 3px 6px;
    border-radius: 8px;
    cursor: pointer;
  }

  .boton-actualizar:hover:not(:disabled) {
    background: #f1f4f7;
    color: #2c3e50;
  }

  .boton-actualizar:disabled {
    opacity: 0.5;
    cursor: default;
  }

  .boton-volver {
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-volver:hover {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .sincronizando {
    font-weight: 600;
    color: var(--color-primario);
  }

  .boton-volver {
    align-self: flex-start;
  }

  .titulo-seccion {
    font-size: 17px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }

  .bloque-busqueda {
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }

  .kpis {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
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

  .kpi-azul {
    background: rgba(59, 130, 246, 0.12);
  }

  .kpi-azul strong {
    color: #2563eb;
  }

  .filtro-visto {
    display: inline-flex;
    padding: 3px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
  }

  .filtro-visto button {
    padding: 7px 12px;
    border-radius: 999px;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-grey);
    cursor: pointer;
  }

  .filtro-visto button.activo {
    background: #ffffff;
    color: var(--color-texto-dark);
  }

  .campo-busqueda {
    position: relative;
    display: inline-flex;
    align-items: center;
  }

  .icono-busqueda {
    position: absolute;
    left: 14px;
    display: inline-flex;
    color: var(--color-texto-grey);
    pointer-events: none;
    transition: color 0.2s ease;
  }

  .campo-busqueda:focus-within .icono-busqueda {
    color: var(--color-primario);
  }

  .buscador {
    width: 240px;
    height: 40px;
    padding: 0 36px 0 38px;
    border-radius: 999px;
    border: none;
    background: var(--color-fondo-soft);
    font: inherit;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-texto-dark);
    transition:
      width 0.3s cubic-bezier(0.32, 0.72, 0, 1),
      box-shadow 0.2s ease,
      background-color 0.2s ease;
  }

  .buscador::placeholder {
    color: var(--color-texto-grey);
  }

  .buscador:focus {
    outline: none;
    width: 290px;
    background: #ffffff;
    box-shadow: 0 0 0 2px rgba(var(--vs-primary-raw), 0.35);
  }

  .buscador::-webkit-search-cancel-button {
    display: none;
  }

  .limpiar-busqueda {
    position: absolute;
    right: 8px;
    width: 22px;
    height: 22px;
    border-radius: 999px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    background: rgba(44, 62, 80, 0.08);
    color: #64748b;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .limpiar-busqueda:hover {
    background: rgba(44, 62, 80, 0.14);
    color: var(--color-texto-dark);
  }

  @media (max-width: 640px) {
    .buscador,
    .buscador:focus {
      width: 100%;
    }

    .campo-busqueda {
      width: 100%;
    }
  }
</style>
