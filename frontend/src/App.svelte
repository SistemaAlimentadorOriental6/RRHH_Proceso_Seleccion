<script lang="ts">
  import { onMount, untrack } from "svelte";
  import {
    entrarPagina,
    salirPagina,
  } from "./compartido/animaciones/transicionPagina";
  import { Toaster } from "svelte-french-toast";
  import LayoutPanelPrincipal from "./compartido/layouts/LayoutPanelPrincipal.svelte";
  import EsqueletoPanelInicial from "./compartido/componentes/EsqueletoPanelInicial.svelte";
  import {
    RUTA_BASE_DESCARTADOS,
    RUTA_BASE_RECLUTAMIENTO_VACANTES,
    RUTA_BASE_VALIDACION_CANDIDATOS,
    RUTA_BASE_VALIDACION_PERSONAL,
  } from "./compartido/configuracion/navegacion.config";
  import { guardiaSesion } from "./compartido/estado/guardiaSesion.svelte";
  import { enrutadorPanel, RUTA_CARGA_DOCUMENTOS } from "./compartido/estado/enrutadorPanel.svelte";
  import VistaInicioSesion from "./dominios/autenticacion/vistas/VistaInicioSesion.svelte";
  import EsqueletoDetalleCandidato from "./dominios/candidatos/componentes/EsqueletoDetalleCandidato.svelte";
  import { etiquetaEstadoAnalisis } from "./dominios/candidatos/dominio/evaluacionEtapas";
  import { almacenCandidatosVacante } from "./dominios/candidatos/estado/almacenCandidatosVacante.svelte";
  import { almacenEjecucionAnalisis } from "./dominios/candidatos/estado/almacenEjecucionAnalisis.svelte";
  import { almacenVacantes } from "./dominios/candidatos/estado/almacenVacantes.svelte";
  import VistaCalendarioAsistencia from "./dominios/candidatos/vistas/VistaCalendarioAsistencia.svelte";
  import VistaDescartados from "./dominios/candidatos/vistas/VistaDescartados.svelte";
  import VistaResultadosCandidato from "./dominios/candidatos/vistas/VistaResultadosCandidato.svelte";
  import VistaVacantesEnVivo from "./dominios/candidatos/vistas/VistaVacantesEnVivo.svelte";
  import VistaValidacionCandidatosLogs from "./dominios/candidatos/vistas/VistaValidacionCandidatosLogs.svelte";
  import VistaCargaDocumentos from "./dominios/seleccion/vistas/VistaCargaDocumentos.svelte";
  import VistaValidacionDatosCandidato from "./dominios/candidatos/vistas/VistaValidacionDatosCandidato.svelte";
  import { almacenAgendaContratos } from "./dominios/configuracion/servicios/almacenAgenda.svelte";
  import VistaCalendarioCitaciones from "./dominios/configuracion/vistas/VistaCalendarioCitaciones.svelte";
  import VistaParametrosAceptacion from "./dominios/configuracion/vistas/VistaParametrosAceptacion.svelte";
  import VistaConsentimientoInformado from "./dominios/pruebas/vistas/VistaConsentimientoInformado.svelte";
  import VistaPruebaConocimiento from "./dominios/pruebas/vistas/VistaPruebaConocimiento.svelte";
  import VistaPruebaTecnicaConduccion from "./dominios/pruebas/vistas/VistaPruebaTecnicaConduccion.svelte";
  import VistaResultadosConsentimiento from "./dominios/pruebas/vistas/VistaResultadosConsentimiento.svelte";
  import VistaResultadosPruebaConocimiento from "./dominios/pruebas/vistas/VistaResultadosPruebaConocimiento.svelte";
  import {
    buscarCandidatoReclutamientoEnVacante,
    buscarVacanteReclutamientoPorSlug,
  } from "./dominios/reclutamiento/modelos/modelosReclutamiento";
  import VistaDetalleVacanteReclutamiento from "./dominios/reclutamiento/vistas/VistaDetalleVacanteReclutamiento.svelte";
  import VistaExpedienteCandidatoReclutamiento from "./dominios/reclutamiento/vistas/VistaExpedienteCandidatoReclutamiento.svelte";
  import VistaVacantesReclutamiento from "./dominios/reclutamiento/vistas/VistaVacantesReclutamiento.svelte";
  import VistaFormularioSeleccion from "./dominios/seleccion/vistas/VistaFormularioSeleccion.svelte";
  import VistaResultadosFormularioSeleccion from "./dominios/seleccion/vistas/VistaResultadosFormularioSeleccion.svelte";
  import VistaDetallePersonaValidacion from "./dominios/validacionPersonal/vistas/VistaDetallePersonaValidacion.svelte";
  import VistaValidacionPersonal from "./dominios/validacionPersonal/vistas/VistaValidacionPersonal.svelte";

  let totalEventosLog = $state<number>(0);
  let estadoMotor = $state<string>("Motor Orquestador Listo");

  const estadoRutaSegmentada = $derived(enrutadorPanel.estadoRutaSegmentada);

  const idVacanteRuta = $derived(
    estadoRutaSegmentada.modulo === "candidatos_validacion"
      ? guardiaSesion.esCandidato
        ? null
        : estadoRutaSegmentada.slugVacante
      : null,
  );

  const vacanteEnVivo = $derived(
    idVacanteRuta ? almacenVacantes.vacantePorId(idVacanteRuta) : undefined,
  );

  const candidatoEnVivo = $derived(
    idVacanteRuta && estadoRutaSegmentada.slugCandidato
      ? almacenCandidatosVacante.obtenerPorIdentificador(
          estadoRutaSegmentada.slugCandidato,
        )
      : undefined,
  );

  const cargandoDetalleRuta = $derived(
    almacenVacantes.estadoCarga === "inicial" ||
      almacenVacantes.estadoCarga === "cargando" ||
      (!candidatoEnVivo &&
        (almacenCandidatosVacante.estadoCargaDetalle === "inicial" ||
          almacenCandidatosVacante.estadoCargaDetalle === "cargando")),
  );

  // Solo dispara catálogo y cambios SSE cuando la sesión ya fue verificada y el rol tiene permiso de panel.
  $effect(() => {
    if (!guardiaSesion.puedeCargarDatosPanel) return;
    untrack(() => {
      void almacenVacantes.asegurarCargado();
      almacenEjecucionAnalisis.conectarCambios();
    });
  });

  $effect(() => {
    const ruta = enrutadorPanel.rutaNavegador;
    untrack(() => {
      guardiaSesion.redirigirSiRutaNoPermitida(ruta);
    });
  });

  // En carga directa o navegación a detalle/resultados de candidato, solicita su detalle y lista de apoyo.
  $effect(() => {
    if (
      !guardiaSesion.puedeCargarDatosPanel ||
      !enrutadorPanel.esRutaDetalleCandidato
    ) {
      return;
    }
    const alcance = idVacanteRuta;
    const segmento = estadoRutaSegmentada.slugCandidato;
    const vacantesListas = almacenVacantes.estadoCarga === "listo";
    if (!alcance || !segmento) return;

    untrack(() => {
      void almacenCandidatosVacante.cargarDetalle(alcance, segmento, {
        incluirCv: true,
      });

      if (
        vacantesListas &&
        almacenCandidatosVacante.alcanceId !== alcance
      ) {
        void almacenCandidatosVacante.cargarLista(alcance, {
          analisisActivo: almacenEjecucionAnalisis.activo,
        });
      }
    });
  });

  const vacanteReclutamientoActiva = $derived.by(() => {
    if (
      estadoRutaSegmentada.modulo === "reclutamiento" &&
      estadoRutaSegmentada.slugVacante
    ) {
      return (
        buscarVacanteReclutamientoPorSlug(estadoRutaSegmentada.slugVacante) ??
        null
      );
    }
    return null;
  });

  const expedienteCandidatoReclutamiento = $derived.by(() => {
    if (
      estadoRutaSegmentada.modulo === "reclutamiento" &&
      estadoRutaSegmentada.slugVacante &&
      estadoRutaSegmentada.slugCandidato
    ) {
      return buscarCandidatoReclutamientoEnVacante(
        estadoRutaSegmentada.slugVacante,
        estadoRutaSegmentada.slugCandidato,
      );
    }
    return null;
  });

  const contextoMigas = $derived({
    idVacante: vacanteEnVivo?.id ?? idVacanteRuta,
    tituloVacante: vacanteEnVivo?.titulo ?? null,
    nombreCandidato: candidatoEnVivo?.nombre ?? null,
    vacanteReclutamiento: vacanteReclutamientoActiva
      ? {
          titulo: vacanteReclutamientoActiva.titulo,
          slug: vacanteReclutamientoActiva.slug,
        }
      : null,
    nombreCandidatoReclutamiento:
      expedienteCandidatoReclutamiento?.candidato.nombreCompleto ?? null,
  });

  const migasDePanActivas = $derived(enrutadorPanel.migasDePan(contextoMigas));
  const seccionEncabezado = $derived(enrutadorPanel.seccionEncabezado());
  const tituloEncabezado = $derived(
    enrutadorPanel.tituloEncabezado(contextoMigas),
  );

  function reintentarCargaDetalle(): void {
    const alcance = idVacanteRuta;
    const segmento = estadoRutaSegmentada.slugCandidato;
    if (almacenVacantes.estadoCarga === "error") {
      void almacenVacantes.asegurarCargado();
    }
    if (alcance && segmento) {
      void almacenCandidatosVacante.cargarDetalle(alcance, segmento, {
        incluirCv: true,
        forzar: true,
      });
    }
  }

  onMount(() => {
    const limpiarEnrutador = enrutadorPanel.inicializar();
    const limpiarGuardia = guardiaSesion.inicializar();
    return () => {
      limpiarEnrutador();
      limpiarGuardia();
    };
  });
</script>

<Toaster
  position="top-right"
  toastOptions={{
    style:
      "border-radius: 16px; background: #ffffff; color: #2c3e50; font-family: Poppins, sans-serif; font-size: 13px; font-weight: 500; padding: 12px 16px; box-shadow: 0 25px 50px -12px rgba(0, 0, 0, 0.25), 0 15px 30px -5px rgba(0, 0, 0, 0.2);",
  }}
/>

{#if enrutadorPanel.rutaNavegador.startsWith(RUTA_CARGA_DOCUMENTOS)}
  <VistaCargaDocumentos />
{:else if enrutadorPanel.esRutaPublicaValidacion}
  <VistaValidacionDatosCandidato />
{:else if !guardiaSesion.sesionVerificada}
  <EsqueletoPanelInicial esDashboard={estadoRutaSegmentada.esDashboard} />
{:else if !estadoRutaSegmentada.esDashboard}
  <VistaInicioSesion
    alAutenticarExitosamente={(u) => guardiaSesion.manejarIngresoExitoso(u)}
  />
{:else}
  <LayoutPanelPrincipal
    rutaActiva={enrutadorPanel.rutaNavegador}
    seccionActiva={seccionEncabezado}
    tituloActivo={tituloEncabezado}
    migasDePan={migasDePanActivas}
    nombreUsuario={guardiaSesion.usuarioActivo?.nombreCompleto ?? ""}
    rolUsuario={guardiaSesion.usuarioActivo?.cargo ?? ""}
    soloPrueba={guardiaSesion.esCandidato}
    rolArea={guardiaSesion.rolArea}
    {estadoMotor}
    {totalEventosLog}
    alCambiarRuta={(item) => enrutadorPanel.seleccionarItemNavegacion(item)}
    alNavegarMiga={(ruta) => enrutadorPanel.navegarHacia(ruta)}
    alCerrarSesion={() => void guardiaSesion.manejarCierreSesion()}
  >
    {#key enrutadorPanel.claveVista}
      <div
        class="transicion-vista"
        in:entrarPagina={() => enrutadorPanel.direccionPagina}
        out:salirPagina={() => enrutadorPanel.direccionPagina}
      >
        {#if estadoRutaSegmentada.modulo === "reclutamiento"}
          {#if expedienteCandidatoReclutamiento}
            <VistaExpedienteCandidatoReclutamiento
              vacante={expedienteCandidatoReclutamiento.vacante}
              candidato={expedienteCandidatoReclutamiento.candidato}
              alVolverAVacante={() =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_RECLUTAMIENTO_VACANTES}/${expedienteCandidatoReclutamiento.vacante.slug}`,
                )}
              alCambiarCandidatoEnVacante={(slugCand) =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_RECLUTAMIENTO_VACANTES}/${expedienteCandidatoReclutamiento.vacante.slug}/${slugCand}`,
                )}
            />
          {:else if vacanteReclutamientoActiva}
            <VistaDetalleVacanteReclutamiento
              vacante={vacanteReclutamientoActiva}
              alVolverAVacantes={() =>
                enrutadorPanel.navegarHacia(RUTA_BASE_RECLUTAMIENTO_VACANTES)}
              alVerExpedienteCandidato={(slugCand) =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_RECLUTAMIENTO_VACANTES}/${vacanteReclutamientoActiva.slug}/${slugCand}`,
                )}
            />
          {:else}
            <VistaVacantesReclutamiento
              alEntrarAVacante={(slugVac) =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_RECLUTAMIENTO_VACANTES}/${slugVac}`,
                )}
              alEntrarACandidatoDirecto={(slugVac, slugCand) =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_RECLUTAMIENTO_VACANTES}/${slugVac}/${slugCand}`,
                )}
            />
          {/if}
        {:else if estadoRutaSegmentada.modulo === "parametros"}
          <VistaParametrosAceptacion />
        {:else if estadoRutaSegmentada.modulo === "parametros_citaciones"}
          <VistaCalendarioCitaciones />
        {:else if estadoRutaSegmentada.modulo === "firmar_contrato"}
          <VistaCalendarioCitaciones
            almacenAgenda={almacenAgendaContratos}
            titulo="Firmar contrato"
            nota="Toca un día hábil para habilitarlo y definir la hora de asistencia."
            conCupo={false}
          />
        {:else if estadoRutaSegmentada.modulo === "prueba_conocimiento"}
          <VistaPruebaConocimiento usuario={guardiaSesion.usuarioActivo} />
        {:else if estadoRutaSegmentada.modulo === "formulario_seleccion"}
          <VistaFormularioSeleccion usuario={guardiaSesion.usuarioActivo} />
        {:else if estadoRutaSegmentada.modulo === "resultados_formulario_seleccion"}
          <VistaResultadosFormularioSeleccion />
        {:else if estadoRutaSegmentada.modulo === "consentimiento_informado"}
          <VistaConsentimientoInformado usuario={guardiaSesion.usuarioActivo} />
        {:else if estadoRutaSegmentada.modulo === "resultados_consentimiento"}
          <VistaResultadosConsentimiento />
        {:else if estadoRutaSegmentada.modulo === "validacion_personal"}
          {#if estadoRutaSegmentada.slugVacante && estadoRutaSegmentada.slugCandidato}
            <VistaDetallePersonaValidacion
              fecha={estadoRutaSegmentada.slugVacante}
              postulacionId={estadoRutaSegmentada.slugCandidato}
              seccion={enrutadorPanel.seccionValidacionPersonal}
              rolArea={guardiaSesion.rolArea}
              alVolver={() =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_VALIDACION_PERSONAL}/${estadoRutaSegmentada.slugVacante}`,
                )}
              alCambiarSeccion={(slug) =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_VALIDACION_PERSONAL}/${estadoRutaSegmentada.slugVacante}/${estadoRutaSegmentada.slugCandidato}/${slug}`,
                )}
            />
          {:else}
            <VistaValidacionPersonal
              puedeSeleccionar={guardiaSesion.usuarioActivo?.rol === "rrhh"}
              fechaInicial={estadoRutaSegmentada.slugVacante}
              alAbrirPersona={(fecha, id) =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_VALIDACION_PERSONAL}/${fecha}/${id}`,
                )}
            />
          {/if}
        {:else if estadoRutaSegmentada.modulo === "resultados_prueba_conocimiento"}
          <VistaResultadosPruebaConocimiento />
        {:else if estadoRutaSegmentada.modulo === "prueba_tecnica_conduccion"}
          <VistaPruebaTecnicaConduccion />
        {:else if estadoRutaSegmentada.modulo === "calendario_asistencia" || estadoRutaSegmentada.modulo === "calendario_firma_contrato"}
          <VistaCalendarioAsistencia
            modo={estadoRutaSegmentada.modulo === "calendario_firma_contrato" ? "contrato" : "asistencia"}
            alAbrirFlujoCandidato={(idVac, slugCand) =>
              enrutadorPanel.navegarHacia(
                `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVac}/${slugCand}`,
              )}
          />
        {:else if estadoRutaSegmentada.modulo === "descartados" || estadoRutaSegmentada.modulo === "semillero" || estadoRutaSegmentada.modulo === "pendientes"}
          <VistaDescartados
            tipo={estadoRutaSegmentada.modulo}
            alAbrirFlujoCandidato={(idVac, slugCand) =>
              enrutadorPanel.navegarHacia(
                `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVac}/${slugCand}`,
              )}
            alAbrirResultadosCandidato={(idVac, slugCand) =>
              enrutadorPanel.navegarHacia(
                `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVac}/${slugCand}/resultados`,
              )}
            alIrAReclutamiento={() =>
              enrutadorPanel.navegarHacia(RUTA_BASE_VALIDACION_CANDIDATOS)}
          />
        {:else if enrutadorPanel.esRutaDetalleCandidato}
          {#if enrutadorPanel.esVistaResultados}
            <VistaResultadosCandidato
              candidato={candidatoEnVivo}
              cargando={cargandoDetalleRuta}
              error={almacenCandidatosVacante.errorDetalle ??
                almacenVacantes.error}
              alReintentar={reintentarCargaDetalle}
              alVolver={() =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVacanteRuta}`,
                )}
              alVerFlujo={() =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVacanteRuta}/${estadoRutaSegmentada.slugCandidato}`,
                )}
            />
          {:else if cargandoDetalleRuta}
            <EsqueletoDetalleCandidato cargando={true} />
          {:else if candidatoEnVivo}
            {@const vacanteIdReal =
              candidatoEnVivo.ofertaId ||
              vacanteEnVivo?.id ||
              idVacanteRuta ||
              ""}
            {@const vacanteRuta = vacanteEnVivo?.id ?? idVacanteRuta ?? ""}
            <VistaValidacionCandidatosLogs
              vacanteTitulo={vacanteEnVivo?.titulo ??
                (candidatoEnVivo.ofertaTitulo || "Vacante activa")}
              vacanteSlug={vacanteRuta}
              candidato={candidatoEnVivo}
              candidatosVacante={almacenCandidatosVacante.alcanceId ===
              idVacanteRuta
                ? almacenCandidatosVacante.candidatos
                : [candidatoEnVivo]}
              analisisActivo={almacenEjecucionAnalisis.activo}
              etiquetaEstado={etiquetaEstadoAnalisis(
                almacenEjecucionAnalisis.estado,
              )}
              alDetenerAnalisis={() =>
                void almacenEjecucionAnalisis.detener()}
              alReanalizar={() =>
                void almacenEjecucionAnalisis.reanalizarUno(
                  vacanteIdReal,
                  candidatoEnVivo.urlDetalle,
                )}
              alVolverAVacantes={() =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_VALIDACION_CANDIDATOS}/${vacanteRuta}`,
                )}
              alCambiarCandidatoEnVacante={(slugVac, slugCand) =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_VALIDACION_CANDIDATOS}/${slugVac}/${slugCand}`,
                )}
              alActualizarContadorLogs={(c) => (totalEventosLog = c)}
              alActualizarEstadoMotor={(e) => (estadoMotor = e)}
            />
          {:else}
            <EsqueletoDetalleCandidato
              cargando={false}
              error={almacenCandidatosVacante.errorDetalle ??
                almacenVacantes.error}
              slugCandidato={estadoRutaSegmentada.slugCandidato}
              alReintentar={reintentarCargaDetalle}
              alVolver={() =>
                enrutadorPanel.navegarHacia(
                  `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVacanteRuta ?? ""}`,
                )}
            />
          {/if}
        {:else}
          <VistaVacantesEnVivo
            idVacanteFiltrada={estadoRutaSegmentada.slugVacante}
            alSeleccionarVacante={(idVac) =>
              enrutadorPanel.navegarHacia(
                `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVac}`,
              )}
            alVerTodasLasVacantes={() =>
              enrutadorPanel.navegarHacia(RUTA_BASE_VALIDACION_CANDIDATOS)}
            alVerDescartados={() =>
              enrutadorPanel.navegarHacia(RUTA_BASE_DESCARTADOS)}
            alAbrirFlujoCandidato={(idVac, slugCand) =>
              enrutadorPanel.navegarHacia(
                `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVac}/${slugCand}`,
              )}
            alAbrirResultadosCandidato={(idVac, slugCand) =>
              enrutadorPanel.navegarHacia(
                `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idVac}/${slugCand}/resultados`,
              )}
          />
        {/if}
      </div>
    {/key}
  </LayoutPanelPrincipal>
{/if}

<style>
  :global(.contenido-vista) {
    display: grid !important;
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
  }

  .transicion-vista {
    grid-area: 1 / 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
  }
</style>
