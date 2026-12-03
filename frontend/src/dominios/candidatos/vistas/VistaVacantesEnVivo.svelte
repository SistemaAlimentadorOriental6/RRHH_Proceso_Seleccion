<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { fade, fly } from "svelte/transition";
  import { cubicOut } from "svelte/easing";
  import { SvelteSet } from "svelte/reactivity";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Alert02Icon, ReloadIcon } from "@hugeicons/core-free-icons";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import type {
    CandidatoEnVivo,
    ElementoCatalogoVista,
    FiltroVisto,
    FiltroComunicado,
    OrdenCandidatos,
  } from "../contratos/modelosCandidatos";
  import {
    filtrarYOrdenarCandidatos,
    veredictoDe,
  } from "../dominio/evaluacionEtapas";
  import { describirHorarioProgramado } from "../dominio/formatoVentanasComputrabajo";
  import { claveRutaCandidato } from "../dominio/identidadCandidato";
  import { almacenCandidatosVacante } from "../estado/almacenCandidatosVacante.svelte";
  import { almacenEjecucionAnalisis } from "../estado/almacenEjecucionAnalisis.svelte";
  import { almacenVacantes } from "../estado/almacenVacantes.svelte";
  import {
    destinoDescartados,
    destinoMenu,
    estaDespachado,
    llevarTarjeta,
    marcarDespachado,
  } from "../servicios/descarteAnimado.svelte";
  import CarrilColaAnalisis from "../componentes/CarrilColaAnalisis.svelte";
  import EncabezadoVacantesVivo from "../componentes/EncabezadoVacantesVivo.svelte";
  import PanelCargaHojasVida from "../componentes/PanelCargaHojasVida.svelte";
  import EstadoCuentasPortal from "../componentes/EstadoCuentasPortal.svelte";
  import { ID_GRUPO_OPERADOR_CONDUCTOR } from "../dominio/calculoKpis";
  import TarjetaCandidatoBase from "../componentes/TarjetaCandidatoBase.svelte";
  import TarjetaResumenVacante from "../componentes/TarjetaResumenVacante.svelte";

  interface Propiedades {
    /** Id o slug de la vacante/grupo seleccionado en la URL; null muestra el catálogo completo. */
    idVacanteFiltrada?: string | null;
    alSeleccionarVacante: (idVacante: string) => void;
    alVerTodasLasVacantes: () => void;
    alVerDescartados?: () => void;
    alAbrirFlujoCandidato: (idVacante: string, slugCandidato: string) => void;
    alAbrirResultadosCandidato: (
      idVacante: string,
      slugCandidato: string,
    ) => void;
  }

  let {
    idVacanteFiltrada = null,
    alSeleccionarVacante,
    alVerTodasLasVacantes,
    alVerDescartados,
    alAbrirFlujoCandidato,
    alAbrirResultadosCandidato,
  }: Propiedades = $props();

  let textoBusqueda = $state("");
  /** Escapa un valor para usarlo dentro de un selector de atributo (jsdom no implementa CSS.escape). */
  function escaparSelector(valor: string): string {
    return typeof CSS !== "undefined" && typeof CSS.escape === "function"
      ? CSS.escape(valor)
      : valor.replace(/([\\"])/g, "\\$1");
  }

  let orden = $state<OrdenCandidatos>("ultimo_analisis");
  let comunicado = $state<FiltroComunicado>("todos");
  const visto: FiltroVisto = "todos"; // se cargan todos y la vista los separa en «No leídos» y «Vistos»

  const LIMITE_ANALISIS = 0;
  const REPOSO_TARJETA_MS = 3000;
  const MAX_ANTIGUEDAD_LLEVAR_MS = 20_000;
  const ESPERA_ANTES_DE_LLEVAR_MS = 1500;
  const TANDA_RESULTADOS = 60;
  const MAX_TARJETAS_ANIMADAS = 40;

  const vacanteActiva = $derived(
    idVacanteFiltrada
      ? almacenVacantes.vacantePorId(idVacanteFiltrada)
      : undefined,
  );

  const vacantesVisibles = $derived.by((): ElementoCatalogoVista[] => {
    const base = idVacanteFiltrada
      ? vacanteActiva
        ? [vacanteActiva]
        : []
      : almacenVacantes.vacantes;
    const termino = textoBusqueda.trim().toLowerCase();
    if (!termino || idVacanteFiltrada) return base;
    return base.filter(
      (v) =>
        v.titulo.toLowerCase().includes(termino) ||
        v.id.toLowerCase().includes(termino) ||
        v.slug.toLowerCase().includes(termino),
    );
  });

  function correspondeVacanteAJob(vacante: ElementoCatalogoVista): boolean {
    const activa = almacenEjecucionAnalisis.ofertaActivaId;
    if (!activa) return false;
    const buscado = activa.toLowerCase();
    return (
      vacante.id.toLowerCase() === buscado ||
      vacante.slug.toLowerCase() === buscado ||
      vacante.idsMiembros.some((m) => m.toLowerCase() === buscado)
    );
  }

  const analisisActivoEnAlcanceActual = $derived(
    Boolean(
      vacanteActiva &&
        correspondeVacanteAJob(vacanteActiva) &&
        almacenEjecucionAnalisis.activo,
    ),
  );

  // Asegura catálogo inicial si aún no se solicitó.
  $effect(() => {
    if (almacenVacantes.estadoCarga === "inicial") {
      untrack(() => {
        void almacenVacantes.asegurarCargado();
      });
    }
  });

  // Carga la lista de candidatos al entrar o cambiar de vacante/grupo.
  $effect(() => {
    const alcance = idVacanteFiltrada;
    if (!alcance) return;
    untrack(() => {
      if (
        almacenCandidatosVacante.alcanceId === alcance &&
        almacenCandidatosVacante.estadoCarga !== "inicial"
      ) {
        return;
      }
      if (
        !almacenCandidatosVacante.alcanceId &&
        almacenCandidatosVacante.estadoCarga === "cargando"
      ) {
        return;
      }
      void almacenCandidatosVacante.cargarLista(alcance, {
        orden,
        visto,
        comunicado,
        analisisActivo: analisisActivoEnAlcanceActual,
      });
    });
  });

  function cambiarComunicado(nuevo: FiltroComunicado): void {
    comunicado = nuevo;
    if (idVacanteFiltrada) {
      void almacenCandidatosVacante.cargarLista(idVacanteFiltrada, {
        orden,
        visto,
        comunicado: nuevo,
        analisisActivo: analisisActivoEnAlcanceActual,
      });
    }
  }

  function alternarVisto(candidato: CandidatoEnVivo, valor: boolean): void {
    const persona = candidato.resultado?.persona_id;
    if (persona) void almacenCandidatosVacante.marcarVisto(persona, valor).catch(() => {});
  }

  function cambiarOrdenCandidatos(nuevoOrden: OrdenCandidatos): void {
    orden = nuevoOrden;
    almacenCandidatosVacante.orden = nuevoOrden;
    if (idVacanteFiltrada) {
      void almacenCandidatosVacante.cargarLista(idVacanteFiltrada, {
        orden: nuevoOrden,
        visto,
        comunicado,
        analisisActivo: analisisActivoEnAlcanceActual,
      });
    }
  }

  function recargarCandidatosVacante(): void {
    if (!idVacanteFiltrada) return;
    void almacenCandidatosVacante.cargarLista(idVacanteFiltrada, {
      orden,
      analisisActivo: analisisActivoEnAlcanceActual,
    });
  }

  let reloj = $state(Date.now());
  $effect(() => {
    const intervalo = setInterval(() => (reloj = Date.now()), 60_000);
    return () => clearInterval(intervalo);
  });
  function enReposo(c: CandidatoEnVivo): boolean {
    return c.terminadoEn !== null && reloj - c.terminadoEn < REPOSO_TARJETA_MS;
  }

  $effect(() => {
    const restantes = almacenCandidatosVacante.candidatos
      .filter(
        (c) =>
          c.terminadoEn !== null && reloj - c.terminadoEn < REPOSO_TARJETA_MS,
      )
      .map((c) => REPOSO_TARJETA_MS - (reloj - (c.terminadoEn as number)));
    if (restantes.length === 0) return;
    const t = setTimeout(
      () => (reloj = Date.now()),
      Math.min(...restantes) + 20,
    );
    return () => clearTimeout(t);
  });

  const enCamino = new SvelteSet<string>();
  const programados = new Set<string>();
  const temporizadores = new Map<string, ReturnType<typeof setTimeout>>();
  function programarTraslado(clave: string, espera: number) {
    temporizadores.set(clave, setTimeout(() => {
      temporizadores.delete(clave);
      llevar(clave);
    }, espera));
  }
  onDestroy(() => {
    for (const t of temporizadores.values()) clearTimeout(t);
  });

  const esperaTurno = (c: CandidatoEnVivo) =>
    c.terminadoEn !== null && c.fase === "completo" && !estaDespachado(c);

  const deReanalisis = (c: CandidatoEnVivo) =>
    almacenEjecucionAnalisis.reanalisis.has(
      c.postulacionId ?? c.resultado?.postulacion_id ?? "",
    );

  function llevar(identidad: string): void {
    const c = almacenCandidatosVacante.candidatos.find(
      (x) => x.identidadEstable === identidad,
    );
    if (!c || estaDespachado(c)) {
      programados.delete(identidad);
      return;
    }
    const tarjeta = document.querySelector<HTMLElement>(
      `.fila-cola [data-identidad="${escaparSelector(identidad)}"]`,
    );
    if (!tarjeta) {
      marcarDespachado(c);
      programados.delete(identidad);
      return;
    }
    const veredicto = veredictoDe(c);
    const saleDeVista =
      veredicto === "no_apto" ||
      veredicto === "semillero" ||
      veredicto === "pendiente";

    const resultado = llevarTarjeta(
      tarjeta,
      veredicto === "no_apto"
        ? "descartar"
        : veredicto === "semillero"
          ? "semillero"
          : veredicto === "pendiente"
            ? "pendiente"
            : "analizar",
      veredicto === "no_apto"
        ? destinoDescartados
        : veredicto === "semillero"
          ? () => destinoMenu("semillero")
          : veredicto === "pendiente"
            ? () => destinoMenu("pendientes")
            : () =>
                document.querySelector<HTMLElement>(
                  `.grilla-candidatos [data-identidad="${escaparSelector(identidad)}"]`,
                ),
      () => enCamino.delete(identidad),
    );

    if (resultado === "ocupado") {
      programarTraslado(identidad, 500);
      return;
    }
    if (resultado === "iniciado" && !saleDeVista) {
      enCamino.add(identidad);
    }
    marcarDespachado(c);
    programados.delete(identidad);
  }

  $effect(() => {
    for (const c of almacenCandidatosVacante.candidatos) {
      const clave = c.identidadEstable;
      if (deReanalisis(c)) {
        marcarDespachado(c);
        continue;
      }
      if (!esperaTurno(c) || programados.has(clave)) continue;
      if (Date.now() - (c.terminadoEn as number) > MAX_ANTIGUEDAD_LLEVAR_MS) {
        marcarDespachado(c);
        continue;
      }
      programados.add(clave);
      const espera = Math.max(
        0,
        (c.terminadoEn as number) + ESPERA_ANTES_DE_LLEVAR_MS - Date.now(),
      );
      programarTraslado(clave, espera);
    }
  });

  const sigueEnReclutamiento = (c: CandidatoEnVivo) => {
    if (deReanalisis(c)) return false;
    const veredicto = veredictoDe(c);
    return (
      (veredicto !== "no_apto" &&
        veredicto !== "semillero" &&
        veredicto !== "pendiente") ||
      esperaTurno(c)
    );
  };

  const candidatosVisibles = $derived.by((): CandidatoEnVivo[] => {
    if (!idVacanteFiltrada) return [];
    return filtrarYOrdenarCandidatos(almacenCandidatosVacante.candidatos, {
      busqueda: textoBusqueda,
      orden,
      predicado: sigueEnReclutamiento,
    });
  });

  const enCola = (c: CandidatoEnVivo) =>
    c.fase !== "completo" || esperaTurno(c);
  const claveCola = (c: CandidatoEnVivo) =>
    esperaTurno(c) ? -1 : c.fase === "analizando" ? 0 : 1;

  const candidatosCola = $derived(
    candidatosVisibles
      .filter(enCola)
      .sort((a, b) => claveCola(a) - claveCola(b) || a.indice - b.indice),
  );
  const candidatosResultados = $derived(
    candidatosVisibles.filter((c) => !enCola(c)),
  );
  const esVisto = (c: CandidatoEnVivo) => Boolean(c.resultado?.visto);

  let limiteResultados = $state(TANDA_RESULTADOS);
  $effect(() => {
    void idVacanteFiltrada;
    void textoBusqueda;
    void orden;
    limiteResultados = TANDA_RESULTADOS;
  });

  const resultadosVisibles = $derived(
    candidatosResultados.slice(0, limiteResultados),
  );

  const animarReacomodo = $derived(
    candidatosCola.length + resultadosVisibles.length <= MAX_TARJETAS_ANIMADAS,
  );

  const idConAvatar = $derived(
    (
      vacantesVisibles.find((v) => correspondeVacanteAJob(v)) ??
      vacantesVisibles[0]
    )?.id ?? null,
  );

  function iniciarAnalisis(
    vacante: ElementoCatalogoVista,
    forzar: boolean,
  ): void {
    if (idVacanteFiltrada !== vacante.id) {
      alSeleccionarVacante(vacante.id);
    }
    void almacenEjecucionAnalisis.iniciarEnAlcance(vacante.id, {
      limite: LIMITE_ANALISIS,
      forzar,
    });
  }

  const horarioProgramado = $derived(
    describirHorarioProgramado(
      almacenVacantes.horarios,
      almacenVacantes.diasHabiles,
    ),
  );

  const cargandoCatalogoInicial = $derived(
    almacenVacantes.estadoCarga === "inicial" ||
      (almacenVacantes.estadoCarga === "cargando" &&
        almacenVacantes.vacantes.length === 0),
  );

  const cargandoCandidatosInicial = $derived(
    Boolean(idVacanteFiltrada) &&
      (almacenCandidatosVacante.estadoCarga === "inicial" ||
        almacenCandidatosVacante.estadoCarga === "cargando") &&
      almacenCandidatosVacante.candidatos.length === 0,
  );

  const kpisEncabezado = $derived(
    idVacanteFiltrada
      ? (almacenCandidatosVacante.kpisAlcance ?? vacanteActiva?.resumen ?? null)
      : null,
  );
</script>

<div class="contenedor-vacantes">
  <EncabezadoVacantesVivo
    titulo={vacanteActiva
      ? vacanteActiva.titulo
      : "Vacantes activas y candidatos"}
    conexion={almacenEjecucionAnalisis.conexion}
    ultimaSincronizacionEn={almacenVacantes.ultimaSincronizacionEn}
    proximaVentanaEn={almacenVacantes.proximaVentanaEn}
    enVentana={almacenVacantes.enVentana}
    ventanaActual={almacenVacantes.ventanaActual}
    horarios={almacenVacantes.horarios}
    diasHabiles={almacenVacantes.diasHabiles}
    sincronizando={almacenVacantes.sincronizando}
    cargandoCatalogo={almacenVacantes.cargando}
    totalVacantes={almacenVacantes.vacantes.length}
    totalesGlobales={almacenVacantes.totalesGlobales}
    kpisAlcance={kpisEncabezado}
    {idVacanteFiltrada}
    bind:textoBusqueda
    bind:orden
    {comunicado}
    alCambiarComunicado={cambiarComunicado}
    alActualizarCatalogo={() => void almacenVacantes.recargar(false)}
    {alVerTodasLasVacantes}
    alCambiarOrden={cambiarOrdenCandidatos}
  >
    {#snippet acciones()}
      {#if idVacanteFiltrada === ID_GRUPO_OPERADOR_CONDUCTOR}
        <PanelCargaHojasVida alCargar={() => void almacenVacantes.recargar(false)} />
      {/if}
    {/snippet}
  </EncabezadoVacantesVivo>

  {#if almacenVacantes.error}
    <div class="caja-aviso caja-error" role="alert">
      <HugeiconsIcon icon={Alert02Icon} size={18} strokeWidth={2} />
      <div>
        <strong>No se pudieron cargar las vacantes</strong>
        <p>{almacenVacantes.error}</p>
      </div>
      <button
        type="button"
        class="boton-secundario"
        onclick={() => void almacenVacantes.recargar(false)}
      >
        <HugeiconsIcon icon={ReloadIcon} size={14} strokeWidth={2} />
        <span>Reintentar</span>
      </button>
    </div>
  {:else if almacenVacantes.aviso}
    <div class="caja-aviso" role="status">
      <HugeiconsIcon icon={Alert02Icon} size={18} strokeWidth={2} />
      <p>{almacenVacantes.aviso}</p>
    </div>
  {/if}

  <EstadoCuentasPortal
    version={almacenEjecucionAnalisis.versionCuentas}
    analisisActivo={almacenEjecucionAnalisis.activo}
    analisisCompletado={almacenEjecucionAnalisis.estado === "completado"}
    alReanudar={() =>
      void almacenEjecucionAnalisis.iniciarEnAlcance(ID_GRUPO_OPERADOR_CONDUCTOR, {
        limite: LIMITE_ANALISIS,
        forzar: false,
      })}
  />

  {#if cargandoCatalogoInicial}
    <div
      class="lista-vacantes"
      aria-busy="true"
      aria-label="Leyendo las vacantes guardadas"
    >
      {#each Array(idVacanteFiltrada ? 1 : 3) as _, i (i)}
        <article class="tarjeta-vacante-esqueleto">
          <div class="esq-fila">
            <Esqueleto ancho="56px" alto="56px" radio="18px" />
            <div class="esq-columna">
              <Esqueleto ancho="45%" alto="14px" />
              <Esqueleto ancho="30%" />
            </div>
            <Esqueleto ancho="90px" alto="34px" radio="14px" />
          </div>
        </article>
      {/each}
    </div>
  {:else if idVacanteFiltrada && !vacanteActiva && almacenVacantes.estadoCarga === "listo"}
    <div class="estado-vacio">
      <p>
        La vacante <strong>{idVacanteFiltrada}</strong> no está entre las ofertas
        activas de Computrabajo.
      </p>
      <button
        type="button"
        class="boton-secundario"
        onclick={alVerTodasLasVacantes}
      >
        Ver todas las vacantes
      </button>
    </div>
  {:else if vacantesVisibles.length === 0 && !almacenVacantes.error && almacenVacantes.estadoCarga === "listo"}
    <div class="estado-vacio">
      <p>
        {textoBusqueda
          ? "Ninguna vacante coincide con la búsqueda."
          : "No hay vacantes activas."}
      </p>
    </div>
  {:else}
    <div class="lista-vacantes">
      {#each vacantesVisibles as vacante (vacante.id)}
        {@const esJobDeEsta = correspondeVacanteAJob(vacante)}
        {@const idsDescarga =
          vacante.idsMiembros.length > 0 ? vacante.idsMiembros : [vacante.id]}
        <TarjetaResumenVacante
          {vacante}
          esVistaDetalleVacante={Boolean(idVacanteFiltrada)}
          mostrarAvatar={vacante.id === idConAvatar}
          sincronizando={almacenVacantes.sincronizando}
          permiteManual={almacenVacantes.permiteManual}
          {horarioProgramado}
          revisando={almacenEjecucionAnalisis.revisando}
          analisisEnEstaVacante={esJobDeEsta}
          analisisActivo={almacenEjecucionAnalisis.activo}
          estadoAnalisis={almacenEjecucionAnalisis.estado}
          mensajeAnalisis={almacenEjecucionAnalisis.mensaje}
          resumenAnalisis={almacenEjecucionAnalisis.resumen}
          bloqueadoPor={almacenEjecucionAnalisis.bloqueadoPor}
          repitiendoAnalisis={almacenEjecucionAnalisis.repitiendo}
          candidatosAvatar={idVacanteFiltrada
            ? almacenCandidatosVacante.candidatos
            : []}
          {alSeleccionarVacante}
          alIniciarAnalisis={(forzar) => iniciarAnalisis(vacante, forzar)}
          alDetenerAnalisis={() => void almacenEjecucionAnalisis.detener()}
          {alVerDescartados}
        >
          {#if idVacanteFiltrada}
            {#if almacenCandidatosVacante.errorCarga}
              <div class="caja-aviso caja-error" role="alert">
                <HugeiconsIcon icon={Alert02Icon} size={18} strokeWidth={2} />
                <div>
                  <strong>No se pudieron cargar todos los candidatos</strong>
                  <p>{almacenCandidatosVacante.errorCarga}</p>
                </div>
                <button
                  type="button"
                  class="boton-secundario"
                  onclick={recargarCandidatosVacante}
                >
                  <HugeiconsIcon icon={ReloadIcon} size={14} strokeWidth={2} />
                  <span>Reintentar</span>
                </button>
              </div>
            {/if}

            {#if cargandoCandidatosInicial}
              <div
                class="grilla-candidatos"
                aria-busy="true"
                aria-label="Leyendo los candidatos guardados"
              >
                {#each Array(6) as _, i (i)}
                  <div class="tarjeta-persona">
                    <div class="esq-fila">
                      <Esqueleto ancho="70px" alto="20px" radio="999px" />
                      <Esqueleto ancho="30px" alto="20px" radio="999px" />
                    </div>
                    <div class="esq-fila">
                      <Esqueleto ancho="50px" alto="50px" radio="50%" />
                      <div class="esq-columna">
                        <Esqueleto ancho="75%" />
                        <Esqueleto ancho="45%" />
                      </div>
                    </div>
                    <div class="esq-bloque">
                      <Esqueleto />
                      <Esqueleto ancho="75%" />
                      <Esqueleto ancho="45%" />
                    </div>
                  </div>
                {/each}
              </div>
            {:else if almacenCandidatosVacante.candidatos.length === 0 && !almacenCandidatosVacante.errorCarga && almacenCandidatosVacante.estadoCarga === "listo"}
              <div class="estado-vacio">
                <p>
                  {#if vacante.origen === "correo"}
                    Esta vacante todavía no tiene personas analizadas. Las hojas
                    de vida que llegan por correo se revisan de forma continua.
                  {:else}
                    Esta vacante todavía no tiene personas analizadas. Sus
                    postulados de Computrabajo se leen y validan automáticamente
                    de <strong>{horarioProgramado}</strong>.
                  {/if}
                </p>
                {#if (vacante.origen === "correo" || almacenVacantes.permiteManual) && !vacante.excluida && !almacenEjecucionAnalisis.activo}
                  <button
                    type="button"
                    class="boton-secundario"
                    onclick={() => iniciarAnalisis(vacante, false)}
                  >
                    <span>Analizar ahora</span>
                  </button>
                {/if}
              </div>
            {:else if almacenCandidatosVacante.candidatos.length > 0}
              <CarrilColaAnalisis
                ahora={reloj}
                {candidatosCola}
                idsVacantes={idsDescarga}
                {enCamino}
                {esperaTurno}
                {enReposo}
                {animarReacomodo}
                alAbrirFlujo={(c) =>
                  alAbrirFlujoCandidato(vacante.id, claveRutaCandidato(c))}
                alAbrirResultados={(c) =>
                  alAbrirResultadosCandidato(vacante.id, claveRutaCandidato(c))}
              />

              <section class="seccion-resultados">
                <div class="titulo-seccion">
                  <h4>
                    Analizados
                    <span class="contador-seccion">
                      {candidatosResultados.length}
                    </span>
                  </h4>
                </div>

                {#if resultadosVisibles.length === 0 && textoBusqueda}
                  <div class="estado-vacio">
                    <p>Ningún candidato coincide con la búsqueda.</p>
                  </div>
                {:else}
                  {#snippet tarjetaResultado(candidato: CandidatoEnVivo)}
                      {@const veredicto = veredictoDe(candidato)}
                      <div
                        data-identidad={candidato.identidadEstable}
                        data-slug={claveRutaCandidato(candidato)}
                        data-fase={candidato.fase}
                        data-espera={esperaTurno(candidato)}
                        class="tarjeta-persona"
                        class:oculta={enCamino.has(candidato.identidadEstable)}
                        class:persona-activa={candidato.fase === "analizando"}
                        class:recien-apto={enReposo(candidato) &&
                          veredicto === "apto"}
                        class:recien-no-apto={enReposo(candidato) &&
                          veredicto === "no_apto"}
                        class:recien-pendiente={enReposo(candidato) &&
                          veredicto === "pendiente"}
                        in:fly={{ y: 24, duration: 350, easing: cubicOut }}
                        out:fade={{ duration: 120 }}
                      >
                        <TarjetaCandidatoBase
                          ahora={reloj}
                          {candidato}
                          idsVacantes={idsDescarga}
                          alAbrirFlujo={() =>
                            alAbrirFlujoCandidato(
                              vacante.id,
                              claveRutaCandidato(candidato),
                            )}
                          alAbrirResultados={() => {
                            alternarVisto(candidato, true);
                            alAbrirResultadosCandidato(
                              vacante.id,
                              claveRutaCandidato(candidato),
                            );
                          }}
                          alAlternarVisto={(v) => alternarVisto(candidato, v)}
                        />
                      </div>
                  {/snippet}

                  {@const sinLeer = resultadosVisibles.filter((c) => !esVisto(c))}
                  {@const leidos = resultadosVisibles.filter(esVisto)}
                  <h5 class="subtitulo-lectura">
                    <span class="punto-no-leido" aria-hidden="true"></span>
                    No leídos
                    <span class="contador-seccion">{sinLeer.length}</span>
                  </h5>
                  {#if sinLeer.length === 0}
                    <p class="nota-lectura">Ya viste a todas las personas de esta lista.</p>
                  {:else}
                    <div class="grilla-candidatos">
                      {#each sinLeer as candidato (candidato.identidadEstable)}
                        {@render tarjetaResultado(candidato)}
                      {/each}
                    </div>
                  {/if}

                  {#if leidos.length > 0}
                    <h5 class="subtitulo-lectura">
                      Vistos
                      <span class="contador-seccion">{leidos.length}</span>
                    </h5>
                    <div class="grilla-candidatos grilla-vistos">
                      {#each leidos as candidato (candidato.identidadEstable)}
                        {@render tarjetaResultado(candidato)}
                      {/each}
                    </div>
                  {/if}
                {/if}

                {#if candidatosResultados.length > resultadosVisibles.length}
                  <button
                    type="button"
                    class="boton-secundario ver-mas"
                    onclick={() => (limiteResultados += TANDA_RESULTADOS)}
                  >
                    Ver más ({candidatosResultados.length -
                      resultadosVisibles.length} restantes)
                  </button>
                {:else if almacenCandidatosVacante.hayMas}
                  <button
                    type="button"
                    class="boton-secundario ver-mas"
                    disabled={almacenCandidatosVacante.cargandoMas}
                    onclick={() => void almacenCandidatosVacante.cargarMas()}
                  >
                    {almacenCandidatosVacante.cargandoMas
                      ? "Cargando más…"
                      : "Cargar más candidatos"}
                  </button>
                {/if}
              </section>
            {/if}
          {/if}
        </TarjetaResumenVacante>
      {/each}
    </div>
  {/if}
</div>

<style>
  .contenedor-vacantes {
    padding: 26px 32px 42px;
    display: flex;
    flex-direction: column;
    gap: 22px;
  }

  .lista-vacantes {
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .tarjeta-vacante-esqueleto {
    background: #ffffff;
    border-radius: 26px;
    padding: 22px 26px;
    display: flex;
    flex-direction: column;
    gap: 18px;
    box-shadow: 0 12px 32px -12px rgba(44, 62, 80, 0.06);
  }

  .caja-aviso {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 14px 18px;
    border-radius: 18px;
    background: rgba(245, 158, 11, 0.1);
    color: #92590b;
    font-size: 13px;
    font-weight: 500;
  }

  .caja-aviso p {
    flex: 1;
    line-height: 1.45;
  }

  .caja-error {
    background: rgba(239, 68, 68, 0.08);
    color: #b42323;
  }

  .caja-error div {
    flex: 1;
  }

  .caja-error strong {
    display: block;
    margin-bottom: 2px;
  }

  .estado-vacio {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
    padding: 38px 20px;
    text-align: center;
    color: var(--color-texto-grey);
    font-size: 13px;
    font-weight: 500;
    line-height: 1.5;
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

  .ver-mas {
    display: flex;
    margin: 14px auto 0;
  }

  .seccion-resultados {
    margin-top: 8px;
  }

  .titulo-seccion {
    display: flex;
    align-items: baseline;
    gap: 12px;
    margin-bottom: 12px;
  }

  .titulo-seccion h4 {
    margin: 0;
    font-size: 14px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .contador-seccion {
    margin-left: 6px;
    padding: 2px 9px;
    border-radius: 999px;
    background: #ffffff;
    font-size: 11px;
    color: #6b7a89;
  }

  .subtitulo-lectura {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 14px 0 8px;
    font-size: 12px;
    font-weight: 700;
    color: var(--color-texto-grey);
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }

  .punto-no-leido {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #2563eb;
  }

  .nota-lectura {
    font-size: 12px;
    color: var(--color-texto-grey);
  }

  .grilla-vistos {
    opacity: 0.72;
  }

  .grilla-candidatos {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(310px, 1fr));
    gap: 16px;
    align-items: stretch;
  }

  .tarjeta-persona {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 18px;
    border-radius: 22px;
    background: var(--color-fondo-soft);
    border: 2px solid transparent;
    transition: var(--transicion-vuesax);
  }

  .oculta {
    visibility: hidden;
  }

  .persona-activa {
    background: #ffffff;
    border-color: var(--color-primario);
    box-shadow: 0 10px 28px -10px rgba(var(--vs-primary-raw), 0.35);
    animation: latido-activa 1.8s ease-in-out infinite;
  }

  @keyframes latido-activa {
    50% {
      box-shadow: 0 14px 36px -8px rgba(var(--vs-primary-raw), 0.6);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .persona-activa {
      animation: none;
    }
  }

  .recien-apto,
  .recien-no-apto,
  .recien-pendiente {
    background: #ffffff;
    transition:
      var(--transicion-vuesax),
      box-shadow 0.4s ease;
  }

  .recien-apto {
    border-color: var(--color-primario);
    box-shadow: 0 0 0 4px rgba(var(--vs-primary-raw), 0.18);
  }

  .recien-no-apto {
    border-color: #e05555;
    box-shadow: 0 0 0 4px rgba(224, 85, 85, 0.16);
  }

  .recien-pendiente {
    border-color: #e0a030;
    box-shadow: 0 0 0 4px rgba(224, 160, 48, 0.16);
  }

  .esq-fila {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 13px;
  }

  .esq-columna {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 9px;
  }

  .esq-bloque {
    display: flex;
    flex-direction: column;
    gap: 9px;
    padding: 12px 4px;
  }
</style>
