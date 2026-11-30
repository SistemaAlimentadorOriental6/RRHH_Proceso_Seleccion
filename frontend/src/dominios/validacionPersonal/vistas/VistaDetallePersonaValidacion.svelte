<script lang="ts">
  import { onMount } from "svelte";
  import type { RolArea } from "../../../compartido/configuracion/navegacion.config";
  import { fly } from "svelte/transition";
  import { cubicOut } from "svelte/easing";
  import FisioterapeutaValoracion from "../componentes/FisioterapeutaValoracion.svelte";
  import BotonInformacionPersona from "../componentes/BotonInformacionPersona.svelte";
  import EstudioSeguridadTab from "../componentes/EstudioSeguridadTab.svelte";
  import ValidacionSST from "../componentes/ValidacionSST.svelte";
  import SolicitudDocumentosTab from "../componentes/SolicitudDocumentosTab.svelte";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { ArrowLeft01Icon, CheckmarkCircle02Icon, Clock01Icon, Calendar03Icon } from "@hugeicons/core-free-icons";
  import type { PruebaConduccion } from "../../pruebas/servicios/pruebaTecnicaConduccion";
  import type { ResultadoPruebaConocimiento } from "../../pruebas/servicios/pruebaConocimiento";
  import type { FormularioRegistrado } from "../../seleccion/servicios/formularioSeleccion";
  import ConsentimientoResultado from "../componentes/ConsentimientoResultado.svelte";
  import type { ConsentimientoGuardado } from "../../pruebas/servicios/consentimientoInformado";
  import TecnicaResultado from "../componentes/TecnicaResultado.svelte";
  import ConocimientoResultado from "../componentes/ConocimientoResultado.svelte";
  import EntrevistaFormulario from "../componentes/EntrevistaFormulario.svelte";
  import { cargarDivisionPolitica, type DivisionPolitica } from "../../seleccion/servicios/divisionPolitica";
  import { etapasDe, type Etapa } from "../modelos/etapasValidacion";
  import ValoracionPrueba from "../componentes/ValoracionPrueba.svelte";
  import { urlCapturaPsicosensometrica } from "../../candidatos/servicios/clienteRrhh";
  import { cargarPersonaValidacion, cargarSeccion, type PersonaValidacion, type SeccionValidacion } from "../servicios/validacionPersonal";
  import {
    cargarPdfPsicosensometrica,
    urlPdfPsicosensometrica,
    existeInformePsicosensometrica,
    traerInformePsicosensometrica,
    urlInformePsicosensometrica,
    type PruebaPsicosensometrica,
  } from "../servicios/psicosensometrica";

  let {
    fecha,
    postulacionId,
    seccion = null,
    rolArea = null,
    alVolver,
    alCambiarSeccion,
  }: {
    fecha: string;
    postulacionId: string;
    seccion?: string | null;
    /** Cuenta de área: solo las pestañas de su área. */
    rolArea?: RolArea | null;
    alVolver: () => void;
    alCambiarSeccion: (slug: string) => void;
  } = $props();

  const TODAS_LAS_TABS = [
    { grupo: "resumen", clave: "resumen", slug: "resumen", etiqueta: "Resumen" },
    { grupo: "evaluaciones", clave: "consentimiento", slug: "consentimiento-informado", etiqueta: "Consentimiento informado" },
    { grupo: "evaluaciones", clave: "entrevista", slug: "entrevista", etiqueta: "Formulario datos candidato" },
    { grupo: "evaluaciones", clave: "psicotecnica", slug: "psicotecnica", etiqueta: "Prueba Psicotécnica" },
    { grupo: "evaluaciones", clave: "fisioterapeuta", slug: "fisioterapeuta", etiqueta: "Evaluación Fisioterapeuta" },
    { grupo: "evaluaciones", clave: "psicosensometrica", slug: "psicosensometrica", etiqueta: "Prueba Psicosensométrica" },
    { grupo: "evaluaciones", clave: "conocimiento", slug: "prueba-conocimiento", etiqueta: "Prueba Teórica" },
    { grupo: "evaluaciones", clave: "tecnica", slug: "prueba-tecnica", etiqueta: "Prueba Técnica" },
    { grupo: "seguridad", clave: "sies24", slug: "sies24", etiqueta: "SIES24 - Estudio de Seguridad" },
    { grupo: "seguridad", clave: "documentos", slug: "solicitud-documentos", etiqueta: "Solicitud Documentos" },
    { grupo: "seguridad", clave: "sst", slug: "validacion-sst", etiqueta: "Validación SST" },
  ] as const;
  type ClaveTab = (typeof TODAS_LAS_TABS)[number]["clave"];
  const TABS_DE_AREA ={ pesv: ["conocimiento", "tecnica"], fisioterapeuta: ["fisioterapeuta"], sies24: ["sies24"], sst: ["sst"] } as const;
  const TABS = $derived(rolArea ? TODAS_LAS_TABS.filter((t) => (TABS_DE_AREA[rolArea] as readonly string[]).includes(t.clave)) : TODAS_LAS_TABS);

  // Las 11 secciones no caben en una fila: se agrupan y la segunda fila muestra solo las del grupo activo.
  const GRUPOS = $derived(
    [
      { clave: "resumen", etiqueta: "Resumen" },
      { clave: "evaluaciones", etiqueta: "Entrevista y pruebas" },
      { clave: "seguridad", etiqueta: "Seguridad y salud" },
    ].filter((g) => TABS.some((t) => t.grupo === g.clave)),
  );
  const grupoActivo = $derived(TABS.find((t) => t.clave === tab)?.grupo ?? "resumen");
  const tabsDelGrupo = $derived(TABS.filter((t) => t.grupo === grupoActivo));
  const irAGrupo = (clave: string) => {
    const primera = TABS.find((t) => t.grupo === clave);
    if (primera) alCambiarSeccion(primera.slug);
  };

  const TEXTO_ESTADO = { aprobado: "Aprobado", reprobado: "Reprobado", completo: "Completo", pendiente: "Pendiente" } as const;

  let persona = $state<PersonaValidacion | null>(null);
  let etapas = $state<Etapa[]>([]);
  let division = $state<DivisionPolitica | null>(null);
  let cargando = $state(true);
  // Lo de cada pestaña se pide al abrirla y se guarda aquí; una clave ausente es que aún no llega (null: no hay).
  let datos = $state<Partial<Record<SeccionValidacion, unknown>>>({});
  const pedidas = new Set<SeccionValidacion>();
  const entrevista = $derived((datos.entrevista ?? null) as FormularioRegistrado | null);
  const psico = $derived((datos.psicosensometrica ?? null) as PruebaPsicosensometrica | null);
  const tecnica = $derived((datos.tecnica ?? null) as PruebaConduccion | null);
  const consentimiento = $derived((datos.consentimiento ?? null) as ConsentimientoGuardado | null);
  const conocimiento = $derived((datos.conocimiento ?? null) as ResultadoPruebaConocimiento | null);
  // Versión del PDF del informe de SIMA: 0 = aún no se ha traído; cambia al traerlo para recargar el visor.
  let informe = $state(0);
  let trayendoInforme = $state(false);

  let cargandoPdf = $state(false);

  async function cargarPdf(entrada: HTMLInputElement) {
    const archivo = entrada.files?.[0];
    entrada.value = ""; // permite volver a elegir el mismo archivo
    if (!archivo || cargandoPdf) return;
    if (archivo.size > 40 * 1024 * 1024) {
      toast.error("El archivo supera los 40 MB");
      return;
    }
    cargandoPdf = true;
    try {
      datos.psicosensometrica = await cargarPdfPsicosensometrica(postulacionId, archivo);
      etapas = etapas.map((e) => (e.clave === "psicosensometrica" ? { ...e, estado: "completo", detalle: "PDF cargado" } : e));
      toast.success("PDF cargado: la prueba psicosensométrica quedó completa");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible cargar el PDF");
    } finally {
      cargandoPdf = false;
    }
  }

  async function traerInforme() {
    trayendoInforme = true;
    try {
      await traerInformePsicosensometrica(postulacionId);
      informe = Date.now();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible traer el informe de SIMA");
    } finally {
      trayendoInforme = false;
    }
  }
  // El slug de la URL manda: uno desconocido o ausente cae en la primera pestaña (el resumen; en una cuenta de área, la primera de su área).
  const tab = $derived<ClaveTab>(TABS.find((t) => t.slug === seccion)?.clave ?? TABS[0].clave);

  // La pastilla verde se desliza hasta la tab activa; la primera colocación no se anima.
  let listaTabs = $state<HTMLDivElement>();
  let pastilla = $state({ x: 0, w: 0, listo: false });
  let grupoPrevio = "";
  $effect(() => {
    tab;
    // Al cambiar de grupo la fila es otra: la pastilla aparece en su sitio en vez de recorrer la pantalla.
    if (grupoPrevio !== grupoActivo) pastilla.listo = false;
    grupoPrevio = grupoActivo;
    const activa = listaTabs?.querySelector<HTMLElement>("button.activo");
    if (!listaTabs || !activa) return;
    const primera = !pastilla.listo;
    pastilla.x = activa.offsetLeft;
    pastilla.w = activa.offsetWidth;
    if (primera) requestAnimationFrame(() => (pastilla.listo = true));
    activa.scrollIntoView({ block: "nearest", inline: "nearest", behavior: "smooth" });
  });

  const iniciales = (nombre: string) =>
    nombre
      .split(" ")
      .slice(0, 2)
      .map((parte) => parte[0])
      .join("")
      .toUpperCase();

  const etapaDe = (clave: string) => etapas.find((e) => e.clave === clave);
  const hechas = $derived(etapas.filter((e) => e.estado !== "pendiente").length);
  const reprobada = $derived(etapas.some((e) => e.estado === "reprobado"));
  const tituloTab = $derived(TABS.find((t) => t.clave === tab)?.etiqueta ?? "");

  const SECCIONES: SeccionValidacion[] = ["entrevista", "psicosensometrica", "conocimiento", "tecnica", "consentimiento"];
  const esperando = $derived(SECCIONES.some((s) => s === tab && !(s in datos)));

  // Cada pestaña pide su dato la primera vez que se abre (el consentimiento trae la firma; los municipios solo
  // traducen códigos de la entrevista).
  $effect(() => {
    if (tab === "entrevista" && !division) void cargarDivisionPolitica().then((d) => (division = d)).catch(() => {});
    const seccion = SECCIONES.find((s) => s === tab);
    if (!seccion || !persona || pedidas.has(seccion)) return;
    pedidas.add(seccion);
    cargarSeccion(postulacionId, seccion)
      .then((dato) => {
        datos[seccion] = dato;
        const sima = dato as PruebaPsicosensometrica | null;
        if (seccion === "psicosensometrica" && sima?.estado === "completado") {
          void existeInformePsicosensometrica(postulacionId).then((hay) => hay && (informe = 1)).catch(() => {});
        }
      })
      .catch((error) => {
        pedidas.delete(seccion); // al volver a la pestaña se reintenta
        toast.error(error instanceof Error ? error.message : "No fue posible leer esta sección");
      });
  });

  onMount(async () => {
    try {
      persona = await cargarPersonaValidacion(postulacionId);
      etapas = etapasDe(persona.etapas);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer la persona");
    } finally {
      cargando = false;
    }
  });
</script>

{#snippet dictamenPrueba(clave: "conocimiento" | "tecnica")}
  <!-- El dictamen sale del resultado de la prueba (aprobada = apto, reprobada = no apto); la observación la escribe el usuario. -->
  {@const etapa = etapaDe(clave)}
  {#if etapa && etapa.estado !== "pendiente"}
    <ValoracionPrueba {postulacionId} prueba={clave} dictamen={etapa.estado === "aprobado" ? "apto" : "no_apto"} />
  {/if}
{/snippet}

{#snippet botonPdf(texto: string)}
  <label class="accion cargar-pdf" class:ocupado={cargandoPdf}>
    {cargandoPdf ? "Cargando PDF…" : texto}
    <input type="file" accept="application/pdf,.pdf" disabled={cargandoPdf} onchange={(e) => void cargarPdf(e.currentTarget)} />
  </label>
{/snippet}

<div class="contenedor">
  <div class="fila-superior">
    <button type="button" class="volver" onclick={alVolver}>
      <HugeiconsIcon icon={ArrowLeft01Icon} size={15} strokeWidth={2.3} />
      <span>Personas confirmadas</span>
    </button>
    {#if rolArea === "sies24" && persona}
      <!-- La cuenta SIES24 no ve el resumen de etapas: sus datos van en el botón de información, junto a "volver". -->
      <BotonInformacionPersona nombre={persona.nombre} cedula={persona.cedula} />
    {/if}
  </div>

  {#if cargando}
    <div aria-busy="true" aria-label="Cargando la persona" class="esq-pagina">
      <div class="panel-perfil">
        <Esqueleto ancho="76px" alto="76px" radio="24px" />
        <div class="identidad esq-identidad">
          <Esqueleto ancho="90px" alto="20px" radio="999px" />
          <Esqueleto ancho="55%" alto="20px" />
          <Esqueleto ancho="40%" />
        </div>
        <div class="bloque-etapas">
          {#each Array(5) as _, i (i)}
            <div class="item-etapa"><Esqueleto alto="6px" radio="999px" /><Esqueleto alto="9px" ancho="70%" /></div>
          {/each}
        </div>
      </div>
      <div class="tabs">
        {#each [110, 100, 130, 110, 170, 150, 120, 100] as ancho, i (i)}
          <Esqueleto ancho={`${ancho}px`} alto="36px" radio="14px" />
        {/each}
      </div>
      <div class="tarjeta">
        <Esqueleto ancho="140px" alto="16px" />
        <div class="estados">
          {#each Array(6) as _, i (i)}
            <Esqueleto alto="44px" radio="14px" />
          {/each}
        </div>
        <div class="datos">
          {#each Array(3) as _, i (i)}
            <Esqueleto alto="48px" radio="14px" />
          {/each}
        </div>
      </div>
    </div>
  {:else if !persona}
    <p class="vacio">No encontramos a esta persona en las citas del {fecha}.</p>
  {:else}
    {#if rolArea !== "sies24"}
    <div class="panel-perfil">
      <span class="avatar" aria-hidden="true">{iniciales(persona.nombre)}</span>
      <div class="identidad">
        <span class="pildora" class:pildora-ok={hechas === etapas.length} class:pildora-mal={reprobada}>
          {#if hechas === etapas.length}<HugeiconsIcon icon={CheckmarkCircle02Icon} size={12} strokeWidth={2.3} />{/if}
          {hechas} de {etapas.length} etapas
        </span>
        <h2>{persona.nombre}</h2>
        <span class="subtitulo">C.C. {persona.cedula} · {persona.vacante_titulo}</span>
        <div class="chips-meta">
          <span class="etiqueta-meta"><HugeiconsIcon icon={Calendar03Icon} size={11} strokeWidth={2.3} /> {persona.fecha}</span>
          <span class="etiqueta-meta"><HugeiconsIcon icon={Clock01Icon} size={11} strokeWidth={2.3} /> {persona.hora}</span>
          {#if persona.telefono}<span class="etiqueta-meta">{persona.telefono}</span>{/if}
        </div>
      </div>
      <div class="bloque-etapas" aria-label="Estado de cada etapa">
        {#each etapas as etapa (etapa.clave)}
          <div class="item-etapa" title={etapa.detalle ? `${etapa.etiqueta}: ${etapa.detalle}` : etapa.etiqueta}>
            <span class="barra {etapa.estado}"></span>
            <span class="nombre-etapa" class:oscuro={etapa.estado !== "pendiente"}>{etapa.etiqueta}</span>
          </div>
        {/each}
      </div>
    </div>

    {/if}

    {#if rolArea !== "sies24"}
    <div class="grupos" role="tablist" aria-label="Grupos de secciones">
      {#each GRUPOS as g (g.clave)}
        <button
          type="button"
          role="tab"
          aria-selected={grupoActivo === g.clave}
          class:activo={grupoActivo === g.clave}
          onclick={() => irAGrupo(g.clave)}
        >
          {g.etiqueta}
        </button>
      {/each}
    </div>
    {/if}

    {#if tabsDelGrupo.length > 1}
    <div class="tabs" role="tablist" aria-label="Secciones de la validación" bind:this={listaTabs}>
      <span class="pastilla" class:animada={pastilla.listo} style:transform={`translateX(${pastilla.x}px)`} style:width={`${pastilla.w}px`} aria-hidden="true"></span>
      {#each tabsDelGrupo as t (t.clave)}
        {@const etapa = etapaDe(t.clave)}
        <button
          type="button"
          role="tab"
          id={`tab-${t.clave}`}
          aria-selected={tab === t.clave}
          aria-controls="panel-validacion"
          class:activo={tab === t.clave}
          onclick={() => alCambiarSeccion(t.slug)}
        >
          {#if etapa}<span class="punto {etapa.estado}" aria-hidden="true"></span>{/if}
          {t.etiqueta}
        </button>
      {/each}
    </div>
    {/if}

    <div class="tarjeta" role="tabpanel" id="panel-validacion" aria-labelledby={`tab-${tab}`}>
      {#key tab}
      <div class="contenido-tab" in:fly={{ y: 10, duration: 240, easing: cubicOut }}>
      <h3>{tituloTab}</h3>
      {#if esperando}
        <Esqueleto alto="160px" radio="14px" />
      {:else if tab === "resumen"}
        <ul class="estados">
          {#each etapas as etapa (etapa.clave)}
            <li>
              <span class="punto {etapa.estado}" aria-hidden="true"></span>
              <strong>{etapa.etiqueta}</strong>
              <span class="estado">{etapa.detalle ?? TEXTO_ESTADO[etapa.estado]}</span>
            </li>
          {/each}
        </ul>
        <dl class="datos">
          <div><dt>Edad</dt><dd>{persona.edad ?? "—"}</dd></div>
          <div><dt>Licencias</dt><dd>{persona.licencias.map((l) => l.categoria).join(" · ") || "—"}</dd></div>
          <div>
            <dt>Experiencia conduciendo</dt>
            <dd>{persona.experiencia_conduccion_meses != null ? `${persona.experiencia_conduccion_meses} meses` : "—"}</dd>
          </div>
        </dl>
      {:else if tab === "entrevista" && entrevista}
        <EntrevistaFormulario formulario={entrevista} {division} />
      {:else if tab === "conocimiento" && conocimiento}
        {@render dictamenPrueba("conocimiento")}
        <ConocimientoResultado resultado={conocimiento} />
      {:else if tab === "consentimiento" && consentimiento}
        <ConsentimientoResultado {consentimiento} />
      {:else if tab === "tecnica" && tecnica}
        {@render dictamenPrueba("tecnica")}
        <TecnicaResultado prueba={tecnica} {persona} />
      {:else if tab === "fisioterapeuta"}
        <FisioterapeutaValoracion postulacionId={persona.postulacion_id} />
      {:else if tab === "sies24"}
        <EstudioSeguridadTab postulacionId={persona.postulacion_id} nombre={persona.nombre} />
      {:else if tab === "sst"}
        <ValidacionSST postulacionId={persona.postulacion_id} nombre={persona.nombre} />
      {:else if tab === "documentos"}
        <SolicitudDocumentosTab postulacionId={persona.postulacion_id} nombre={persona.nombre} />
      {:else if tab === "psicosensometrica" && psico?.pdf_cargado}
        <span class="insignia completo">PDF cargado</span>
        <dl class="datos">
          <div>
            <dt>Cargado el</dt>
            <dd>{new Date(psico.registrada_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" })}</dd>
          </div>
          <div><dt>Fecha de la prueba</dt><dd>{psico.fecha_prueba}</dd></div>
        </dl>
        <div class="evidencias una">
          <section class="evidencia">
            <header>
              <div class="titulo">
                <h3>Resultado de la prueba</h3>
                <p>PDF cargado por RRHH</p>
              </div>
              <a class="accion" href={urlPdfPsicosensometrica(psico.postulacion_id, psico.registrada_en)} target="_blank" rel="noopener">Abrir PDF</a>
              {@render botonPdf("Reemplazar PDF")}
            </header>
            <iframe class="marco" title="PDF de la prueba psicosensométrica" src={urlPdfPsicosensometrica(psico.postulacion_id, psico.registrada_en)}></iframe>
          </section>
        </div>
      {:else if tab === "psicosensometrica" && psico}
        <span class="insignia {psico.estado === 'completado' ? 'completo' : 'reprobado'}">
          {psico.estado === "completado" ? "Registrada en SIMA" : "Error al registrar"}
        </span>
        <dl class="datos">
          <div class="ancho"><dt>Resultado</dt><dd>{psico.mensaje}</dd></div>
          <div>
            <dt>Registrada el</dt>
            <dd>{new Date(psico.registrada_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" })}</dd>
          </div>
          <div><dt>Fecha de la prueba</dt><dd>{psico.fecha_prueba}</dd></div>
        </dl>
        {#if psico.estado !== "completado"}
          {@render botonPdf("Cargar PDF")}
        {/if}
        <div class="evidencias" class:una={psico.estado !== "completado"}>
          <section class="evidencia">
            <header>
              <span class="numero">1</span>
              <div class="titulo">
                <h3>Formulario enviado</h3>
                <p>Lo que se escribió en SIMA antes de guardar</p>
              </div>
              {#if psico.tiene_captura}
                <a class="accion" href={urlCapturaPsicosensometrica(psico.postulacion_id, psico.registrada_en)} target="_blank" rel="noopener">Ampliar</a>
              {/if}
            </header>
            {#if psico.tiene_captura}
              <div class="marco captura">
                <img src={urlCapturaPsicosensometrica(psico.postulacion_id, psico.registrada_en)} alt="Formulario de SIMA lleno antes de guardar" loading="lazy" />
              </div>
            {:else}
              <div class="marco vacio"><p>Este registro no guardó captura.</p></div>
            {/if}
          </section>

          {#if psico.estado === "completado"}
            <section class="evidencia">
              <header>
                <span class="numero">2</span>
                <div class="titulo">
                  <h3>Informe psicosensométrico</h3>
                  <p>PDF generado por SIMA</p>
                </div>
                {#if informe}
                  <a class="accion" href={urlInformePsicosensometrica(psico.postulacion_id, informe)} target="_blank" rel="noopener">Abrir PDF</a>
                {/if}
                <button type="button" class="accion primaria" onclick={traerInforme} disabled={trayendoInforme}>
                  {trayendoInforme ? "Buscando en SIMA…" : informe ? "Actualizar" : "Traer informe"}
                </button>
              </header>
              {#if informe}
                <iframe class="marco" title="Informe psicosensométrico de SIMA" src={urlInformePsicosensometrica(psico.postulacion_id, informe)}></iframe>
              {:else}
                <div class="marco vacio">
                  <p>{trayendoInforme ? "Buscando el informe en SIMA, puede tardar un minuto…" : "Todavía no se ha traído el informe de SIMA."}</p>
                </div>
              {/if}
            </section>
          {/if}
        </div>
      {:else}
        {@const etapa = etapaDe(tab)}
        {#if etapa}
          <span class="insignia {etapa.estado}">{etapa.detalle ?? TEXTO_ESTADO[etapa.estado]}</span>
        {/if}
        <p class="aviso">
          {tab === "entrevista"
            ? "Esta persona todavía no ha enviado el formulario de selección."
            : tab === "psicosensometrica"
              ? "Esta persona todavía no se ha registrado en SIMA."
              : tab === "consentimiento"
                ? "Esta persona todavía no ha firmado el consentimiento informado."
                : tab === "conocimiento"
                ? "Esta persona todavía no ha enviado la prueba de conocimiento."
                : tab === "tecnica"
                  ? "Todavía no se ha diligenciado la prueba técnica de esta persona."
                  : "El detalle de esta sección llega en el siguiente paso."}
        </p>
        {#if tab === "psicosensometrica"}
          <p class="aviso">También puedes cargar el PDF del resultado: la prueba queda completa.</p>
          {@render botonPdf("Cargar PDF")}
        {/if}
      {/if}
      </div>
      {/key}
    </div>
  {/if}
</div>

<style>
  .contenedor {
    padding: 26px 32px 42px;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .fila-superior {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }

  .volver {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 38px;
    padding: 0 16px;
    border-radius: 999px;
    background: #ffffff;
    box-shadow: 0 2px 6px rgba(15, 23, 42, 0.05);
    color: var(--color-texto-dark);
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }

  .volver:hover {
    color: var(--color-primario);
  }

  .vacio {
    padding: 40px 0;
    text-align: center;
    font-size: 13px;
    color: var(--color-texto-grey);
  }

  .panel-perfil {
    background: #ffffff;
    border-radius: 26px;
    padding: 24px 28px;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 20px 24px;
    box-shadow: 0 12px 32px -12px rgba(44, 62, 80, 0.06);
  }

  .avatar {
    display: grid;
    place-items: center;
    width: 76px;
    height: 76px;
    flex-shrink: 0;
    border-radius: 24px;
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
    font-size: 24px;
    font-weight: 700;
  }

  .identidad {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 5px;
    min-width: 0;
    flex: 1;
  }

  .identidad h2 {
    font-size: 21px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: -0.01em;
    color: var(--color-texto-dark);
  }

  .subtitulo {
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .chips-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 2px;
  }

  .pildora {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font-size: 10.5px;
    font-weight: 700;
  }

  .pildora-ok {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .pildora-mal {
    background: rgba(239, 68, 68, 0.1);
    color: #d14343;
  }

  .etiqueta-meta {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 3px 9px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font-size: 10px;
    font-weight: 700;
  }

  .bloque-etapas {
    display: grid;
    grid-template-columns: repeat(5, minmax(64px, 1fr));
    gap: 8px;
    background: var(--color-fondo-soft);
    padding: 12px;
    border-radius: 16px;
    flex: 1 1 360px;
    max-width: 480px;
  }

  .item-etapa {
    display: flex;
    flex-direction: column;
    gap: 5px;
    min-width: 0;
  }

  .nombre-etapa {
    font-size: 9px;
    font-weight: 700;
    letter-spacing: 0.02em;
    text-transform: uppercase;
    color: var(--color-texto-grey);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .nombre-etapa.oscuro {
    color: var(--color-texto-dark);
  }

  .barra {
    height: 6px;
    border-radius: 999px;
    background: rgba(44, 62, 80, 0.12);
  }

  .barra.completo,
  .barra.aprobado,
  .punto.completo,
  .punto.aprobado {
    background: var(--color-primario);
  }

  .barra.reprobado,
  .punto.reprobado {
    background: #ef4444;
  }

  .grupos {
    display: flex;
    gap: 22px;
    padding: 0 6px;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .grupos button {
    padding: 6px 0;
    border: 0;
    border-bottom: 2px solid transparent;
    background: transparent;
    color: var(--color-texto-grey);
    font-size: 13px;
    font-weight: 700;
    white-space: nowrap;
    cursor: pointer;
    transition:
      color 0.2s ease,
      border-color 0.2s ease;
  }

  .grupos button:hover:not(.activo) {
    color: var(--color-texto-dark);
  }

  .grupos button.activo {
    color: var(--color-primario);
    border-bottom-color: var(--color-primario);
  }

  .tabs {
    position: relative;
    display: flex;
    gap: 6px;
    overflow-x: auto;
    scrollbar-width: none;
    padding-bottom: 2px;
  }

  .tabs button {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 9px 16px;
    border-radius: 14px;
    background: #ffffff;
    color: var(--color-texto-grey);
    font-size: 12px;
    font-weight: 700;
    white-space: nowrap;
    cursor: pointer;
    transition:
      color 0.2s ease,
      background-color 0.2s ease;
  }

  .tabs button:hover:not(.activo) {
    color: var(--color-texto-dark);
  }

  /* El verde lo pinta la pastilla deslizante, que va por debajo del texto. */
  .tabs button.activo {
    background: transparent;
    color: #ffffff;
  }

  .pastilla {
    position: absolute;
    left: 0;
    top: 0;
    bottom: 2px;
    z-index: 0;
    border-radius: 14px;
    background: var(--color-primario);
    pointer-events: none;
  }

  .pastilla.animada {
    transition:
      transform 0.38s cubic-bezier(0.32, 0.72, 0, 1),
      width 0.38s cubic-bezier(0.32, 0.72, 0, 1);
  }

  .contenido-tab {
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
  }

  .esq-pagina {
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .esq-identidad {
    gap: 9px;
  }

  @media (prefers-reduced-motion: reduce) {
    .pastilla.animada {
      transition: none;
    }
  }

  .punto {
    width: 8px;
    height: 8px;
    flex-shrink: 0;
    border-radius: 50%;
    background: rgba(44, 62, 80, 0.2);
  }

  .tabs button.activo .punto {
    box-shadow: 0 0 0 2px rgba(255, 255, 255, 0.85);
  }

  .tarjeta {
    background: #ffffff;
    border-radius: 28px;
    padding: 24px 28px;
    min-height: 220px;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
    box-shadow: 0 14px 36px -14px rgba(44, 62, 80, 0.07);
  }

  .tarjeta h3 {
    font-size: 16px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .estados {
    list-style: none;
    margin: 0;
    padding: 0;
    width: 100%;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: 10px;
  }

  .estados li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 14px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
    font-size: 12.5px;
    color: var(--color-texto-dark);
  }

  .estado {
    margin-left: auto;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .datos {
    width: 100%;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 10px;
    margin: 0;
  }

  .datos div {
    padding: 10px 14px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
  }

  .datos div.ancho {
    grid-column: 1 / -1;
  }

  .evidencias {
    width: 100%;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
    align-items: start;
  }

  .evidencias.una {
    grid-template-columns: minmax(0, 1fr);
  }

  .evidencia {
    display: flex;
    flex-direction: column;
    gap: 14px;
    min-width: 0;
    padding: 16px;
    border-radius: 22px;
    background: var(--color-fondo-soft);
  }

  .evidencia header {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .numero {
    flex-shrink: 0;
    width: 28px;
    height: 28px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--color-primario);
    color: #fff;
    font-size: 12px;
    font-weight: 700;
  }

  .titulo {
    flex: 1;
    min-width: 0;
  }

  .evidencia h3 {
    margin: 0;
    font-size: 14px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .titulo p {
    margin: 1px 0 0;
    font-size: 11px;
    color: var(--color-texto-grey);
  }

  .accion {
    flex-shrink: 0;
    padding: 7px 14px;
    border: 1px solid rgba(44, 62, 80, 0.14);
    border-radius: 999px;
    background: #fff;
    color: var(--color-texto-dark);
    font-size: 12px;
    font-weight: 700;
    text-decoration: none;
    cursor: pointer;
    transition: background 0.15s, border-color 0.15s;
  }

  .accion:hover:not(:disabled) {
    border-color: rgba(44, 62, 80, 0.3);
  }

  .accion.primaria {
    border-color: transparent;
    background: var(--color-texto-dark);
    color: #fff;
  }

  .accion:disabled {
    opacity: 0.6;
    cursor: progress;
  }

  .cargar-pdf input {
    position: absolute;
    width: 1px;
    height: 1px;
    opacity: 0;
  }

  .cargar-pdf {
    position: relative;
  }

  .cargar-pdf:focus-within {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .cargar-pdf.ocupado {
    opacity: 0.6;
    cursor: progress;
  }

  /* Ambas piezas comparten marco y alto para que queden alineadas lado a lado. */
  .marco {
    display: block;
    width: 100%;
    height: 72vh;
    min-height: 420px;
    border: 0;
    border-radius: 14px;
    background: #fff;
    box-shadow: 0 6px 20px -10px rgba(44, 62, 80, 0.25);
  }

  .marco.captura {
    overflow-y: auto;
  }

  .marco.captura img {
    display: block;
    width: 100%;
    height: auto;
  }

  .marco.vacio {
    display: grid;
    place-items: center;
    padding: 24px;
    text-align: center;
    border: 1.5px dashed rgba(44, 62, 80, 0.18);
    background: transparent;
    box-shadow: none;
  }

  .marco.vacio p {
    margin: 0;
    max-width: 260px;
    font-size: 13px;
    color: var(--color-texto-grey);
  }

  @media (max-width: 640px) {
    .evidencia header {
      flex-wrap: wrap;
    }
    .titulo {
      flex-basis: calc(100% - 40px);
    }
  }

  dt {
    font-size: 9.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  dd {
    margin: 2px 0 0;
    font-size: 12.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .insignia {
    padding: 4px 12px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 11px;
    font-weight: 700;
  }

  .insignia.completo,
  .insignia.aprobado {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .insignia.reprobado {
    background: rgba(239, 68, 68, 0.12);
    color: #d14343;
  }

  .aviso {
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  @media (max-width: 1000px) {
    .evidencias {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  @media (max-width: 640px) {
    .contenedor {
      padding: 18px 16px 32px;
    }
  }
</style>
