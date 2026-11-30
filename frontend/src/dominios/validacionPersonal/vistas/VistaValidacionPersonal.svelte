<script lang="ts">
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { EyeIcon, UserGroupIcon, Clock01Icon, CheckmarkCircle02Icon, Copy01Icon, Mail01Icon, Tick02Icon, Cancel01Icon, CheckmarkSquare02Icon } from "@hugeicons/core-free-icons";
  import { lunesDe } from "../../configuracion/modelos/agendaCitaciones";
  import { etapasDe } from "../modelos/etapasValidacion";
  import { realizarPsicosensometrica } from "../servicios/psicosensometrica";
  import { cargarLoteSies24, cargarSemana, enviarCorreoPersonas, enviarLoteSies24, type EstadoLoteSies24, type PersonaValidacion, type TipoCorreo } from "../servicios/validacionPersonal";
  import { urlCapturaPsicosensometrica } from "../../candidatos/servicios/clienteRrhh";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import SelectorDiasCitacion from "../componentes/SelectorDiasCitacion.svelte";

  let {
    fechaInicial = null,
    puedeSeleccionar = false,
    alAbrirPersona,
  }: {
    fechaInicial?: string | null;
    /** Solo la cuenta rrhh elige personas, envía el correo de solicitud de atención y ve los totales (KPIs). */
    puedeSeleccionar?: boolean;
    alAbrirPersona: (fecha: string, postulacionId: string) => void;
  } = $props();

  const ETIQUETA_CORTA: Record<string, string> = {
    consentimiento: "Consent.",
    entrevista: "Form.",
    fisioterapeuta: "Fisio.",
    psicosensometrica: "Psico.",
    conocimiento: "Teórica",
    tecnica: "Técnica",
  };

  // svelte-ignore state_referenced_locally
  let fechas = $state<string[]>([fechaInicial ?? new Date().toLocaleDateString("sv-SE")]);
  let personas = $state<PersonaValidacion[]>([]);
  let procesando = $state<string | null>(null); // postulación que se está registrando en SIMA
  let cargando = $state(true);
  let busqueda = $state("");

  const iniciales = (nombre: string) =>
    nombre
      .split(" ")
      .slice(0, 2)
      .map((parte) => parte[0])
      .join("")
      .toUpperCase();

  // Selección: con el modo activo, tocar una tarjeta la marca; al terminar se copian nombre y cédula de las marcadas.
  let modoSeleccion = $state(false);
  let seleccion = $state<Record<string, PersonaValidacion>>({});
  const elegidas = $derived(Object.values(seleccion));

  // Última tarjeta marcada o desmarcada con un clic simple: el punto de partida del rango.
  let ancla: string | null = null;

  function alternar(persona: PersonaValidacion): void {
    if (persona.postulacion_id in seleccion) delete seleccion[persona.postulacion_id];
    else seleccion[persona.postulacion_id] = persona;
    ancla = persona.postulacion_id;
  }

  // Shift + clic: marca todas las tarjetas entre el ancla y la tocada (ambas incluidas).
  function marcarRango(persona: PersonaValidacion): void {
    const desde = enOrden.findIndex((p) => p.postulacion_id === ancla);
    const hasta = enOrden.findIndex((p) => p.postulacion_id === persona.postulacion_id);
    if (desde < 0 || hasta < 0) return alternar(persona);
    for (const p of enOrden.slice(Math.min(desde, hasta), Math.max(desde, hasta) + 1)) seleccion[p.postulacion_id] = p;
  }

  // Shift + clic en una tarjeta también abre el modo selección, sin pasar por el botón.
  function tocarTarjeta(e: MouseEvent, persona: PersonaValidacion): void {
    e.preventDefault();
    if (e.shiftKey && puedeSeleccionar) modoSeleccion = true;
    if (!modoSeleccion) alAbrirPersona(persona.fecha, persona.postulacion_id);
    else if (e.shiftKey) marcarRango(persona);
    else alternar(persona);
  }

  function alternarDia(items: { persona: PersonaValidacion }[]): void {
    const todas = items.every(({ persona }) => persona.postulacion_id in seleccion);
    for (const { persona } of items) {
      if (todas) delete seleccion[persona.postulacion_id];
      else seleccion[persona.postulacion_id] = persona;
    }
  }

  // Una línea por persona, "NOMBRE<tab>CÉDULA": pega en columnas en una hoja de cálculo y se lee bien en un chat.
  async function copiar(): Promise<boolean> {
    const texto = elegidas.map((p) => `${p.nombre}\t${p.cedula}`).join("\n");
    try {
      await navigator.clipboard.writeText(texto);
      toast.success(`Copiado: ${elegidas.length} ${elegidas.length === 1 ? "persona" : "personas"}`);
      return true;
    } catch {
      toast.error("No fue posible copiar al portapapeles");
      return false;
    }
  }

  // Enviar escribe a un tercero: la barra pide una confirmación antes de mandar el correo.
  let confirmando = $state<TipoCorreo | null>(null);
  let enviando = $state(false);
  const NOMBRE_CORREO: Record<TipoCorreo, string> = { predilabor: "Correo Predilabor", sies24: "Correo SIES24" };

  async function enviarCorreo(tipo: TipoCorreo): Promise<void> {
    enviando = true;
    try {
      const r = await enviarCorreoPersonas(tipo, elegidas.map((p) => p.postulacion_id));
      toast.success(`Correo enviado a ${r.destino} con ${r.enviadas} ${r.enviadas === 1 ? "persona" : "personas"}`);
      cancelarSeleccion();
    } catch (error) {
      confirmando = null;
      toast.error(error instanceof Error ? error.message : "No fue posible enviar el correo");
    } finally {
      enviando = false;
    }
  }

  // Lote diario a SIES24: contador de pendientes y envío manual con confirmación.
  let lote = $state<EstadoLoteSies24 | null>(null);
  let confirmandoLote = $state(false);
  let enviandoLote = $state(false);
  const pendientesLote = $derived(lote?.pendientes ?? 0);
  const sinDestino = $derived(lote !== null && !lote.destino_configurado);

  async function refrescarLote(): Promise<void> {
    try {
      lote = await cargarLoteSies24();
    } catch {
      lote = null; // sin contador el botón queda deshabilitado
    }
  }

  async function enviarLote(): Promise<void> {
    enviandoLote = true;
    try {
      const r = await enviarLoteSies24();
      toast.success(`${r.enviadas} ${r.enviadas === 1 ? "persona enviada" : "personas enviadas"}`);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible enviar a SIES24");
    } finally {
      confirmandoLote = false;
      enviandoLote = false;
      await refrescarLote();
    }
  }

  $effect(() => {
    if (puedeSeleccionar) void refrescarLote();
  });

  function cancelarSeleccion(): void {
    confirmando = null;
    modoSeleccion = false;
    seleccion = {};
    ancla = null;
  }

  const hechas = (etapas: { estado: string }[]) => etapas.filter((e) => e.estado !== "pendiente").length;

  // La pestaña se recuerda para no perderla al volver del detalle de una persona.
  const CLAVE_PESTANA = "validacion-personal:pestana";
  type Pestana = "pendientes" | "validadas";
  function pestanaGuardada(): Pestana {
    try {
      return sessionStorage.getItem(CLAVE_PESTANA) === "validadas" ? "validadas" : "pendientes";
    } catch {
      return "pendientes";
    }
  }
  let pestana = $state<Pestana>(pestanaGuardada());

  function cambiarPestana(nueva: Pestana): void {
    if (nueva === pestana) return;
    cancelarSeleccion(); // nadie que no se ve debe quedar elegido para un correo
    pestana = nueva;
    try {
      sessionStorage.setItem(CLAVE_PESTANA, nueva);
    } catch {
      // sin almacenamiento solo no se recuerda
    }
  }

  const encontradas = $derived.by(() => {
    const q = busqueda.trim().toLowerCase();
    return personas
      .filter((p) => !q || p.nombre.toLowerCase().includes(q) || p.cedula.includes(q))
      .map((persona) => ({
        persona,
        etapas: etapasDe(persona.etapas),
        psico: persona.psico,
      }));
  });

  const PESTANAS = $derived(
    (
      [
        { clave: "pendientes", etiqueta: "Pendientes" },
        { clave: "validadas", etiqueta: "Validadas" },
      ] as const
    ).map((p) => ({
      ...p,
      cuantas: encontradas.filter((v) => !!v.persona.mi_parte_lista === (p.clave === "validadas")).length,
    })),
  );
  const visibles = $derived(encontradas.filter((v) => !!v.persona.mi_parte_lista === (pestana === "validadas")));

  // Una sección por día de la semana elegida, en orden; la hora ordena dentro de cada día.
  const grupos = $derived.by(() => {
    const porDia = new Map<string, typeof visibles>();
    for (const v of visibles) porDia.set(v.persona.fecha, [...(porDia.get(v.persona.fecha) ?? []), v]);
    return [...porDia]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([fecha, items]) => ({ fecha, items: items.toSorted((x, y) => x.persona.hora.localeCompare(y.persona.hora)) }));
  });

  // Las tarjetas en el orden en que se ven: es el orden del rango que se marca con Shift.
  const enOrden = $derived(grupos.flatMap((g) => g.items.map((i) => i.persona)));

  const DIAS = ["Lun", "Mar", "Mié", "Jue", "Vie", "Sáb", "Dom"];
  const MESES = ["enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"];
  function etiquetaDia(f: string): string {
    const d = new Date(`${f}T00:00:00`);
    return `${DIAS[(d.getDay() + 6) % 7]} ${d.getDate()} de ${MESES[d.getMonth()]}`;
  }

  const conSima = $derived(personas.filter((p) => p.psico?.estado === "completado" && !p.psico.pdf_cargado).length);
  const conEntrevista = $derived(
    encontradas.filter((v) => v.etapas.find((e) => e.clave === "entrevista")?.estado !== "pendiente").length
  );

  let cargaVigente = 0;
  // Una sola petición trae a las personas de la semana con el estado de cada etapa.
  async function cargar(lunes: string | null): Promise<void> {
    const turno = ++cargaVigente;
    if (!lunes) {
      personas = [];
      cargando = false;
      return;
    }
    cargando = true;
    try {
      const lista = await cargarSemana(lunes);
      if (turno !== cargaVigente) return; // llegó una selección más nueva
      personas = lista;
    } catch (error) {
      if (turno !== cargaVigente) return;
      personas = [];
      toast.error(error instanceof Error ? error.message : "No fue posible leer las personas confirmadas");
    } finally {
      if (turno === cargaVigente) cargando = false;
    }
  }

  async function realizarProceso(persona: PersonaValidacion): Promise<void> {
    procesando = persona.postulacion_id;
    try {
      const resultado = await realizarPsicosensometrica(persona.postulacion_id);
      const completado = resultado.estado === "completado";
      const etapa = completado
        ? { estado: "completo" as const, detalle: "Registrada en SIMA" }
        : { estado: "reprobado" as const, detalle: "Error en SIMA" };
      personas = personas.map((p) =>
        p.postulacion_id === resultado.postulacion_id ? { ...p, psico: resultado, etapas: { ...p.etapas, psicosensometrica: etapa } } : p,
      );
      if (completado) toast.success(`${persona.nombre} quedó registrada en SIMA`);
      else toast.error(`SIMA no guardó a ${persona.nombre}: ${resultado.mensaje}`);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible realizar el proceso en SIMA");
    } finally {
      procesando = null;
    }
  }

  // El lunes de la semana elegida identifica el grupo de días; se carga al entrar y cuando el selector cambia de semana
  // (completar los días de la semana no la recarga: el lunes es el mismo).
  const lunes = $derived(fechas[0] ? lunesDe(fechas[0]) : null);
  $effect(() => {
    void cargar(lunes);
  });
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && modoSeleccion && cancelarSeleccion()} />

<div class="contenedor" class:seleccionando={modoSeleccion}>
  <div class="panel-resumen">
    <div class="textos">
      <span class="insignia"><HugeiconsIcon icon={UserGroupIcon} size={13} strokeWidth={2.2} /> Validación personal</span>
      <h2 class="titulo">Personas confirmadas</h2>
      <p class="descripcion">Verde: aprobada o completa. Rojo: reprobada. Gris: sin formato todavía.</p>
    </div>
    <div class="bloque-busqueda">
      {#if puedeSeleccionar}
        <div class="kpis">
          <span class="kpi">Confirmadas <strong>{personas.length}</strong></span>
          <span class="kpi">Con entrevista <strong>{conEntrevista}</strong></span>
          <span class="kpi kpi-verde">En SIMA <strong>{conSima}</strong></span>
        </div>
      {/if}
      <div class="filtros">
        <SelectorDiasCitacion bind:fechas />
        <input class="buscador" type="search" placeholder="Buscar por nombre o cédula" bind:value={busqueda} aria-label="Buscar" />
        {#if puedeSeleccionar}
          <button
            type="button"
            class="boton-seleccionar"
            class:activo={modoSeleccion}
            aria-pressed={modoSeleccion}
            title="Seleccionar personas (también: Shift + clic en una tarjeta)"
            onclick={() => (modoSeleccion ? cancelarSeleccion() : (modoSeleccion = true))}
          >
            <HugeiconsIcon icon={modoSeleccion ? Cancel01Icon : CheckmarkSquare02Icon} size={15} strokeWidth={2.2} />
            <span>{modoSeleccion ? "Cancelar selección" : "Seleccionar"}</span>
          </button>
        {/if}
      </div>
      {#if puedeSeleccionar}
        <div class="lote-sies24">
          {#if confirmandoLote}
            <span class="lote-aviso" role="alert">Se enviarán {pendientesLote} {pendientesLote === 1 ? "persona" : "personas"} que aún no se han enviado</span>
            <button type="button" class="boton-seleccionar" disabled={enviandoLote} onclick={() => (confirmandoLote = false)}>Volver</button>
            <button type="button" class="boton-seleccionar activo" disabled={enviandoLote} onclick={() => void enviarLote()}>
              {enviandoLote ? "Enviando…" : "Sí, enviar"}
            </button>
          {:else}
            <button
              type="button"
              class="boton-seleccionar"
              disabled={pendientesLote === 0 || sinDestino || enviandoLote}
              title={sinDestino ? "No hay un destino de correo configurado para SIES24" : pendientesLote === 0 ? "No hay personas pendientes" : "Enviar a SIES24 las personas pendientes"}
              aria-label={`Enviar a SIES24 pendientes: ${pendientesLote}`}
              onclick={() => (confirmandoLote = true)}
            >
              <HugeiconsIcon icon={Mail01Icon} size={15} strokeWidth={2.2} />
              <span>Enviar a SIES24 pendientes</span>
              <span class="badge-lote" data-testid="pendientes-sies24">{pendientesLote}</span>
            </button>
          {/if}
          <small class="lote-ayuda">Envío automático lunes a viernes 5:00 p. m.</small>
        </div>
      {/if}
    </div>
  </div>

  <div class="pestanas" role="group" aria-label="Estado de mi validación">
    {#each PESTANAS as p (p.clave)}
      <button
        type="button"
        class="pestana"
        class:activa={pestana === p.clave}
        aria-pressed={pestana === p.clave}
        onclick={() => cambiarPestana(p.clave)}
      >
        <span>{p.etiqueta}</span>
        {#if !cargando}<span class="cuenta-pestana">{p.cuantas}</span>{/if}
      </button>
    {/each}
  </div>

  {#if cargando}
    <div class="grilla" aria-busy="true" aria-label="Cargando personas confirmadas">
      {#each Array(6) as _, i (i)}
        <div class="tarjeta">
          <div class="fila-superior">
            <Esqueleto ancho="84px" alto="20px" radio="999px" />
            <Esqueleto ancho="52px" alto="20px" radio="999px" />
          </div>
          <div class="cabecera-persona">
            <Esqueleto ancho="56px" alto="56px" radio="18px" />
            <div class="identidad esq-identidad">
              <Esqueleto ancho="70%" />
              <Esqueleto ancho="40%" />
              <Esqueleto ancho="55%" />
            </div>
          </div>
          <Esqueleto alto="46px" radio="14px" />
          <div class="pie-persona">
            <Esqueleto alto="36px" radio="14px" />
            <Esqueleto alto="36px" radio="14px" />
          </div>
        </div>
      {/each}
    </div>
  {:else if visibles.length === 0}
    <div class="vacio" role="status">
      <span class="insignia-vacio"><HugeiconsIcon icon={UserGroupIcon} size={22} strokeWidth={2} /></span>
      {#if encontradas.length > 0}
        {#if pestana === "pendientes"}
          <strong>Nada pendiente</strong>
          <p>Ya completaste tu parte con las personas que se muestran.</p>
        {:else}
          <strong>Aún no hay validadas</strong>
          <p>Aquí aparecen las personas cuando completas tu parte.</p>
        {/if}
      {:else if personas.length > 0}
        <strong>Sin resultados</strong>
        <p>Ninguna persona coincide con la búsqueda.</p>
      {:else}
        <strong>Aún no hay personas</strong>
        <p>Prueba con otra semana desde el selector de días.</p>
      {/if}
    </div>
  {:else}
    {#each grupos as grupo (grupo.fecha)}
    <section class="grupo-dia" aria-label={etiquetaDia(grupo.fecha)}>
      <div class="divisor entra">
        <span class="nombre-grupo">{etiquetaDia(grupo.fecha)}</span>
        <span class="linea" aria-hidden="true"></span>
        {#if modoSeleccion}
          <button type="button" class="enlace-dia" onclick={() => alternarDia(grupo.items)}>
            {grupo.items.every(({ persona }) => persona.postulacion_id in seleccion) ? "Quitar el día" : "Elegir el día"}
          </button>
        {/if}
        <span class="cuenta-grupo">{grupo.items.length} {grupo.items.length === 1 ? "persona" : "personas"}</span>
      </div>
    <div class="grilla">
      {#each grupo.items as { persona, etapas, psico }, i (persona.postulacion_id)}
        {@const sinFormulario = etapas.find((e) => e.clave === "entrevista")?.estado === "pendiente"}
        {@const reprobada = etapas.some((e) => e.estado === "reprobado")}
        {@const completa = hechas(etapas) === etapas.length}
        {@const marcada = persona.postulacion_id in seleccion}
        <article class="tarjeta entra" class:marcada style:animation-delay="{Math.min(i, 8) * 45}ms">
          <div class="fila-superior">
            <span class="pildora" class:pildora-ok={completa} class:pildora-mal={reprobada}>
              {#if completa}<HugeiconsIcon icon={CheckmarkCircle02Icon} size={12} strokeWidth={2.3} />{/if}
              {hechas(etapas)} de {etapas.length} etapas
            </span>
            <span class="etiqueta-meta"><HugeiconsIcon icon={Clock01Icon} size={11} strokeWidth={2.3} /> {fechas.length > 1 ? `${persona.fecha.slice(5)} · ` : ""}{persona.hora}</span>
          </div>

          <div class="cabecera-persona">
            <span class="avatar" class:seleccionable={modoSeleccion} class:marcada aria-hidden="true">
              {#if marcada}<HugeiconsIcon icon={Tick02Icon} size={22} strokeWidth={2.6} />{:else}{iniciales(persona.nombre)}{/if}
            </span>
            <div class="identidad">
              <h4>
                <a
                  class="abrir"
                  href={`/dashboard/validacion-personal/${persona.fecha}/${persona.postulacion_id}`}
                  onmousedown={(e) => e.shiftKey && e.preventDefault()}
                  onclick={(e) => tocarTarjeta(e, persona)}>{persona.nombre}</a
                >
              </h4>
              <span class="subtitulo">C.C. {persona.cedula}</span>
              <span class="vacante" title={persona.vacante_titulo}>{persona.vacante_titulo}</span>
            </div>
          </div>

          <div class="bloque-etapas" aria-label="Estado de cada etapa">
            {#each etapas as etapa (etapa.clave)}
              <div class="item-etapa" title={etapa.detalle ? `${etapa.etiqueta}: ${etapa.detalle}` : etapa.etiqueta}>
                <span class="barra {etapa.estado}"></span>
                <span class="nombre-etapa" class:oscuro={etapa.estado !== "pendiente"}>{ETIQUETA_CORTA[etapa.clave] ?? etapa.etiqueta}</span>
              </div>
            {/each}
          </div>

          {#if psico && !psico.pdf_cargado}
            <details class="sima" open={psico.estado === "error"}>
              <summary>SIMA · {psico.estado === "completado" ? "registrada" : "error"} · {psico.mensaje}</summary>
              {#if psico.tiene_captura}
                <a href={urlCapturaPsicosensometrica(psico.postulacion_id, psico.registrada_en)} target="_blank" rel="noopener">
                  <img
                    src={urlCapturaPsicosensometrica(psico.postulacion_id, psico.registrada_en)}
                    alt="Formulario de SIMA lleno antes de guardar"
                    loading="lazy"
                  />
                </a>
              {/if}
            </details>
          {/if}

          <div class="pie-persona">
            {#if psico?.estado !== "completado"}
              <button
                type="button"
                class="boton-proceso boton-premium"
                disabled={procesando !== null || sinFormulario}
                title={sinFormulario ? "Falta el formulario de selección" : "Registrar la prueba psicosensométrica en SIMA"}
                onclick={() => realizarProceso(persona)}
              >
                {procesando === persona.postulacion_id ? "Procesando en SIMA…" : "Realizar proceso"}
              </button>
            {/if}
            <button type="button" class="boton-detalle" onclick={() => alAbrirPersona(persona.fecha, persona.postulacion_id)}>
              <HugeiconsIcon icon={EyeIcon} size={14} strokeWidth={2.2} />
              <span>Ver detalle</span>
            </button>
          </div>
        </article>
      {/each}
    </div>
    </section>
    {/each}
  {/if}

  {#if modoSeleccion}
    <div class="barra-seleccion" role="region" aria-label="Selección de personas">
      <div class="identidad-barra">
        <span class="insignia-barra"><HugeiconsIcon icon={UserGroupIcon} size={19} strokeWidth={2.1} /></span>
        <div class="textos-barra">
          <span class="titulo-barra">{elegidas.length} {elegidas.length === 1 ? "seleccionada" : "seleccionadas"}</span>
          {#if confirmando}
            <span class="subtitulo-barra">¿Enviar {NOMBRE_CORREO[confirmando]} con {elegidas.length === 1 ? "esta persona" : `estas ${elegidas.length} personas`}?</span>
          {:else}
            <span class="subtitulo-barra"><kbd>Shift</kbd> + clic para marcar un rango</span>
          {/if}
        </div>
      </div>
      <div class="acciones-barra">
        {#if confirmando}
          <button type="button" class="accion-barra" disabled={enviando} onclick={() => (confirmando = null)}>
            <span>Volver</span>
          </button>
          <button type="button" class="accion-barra principal" disabled={enviando} onclick={() => void enviarCorreo(confirmando!)}>
            <HugeiconsIcon icon={Tick02Icon} size={14} strokeWidth={2.4} /><span>{enviando ? "Enviando…" : "Sí, enviar"}</span>
          </button>
        {:else}
          <button type="button" class="accion-barra" disabled={elegidas.length === 0} onclick={() => void copiar()}>
            <HugeiconsIcon icon={Copy01Icon} size={14} strokeWidth={2.2} /><span>Copiar</span>
          </button>
          <button type="button" class="accion-barra principal" disabled={elegidas.length === 0} onclick={() => (confirmando = "predilabor")}>
            <HugeiconsIcon icon={Mail01Icon} size={14} strokeWidth={2.4} /><span>Correo Predilabor</span>
          </button>
          <button type="button" class="accion-barra principal" disabled={elegidas.length === 0} onclick={() => (confirmando = "sies24")}>
            <HugeiconsIcon icon={Mail01Icon} size={14} strokeWidth={2.4} /><span>Correo SIES24</span>
          </button>
        {/if}
        <button type="button" class="accion-barra cerrar" disabled={enviando} onclick={cancelarSeleccion} aria-label="Cancelar la selección">
          <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
        </button>
      </div>
    </div>
  {/if}
</div>

<style>
  .contenedor {
    padding: 26px 32px 42px;
    display: flex;
    flex-direction: column;
    gap: 24px;
  }

  .panel-resumen {
    background: #ffffff;
    border-radius: 26px;
    padding: 24px 28px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 20px;
    box-shadow: 0 12px 32px -12px rgba(44, 62, 80, 0.06);
  }

  .textos {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-width: 560px;
  }

  .insignia {
    align-self: flex-start;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 12px;
    border-radius: 999px;
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-size: 11px;
    font-weight: 700;
  }

  .titulo {
    font-size: 21px;
    font-weight: 700;
    color: var(--color-texto-dark);
    letter-spacing: -0.01em;
  }

  .descripcion {
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-grey);
    line-height: 1.45;
  }

  .bloque-busqueda {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 12px;
    flex: 1;
    min-width: 300px;
  }

  .kpis,
  .filtros {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 10px;
  }

  .kpi {
    background: var(--color-fondo-soft);
    padding: 7px 14px;
    border-radius: 14px;
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 11.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .kpi strong {
    font-size: 14px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .kpi-verde {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .kpi-verde strong {
    color: var(--color-primario);
  }

  .buscador {
    width: 260px;
    max-width: 100%;
    padding: 11px 16px;
    border-radius: 14px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-texto-dark);
  }

  .vacio {
    align-self: center;
    max-width: 460px;
    margin: 28px 0;
    padding: 28px 26px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    text-align: center;
  }

  .vacio strong {
    font-size: 15px;
    font-weight: 800;
    letter-spacing: -0.01em;
    color: var(--color-texto-dark);
  }

  .vacio p {
    font-size: 12.5px;
    font-weight: 500;
    line-height: 1.5;
    color: var(--color-texto-grey);
  }

  .insignia-vacio {
    width: 48px;
    height: 48px;
    border-radius: 16px;
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    margin-bottom: 4px;
  }

  .grupo-dia {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .grupo-dia + .grupo-dia {
    margin-top: 10px;
  }

  /* Línea que separa a las personas de cada día. */
  .divisor {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .nombre-grupo {
    font-size: 13px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .linea {
    flex: 1;
    height: 1px;
    background: rgba(44, 62, 80, 0.08);
  }

  .cuenta-grupo {
    padding: 3px 10px;
    border-radius: 999px;
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-size: 10.5px;
    font-weight: 700;
  }

  .grilla {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
    gap: 16px;
  }

  .tarjeta {
    position: relative;
    background: #ffffff;
    border-radius: 22px;
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    box-shadow:
      0 0 0 1px rgba(44, 62, 80, 0.05),
      0 10px 28px -14px rgba(44, 62, 80, 0.14);
  }

  .seleccionando .tarjeta {
    user-select: none;
  }

  .tarjeta.marcada {
    box-shadow:
      0 0 0 2px var(--color-primario),
      0 16px 34px -14px rgba(var(--vs-primary-raw), 0.35);
  }

  /* Misma entrada que el resto de la app: sube y aparece, escalonada por tarjeta. */
  .entra {
    animation: entrada-tarjeta 0.42s cubic-bezier(0.32, 0.72, 0, 1) both;
  }

  @keyframes entrada-tarjeta {
    from {
      opacity: 0;
      transform: translateY(12px);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .entra {
      animation: none;
    }
  }

  .esq-identidad {
    flex: 1;
    gap: 9px;
  }

  .fila-superior {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .pildora {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 4px 10px;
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
    padding: 4px 9px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font-size: 10px;
    font-weight: 700;
  }

  .cabecera-persona {
    display: flex;
    align-items: center;
    gap: 13px;
  }

  .avatar {
    display: grid;
    place-items: center;
    width: 56px;
    height: 56px;
    flex-shrink: 0;
    border-radius: 18px;
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
    font-size: 17px;
    font-weight: 700;
    transition:
      background-color 0.2s ease,
      color 0.2s ease,
      transform 0.2s ease;
  }

  /* En modo selección el avatar hace de casilla: anillo punteado y, marcada, relleno con una palomita. */
  .avatar.seleccionable {
    outline: 2px dashed rgba(var(--vs-primary-raw), 0.45);
    outline-offset: 2px;
  }

  .avatar.marcada {
    background: var(--color-primario);
    color: #ffffff;
    outline-style: solid;
    transform: scale(1.04);
  }

  .identidad {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }

  .identidad h4 {
    font-size: 14px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.01em;
    color: var(--color-texto-dark);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* El enlace cubre toda la tarjeta; los botones y el detalle de SIMA quedan por encima para seguir siendo clicables. */
  .abrir {
    color: inherit;
    text-decoration: none;
  }

  .abrir::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: 22px;
  }

  .abrir:focus-visible {
    outline: none;
  }

  .abrir:focus-visible::after {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .subtitulo {
    align-self: flex-start;
    padding: 2px 8px;
    border-radius: 8px;
    background: var(--color-fondo-soft);
    font-size: 11px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    color: var(--color-texto-dark);
  }

  .vacante {
    font-size: 10.5px;
    color: #8a97a4;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .bloque-etapas {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 5px;
    background: var(--color-fondo-soft);
    padding: 10px;
    border-radius: 14px;
  }

  .item-etapa {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }

  .nombre-etapa {
    font-size: 8.5px;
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
  .barra.aprobado {
    background: var(--color-primario);
  }

  .barra.reprobado {
    background: #ef4444;
  }

  .sima {
    position: relative;
    z-index: 1;
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .sima summary {
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .sima img {
    display: block;
    width: 100%;
    margin-top: 10px;
    border-radius: 12px;
  }

  .pie-persona {
    position: relative;
    z-index: 1;
    margin-top: auto;
    display: flex;
    gap: 8px;
  }

  .boton-proceso,
  .boton-detalle {
    flex: 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 9px 14px;
    font-size: 12px;
    font-weight: 700;
  }

  .boton-detalle {
    border-radius: 14px;
    background: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-detalle:hover {
    background: rgba(var(--vs-primary-raw), 0.18);
  }

  .boton-seleccionar {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 10px 16px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .boton-seleccionar:hover {
    background: #e9eef2;
  }

  .boton-seleccionar.activo {
    background: var(--color-primario);
    color: #ffffff;
  }

  .boton-seleccionar:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  .lote-sies24 {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 10px;
  }

  .lote-aviso {
    font-size: 12.5px;
    font-weight: 600;
    color: var(--color-texto-dark);
  }

  .lote-ayuda {
    font-size: 11px;
    color: var(--color-texto-grey);
  }

  .badge-lote {
    min-width: 20px;
    padding: 1px 7px;
    border-radius: 999px;
    background: var(--color-primario);
    color: #ffffff;
    font-size: 11px;
    text-align: center;
  }

  .enlace-dia {
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 10.5px;
    font-weight: 700;
    cursor: pointer;
  }

  .enlace-dia:hover {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  /* Barra flotante: misma tarjeta blanca del panel de Configuración; se queda al pie mientras se recorre la lista. */
  .barra-seleccion {
    position: sticky;
    bottom: 18px;
    z-index: 20;
    align-self: center;
    display: flex;
    align-items: center;
    gap: 22px;
    max-width: 100%;
    padding: 10px 10px 10px 14px;
    border-radius: 30px;
    background: #ffffff;
    box-shadow:
      0 0 0 1px rgba(44, 62, 80, 0.05),
      0 16px 36px -10px rgba(15, 23, 42, 0.22);
    animation: entrada-barra 0.32s cubic-bezier(0.32, 0.72, 0, 1) both;
  }

  @keyframes entrada-barra {
    from {
      opacity: 0;
      transform: translateY(14px);
    }
  }

  .identidad-barra {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
  }

  .insignia-barra {
    width: 38px;
    height: 38px;
    border-radius: 13px;
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .textos-barra {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .titulo-barra {
    font-size: 13.5px;
    font-weight: 800;
    letter-spacing: -0.01em;
    color: var(--color-texto-dark);
    white-space: nowrap;
  }

  .subtitulo-barra {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
    white-space: nowrap;
  }

  .subtitulo-barra kbd {
    padding: 1px 6px;
    border-radius: 6px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font: inherit;
    font-weight: 700;
  }

  .acciones-barra {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  @media (max-width: 720px) {
    .barra-seleccion {
      flex-direction: column;
      align-items: stretch;
      gap: 10px;
      border-radius: 26px;
    }

    .subtitulo-barra {
      display: none;
    }
  }

  .accion-barra {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    height: 38px;
    padding: 0 16px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .accion-barra:hover:not(:disabled) {
    background: #e9eef2;
  }

  .accion-barra:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .accion-barra.principal {
    background: var(--color-primario);
    color: #ffffff;
  }

  .accion-barra.principal:hover:not(:disabled) {
    background: var(--color-primario);
    filter: brightness(1.08);
  }

  .accion-barra.cerrar {
    width: 38px;
    padding: 0;
    color: #64748b;
  }
  .pestanas {
    align-self: flex-start;
    display: inline-flex;
    gap: 4px;
    padding: 4px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
  }

  .pestana {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 8px 18px;
    border: none;
    border-radius: 999px;
    background: transparent;
    color: var(--color-texto-dark);
    font-size: 12.5px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .pestana.activa {
    background: var(--color-primario);
    color: #ffffff;
  }

  .pestana:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .cuenta-pestana {
    min-width: 20px;
    padding: 1px 6px;
    border-radius: 999px;
    background: #ffffff;
    color: var(--color-texto-dark);
    font-size: 11px;
    text-align: center;
  }

</style>
