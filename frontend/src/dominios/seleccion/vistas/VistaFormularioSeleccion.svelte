<script lang="ts">
  import { onMount } from "svelte";
  import { fade, fly } from "svelte/transition";
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Tick02Icon } from "@hugeicons/core-free-icons";
  import SelectorTarjetas from "../../../compartido/componentes/SelectorTarjetas.svelte";
  import CampoFechaPersonalizado from "../../../compartido/componentes/CampoFechaPersonalizado.svelte";
  import {
    SECCIONES,
    camposVisibles,
    epsParaFormulario,
    erroresDeCampos,
    opcionesDe,
  } from "../modelos/formularioSeleccion";
  import { cargarDivisionPolitica, type DivisionPolitica } from "../servicios/divisionPolitica";
  import { cargarDatosCandidato } from "../servicios/datosCandidato";
  import { cargarFormularioSeleccion, enviarFormularioSeleccion, type FormularioEnviado } from "../servicios/formularioSeleccion";
  import type { UsuarioAutenticado } from "../../autenticacion/modelos/credenciales";

  let { usuario = null }: { usuario?: UsuarioAutenticado | null } = $props();

  const totalPasos = SECCIONES.length;
  const reducido = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;

  // La cuenta de un candidato ya trae su cédula, nombre y cargo: esos campos no se editan. El correo y el celular sí,
  // por si quiere corregirlos o agregar otro.
  const esCandidato = $derived(usuario?.rol === "candidato");
  const CAMPOS_DEL_CANDIDATO = new Set(["numero_identificacion", "nombres_completos", "cargo"]);
  const bloqueado = (clave: string) => esCandidato && CAMPOS_DEL_CANDIDATO.has(clave);

  // Valores que la cuenta de candidato ya tiene. Se usan al entrar y al reiniciar el formulario.
  let prellenado = $state<Record<string, string>>({});
  let respuestas = $state<Record<string, string>>({});
  // Departamentos y municipios de Colombia (datos.gov.co). Hasta que llegan, las listas que dependen de ellos están vacías.
  let division = $state<DivisionPolitica | null>(null);
  let errorDivision = $state(false);

  // Calcula automáticamente la edad en años cumplidos a partir de la fecha de nacimiento.
  $effect(() => {
    const fechaNac = respuestas.fecha_nacimiento;
    if (!fechaNac) return;
    const partes = fechaNac.split("-").map(Number);
    if (partes.length !== 3 || partes.some(Number.isNaN)) return;
    const [anio, mes, dia] = partes;
    const hoy = new Date();
    let edadCalculada = hoy.getFullYear() - anio;
    const mesActual = hoy.getMonth() + 1;
    if (mesActual < mes || (mesActual === mes && hoy.getDate() < dia)) {
      edadCalculada--;
    }
    if (edadCalculada >= 0 && edadCalculada <= 120) {
      respuestas.edad = String(edadCalculada);
    }
  });

  onMount(() => {
    cargarDivisionPolitica()
      .then((d) => (division = d))
      .catch(() => {
        errorDivision = true;
        toast.error("No se pudo cargar la lista de departamentos y municipios");
      });

    if (esCandidato) {
      cargandoPrevio = true;
      cargarFormularioSeleccion()
        .then((f) => (previo = f.enviado ? f : null))
        .catch(() => toast.error("No se pudo consultar si ya enviaste el formulario"))
        .finally(() => (cargandoPrevio = false));

      cargarDatosCandidato()
        .then((datos) => {
          const valores: Record<string, string> = { cargo: "OPERADOR" };
          if (datos.cedula) valores.numero_identificacion = datos.cedula;
          if (datos.nombre) valores.nombres_completos = datos.nombre;
          if (datos.telefono) valores.celular = datos.telefono;
          if (datos.correo) valores.correo = datos.correo;
          if (datos.eps) Object.assign(valores, epsParaFormulario(datos.eps));
          prellenado = valores;
          respuestas = { ...respuestas, ...valores };
        })
        .catch(() => toast.error("No se pudieron cargar tus datos; complétalos a mano"));
    }
  });

  // 1 avanza (la sección entra por la derecha), -1 retrocede (entra por la izquierda).
  let paso = $state(0);
  let direccion = $state(1);
  let intentado = $state(false);
  let enviado = $state(false);
  let guardando = $state(false);
  // Formulario que la cuenta de candidato ya envió: si existe, no se vuelve a mostrar el formulario.
  let previo = $state<FormularioEnviado | null>(null);
  let cargandoPrevio = $state(false);
  const fechaEnvio = $derived(
    previo?.registrado_en ? new Date(previo.registrado_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" }) : "",
  );

  const entrada = $derived({ x: reducido ? 0 : 32 * direccion, duration: reducido ? 0 : 280, delay: reducido ? 0 : 140 });
  const salida = { duration: reducido ? 0 : 120 };
  const esUltimo = $derived(paso === totalPasos - 1);
  const campos = $derived(camposVisibles(SECCIONES[paso].campos, respuestas));
  // Los errores se muestran tras el primer intento de avanzar; desde ahí se actualizan en vivo.
  const errores = $derived(erroresDeCampos(SECCIONES[paso].campos, respuestas, division));
  const visibles = $derived(intentado ? errores : {});

  function cambiarPaso(nuevo: number): void {
    direccion = nuevo > paso ? 1 : -1;
    paso = nuevo;
    intentado = false;
    document.querySelector(".area-principal")?.scrollTo({ top: 0, behavior: "smooth" });
  }

  /** Valida solo la sección actual; false si falta algo (y deja los errores a la vista). */
  function seccionCompleta(): boolean {
    intentado = true;
    if (Object.keys(errores).length) {
      toast.error("Completa esta sección para continuar");
      return false;
    }
    return true;
  }

  function enviar(e: SubmitEvent): void {
    e.preventDefault();
    if (!esUltimo) {
      if (seccionCompleta()) cambiarPaso(paso + 1);
      return;
    }
    // Antes de dar por completo el formulario se revisan todas las secciones, por si quedó alguna sin responder.
    for (let i = 0; i < totalPasos; i++) {
      if (Object.keys(erroresDeCampos(SECCIONES[i].campos, respuestas, division)).length) {
        cambiarPaso(i);
        intentado = true;
        toast.error("Revisa las secciones marcadas");
        return;
      }
    }
    void guardar();
  }

  async function guardar(): Promise<void> {
    if (guardando) return;
    guardando = true;
    try {
      await enviarFormularioSeleccion($state.snapshot(respuestas));
      enviado = true;
      previo = await cargarFormularioSeleccion().then((f) => (f.enviado ? f : null)).catch(() => null);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible guardar el formulario");
    } finally {
      guardando = false;
    }
  }

  function reiniciar(): void {
    respuestas = { ...prellenado };
    enviado = false;
    cambiarPaso(0);
  }
</script>

{#if cargandoPrevio}
  <div class="pagina estado-carga" aria-busy="true">
    <span class="girando" aria-hidden="true"></span>
    <p>Cargando tu formulario…</p>
  </div>
{:else if previo || enviado}
  <section class="pagina confirmacion" in:fly={{ y: 16, duration: reducido ? 0 : 320 }}>
    <div class="marca" aria-hidden="true">
      <HugeiconsIcon icon={Tick02Icon} size={28} strokeWidth={3} />
    </div>
    <h2>Formulario enviado</h2>
    <p>
      {#if fechaEnvio}
        Recibimos tus respuestas el {fechaEnvio}. No necesitas enviarlo de nuevo.
      {:else}
        Tu formulario quedó guardado correctamente.
      {/if}
    </p>
    {#if !esCandidato}
      <button type="button" class="boton-premium" onclick={reiniciar}>Diligenciar otro formulario</button>
    {/if}
  </section>
{:else}
  <form class="pagina" onsubmit={enviar} novalidate>
    <header class="encabezado">
      <span class="etiqueta">FORMULARIO DE SELECCIÓN</span>
      <h2>Entrevista de selección SAO6</h2>
      <p class="instrucciones">A continuación encontrará una serie de preguntas sobre información personal. Por favor léalas y responda atentamente. Los campos con * son obligatorios.</p>
    </header>

    {#if !division}
      <p class="aviso">{errorDivision ? "No se pudo cargar la lista de departamentos y municipios. Recarga la página para intentarlo de nuevo." : "Cargando departamentos y municipios…"}</p>
    {/if}

    <nav class="pasos" aria-label="Secciones del formulario">
      <span class="pasos-texto">Sección {paso + 1} de {totalPasos}: <b>{SECCIONES[paso].titulo}</b></span>
      <div class="pasos-barra" aria-hidden="true">
        {#each SECCIONES as _, i (i)}<span class:hecho={i <= paso}></span>{/each}
      </div>
    </nav>

    {#key paso}
      <div class="paso" in:fly={entrada} out:fade={salida}>
        <section class="tarjeta campos">
          {#each campos as campo (campo.clave)}
            <div class="campo" class:ancho={campo.ancho} class:invalido={visibles[campo.clave]} in:fade={{ duration: 160 }}>
              {#if campo.tipo === "opcion"}
                <fieldset>
                  <legend>{campo.etiqueta}{#if campo.requerido}<span class="req"> *</span>{/if}</legend>
                  <div class="opciones">
                    {#each opcionesDe(campo, respuestas, division) as opcion (opcion.valor)}
                      <label class="opcion">
                        <input type="radio" name={campo.clave} value={opcion.valor} bind:group={respuestas[campo.clave]} disabled={bloqueado(campo.clave)} />
                        <span class="caja" aria-hidden="true">
                          <HugeiconsIcon icon={Tick02Icon} size={12} strokeWidth={3.2} />
                        </span>
                        <span>{opcion.etiqueta}</span>
                      </label>
                    {/each}
                  </div>
                </fieldset>
              {:else if campo.tipo === "seleccion"}
                <div class="bloque-campo">
                  <span class="etiqueta-campo" id={`etiqueta-${campo.clave}`}>{campo.etiqueta}{#if campo.requerido}<span class="req"> *</span>{/if}</span>
                  <SelectorTarjetas
                    id={`campo-${campo.clave}`}
                    etiquetadoPor={`etiqueta-${campo.clave}`}
                    subtitulo={campo.etiqueta}
                    bind:valor={respuestas[campo.clave]}
                    opciones={opcionesDe(campo, respuestas, division)}
                    placeholder={campo.depende && !respuestas[campo.depende] ? "Primero elige el departamento" : "Selecciona"}
                    deshabilitado={bloqueado(campo.clave) || (campo.origen !== undefined && opcionesDe(campo, respuestas, division).length === 0)}
                    invalido={!!visibles[campo.clave]}
                  />
                </div>
              {:else if campo.tipo === "fecha"}
                <div class="bloque-campo">
                  <span class="etiqueta-campo" id={`etiqueta-${campo.clave}`}>{campo.etiqueta}{#if campo.requerido}<span class="req"> *</span>{/if}</span>
                  <CampoFechaPersonalizado
                    id={`campo-${campo.clave}`}
                    etiquetadoPor={`etiqueta-${campo.clave}`}
                    variante="pildora"
                    bind:valor={respuestas[campo.clave]}
                    deshabilitado={bloqueado(campo.clave)}
                    invalido={!!visibles[campo.clave]}
                  />
                </div>
              {:else}
                <label>
                  <span class="etiqueta-campo">{campo.etiqueta}{#if campo.requerido}<span class="req"> *</span>{/if}</span>
                  <input
                    type={campo.tipo === "numero" ? "number" : "text"}
                    inputmode={campo.patron ? "numeric" : undefined}
                    placeholder={bloqueado(campo.clave) ? undefined : "Escribe aquí"}
                    readonly={bloqueado(campo.clave)}
                    class:bloqueado={bloqueado(campo.clave)}
                    bind:value={respuestas[campo.clave]}
                  />
                </label>
              {/if}
              {#if visibles[campo.clave]}<small class="error">{visibles[campo.clave]}</small>{/if}
            </div>
          {/each}
        </section>
      </div>
    {/key}

    <div class="navegacion-pasos">
      {#if paso > 0}
        <button type="button" class="anterior" onclick={() => cambiarPaso(paso - 1)}>Anterior</button>
      {/if}
      <button type="submit" class="boton-premium enviar" disabled={guardando}>
        {#if guardando}<span class="girando" aria-hidden="true"></span>Guardando…{:else}{esUltimo ? "Enviar formulario" : "Siguiente"}{/if}
      </button>
    </div>
  </form>
{/if}

<style>
  .pagina {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 24px 24px 64px;
    max-width: 880px;
    width: 100%;
    margin: 0 auto;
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

  .instrucciones {
    font-size: 12.5px;
    line-height: 1.6;
    color: var(--color-texto-grey);
  }

  .aviso {
    font-size: 12px;
    font-weight: 600;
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

  label,
  .bloque-campo {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  input {
    height: 38px;
    padding: 0 14px;
    border-radius: 999px;
    border: none;
    background: var(--color-fondo-soft);
    font: inherit;
    font-size: 12.5px;
    font-weight: 700;
    letter-spacing: -0.01em;
    color: var(--color-texto-dark);
    transition:
      background-color 0.2s ease,
      color 0.2s ease,
      box-shadow 0.15s ease;
  }

  input::placeholder {
    color: var(--color-texto-grey);
    font-weight: 700;
  }

  input:hover:not(:focus):not(.bloqueado) {
    background: #eef2f5;
  }

  input:not(:placeholder-shown):not(:focus):not(.bloqueado) {
    background: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
  }

  input.bloqueado {
    background: var(--color-fondo-soft);
    opacity: 0.65;
    cursor: not-allowed;
  }

  input:focus {
    outline: none;
    background: #ffffff;
    box-shadow:
      inset 0 0 0 1.5px var(--color-primario),
      0 0 0 3px rgba(var(--vs-primary-raw), 0.15);
  }

  .campo.invalido input,
  .campo.invalido legend {
    color: #ef4444;
  }

  .campo.invalido input {
    box-shadow: inset 0 0 0 1.5px #ef4444;
  }

  fieldset {
    border: none;
    padding: 0;
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .opciones {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  /* El radio real queda accesible por teclado pero invisible; la caja imita a CasillaPersonalizada. */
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

  .enviar:disabled {
    cursor: progress;
    opacity: 0.85;
  }

  .estado-carga {
    align-items: center;
    justify-content: center;
    min-height: 240px;
    font-size: 13px;
    color: var(--color-texto-grey);
  }

  .estado-carga .girando {
    width: 22px;
    height: 22px;
    margin-right: 0;
    border-color: rgba(var(--vs-primary-raw), 0.25);
    border-top-color: var(--color-primario);
  }

  .confirmacion {
    align-items: center;
    justify-content: center;
    min-height: 320px;
    text-align: center;
  }

  .confirmacion p {
    max-width: 420px;
    font-size: 13px;
    line-height: 1.6;
    color: var(--color-texto-grey);
  }

  .marca {
    display: grid;
    place-items: center;
    width: 64px;
    height: 64px;
    border-radius: 50%;
    background: var(--color-primario);
    color: #ffffff;
    animation: aparecer 0.5s cubic-bezier(0.2, 0.8, 0.2, 1) both;
  }

  .girando {
    display: inline-block;
    width: 14px;
    height: 14px;
    margin-right: 8px;
    vertical-align: -2px;
    border: 2px solid rgba(255, 255, 255, 0.5);
    border-top-color: #ffffff;
    border-radius: 50%;
    animation: giro 0.8s linear infinite;
  }

  @keyframes giro {
    to {
      transform: rotate(360deg);
    }
  }

  @keyframes aparecer {
    from {
      opacity: 0;
      transform: scale(0.4);
    }
    to {
      opacity: 1;
      transform: scale(1);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .marca {
      animation: none;
    }

    .girando {
      animation-duration: 2s;
    }
  }

  @media (max-width: 640px) {
    .pagina {
      padding: 16px 16px 48px;
    }

    .tarjeta {
      padding: 16px;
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
