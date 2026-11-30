<script lang="ts">
  import type { Snippet } from "svelte";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import {
    UserGroupIcon,
    PlayIcon,
    StopIcon,
    ReloadIcon,
    CheckmarkCircle02Icon,
    ChevronRightIcon,
    Clock01Icon,
  } from "@hugeicons/core-free-icons";
  import ConfirmarAccion from "../../../compartido/componentes/ConfirmarAccion.svelte";
  import type {
    CandidatoEnVivo,
    ElementoCatalogoVista,
    EstadoAnalisis,
    ResumenAnalisis,
  } from "../contratos/modelosCandidatos";
  import { resumenTarjetasVacante } from "../dominio/calculoKpis";
  import { etiquetaEstadoAnalisis } from "../dominio/evaluacionEtapas";
  import { describirHorarioProgramado } from "../dominio/formatoVentanasComputrabajo";
  import AvatarAnalisis from "./AvatarAnalisis.svelte";
  import BotonDescargaCandidato from "./BotonDescargaCandidato.svelte";

  interface Propiedades {
    vacante: ElementoCatalogoVista;
    esVistaDetalleVacante?: boolean;
    mostrarAvatar?: boolean;
    sincronizando?: boolean;
    /** Disparo manual de análisis contra Computrabajo; el correo no depende de esto (24/7). */
    permiteManual?: boolean;
    /** Texto del horario de los cortes, p. ej. "lunes a viernes a las 08:00, 12:00 y 17:00". */
    horarioProgramado?: string;
    revisando?: boolean;
    analisisEnEstaVacante?: boolean;
    analisisActivo?: boolean;
    estadoAnalisis?: EstadoAnalisis;
    mensajeAnalisis?: string | null;
    resumenAnalisis?: ResumenAnalisis | null;
    bloqueadoPor?: { id: string; titulo: string } | null;
    repitiendoAnalisis?: boolean;
    candidatosAvatar?: CandidatoEnVivo[];
    alSeleccionarVacante: (idVacante: string) => void;
    alIniciarAnalisis: (forzar: boolean) => void;
    alDetenerAnalisis: () => void;
    alVerDescartados?: () => void;
    children?: Snippet;
  }

  let {
    vacante,
    esVistaDetalleVacante = false,
    mostrarAvatar = false,
    sincronizando = false,
    permiteManual = false,
    horarioProgramado = describirHorarioProgramado(),
    revisando = false,
    analisisEnEstaVacante = false,
    analisisActivo = false,
    estadoAnalisis = "inactivo",
    mensajeAnalisis = null,
    resumenAnalisis = null,
    bloqueadoPor = null,
    repitiendoAnalisis = false,
    candidatosAvatar = [],
    alSeleccionarVacante,
    alIniciarAnalisis,
    alDetenerAnalisis,
    alVerDescartados,
    children,
  }: Propiedades = $props();

  const kpis = $derived(
    resumenTarjetasVacante(
      vacante,
      analisisEnEstaVacante ? resumenAnalisis : null,
      analisisEnEstaVacante && analisisActivo,
    ),
  );

  // Solo se bloquea si el servidor desactivó el disparo manual en Computrabajo; el correo siempre corre 24/7.
  const manualBloqueado = $derived(vacante.origen !== "correo" && !permiteManual);
  const otroAnalisisActivo = $derived(analisisActivo && !analisisEnEstaVacante);
  const deshabilitarDisparo = $derived(vacante.excluida || otroAnalisisActivo);
  const ayudaAnalizarAhora = $derived(
    vacante.excluida
      ? "Esta vacante está excluida por configuración"
      : otroAnalisisActivo
        ? `Ya hay un análisis en curso${bloqueadoPor?.titulo ? `: ${bloqueadoPor.titulo}` : ""}`
        : "Analizar ahora los nuevos postulados y pendientes sin reevaluar los ya validados",
  );

  const sesionAvatar = $derived({
    activo: analisisEnEstaVacante && analisisActivo,
    estado: analisisEnEstaVacante ? estadoAnalisis : "inactivo",
    candidatos: candidatosAvatar,
    repitiendo: repitiendoAnalisis,
  });

  function porcentaje(procesados: number, total: number): number {
    if (total <= 0) return 0;
    return Math.min(100, Math.round((procesados / total) * 100));
  }

  function totalEsperado(descubiertos: number): number {
    const inscritos = vacante.totalInscritos ?? 0;
    return Math.max(inscritos || descubiertos, descubiertos);
  }
</script>

<article class="tarjeta-vacante">
  <div class="cabecera-vacante">
    {#if mostrarAvatar}
      <AvatarAnalisis sesion={sesionAvatar} {revisando} />
    {/if}
    <div class="info-vacante">
      <div class="fila-chips">
        {#if vacante.origen === "correo"}
          <span class="chip chip-id" title="Hojas de vida recibidas por correo">
            Correo
          </span>
        {:else}
          <span class="chip chip-id" title="Identificador en Computrabajo">
            {vacante.id.slice(0, 8)}…
          </span>
        {/if}
        {#if vacante.esGrupo || vacante.idsMiembros.length > 1}
          <span class="chip chip-procesada">
            {vacante.idsMiembros.length} vacantes agrupadas
          </span>
        {/if}
        <span class="chip chip-slug">/{vacante.slug}</span>
        {#if vacante.excluida}
          <span class="chip chip-excluida">Excluida por configuración</span>
        {:else if vacante.procesada}
          <span class="chip chip-procesada">Con análisis guardado</span>
        {:else}
          <span class="chip">Sin analizar</span>
        {/if}
        {#if !vacante.conteosCompletos && vacante.totalInscritos !== null}
          <span class="chip" title="Alguna vacante del grupo aún no tiene conteo completo">
            Conteo parcial
          </span>
        {/if}
      </div>

      <h3 class="titulo-vacante">
        {#if esVistaDetalleVacante}
          {vacante.titulo}
        {:else}
          <button
            type="button"
            class="boton-titulo"
            onclick={() => alSeleccionarVacante(vacante.id)}
          >
            {vacante.titulo}
          </button>
        {/if}
      </h3>

      <div class="meta">
        <span class="meta-item">
          <HugeiconsIcon icon={UserGroupIcon} size={14} strokeWidth={2} />
          {#if vacante.totalInscritos !== null}
            {#if vacante.origen === "correo"}
              <span>
                <strong>{vacante.totalInscritos}</strong> hojas de vida recibidas por correo
              </span>
            {:else if vacante.totalCorreo > 0}
              <span>
                <strong>{Math.max(vacante.totalInscritos - vacante.totalCorreo, 0)}</strong>
                inscritos en Computrabajo + <strong>{vacante.totalCorreo}</strong> por correo
              </span>
            {:else}
              <span>
                <strong>{vacante.totalInscritos}</strong> inscritos en Computrabajo
              </span>
            {/if}
          {:else if sincronizando}
            <span class="texto-suave">Contando inscritos…</span>
          {:else}
            <span class="texto-suave" title={vacante.errorConteo ?? undefined}>
              Inscritos sin contar
            </span>
          {/if}
        </span>

        {#if kpis.postulados > 0}
          <span class="meta-item">
            <HugeiconsIcon
              icon={CheckmarkCircle02Icon}
              size={14}
              strokeWidth={2}
            />
            <span><strong>{kpis.postulados}</strong> con resultado</span>
          </span>
        {/if}
      </div>
    </div>

    <div class="acciones-vacante">
      {#if !esVistaDetalleVacante}
        <button
          type="button"
          class="boton-secundario"
          onclick={() => alSeleccionarVacante(vacante.id)}
        >
          <span>Ver candidatos</span>
          <HugeiconsIcon
            icon={ChevronRightIcon}
            size={14}
            strokeWidth={2.2}
          />
        </button>
      {/if}

      {#if analisisEnEstaVacante && analisisActivo}
        <button
          type="button"
          class="boton-detener"
          onclick={alDetenerAnalisis}
        >
          <HugeiconsIcon icon={StopIcon} size={15} strokeWidth={2.3} />
          <span>Detener</span>
        </button>
      {:else if esVistaDetalleVacante && manualBloqueado}
        <p class="nota-programado" role="note">
          <HugeiconsIcon icon={Clock01Icon} size={14} strokeWidth={2.2} />
          <span>
            Los análisis de Computrabajo se ejecutan automáticamente de
            {horarioProgramado}.
          </span>
        </p>
      {:else if esVistaDetalleVacante}
        <button
          type="button"
          class="boton-primario"
          disabled={deshabilitarDisparo}
          title={ayudaAnalizarAhora}
          onclick={() => alIniciarAnalisis(false)}
        >
          <HugeiconsIcon icon={PlayIcon} size={15} strokeWidth={2.3} />
          <span>Analizar ahora</span>
        </button>
        {#if kpis.postulados > 0}
          <ConfirmarAccion
            etiqueta="Reanalizar todos"
            icono={ReloadIcon}
            titulo="Reanalizar todos"
            descripcion="Vuelve a consultar a cada persona, aunque ya tenga resultado guardado. Puede tardar un buen rato."
            cantidad={kpis.postulados}
            textoConfirmar="Reanalizar"
            deshabilitado={deshabilitarDisparo}
            ayuda="Vuelve a consultar a todos, aunque ya tengan resultado guardado"
            alConfirmar={() => alIniciarAnalisis(true)}
          />
        {/if}
      {/if}

      {#if kpis.aceptados > 0}
        <BotonDescargaCandidato
          nombre={vacante.titulo}
          idsVacantes={vacante.idsMiembros.length > 0 ? vacante.idsMiembros : [vacante.id]}
          etiquetaBoton="Exportar aptos"
          cantidad={kpis.aceptados}
        />
      {/if}
    </div>
  </div>

  {#if kpis.postulados > 0}
    <div class="resumen-vacante">
      <div class="fila-cifras">
        <div class="cifra">
          <strong>{kpis.postulados}</strong>
          <span>Postulados</span>
        </div>
        <div class="cifra cifra-ok">
          <strong>{kpis.aceptados}</strong>
          <span>Reclutados P1</span>
        </div>
        {#if kpis.semilleros > 0}
          <div class="cifra cifra-semillero">
            <strong>{kpis.semilleros}</strong>
            <span>Semillero</span>
          </div>
        {/if}
        <button
          type="button"
          class="cifra cifra-mal cifra-enlace"
          disabled={!alVerDescartados}
          title="Los rechazados están en Descartados"
          onclick={() => alVerDescartados?.()}
        >
          <strong>{kpis.rechazados}</strong>
          <span>Descartados</span>
        </button>
        {#if kpis.pendientes > 0}
          <div class="cifra cifra-aviso">
            <strong>{kpis.pendientes}</strong>
            <span>Verificación pendiente</span>
          </div>
        {/if}
      </div>
    </div>
  {/if}

  {#if analisisEnEstaVacante && (estadoAnalisis !== "inactivo" || mensajeAnalisis)}
    <div class="franja-estado estado-{estadoAnalisis}">
      <div class="fila-estado">
        <strong>{etiquetaEstadoAnalisis(estadoAnalisis)}</strong>
        {#if mensajeAnalisis}
          <span class="mensaje">{mensajeAnalisis}</span>
        {/if}
        {#if bloqueadoPor}
          <button
            type="button"
            class="boton-secundario"
            onclick={() => alSeleccionarVacante(bloqueadoPor.id)}
          >
            Ir a ese análisis
          </button>
        {/if}
      </div>

      {#if resumenAnalisis && (estadoAnalisis !== "error" || resumenAnalisis.descubiertos > 0)}
        <div class="barra-progreso" aria-hidden="true">
          <div
            class="relleno"
            style="width: {porcentaje(
              resumenAnalisis.procesados,
              totalEsperado(resumenAnalisis.descubiertos),
            )}%"
          ></div>
        </div>
        <div class="contadores">
          <span>
            {resumenAnalisis.procesados} de {totalEsperado(
              resumenAnalisis.descubiertos,
            )} revisados
          </span>
          <span class="c-apto">{resumenAnalisis.aptos} reclutados P1</span>
          {#if resumenAnalisis.semilleros > 0}
            <span class="c-semillero">
              {resumenAnalisis.semilleros} semilleros
            </span>
          {/if}
          <span class="c-no-apto">
            {Math.max(
              resumenAnalisis.no_aptos -
                resumenAnalisis.pendientes -
                (resumenAnalisis.semilleros ?? 0),
              0,
            )} descartados
          </span>
          {#if resumenAnalisis.pendientes > 0}
            <span class="c-pendiente">
              {resumenAnalisis.pendientes} con verificación pendiente
            </span>
          {/if}
          {#if resumenAnalisis.omitidos}
            <span>{resumenAnalisis.omitidos} omitidos (cédula ya registrada)</span>
          {/if}
          {#if resumenAnalisis.cache > 0}
            <span>{resumenAnalisis.cache} desde guardado</span>
          {/if}
        </div>
      {/if}
    </div>
  {/if}

  {#if children}
    {@render children()}
  {/if}
</article>

<style>
  .tarjeta-vacante {
    background: #ffffff;
    border-radius: 26px;
    padding: 22px 26px;
    display: flex;
    flex-direction: column;
    gap: 18px;
    box-shadow: 0 12px 32px -12px rgba(44, 62, 80, 0.06);
  }

  .cabecera-vacante {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 16px;
  }

  .info-vacante {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
    flex: 1 1 320px;
  }

  .fila-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .chip {
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font-size: 11px;
    font-weight: 600;
  }

  .chip-id {
    font-family: ui-monospace, Consolas, monospace;
  }

  .chip-procesada {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .chip-excluida {
    background: rgba(239, 68, 68, 0.1);
    color: #c43030;
  }

  .titulo-vacante {
    font-size: 17px;
    font-weight: 700;
    letter-spacing: -0.01em;
  }

  .boton-titulo {
    text-align: left;
    font: inherit;
    color: inherit;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-titulo:hover {
    color: var(--color-primario);
  }

  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 16px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-texto-dark);
  }

  .meta-item {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  .texto-suave {
    color: var(--color-texto-grey);
  }

  .acciones-vacante {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
  }

  .boton-primario {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 10px 18px;
    border-radius: 14px;
    background: var(--color-primario);
    color: #ffffff;
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
    box-shadow: 0 10px 20px -10px rgba(var(--vs-primary-raw), 0.55);
    transition: var(--transicion-vuesax);
  }

  .boton-primario:hover:not(:disabled) {
    filter: brightness(0.95);
    transform: translateY(-1px);
  }

  .boton-primario:disabled {
    opacity: 0.5;
    cursor: not-allowed;
    box-shadow: none;
  }

  .boton-secundario {
    display: inline-flex;
    text-decoration: none;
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

  .boton-secundario:hover:not(:disabled) {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .boton-secundario:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .boton-detener {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 10px 18px;
    border-radius: 14px;
    background: #ef4444;
    color: #ffffff;
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
    box-shadow: 0 10px 20px -10px rgba(239, 68, 68, 0.55);
    transition: var(--transicion-vuesax);
  }

  .boton-detener:hover {
    background: #dc2626;
  }

  .nota-programado {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    max-width: 300px;
    margin: 0;
    padding: 8px 12px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
    color: #5c6b7a;
    font-size: 12px;
    font-weight: 600;
    line-height: 1.35;
  }

  .resumen-vacante {
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 16px 18px;
    border-radius: 18px;
    background: var(--color-fondo-soft);
  }

  .fila-cifras {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }

  .cifra {
    display: flex;
    flex-direction: column;
    min-width: 120px;
    padding: 8px 14px;
    border-radius: 14px;
    background: #ffffff;
  }

  .cifra-enlace {
    border: 0;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }

  .cifra-enlace:disabled {
    cursor: default;
  }

  .cifra-enlace:not(:disabled):hover {
    transform: translateY(-2px);
  }

  .cifra strong {
    font-size: 20px;
  }

  .cifra span {
    font-size: 10.5px;
    color: var(--color-texto-grey);
  }

  .cifra-ok strong {
    color: var(--color-primario);
  }

  .cifra-mal strong {
    color: #d14343;
  }

  .cifra-semillero strong {
    color: #2563eb;
  }

  .cifra-aviso strong {
    color: #c27a0a;
  }

  .franja-estado {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 14px 18px;
    border-radius: 18px;
    background: var(--color-fondo-soft);
  }

  .franja-estado.estado-en_curso {
    background: rgba(var(--vs-primary-raw), 0.08);
  }

  .franja-estado.estado-error {
    background: rgba(239, 68, 68, 0.07);
  }

  .fila-estado {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 12px;
    font-size: 13px;
  }

  .fila-estado .mensaje {
    color: var(--color-texto-grey);
    font-weight: 500;
    flex: 1;
    min-width: 200px;
  }

  .barra-progreso {
    height: 8px;
    border-radius: 999px;
    background: rgba(44, 62, 80, 0.08);
    overflow: hidden;
  }

  .relleno {
    height: 100%;
    border-radius: inherit;
    background: var(--color-primario);
    transition: width 0.4s ease;
  }

  .contadores {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .c-apto {
    color: var(--color-primario);
  }

  .c-no-apto {
    color: #d14343;
  }

  .c-semillero {
    color: #2563eb;
  }

  .c-pendiente {
    color: #c27a0a;
  }
</style>
