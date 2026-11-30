<script lang="ts">
  import toast from "svelte-french-toast";
  import { tick, untrack } from "svelte";
  import type { CandidatoEnVivo } from "../contratos/modelosCandidatos";
  import type { DefinicionNodoValidacion } from "../contratos/modelosFlujo";
  import {
    construirNodosEnVivo,
    datosCandidatoDesdeVivo,
  } from "../dominio/constructorNodosFlujo";
  import { ETIQUETA_VEREDICTO, veredictoDe } from "../dominio/evaluacionEtapas";
  import {
    claveRutaCandidato,
    normalizarCedula,
  } from "../dominio/identidadCandidato";
  import { almacenEjecucionAnalisis } from "../estado/almacenEjecucionAnalisis.svelte";
  import {
    servicioFlujoEnVivo,
    type ServicioFlujoEnVivo,
  } from "../estado/servicioFlujoEnVivo.svelte";
  import { urlCaptura } from "../infraestructura/clienteDescargasHttp";
  import BarraControlesFlujo, {
    type OpcionCandidatoFlujo,
  } from "../componentes/BarraControlesFlujo.svelte";
  import LienzoFlujoN8n, {
    type DictamenPipeline,
  } from "../componentes/LienzoFlujoN8n.svelte";
  import ModalDetalleNodoValidacion from "../componentes/ModalDetalleNodoValidacion.svelte";
  import ModalFotoCandidato from "../componentes/ModalFotoCandidato.svelte";

  interface ContextoEnVivoFlujo {
    candidato: CandidatoEnVivo;
    analisisActivo: boolean;
    etiquetaEstado: string;
    alDetenerAnalisis: () => void;
    alReanalizar: () => void;
  }

  interface Propiedades {
    candidato?: CandidatoEnVivo;
    vacanteTitulo?: string;
    vacanteSlug?: string;
    candidatosVacante?: CandidatoEnVivo[];
    analisisActivo?: boolean;
    etiquetaEstado?: string;
    alDetenerAnalisis?: () => void;
    alReanalizar?: () => void;
    alVolverAVacantes?: () => void;
    alCambiarCandidatoEnVacante?: (
      slugVacante: string,
      slugCandidato: string,
    ) => void;
    alActualizarContadorLogs?: (cantidad: number) => void;
    alActualizarEstadoMotor?: (estado: string) => void;
    /** Estructura opcional agrupada para compatibilidad con invocadores existentes. */
    enVivo?: ContextoEnVivoFlujo;
    servicioFlujo?: ServicioFlujoEnVivo;
  }

  let {
    candidato: candidatoProp,
    vacanteTitulo = "Vacante activa",
    vacanteSlug = "",
    candidatosVacante = [],
    analisisActivo: analisisActivoProp = false,
    etiquetaEstado: etiquetaEstadoProp = "Sin análisis en esta sesión",
    alDetenerAnalisis: alDetenerProp,
    alReanalizar: alReanalizarProp,
    alVolverAVacantes,
    alCambiarCandidatoEnVacante,
    alActualizarContadorLogs,
    alActualizarEstadoMotor,
    enVivo,
    servicioFlujo = servicioFlujoEnVivo,
  }: Propiedades = $props();

  const candidatoReal = $derived(enVivo?.candidato ?? candidatoProp!);
  const analisisActivo = $derived(enVivo?.analisisActivo ?? analisisActivoProp);
  const etiquetaEstado = $derived(enVivo?.etiquetaEstado ?? etiquetaEstadoProp);
  const detenerAnalisis = () =>
    (enVivo?.alDetenerAnalisis ?? alDetenerProp)?.();
  const reanalizarCandidato = () => (enVivo?.alReanalizar ?? alReanalizarProp)?.();

  const postulacionId = $derived(
    candidatoReal.postulacionId ??
      candidatoReal.resultado?.postulacion_id ??
      null,
  );

  const requiereSolicitud = $derived(
    Boolean(candidatoReal.resultado?.estado_proceso) ||
      normalizarCedula(candidatoReal.cedula).length < 6,
  );

  // Al cambiar de candidato (o cuando llega un aviso SSE), recarga solicitud/citación limpiando estado residual.
  $effect(() => {
    void candidatoReal.identidadEstable;
    const id = postulacionId;
    const consultarSolicitud = requiereSolicitud;
    void almacenEjecucionAnalisis.versionCambios;
    untrack(() => {
      void servicioFlujo.cargarParaCandidato(id, { consultarSolicitud });
    });
  });

  // Evita exponer el contacto/citación del candidato previo durante el primer render de transición.
  const correspondePostulacionActiva = $derived(
    postulacionId !== null && servicioFlujo.postulacionActivaId === postulacionId,
  );

  const contactoActivo = $derived(
    correspondePostulacionActiva ? servicioFlujo.contactoDetectado : undefined,
  );
  const citacionActiva = $derived(
    correspondePostulacionActiva ? servicioFlujo.citacionDetectada : undefined,
  );
  const citacionLista = $derived(
    correspondePostulacionActiva ? servicioFlujo.citacionLista : null,
  );

  const nodosBaseEnVivo = $derived(
    construirNodosEnVivo(candidatoReal, {
      contacto: contactoActivo,
      citacion: citacionActiva,
      resolverUrlCaptura: urlCaptura,
    }),
  );

  const datosCandidato = $derived(
    datosCandidatoDesdeVivo(candidatoReal, {
      contacto: contactoActivo,
      resolverUrlCaptura: urlCaptura,
    }),
  );

  const opcionesSelector = $derived.by((): OpcionCandidatoFlujo[] => {
    const lista =
      candidatosVacante.length > 0 ? candidatosVacante : [candidatoReal];
    return lista.map((c) => ({
      slug: claveRutaCandidato(c),
      nombre: c.nombre,
      etiquetaDictamen: ETIQUETA_VEREDICTO[veredictoDe(c)],
    }));
  });

  let nodos = $state<DefinicionNodoValidacion[]>([]);
  let idNodoSeleccionado = $state<string>("perfil");
  let idNodoActivoEjecucion = $state<string | null>(null);
  let ejecucionEnCurso = $state(false);
  let seguimientoCamaraActivo = $state<boolean>(true);
  let dictamenPipeline = $state<DictamenPipeline>("en_espera");

  let cabeceraRef = $state<HTMLElement | null>(null);
  let lienzoRef = $state<ReturnType<typeof LienzoFlujoN8n> | null>(null);

  let identidadPrevia: string | null = null;
  let nodoEnfocadoPrevio: string | null = null;

  $effect(() => {
    const vivos = nodosBaseEnVivo;
    const actual = candidatoReal;

    untrack(() => {
      const cambioPersona = actual.identidadEstable !== identidadPrevia;
      const posiciones = new Map(
        nodos.map((n) => [n.id, { x: n.posicionX, y: n.posicionY }]),
      );
      nodos = vivos.map((n) => {
        const pos = cambioPersona ? undefined : posiciones.get(n.id);
        return pos ? { ...n, posicionX: pos.x, posicionY: pos.y } : n;
      });

      const activo = vivos.find(
        (n) => n.estado === "ejecutando" || n.estado === "reintentando",
      );
      idNodoActivoEjecucion = activo?.id ?? null;
      ejecucionEnCurso = actual.fase === "analizando";
      dictamenPipeline =
        actual.fase === "analizando"
          ? "ejecutando"
          : actual.fase === "en_cola" || actual.resultado?.omision
            ? "en_espera"
            : actual.resultado?.es_apto
              ? "apto_aprobado"
              : "detenido_critico";

      if (cambioPersona) {
        identidadPrevia = actual.identidadEstable;
        nodoEnfocadoPrevio = null;
        idNodoSeleccionado = (
          vivos.find((n) => n.estado === "detenido_error") ?? vivos[0]
        ).id;
        void tick().then(() => lienzoRef?.encuadrarTodoElFlujo());
      } else if (activo && activo.id !== nodoEnfocadoPrevio) {
        nodoEnfocadoPrevio = activo.id;
        idNodoSeleccionado = activo.id;
        if (seguimientoCamaraActivo) {
          const nodoPosicionado = nodos.find((n) => n.id === activo.id);
          if (nodoPosicionado) {
            lienzoRef?.enfocarNodoEnCamara(nodoPosicionado);
          }
        }
      }

      alActualizarContadorLogs?.(actual.registro.length);
    });
  });

  $effect(() => {
    const c = candidatoReal;
    alActualizarEstadoMotor?.(
      analisisActivo ? `Analizando en vivo — ${c.nombre}` : etiquetaEstado,
    );
  });

  const citacionPuedeEnviarse = $derived(
    citacionActiva?.estado === "sin_citacion" &&
      nodosBaseEnVivo.find((n) => n.id === "ia")?.estado === "completado",
  );

  async function manejarEnvioCitacion(): Promise<void> {
    if (!postulacionId || !citacionPuedeEnviarse || servicioFlujo.enviandoCitacion) return;
    const enviada = await servicioFlujo.enviarCitacion(postulacionId);
    if (enviada?.estado === "invitada") {
      toast.success("Invitación enviada por WhatsApp");
    } else if (servicioFlujo.errorCitacion) {
      toast.error(servicioFlujo.errorCitacion);
    }
  }

  function obtenerAccionNodo(nodo: DefinicionNodoValidacion) {
    if (nodo.id !== "citacion-whatsapp" || !citacionPuedeEnviarse) {
      return undefined;
    }
    return {
      etiqueta: servicioFlujo.enviandoCitacion
        ? "Enviando…"
        : "Enviar WhatsApp",
      deshabilitada: servicioFlujo.enviandoCitacion,
      alPulsar: () => void manejarEnvioCitacion(),
    };
  }

  const nodosFlujo = $derived(nodos.filter((n) => !n.esRama));
  const totalCompletados = $derived(
    nodosFlujo.filter((n) => n.estado === "completado").length,
  );
  const totalReintentosActivos = $derived(
    nodos.reduce(
      (acum, n) => acum + (n.intentoActual > 1 ? n.intentoActual - 1 : 0),
      0,
    ),
  );
  const porcentajeProgreso = $derived(
    nodosFlujo.length > 0
      ? Math.round((totalCompletados / nodosFlujo.length) * 100)
      : 0,
  );

  let modalDetalleAbierto = $state<boolean>(false);
  let idNodoEnModal = $state<string>("perfil");
  let pestanaModalInicial = $state<"datos" | "evidencia" | "json">("datos");
  let modalFotoCandidatoAbierto = $state<boolean>(false);

  const nodoParaModal = $derived(
    nodos.find((n) => n.id === idNodoEnModal) ?? nodos[0] ?? null,
  );

  function abrirModalDetalleNodo(
    nodo: DefinicionNodoValidacion,
    pestana: "datos" | "evidencia",
  ): void {
    idNodoSeleccionado = nodo.id;
    idNodoEnModal = nodo.id;
    pestanaModalInicial = pestana;
    modalDetalleAbierto = true;
  }

  function moverNodo(idNodo: string, x: number, y: number): void {
    nodos = nodos.map((n) =>
      n.id === idNodo ? { ...n, posicionX: x, posicionY: y } : n,
    );
  }

  function autoOrganizarGrafo(): void {
    const mapaBase = new Map(
      nodosBaseEnVivo.map((b) => [b.id, { x: b.posicionX, y: b.posicionY }]),
    );
    nodos = nodos.map((n) => {
      const pos = mapaBase.get(n.id);
      return pos ? { ...n, posicionX: pos.x, posicionY: pos.y } : n;
    });
    lienzoRef?.encuadrarTodoElFlujo();
    toast.success("Nodos organizados suavemente.");
  }
</script>

<div class="estudio-flujo-vuesax">
  <LienzoFlujoN8n
    bind:this={lienzoRef}
    {nodos}
    candidato={datosCandidato}
    {idNodoSeleccionado}
    {idNodoActivoEjecucion}
    {ejecucionEnCurso}
    {seguimientoCamaraActivo}
    {dictamenPipeline}
    {totalCompletados}
    totalNodosFlujo={nodosFlujo.length}
    {postulacionId}
    nombreCandidatoCitacion={candidatoReal.nombre}
    {citacionLista}
    alturaCabecera={cabeceraRef?.offsetHeight ?? 60}
    {obtenerAccionNodo}
    alSeleccionarNodo={(n) => (idNodoSeleccionado = n.id)}
    alMoverNodo={moverNodo}
    alOrganizarNodos={autoOrganizarGrafo}
    alAbrirDetalleNodo={abrirModalDetalleNodo}
    alAbrirFotoCandidato={() => (modalFotoCandidatoAbierto = true)}
  >
    {#snippet barraSuperior()}
      <BarraControlesFlujo
        bind:cabeceraEl={cabeceraRef}
        {vacanteTitulo}
        candidato={datosCandidato}
        slugSeleccionado={claveRutaCandidato(candidatoReal)}
        opcionesCandidatos={opcionesSelector}
        {totalCompletados}
        totalNodos={nodosFlujo.length}
        {totalReintentosActivos}
        {porcentajeProgreso}
        esDetenidoCritico={dictamenPipeline === "detenido_critico"}
        {seguimientoCamaraActivo}
        {analisisActivo}
        puedeReanalizar={Boolean(candidatoReal.urlDetalle) && !candidatoReal.resultado?.omision}
        {alVolverAVacantes}
        alAbrirFotoCandidato={() => (modalFotoCandidatoAbierto = true)}
        alCambiarCandidato={(nuevoSlug) =>
          alCambiarCandidatoEnVacante?.(
            vacanteSlug || candidatoReal.ofertaId,
            nuevoSlug,
          )}
        alAlternarSeguimiento={() =>
          (seguimientoCamaraActivo = !seguimientoCamaraActivo)}
        alDetenerAnalisis={detenerAnalisis}
        alReanalizar={reanalizarCandidato}
      />
    {/snippet}
  </LienzoFlujoN8n>

  <ModalDetalleNodoValidacion
    abierto={modalDetalleAbierto}
    nodo={nodoParaModal}
    candidato={datosCandidato}
    vacante={vacanteTitulo || candidatoReal.ofertaTitulo}
    pestanaInicial={pestanaModalInicial}
    alCerrar={() => (modalDetalleAbierto = false)}
    alAbrirFotoCandidato={() => {
      modalDetalleAbierto = false;
      modalFotoCandidatoAbierto = true;
    }}
  />

  <ModalFotoCandidato
    abierto={modalFotoCandidatoAbierto}
    candidato={datosCandidato}
    vacante={vacanteTitulo || candidatoReal.ofertaTitulo}
    {totalCompletados}
    totalNodos={nodosFlujo.length}
    alCerrar={() => (modalFotoCandidatoAbierto = false)}
  />
</div>

<style>
  .estudio-flujo-vuesax {
    flex: 1;
    width: 100%;
    height: 100%;
    min-height: calc(100vh - 76px);
    display: flex;
    position: relative;
    overflow: hidden;
    background-color: var(--color-fondo-soft);
  }
</style>
