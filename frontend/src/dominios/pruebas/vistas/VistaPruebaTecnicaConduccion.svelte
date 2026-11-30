<script lang="ts">
  import { fade, fly } from "svelte/transition";
  import toast from "svelte-french-toast";
  import SelectorPersonalizado from "../../../compartido/componentes/SelectorPersonalizado.svelte";
  import CampoFechaPersonalizado from "../../../compartido/componentes/CampoFechaPersonalizado.svelte";
  import { entrarPagina, salirPagina } from "../../../compartido/animaciones/transicionPagina";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Tick02Icon, Clock01Icon, CheckmarkCircle02Icon, UserGroupIcon } from "@hugeicons/core-free-icons";
  import { LICENCIAS_DISPONIBLES } from "../../configuracion/modelos/parametrosAceptacion";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import SelectorDiasCitacion from "../../validacionPersonal/componentes/SelectorDiasCitacion.svelte";
  import { cargarPersonasDelDia, type PersonaCitada } from "../servicios/personasPruebaConduccion";
  import {
    cargarPruebasConduccionDelDia,
    enviarPruebaConduccion,
    type PruebaConduccion,
  } from "../servicios/pruebaTecnicaConduccion";
  import ResultadoPruebaConduccion from "../componentes/ResultadoPruebaConduccion.svelte";
  import { cargarResultadosFormularioSeleccion, type FormularioRegistrado } from "../../seleccion/servicios/formularioSeleccion";
  import {
    CRITERIOS_EVALUACION,
    ESTADOS_EMOCIONALES,
    PISTA_PRUEBA_CONDUCCION,
    validarRegistroPruebaTecnica,
    type RegistroPruebaTecnica,
  } from "../modelos/pruebaTecnicaConduccion";

  type PersonaDelDia = PersonaCitada & { fecha: string };

  const formatearFecha = (iso: string, opciones: Intl.DateTimeFormatOptions) =>
    new Date(`${iso}T00:00:00`).toLocaleDateString("es-CO", opciones);

  const iniciales = (nombre: string) =>
    nombre
      .split(" ")
      .slice(0, 2)
      .map((parte) => parte[0])
      .join("")
      .toUpperCase();


  const DIAS = ["Lun", "Mar", "Mié", "Jue", "Vie", "Sáb", "Dom"];
  const etiquetaDia = (f: string) => {
    const d = new Date(`${f}T00:00:00`);
    return `${DIAS[(d.getDay() + 6) % 7]} ${formatearFecha(f, { day: "numeric", month: "long" })}`;
  };

  // Días de la semana elegida en el selector (AAAA-MM-DD, hora local); el selector los completa al leer la agenda.
  let fechas = $state<string[]>([new Date().toLocaleDateString("sv-SE")]);
  let personas = $state<PersonaDelDia[]>([]);
  let cargandoPersonas = $state(true);
  let busqueda = $state("");
  let personaElegida = $state<PersonaDelDia | null>(null);
  // 1 al abrir a una persona (la vista entra por la derecha), -1 al volver a la lista.
  let sentido = $state(1);
  const volverALista = () => {
    sentido = -1;
    personaElegida = null;
  };
  // Formatos ya diligenciados del día: si la persona elegida tiene uno, se muestra en vez del formulario.
  let pruebas = $state<PruebaConduccion[]>([]);
  // Formularios de selección: de ahí salen nombres y celular tal como los escribió la persona.
  let formularios = $state<FormularioRegistrado[]>([]);
  let guardando = $state(false);
  const filtradas = $derived.by(() => {
    const q = busqueda.trim().toLowerCase();
    return personas.filter((p) => !q || p.nombre.toLowerCase().includes(q) || p.cedula.includes(q));
  });
  const diligenciada = (p: PersonaCitada) => pruebas.some((x) => x.postulacion_id === p.postulacion_id);
  const hechas = $derived(personas.filter(diligenciada).length);

  // Una sección por día de la semana, en orden; la hora ordena dentro de cada día.
  const grupos = $derived.by(() => {
    const porDia = new Map<string, PersonaDelDia[]>();
    for (const p of filtradas) porDia.set(p.fecha, [...(porDia.get(p.fecha) ?? []), p]);
    return [...porDia]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([fecha, items]) => ({ fecha, items: items.toSorted((x, y) => x.hora.localeCompare(y.hora)) }));
  });

  const pruebaDeElegida = $derived(
    personaElegida ? (pruebas.find((p) => p.postulacion_id === personaElegida?.postulacion_id) ?? null) : null,
  );

  let borrador = $state<RegistroPruebaTecnica>({
    nombres: "",
    fechaPrueba: new Date().toISOString().slice(0, 10),
    telefono: "",
    cedula: "",
    edad: null,
    categoriaLicencia: "",
    fechaVencimientoLicencia: "",
    anosExperiencia: null,
    empresas: "",
    vehiculos: "",
    criterios: {},
    estadoEmocional: [],
  });
  // Secciones del formato, como en el formulario de selección. Los criterios sin marcar llegan como `c<n>`.
  const esCriterio = (clave: string) => /^c\d+$/.test(clave);
  const PASOS = [
    { titulo: "Datos del aspirante", incluye: (clave: string) => !esCriterio(clave) },
    { titulo: "Prueba de pista y criterios", incluye: esCriterio },
    { titulo: "Estado emocional", incluye: () => false },
  ];
  const reducido = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  const opcionesLicencia = LICENCIAS_DISPONIBLES.map((l) => ({ valor: l, etiqueta: l }));

  // 1 avanza (la sección entra por la derecha), -1 retrocede (entra por la izquierda).
  let paso = $state(0);
  let direccion = $state(1);
  const entrada = $derived({ x: reducido ? 0 : 32 * direccion, duration: reducido ? 0 : 280, delay: reducido ? 0 : 140 });
  const salida = { duration: reducido ? 0 : 120 };
  const esUltimo = $derived(paso === PASOS.length - 1);

  // Los errores se muestran tras el primer intento de avanzar; desde ahí se actualizan en vivo.
  let intentado = $state(false);

  const errores = $derived(validarRegistroPruebaTecnica($state.snapshot(borrador)));
  const erroresDePaso = (i: number) => Object.keys(errores).filter(PASOS[i].incluye);
  const visibles = $derived(intentado ? errores : {});

  function cambiarPaso(nuevo: number): void {
    direccion = nuevo > paso ? 1 : -1;
    paso = nuevo;
    intentado = false;
    document.querySelector(".area-principal")?.scrollTo({ top: 0, behavior: "smooth" });
  }

  let cargaVigente = 0;
  async function cargar(dias: string[]): Promise<void> {
    const turno = ++cargaVigente;
    cargandoPersonas = true;
    try {
      const [porDia, pruebasDias, forms] = await Promise.all([
        Promise.all(dias.map((d) => cargarPersonasDelDia(d).then((ps) => ps.map((p) => ({ ...p, fecha: d }))))),
        Promise.all(dias.map((d) => cargarPruebasConduccionDelDia(d))),
        // Sin formularios se autocompleta con lo que ya trae la persona citada.
        cargarResultadosFormularioSeleccion().catch(() => []),
      ]);
      if (turno !== cargaVigente) return; // llegó una selección más nueva
      personas = porDia.flat();
      pruebas = pruebasDias.flat();
      formularios = forms;
    } catch {
      if (turno !== cargaVigente) return;
      personas = [];
      pruebas = [];
      toast.error("No se pudo leer a las personas de esa semana");
    } finally {
      if (turno === cargaVigente) cargandoPersonas = false;
    }
  }

  // Carga al entrar y cada vez que el selector cambia de semana.
  $effect(() => {
    void cargar([...fechas]);
  });

  function elegirPersona(persona: PersonaDelDia): void {
    // Para conducir un bus importa la C2 o la C3: si tiene C3 se registra C3, y el vencimiento es la fecha más
    // lejana entre las dos (AAAA-MM-DD se compara como texto). Sin ninguna, se toma la primera que tenga.
    const buses = persona.licencias.filter((l) => l.categoria === "C2" || l.categoria === "C3");
    const categoria = buses.some((l) => l.categoria === "C3") ? "C3" : (buses[0] ?? persona.licencias[0])?.categoria ?? "";
    const vencimiento = buses.length
      ? buses.reduce((mayor, l) => ((l.fecha_vencimiento ?? "") > mayor ? (l.fecha_vencimiento ?? "") : mayor), "")
      : (persona.licencias[0]?.fecha_vencimiento ?? "");
    const r = formularios.find((f) => f.respuestas.numero_identificacion === persona.cedula)?.respuestas;
    const nombreFormulario = r
      ? [r.primer_nombre, r.segundo_nombre, r.primer_apellido, r.segundo_apellido].filter(Boolean).join(" ")
      : "";
    sentido = 1;
    personaElegida = persona;
    document.querySelector(".area-principal")?.scrollTo({ top: 0 });
    borrador.nombres = nombreFormulario || persona.nombre;
    borrador.cedula = persona.cedula;
    borrador.telefono = r?.celular || persona.telefono || "";
    borrador.edad = persona.edad;
    borrador.fechaPrueba = persona.fecha;
    borrador.categoriaLicencia = categoria;
    borrador.fechaVencimientoLicencia = vencimiento;
    borrador.anosExperiencia =
      persona.experiencia_conduccion_meses === null ? null : Math.floor(persona.experiencia_conduccion_meses / 12);
    borrador.empresas = persona.empresas_conduccion.join(", ");
    paso = 0;
    intentado = false;
  }

  async function refrescarPruebas(): Promise<void> {
    try {
      pruebas = (await Promise.all(fechas.map((d) => cargarPruebasConduccionDelDia(d)))).flat();
    } catch {
      toast.error("No se pudieron leer los formatos guardados");
    }
  }

  async function enviar(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    intentado = true;
    if (!personaElegida || guardando) return;
    if (!esUltimo) {
      if (erroresDePaso(paso).length) toast.error("Completa esta sección para continuar");
      else cambiarPaso(paso + 1);
      return;
    }
    // Antes de guardar se revisan todas las secciones, por si quedó alguna sin responder.
    const pendiente = PASOS.findIndex((_, i) => erroresDePaso(i).length > 0);
    if (pendiente >= 0) {
      cambiarPaso(pendiente);
      intentado = true;
      toast.error("Revisa las secciones marcadas");
      return;
    }
    guardando = true;
    try {
      await enviarPruebaConduccion({
        postulacion_id: personaElegida.postulacion_id,
        nombres: borrador.nombres,
        fecha_prueba: borrador.fechaPrueba,
        telefono: borrador.telefono,
        cedula: borrador.cedula,
        edad: borrador.edad ?? 0,
        categoria_licencia: borrador.categoriaLicencia,
        vencimiento_licencia: borrador.fechaVencimientoLicencia,
        anos_experiencia: borrador.anosExperiencia ?? 0,
        empresas: borrador.empresas,
        vehiculos: borrador.vehiculos,
        criterios: $state.snapshot(borrador.criterios),
        estado_emocional: $state.snapshot(borrador.estadoEmocional),
      });
      toast.success("Formato guardado correctamente");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible guardar el formato");
    } finally {
      guardando = false;
      // Al guardarse, la persona pasa a mostrar sus resultados; si ya estaba guardado, también se actualiza la lista.
      await refrescarPruebas();
    }
  }
</script>

<div class="escena">
{#if personaElegida === null}
  <div class="vista contenedor-lista" in:entrarPagina={() => sentido} out:salirPagina={() => sentido}>
    <div class="panel-resumen">
      <div class="textos">
        <span class="insignia"><HugeiconsIcon icon={UserGroupIcon} size={13} strokeWidth={2.2} /> Pruebas PESV</span>
        <h2 class="titulo">Personas citadas</h2>
        <p class="descripcion">Elige la semana y selecciona a la persona para diligenciar el formato de la prueba técnica.</p>
      </div>
      <div class="bloque-busqueda">
        <div class="kpis">
          <span class="kpi">Citadas <strong>{personas.length}</strong></span>
          <span class="kpi kpi-verde">Diligenciados <strong>{hechas}</strong></span>
          <span class="kpi">Pendientes <strong>{personas.length - hechas}</strong></span>
        </div>
        <div class="filtros">
          <SelectorDiasCitacion bind:fechas />
          <input class="buscador" type="search" placeholder="Buscar por nombre o cédula" bind:value={busqueda} aria-label="Buscar" />
        </div>
      </div>
    </div>

    {#if cargandoPersonas}
      <div class="grilla" aria-busy="true" aria-label="Cargando personas citadas">
        {#each Array(6) as _, i (i)}
          <div class="tarjeta-lista">
            <div class="fila-superior">
              <Esqueleto ancho="84px" alto="20px" radio="999px" />
              <Esqueleto ancho="52px" alto="20px" radio="999px" />
            </div>
            <div class="cabecera-persona">
              <Esqueleto ancho="56px" alto="56px" radio="18px" />
              <div class="datos-persona esq-datos">
                <Esqueleto ancho="70%" />
                <Esqueleto ancho="40%" />
              </div>
            </div>
          </div>
        {/each}
      </div>
    {:else if filtradas.length === 0}
      <p class="vacio">{personas.length === 0 ? "Nadie confirmó su asistencia para esta semana." : "Ninguna persona coincide con la búsqueda."}</p>
    {:else}
      {#each grupos as grupo (grupo.fecha)}
        <section class="grupo-dia" aria-label={etiquetaDia(grupo.fecha)}>
          <div class="divisor entra">
            <span class="nombre-grupo">{etiquetaDia(grupo.fecha)}</span>
            <span class="linea" aria-hidden="true"></span>
            <span class="cuenta-grupo">{grupo.items.length} {grupo.items.length === 1 ? "persona" : "personas"}</span>
          </div>
          <div class="grilla">
            {#each grupo.items as persona, i (persona.postulacion_id)}
              {@const hecha = diligenciada(persona)}
              <button
                type="button"
                class="tarjeta-lista persona entra"
                style:animation-delay="{Math.min(i, 8) * 45}ms"
                onclick={() => elegirPersona(persona)}
              >
                <span class="fila-superior">
                  <span class="estado-prueba" class:diligenciada={hecha}>
                    {#if hecha}<HugeiconsIcon icon={CheckmarkCircle02Icon} size={12} strokeWidth={2.3} />{/if}
                    {hecha ? "Diligenciado" : "Pendiente"}
                  </span>
                  <span class="etiqueta-meta"><HugeiconsIcon icon={Clock01Icon} size={11} strokeWidth={2.3} /> {persona.hora}</span>
                </span>
                <span class="cabecera-persona">
                  <span class="avatar" aria-hidden="true">
                    {#if persona.foto_url}
                      <img src={persona.foto_url} alt="" referrerpolicy="no-referrer" />
                    {:else}
                      {iniciales(persona.nombre)}
                    {/if}
                  </span>
                  <span class="datos-persona">
                    <b>{persona.nombre}</b>
                    <small>C.C. {persona.cedula}</small>
                  </span>
                </span>
              </button>
            {/each}
          </div>
        </section>
      {/each}
    {/if}
  </div>
{:else}
<div class="vista" in:entrarPagina={() => sentido} out:salirPagina={() => sentido}>
{#if pruebaDeElegida && personaElegida}
<ResultadoPruebaConduccion prueba={pruebaDeElegida} persona={personaElegida} alVolver={volverALista} />
{:else}
<form class="pagina" onsubmit={enviar} novalidate>
  <header class="encabezado">
    <span class="etiqueta">PRUEBAS PESV</span>
    <h2>Formato prueba técnica de conducción</h2>
    <p class="instrucciones">
      Aspirante: <b>{personaElegida?.nombre}</b>. Los datos llegan llenos desde su formulario de selección y la licencia del
      RUNT; revísalos antes de continuar. Los campos con * son obligatorios.
    </p>
    <button type="button" class="volver" onclick={volverALista}>← Volver a la lista</button>
  </header>

  <nav class="pasos" aria-label="Secciones del formato">
    <span class="pasos-texto">Sección {paso + 1} de {PASOS.length}: <b>{PASOS[paso].titulo}</b></span>
    <div class="pasos-barra" aria-hidden="true">
      {#each PASOS as _, i (i)}<span class:hecho={i <= paso}></span>{/each}
    </div>
  </nav>

  {#key paso}
    <div class="paso" in:fly={entrada} out:fade={salida}>
      {#if paso === 0}
        <section class="tarjeta campos">
          <div class="campo ancho" class:invalido={visibles.nombres}>
            <label>
              <span class="etiqueta-campo">Nombres y apellidos del aspirante<span class="req"> *</span></span>
              <input type="text" bind:value={borrador.nombres} />
            </label>
            {#if visibles.nombres}<small class="error">{visibles.nombres}</small>{/if}
          </div>

          <div class="campo" class:invalido={visibles.fechaPrueba}>
            <div class="bloque-campo">
              <span class="etiqueta-campo" id="etiqueta-fecha-prueba">Fecha de prueba<span class="req"> *</span></span>
              <CampoFechaPersonalizado id="campo-fecha-prueba" etiquetadoPor="etiqueta-fecha-prueba" bind:valor={borrador.fechaPrueba} invalido={!!visibles.fechaPrueba} />
            </div>
            {#if visibles.fechaPrueba}<small class="error">{visibles.fechaPrueba}</small>{/if}
          </div>

          <div class="campo" class:invalido={visibles.telefono}>
            <label>
              <span class="etiqueta-campo">Número de teléfono<span class="req"> *</span></span>
              <input type="tel" bind:value={borrador.telefono} />
            </label>
            {#if visibles.telefono}<small class="error">{visibles.telefono}</small>{/if}
          </div>

          <div class="campo" class:invalido={visibles.cedula}>
            <label>
              <span class="etiqueta-campo">Número de cédula de ciudadanía colombiana<span class="req"> *</span></span>
              <input type="text" inputmode="numeric" bind:value={borrador.cedula} />
            </label>
            {#if visibles.cedula}<small class="error">{visibles.cedula}</small>{/if}
          </div>

          <div class="campo" class:invalido={visibles.edad}>
            <label>
              <span class="etiqueta-campo">Edad<span class="req"> *</span></span>
              <input type="number" bind:value={borrador.edad} />
            </label>
            {#if visibles.edad}<small class="error">{visibles.edad}</small>{/if}
          </div>

          <div class="campo" class:invalido={visibles.categoriaLicencia}>
            <div class="bloque-campo">
              <span class="etiqueta-campo" id="etiqueta-licencia">Categoría de licencia de conducción<span class="req"> *</span></span>
              <SelectorPersonalizado
                id="campo-licencia"
                etiquetadoPor="etiqueta-licencia"
                bind:valor={borrador.categoriaLicencia}
                opciones={opcionesLicencia}
                invalido={!!visibles.categoriaLicencia}
              />
            </div>
            {#if visibles.categoriaLicencia}<small class="error">{visibles.categoriaLicencia}</small>{/if}
          </div>

          <div class="campo" class:invalido={visibles.fechaVencimientoLicencia}>
            <div class="bloque-campo">
              <span class="etiqueta-campo" id="etiqueta-vencimiento">Fecha de vencimiento de la licencia<span class="req"> *</span></span>
              <CampoFechaPersonalizado id="campo-vencimiento" etiquetadoPor="etiqueta-vencimiento" bind:valor={borrador.fechaVencimientoLicencia} invalido={!!visibles.fechaVencimientoLicencia} />
            </div>
            {#if visibles.fechaVencimientoLicencia}<small class="error">{visibles.fechaVencimientoLicencia}</small>{/if}
          </div>

          <div class="campo" class:invalido={visibles.anosExperiencia}>
            <label>
              <span class="etiqueta-campo">Años de experiencia como conductor<span class="req"> *</span></span>
              <input type="number" bind:value={borrador.anosExperiencia} />
            </label>
            {#if visibles.anosExperiencia}<small class="error">{visibles.anosExperiencia}</small>{/if}
          </div>

          <div class="campo ancho" class:invalido={visibles.empresas}>
            <label>
              <span class="etiqueta-campo">Empresas que certifiquen su conducción con vinculación superior a un año<span class="req"> *</span></span>
              <textarea rows="2" bind:value={borrador.empresas}></textarea>
            </label>
            {#if visibles.empresas}<small class="error">{visibles.empresas}</small>{/if}
          </div>

          <div class="campo ancho" class:invalido={visibles.vehiculos}>
            <label>
              <span class="etiqueta-campo">Marca, año y tipología de vehículos con los cuales adquirió la experiencia<span class="req"> *</span></span>
              <textarea rows="2" bind:value={borrador.vehiculos}></textarea>
            </label>
            {#if visibles.vehiculos}<small class="error">{visibles.vehiculos}</small>{/if}
          </div>
        </section>
      {:else if paso === 1}
        <section class="tarjeta">
          <h3>Prueba de pista</h3>
          <p class="instrucciones">{PISTA_PRUEBA_CONDUCCION}</p>
        </section>

        <section class="tarjeta">
          <h3>Criterios de evaluación en prueba técnica de conducción</h3>
          <p class="instrucciones">Marque SI o NO en cada criterio.</p>
          {#each CRITERIOS_EVALUACION as criterio, indice (indice)}
            {@const numero = indice + 1}
            <fieldset class="criterio" class:invalido={visibles[`c${numero}`]}>
              <legend><b>{numero}.</b> {criterio}<span class="req"> *</span></legend>
              <div class="opciones">
                {#each ["SI", "NO"] as opcion (opcion)}
                  <label class="opcion">
                    <input type="radio" name={`c${numero}`} value={opcion} bind:group={borrador.criterios[numero]} />
                    <span class="caja" aria-hidden="true">
                      <HugeiconsIcon icon={Tick02Icon} size={12} strokeWidth={3.2} />
                    </span>
                    <b>{opcion}</b>
                  </label>
                {/each}
              </div>
              {#if visibles[`c${numero}`]}<small class="error">{visibles[`c${numero}`]}</small>{/if}
            </fieldset>
          {/each}
        </section>
      {:else}
        <section class="tarjeta">
          <h3>Estado emocional a simple vista</h3>
          <p class="instrucciones">No se califica cuantitativamente. Marque lo que observe.</p>
          <div class="estados">
            {#each ESTADOS_EMOCIONALES as estado (estado)}
              <label class="opcion">
                <input type="checkbox" value={estado} bind:group={borrador.estadoEmocional} />
                <span class="caja" aria-hidden="true">
                  <HugeiconsIcon icon={Tick02Icon} size={12} strokeWidth={3.2} />
                </span>
                <span>{estado}</span>
              </label>
            {/each}
          </div>
        </section>
      {/if}
    </div>
  {/key}

  <div class="navegacion-pasos">
    {#if paso > 0}
      <button type="button" class="anterior" onclick={() => cambiarPaso(paso - 1)}>Anterior</button>
    {/if}
    <button type="submit" class="boton-premium enviar" disabled={guardando}>
      {guardando ? "Guardando…" : esUltimo ? "Enviar formato" : "Siguiente"}
    </button>
  </div>
</form>
{/if}
</div>
{/if}
</div>

<style>
  .pagina {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 24px 24px 64px;
    max-width: 880px;
    width: 100%;
    margin: 0 auto;
    overflow-y: auto;
  }

  .etiqueta {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.06em;
    color: var(--color-primario);
  }

  h2 {
    font-size: 20px;
    font-weight: 800;
    color: var(--color-texto-dark);
    margin: 4px 0 8px;
  }

  h3 {
    font-size: 14px;
    font-weight: 800;
    color: var(--color-texto-dark);
    margin-bottom: 8px;
  }

  .instrucciones {
    font-size: 12.5px;
    line-height: 1.6;
    color: var(--color-texto-grey);
  }

  .tarjeta {
    background: #ffffff;
    border: 1px solid var(--color-fondo-soft);
    border-radius: 16px;
    padding: 20px;
  }

  .pasos {
    display: flex;
    flex-direction: column;
    gap: 8px;
    font-size: 13px;
    color: var(--color-texto-dark);
  }

  .pasos-barra {
    display: flex;
    gap: 6px;
  }

  .pasos-barra span {
    flex: 1;
    height: 5px;
    border-radius: 3px;
    background: var(--color-fondo-soft);
    transition: background-color 0.3s ease;
  }

  .pasos-barra span.hecho {
    background: var(--color-primario);
  }

  .paso {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .campos {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
    gap: 16px 18px;
    align-items: end;
  }

  .campo {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }

  .campo.ancho {
    grid-column: 1 / -1;
  }

  .etiqueta-campo,
  legend {
    font-size: 11.5px;
    font-weight: 700;
    line-height: 1.45;
    color: var(--color-texto-dark);
  }

  .req {
    color: #ef4444;
  }

  .campo label,
  .bloque-campo {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  .campo input,
  .campo textarea {
    padding: 9px 12px;
    border-radius: 10px;
    border: 1.5px solid var(--color-fondo-soft);
    background: #ffffff;
    font: inherit;
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-dark);
    resize: vertical;
    transition:
      border-color 0.15s ease,
      box-shadow 0.15s ease;
  }

  .campo input:focus,
  .campo textarea:focus {
    outline: none;
    border-color: var(--color-primario);
    box-shadow: 0 0 0 3px rgba(var(--vs-primary-raw), 0.15);
  }

  .campo.invalido input,
  .campo.invalido textarea {
    color: #ef4444;
    border-color: #ef4444;
  }

  .criterio {
    border: none;
    border-bottom: 1px solid var(--color-fondo-soft);
    padding: 12px 0;
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .criterio:last-of-type {
    border-bottom: none;
  }

  .criterio legend {
    font-size: 12.5px;
    font-weight: 500;
    line-height: 1.5;
    margin-bottom: 4px;
  }

  .criterio.invalido legend {
    color: #ef4444;
  }

  .opciones,
  .estados {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .estados {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));
  }

  .opcion {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 10px;
    border-radius: 10px;
    font-size: 12.5px;
    color: #475569;
    cursor: pointer;
  }

  .opcion:hover {
    background: var(--color-fondo-soft);
  }

  .opcion:has(input:checked) {
    background: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
  }

  /* El control real queda accesible por teclado pero invisible; la caja imita a CasillaPersonalizada. */
  .opcion input {
    position: absolute;
    opacity: 0;
    width: 0;
    height: 0;
  }

  .caja {
    display: grid;
    place-items: center;
    flex-shrink: 0;
    width: 20px;
    height: 20px;
    border-radius: 7px;
    background: #ffffff;
    border: 2px solid #dfe5ea;
    color: transparent;
    transition: var(--transicion-vuesax);
  }

  .opcion:hover .caja {
    border-color: var(--color-primario);
  }

  .opcion:has(input:checked) .caja {
    background: var(--color-primario);
    border-color: var(--color-primario);
    color: #ffffff;
  }

  .opcion:has(input:focus-visible) .caja {
    outline: 3px solid rgba(var(--vs-primary-raw), 0.25);
  }

  /* Lista y detalle se apilan en la misma celda: mientras una sale, la otra entra. */
  .escena {
    display: grid;
  }

  .vista {
    grid-area: 1 / 1;
    min-width: 0;
  }

  .contenedor-lista {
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
    margin: 0;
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
    padding: 40px 0;
    text-align: center;
    font-size: 13px;
    color: var(--color-texto-grey);
  }

  .grupo-dia {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .grupo-dia + .grupo-dia {
    margin-top: 10px;
  }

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

  .tarjeta-lista {
    background: var(--color-fondo-soft);
    border-radius: 22px;
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 13px;
    text-align: left;
    font: inherit;
  }

  .persona {
    cursor: pointer;
  }

  .persona:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  /* Misma entrada que en validación personal: sube y aparece, escalonada por tarjeta. */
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

  .fila-superior {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .cabecera-persona {
    display: flex;
    align-items: center;
    gap: 13px;
  }

  .esq-datos {
    gap: 9px;
  }

  .etiqueta-meta {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 3px 8px;
    border-radius: 999px;
    background: #ffffff;
    color: var(--color-texto-grey);
    font-size: 10px;
    font-weight: 700;
  }

  .avatar {
    width: 56px;
    height: 56px;
    flex-shrink: 0;
    border-radius: 18px;
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-weight: 800;
    display: grid;
    place-items: center;
    overflow: hidden;
  }

  .avatar img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .datos-persona {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    flex: 1;
    font-size: 13px;
    color: var(--color-texto-dark);
  }

  .datos-persona small {
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .estado-prueba {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 3px 10px;
    border-radius: 999px;
    background: #ffffff;
    font-size: 11px;
    font-weight: 700;
    color: var(--color-texto-grey);
    white-space: nowrap;
  }

  .estado-prueba.diligenciada {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .volver {
    align-self: flex-start;
    margin-top: 8px;
    font-size: 12px;
    font-weight: 700;
    color: var(--color-primario);
    cursor: pointer;
  }

  .volver:hover {
    text-decoration: underline;
  }

  .error {
    color: #ef4444;
    font-size: 11px;
    font-weight: 600;
  }

  .navegacion-pasos {
    display: flex;
    justify-content: space-between;
    gap: 12px;
  }

  .anterior {
    padding: 11px 24px;
    border-radius: 10px;
    border: 1.5px solid var(--color-fondo-soft);
    background: transparent;
    color: var(--color-texto-dark);
    font: inherit;
    font-weight: 700;
    cursor: pointer;
  }

  .enviar {
    margin-left: auto;
    padding: 11px 28px;
    font-weight: 700;
  }

  @media (max-width: 640px) {
    .pagina {
      padding: 16px 16px 48px;
    }

    .tarjeta {
      padding: 16px;
    }

    .contenedor-lista {
      padding: 16px 16px 48px;
    }

    .grilla {
      grid-template-columns: 1fr;
    }

    .campos {
      grid-template-columns: 1fr;
    }

    .navegacion-pasos {
      flex-direction: column-reverse;
    }

    .anterior,
    .enviar {
      width: 100%;
      margin-left: 0;
      text-align: center;
    }
  }
</style>
