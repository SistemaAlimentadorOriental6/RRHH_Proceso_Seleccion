<script lang="ts">
  import { fade } from "svelte/transition";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import {
    CheckmarkCircle02Icon,
    Cancel01Icon,
    Leaf01Icon,
    Alert02Icon,
    WorkflowSquare10Icon,
    File02Icon,
    Mail01Icon,
    MailOpen01Icon,
    WhatsappIcon,
  } from "@hugeicons/core-free-icons";
  import {
    ETIQUETA_ETAPA,
    ORDEN_ETAPAS,
    type CandidatoEnVivo,
  } from "../contratos/modelosCandidatos";
  import {
    ETIQUETA_VEREDICTO,
    fechaUltimoAnalisis,
    resumenEstadoCandidato,
    veredictoDe,
  } from "../dominio/evaluacionEtapas";
  import BotonDescargaCandidato from "./BotonDescargaCandidato.svelte";

  import { tiempoTranscurrido } from "../dominio/formatoVentanasComputrabajo";

  interface Propiedades {
    ahora?: number;
    candidato: CandidatoEnVivo;
    idsVacantes: string[];
    /** Título de la vacante cuando la tarjeta se muestra en una vista transversal. */
    vacanteTitulo?: string;
    /** Modo compacto para postulados aún en cola sin resultado preliminar. */
    compacta?: boolean;
    /** Está en la cola de reanálisis de parámetros nuevos. */
    enColaReanalisis?: boolean;
    mostrarGuardado?: boolean;
    mostrarOrden?: boolean;
    mostrarSintesisIa?: boolean;
    siempreMostrarResultados?: boolean;
    alAbrirFlujo: () => void;
    alAbrirResultados: () => void;
    /** Si se pasa, la tarjeta muestra el botón «visto» (solo con persona identificada). */
    alAlternarVisto?: (visto: boolean) => void;
  }

  let {
    candidato,
    ahora,
    idsVacantes,
    vacanteTitulo,
    compacta = false,
    enColaReanalisis = false,
    mostrarGuardado = true,
    mostrarOrden = true,
    mostrarSintesisIa = true,
    siempreMostrarResultados = false,
    alAbrirFlujo,
    alAbrirResultados,
    alAlternarVisto,
  }: Propiedades = $props();

  const ETIQUETA_CORTA_ETAPA: Record<(typeof ORDEN_ETAPAS)[number], string> = {
    perfil: "Perfil",
    genero: "Género",
    reintegro: "Reint.",
    adres: "EPS",
    runt: "RUNT",
    simit: "SIMIT",
    procuraduria: "Proc.",
    sarlaft: "ONU",
    ofac: "OFAC",
    ia: "IA",
  };

  const ultimoAnalisis = $derived(fechaUltimoAnalisis(candidato));
  const veredicto = $derived(veredictoDe(candidato));
  const ev = $derived(candidato.resultado?.evaluacion_idoneidad);
  const ia = $derived(candidato.resultado?.evaluacion_ia ?? null);
  const resumen = $derived(resumenEstadoCandidato(candidato));
  const textoSintesis = $derived(ia?.por_que_es_el_hombre || ia?.dictamen || "");
  const visto = $derived(Boolean(candidato.resultado?.visto));
  const puedeMarcar = $derived(Boolean(alAlternarVisto && candidato.resultado?.persona_id));
  const citacion = $derived(candidato.resultado?.citacion ?? null);
  const ETIQUETA_CITACION: Record<string, string> = {
    invitada: "Citación enviada",
    confirmada: "Confirmó asistencia",
    rechazada: "No asistirá",
    esperando_opcion: "Reagendando",
    sin_disponibilidad: "Sin fechas para reagendar",
    pendiente_envio: "Citación por enviar",
    error_envio: "Falló el envío de la citación",
  };
  const porCorreo = $derived(
    candidato.origen === "correo" || candidato.urlDetalle.startsWith("correo:"),
  );

  const textoMotivo = $derived(
    enColaReanalisis && candidato.fase === "analizando"
      ? "Reanalizando con los parámetros vigentes…"
      : resumen.texto,
  );

  const mostrarAccionesResultados = $derived(
    siempreMostrarResultados || candidato.fase === "completo",
  );
</script>

{#snippet antiguedad()}
  {#if ahora !== undefined}
    {#if ultimoAnalisis !== null}
      <time class="subtitulo" datetime={new Date(ultimoAnalisis).toISOString()} title={new Date(ultimoAnalisis).toLocaleString("es-CO")}>
        Último análisis {tiempoTranscurrido(ultimoAnalisis, ahora)}
      </time>
    {:else}
      <span class="subtitulo">Sin fecha de análisis</span>
    {/if}
  {/if}
{/snippet}

{#if compacta}
  <div class="fila-superior-persona">
    <span class="pildora veredicto-en_cola">En cola</span>
    <span class="etiqueta-orden">#{candidato.indice}</span>
  </div>
  <div class="cabecera-persona">
    <img
      class="avatar"
      src={candidato.fotoUrl}
      alt={candidato.nombre}
      width="50"
      height="50"
      loading="lazy"
      decoding="async"
    />
    <div class="identidad">
      <h4 title={candidato.nombre.toUpperCase()}>
        {candidato.nombre.toUpperCase()}
      </h4>
      {@render antiguedad()}
      <span class="esqueleto esq-linea esq-corta" aria-hidden="true"></span>
    </div>
  </div>
{:else}
  <div class="fila-superior-persona">
    <span
      class="pildora veredicto-{veredicto}"
      title={[
        ev?.regla_version ? `Reglas v${ev.regla_version}` : "",
        mostrarGuardado && candidato.desdeCache ? "Guardado" : "",
      ]
        .filter(Boolean)
        .join(" · ")}
    >
      {#if veredicto === "apto"}
        <HugeiconsIcon icon={CheckmarkCircle02Icon} size={12} strokeWidth={2.3} />
      {:else if veredicto === "no_apto"}
        <HugeiconsIcon icon={Cancel01Icon} size={12} strokeWidth={2.3} />
      {:else if veredicto === "semillero"}
        <HugeiconsIcon icon={Leaf01Icon} size={12} strokeWidth={2.3} />
      {:else if veredicto === "pendiente"}
        <HugeiconsIcon icon={Alert02Icon} size={12} strokeWidth={2.3} />
      {:else if veredicto === "analizando"}
        <span class="mini-spinner"></span>
      {/if}
      {ETIQUETA_VEREDICTO[veredicto]}
    </span>

    <div class="chips-meta-persona">
      {#if enColaReanalisis && candidato.fase !== "analizando"}
        <span
          class="etiqueta-meta etiqueta-cola"
          title="Se reanalizará con los parámetros vigentes"
        >
          En cola
        </span>
      {/if}
      <span
        class="etiqueta-meta {porCorreo
          ? 'etiqueta-correo'
          : 'etiqueta-computrabajo'}"
        title={porCorreo
          ? "Llegó como hoja de vida por correo"
          : "Se postuló por Computrabajo"}
      >
        {porCorreo ? "Correo" : "Computrabajo"}
      </span>
      {#if puedeMarcar}
        <button
          type="button"
          class="boton-visto"
          class:activo={visto}
          aria-pressed={visto}
          title={visto ? "Visto · clic para marcar como no leído" : "No leído · clic para marcar como visto"}
          onclick={() => alAlternarVisto?.(!visto)}
        >
          <HugeiconsIcon icon={visto ? MailOpen01Icon : Mail01Icon} size={13} strokeWidth={2.2} />
        </button>
      {/if}
      {#if mostrarOrden}
        <span
          class="etiqueta-orden"
          title={porCorreo
            ? "Orden de llegada de la hoja de vida por correo"
            : "Orden de postulación en Computrabajo"}
        >
          #{candidato.indice}
        </span>
      {/if}
    </div>
  </div>

  <div class="cabecera-persona">
    <img
      class="avatar"
      src={candidato.fotoUrl}
      alt={candidato.nombre}
      width="50"
      height="50"
      loading="lazy"
      decoding="async"
    />
    <div class="identidad">
      <h4 title={candidato.nombre.toUpperCase()}>
        {candidato.nombre.toUpperCase()}
      </h4>
      {#if !candidato.resultado && !candidato.cedula}
        <span class="esqueleto esq-linea esq-corta" aria-hidden="true"></span>
      {:else}
        <span class="subtitulo" in:fade={{ duration: 300 }}>
          {candidato.cedula
            ? `C.C. ${candidato.cedula}`
            : "Sin cédula en perfil"}
        </span>
      {/if}
      {@render antiguedad()}
      {#if vacanteTitulo}
        <span class="vacante" title={vacanteTitulo}>{vacanteTitulo}</span>
      {/if}
    </div>
    {#if !candidato.resultado}
      <span class="esqueleto esq-anillo" aria-hidden="true"></span>
    {:else if ia}
      <div
        class="anillo-score"
        style="--p: {ia.score_total}"
        title="Score IA: {ia.score_total} de 100 · {ia.dictamen}"
      >
        <div class="anillo-interior">
          <strong>{ia.score_total}</strong>
          <span>SCORE</span>
        </div>
      </div>
    {/if}
  </div>

  <div class="bloque-etapas" aria-label="Estado de cada validación">
    {#each ORDEN_ETAPAS as etapa (etapa)}
      {@const e = candidato.etapas[etapa]}
      {@const estadoEtapa = e?.estado ?? "pendiente"}
      <div
        class="item-etapa etapa-{estadoEtapa}"
        title="{ETIQUETA_ETAPA[etapa]}: {e
          ? (e.detalle ?? e.estado)
          : 'pendiente'}"
      >
        <span class="punto punto-{estadoEtapa}"></span>
        <span class="nombre-etapa">{ETIQUETA_CORTA_ETAPA[etapa]}</span>
      </div>
    {/each}
  </div>

  {#if !candidato.resultado && candidato.fase !== "completo"}
    <div class="esq-bloque" aria-label="Cargando información del candidato">
      <span class="esqueleto esq-linea"></span>
      <span class="esqueleto esq-linea esq-media"></span>
      <span class="esqueleto esq-linea esq-corta"></span>
    </div>
  {:else}
    {#key textoMotivo}
      <p
        class="motivo motivo-{veredicto} motivo-tipo-{resumen.tipo}"
        in:fade={{ duration: 300 }}
      >
        {textoMotivo}
      </p>
    {/key}
  {/if}

  {#if citacion}
    <span
      class="pildora-citacion"
      class:enviada={citacion.comunicada}
      title={citacion.invitada_en ? `Enviada el ${new Date(citacion.invitada_en).toLocaleString("es-CO")}` : "Aún no se ha enviado"}
    >
      <HugeiconsIcon icon={WhatsappIcon} size={12} strokeWidth={2.2} />
      {ETIQUETA_CITACION[citacion.estado] ?? citacion.estado}
    </span>
  {/if}

  {#if mostrarSintesisIa && textoSintesis}
    <div class="sintesis-ia">
      <span class="etiqueta-sintesis">Síntesis IA</span>
      <p>{textoSintesis}</p>
    </div>
  {/if}

  <div class="pie-persona">
    <button
      type="button"
      class="boton-flujo boton-premium"
      onclick={alAbrirFlujo}
    >
      <HugeiconsIcon icon={WorkflowSquare10Icon} size={14} strokeWidth={2.2} />
      <span>Ver flujo</span>
    </button>
    {#if mostrarAccionesResultados}
      <button
        type="button"
        class="boton-resultados"
        onclick={alAbrirResultados}
      >
        <HugeiconsIcon icon={File02Icon} size={14} strokeWidth={2.2} />
        <span>Ver resultados</span>
      </button>
      {#if candidato.urlDetalle}
        <BotonDescargaCandidato
          nombre={candidato.nombre}
          {idsVacantes}
          urlDetalle={candidato.urlDetalle}
        />
      {/if}
    {/if}
  </div>
{/if}

<style>
  .fila-superior-persona {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px 8px;
    min-width: 0;
  }

  .chips-meta-persona {
    display: inline-flex;
    align-items: center;
    flex-wrap: nowrap;
    justify-content: flex-end;
    gap: 6px;
    min-width: 0;
  }

  .etiqueta-meta,
  .etiqueta-orden {
    white-space: nowrap;
    padding: 3px 8px;
    border-radius: 999px;
    background: #ffffff;
    color: var(--color-texto-grey);
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.02em;
  }

  .etiqueta-meta.etiqueta-computrabajo {
    background: #e6f6e9;
    color: #1f7a33;
  }

  .etiqueta-meta.etiqueta-correo {
    background: #e8f0fe;
    color: #1a56c4;
  }

  .etiqueta-meta.etiqueta-cola {
    background: rgba(245, 158, 11, 0.14);
    color: #b9700a;
  }

  .boton-visto {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 22px;
    border-radius: 999px;
    background: #ffffff;
    color: var(--color-texto-grey);
    cursor: pointer;
  }

  .boton-visto:not(.activo) {
    background: rgba(37, 99, 235, 0.12);
    color: #2563eb;
  }

  .boton-visto.activo {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .pildora-citacion {
    align-self: flex-start;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 10px;
    border-radius: 999px;
    background: rgba(245, 158, 11, 0.14);
    color: #b9700a;
    font-size: 10.5px;
    font-weight: 700;
  }

  .pildora-citacion.enviada {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .cabecera-persona {
    display: flex;
    gap: 12px;
    align-items: center;
    min-height: 58px;
  }

  .avatar {
    width: 50px;
    height: 50px;
    border-radius: 15px;
    object-fit: cover;
    flex: none;
    background: #ffffff;
  }

  .identidad {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
    flex: 1;
  }

  .identidad h4 {
    font-size: 13px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.01em;
    line-height: 1.3;
    color: var(--color-texto-dark);
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .subtitulo {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .vacante {
    font-size: 10.5px;
    color: #8a97a4;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .pildora {
    white-space: nowrap;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 3px 10px;
    border-radius: 999px;
    font-size: 10.5px;
    font-weight: 700;
    background: #ffffff;
    color: var(--color-texto-grey);
    flex-shrink: 0;
  }

  .veredicto-apto {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .veredicto-no_apto {
    background: rgba(239, 68, 68, 0.1);
    color: #d14343;
  }

  .veredicto-semillero {
    background: rgba(59, 130, 246, 0.12);
    color: #2563eb;
  }

  .veredicto-omitido {
    background: rgba(100, 116, 139, 0.14);
    color: #526071;
  }

  .veredicto-pendiente {
    background: rgba(245, 158, 11, 0.14);
    color: #b9700a;
  }

  .veredicto-analizando {
    background: rgba(59, 130, 246, 0.12);
    color: #2f6fd6;
  }

  .mini-spinner {
    display: inline-block;
    width: 11px;
    height: 11px;
    border-radius: 50%;
    border: 2px solid rgba(var(--vs-primary-raw), 0.2);
    border-top-color: var(--color-primario);
    animation: girar 0.8s linear infinite;
  }

  @keyframes girar {
    to {
      transform: rotate(360deg);
    }
  }

  .anillo-score {
    margin-left: auto;
    flex-shrink: 0;
    width: 54px;
    height: 54px;
    border-radius: 50%;
    padding: 5px;
    background: conic-gradient(
      var(--color-primario) calc(var(--p) * 1%),
      rgba(var(--vs-primary-raw), 0.15) 0
    );
  }

  .anillo-interior {
    width: 100%;
    height: 100%;
    border-radius: 50%;
    background: #ffffff;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    line-height: 1;
  }

  .anillo-interior strong {
    font-size: 18px;
    font-weight: 800;
    color: var(--color-primario);
  }

  .anillo-interior span {
    font-size: 8.5px;
    font-weight: 700;
    color: var(--color-texto-grey);
    margin-top: 2px;
  }

  .bloque-etapas {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 6px;
    background: #ffffff;
    padding: 10px;
    border-radius: 14px;
  }

  .item-etapa {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .nombre-etapa {
    font-size: 9.5px;
    font-weight: 700;
    color: var(--color-texto-grey);
    text-transform: uppercase;
    letter-spacing: 0.02em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .etapa-ok .nombre-etapa {
    color: var(--color-texto-dark);
  }

  .etapa-rechazado .nombre-etapa,
  .etapa-error .nombre-etapa {
    color: #d14343;
  }

  .etapa-semillero .nombre-etapa {
    color: #2563eb;
  }

  .punto {
    width: 100%;
    height: 6px;
    border-radius: 999px;
    background: rgba(44, 62, 80, 0.12);
  }

  .punto-ok {
    background: var(--color-primario);
  }

  .punto-alerta {
    background: #f59e0b;
  }

  .punto-rechazado {
    background: #ef4444;
  }

  .punto-semillero {
    background: #3b82f6;
  }

  .punto-error {
    background: #f97316;
  }

  .punto-omitida {
    background: rgba(44, 62, 80, 0.08);
  }

  .punto-ejecutando,
  .punto-reintentando {
    background: #3b82f6;
    animation: parpadeo 0.9s ease-in-out infinite;
  }

  .punto-reintentando {
    background: #f59e0b;
  }

  @keyframes parpadeo {
    50% {
      opacity: 0.35;
    }
  }

  .esqueleto {
    display: block;
    border-radius: 8px;
    background: linear-gradient(90deg, #e6ece8 25%, #f4f8f5 50%, #e6ece8 75%);
    background-size: 200% 100%;
    animation: brillo-esqueleto 1.3s linear infinite;
  }

  .esq-linea {
    height: 11px;
    width: 100%;
  }

  .esq-media {
    width: 75%;
  }

  .esq-corta {
    width: 45%;
  }

  .esq-anillo {
    flex-shrink: 0;
    width: 56px;
    height: 56px;
    border-radius: 50%;
  }

  .esq-bloque {
    display: flex;
    flex-direction: column;
    gap: 9px;
    padding: 12px 4px;
  }

  @keyframes brillo-esqueleto {
    to {
      background-position: -200% 0;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .punto-ejecutando,
    .punto-reintentando,
    .mini-spinner,
    .esqueleto {
      animation: none;
    }
  }

  .motivo {
    font-size: 11.5px;
    font-weight: 500;
    line-height: 1.4;
    padding: 9px 12px;
    border-radius: 12px;
    background: rgba(44, 62, 80, 0.04);
    color: var(--color-texto-grey);
    overflow-wrap: anywhere;
  }

  .motivo-apto,
  .motivo-tipo-apto {
    background: rgba(var(--vs-primary-raw), 0.08);
    color: #25792b;
  }

  .motivo-no_apto,
  .motivo-tipo-descarte {
    background: rgba(239, 68, 68, 0.08);
    color: #b42323;
  }

  .motivo-semillero {
    background: rgba(59, 130, 246, 0.08);
    color: #1d4ed8;
  }

  .sintesis-ia {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 10px 12px;
    border-radius: 14px;
    background: rgba(var(--vs-primary-raw), 0.07);
  }

  .etiqueta-sintesis {
    font-size: 9px;
    font-weight: 800;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--color-primario);
  }

  .sintesis-ia p {
    margin: 0;
    font-size: 10.5px;
    line-height: 1.4;
    color: var(--color-texto-dark);
    max-height: 4.2em;
    overflow-y: auto;
    padding-right: 4px;
    scrollbar-width: thin;
  }

  .pie-persona {
    margin-top: auto;
    display: flex;
    gap: 8px;
  }

  .boton-flujo {
    flex: 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 9px 14px;
    font-size: 12px;
    font-weight: 700;
  }

  .boton-resultados {
    flex: 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 9px 10px;
    white-space: nowrap;
    border-radius: 14px;
    background: #ffffff;
    color: var(--color-primario);
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-resultados:hover {
    background: rgba(var(--vs-primary-raw), 0.14);
  }
</style>
