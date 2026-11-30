<script lang="ts">
  import { onMount } from "svelte";
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Tick02Icon } from "@hugeicons/core-free-icons";
  import { fade, fly } from "svelte/transition";
  import {
    PRUEBA_CONOCIMIENTO as prueba,
    validarRespuestaPrueba,
    type RespuestaPrueba,
  } from "../modelos/pruebaConocimiento";
  import {
    cargarEstadoPruebaConocimiento,
    enviarPruebaConocimiento,
    type EstadoPruebaConocimiento,
  } from "../servicios/pruebaConocimiento";

  import type { UsuarioAutenticado } from "../../autenticacion/modelos/credenciales";

  let { usuario = null }: { usuario?: UsuarioAutenticado | null } = $props();

  // La cuenta de un candidato trae su nombre y cédula: no se escriben ni se cambian. La fecha y la hora son las
  // de cuando entra a la prueba (locales, no UTC) y tampoco se editan.
  const esCandidato = $derived(usuario?.rol === "candidato");
  const ahora = new Date();
  const dos = (n: number) => String(n).padStart(2, "0");

  let borrador = $state<RespuestaPrueba>({
    fecha: `${ahora.getFullYear()}-${dos(ahora.getMonth() + 1)}-${dos(ahora.getDate())}`,
    hora: `${dos(ahora.getHours())}:${dos(ahora.getMinutes())}`,
    nombre: "",
    cedula: "",
    respuestas: {},
  });
  $effect(() => {
    if (usuario?.rol === "candidato") {
      borrador.nombre = usuario.nombreCompleto;
      borrador.cedula = usuario.cedula ?? "";
    }
  });
  // Lo que el servidor dice de esta cuenta: si ya envió la prueba, no se vuelve a mostrar el formulario.
  let cargando = $state(true);
  let enviada = $state<EstadoPruebaConocimiento | null>(null);
  let guardando = $state(false);
  const fechaEnvio = $derived(
    enviada?.enviada_en ? new Date(enviada.enviada_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" }) : ""
  );
  // Los errores se muestran tras el primer intento de avanzar; desde ahí se actualizan en vivo.
  let intentado = $state(false);

  const errores = $derived(validarRespuestaPrueba($state.snapshot(borrador)));
  const visibles = $derived(intentado ? errores : {});

  // Pasos: 0 son los datos de la persona y cada sección de preguntas es un paso. No se avanza sin completar el actual.
  const totalPasos = prueba.secciones.length + 1;
  let paso = $state(0);
  // 1 avanza (la sección entra por la derecha), -1 retrocede (entra por la izquierda).
  let direccion = $state(1);
  const reducido = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  const entrada = $derived({ x: reducido ? 0 : 32 * direccion, duration: reducido ? 0 : 280, delay: reducido ? 0 : 140 });
  const salida = { duration: reducido ? 0 : 120 };
  const esUltimo = $derived(paso === totalPasos - 1);
  const titulos = ["Datos", ...prueba.secciones.map((s) => s.titulo)];

  function clavesDelPaso(i: number): string[] {
    return i === 0
      ? ["fecha", "hora", "nombre", "cedula"]
      : prueba.secciones[i - 1].preguntas.map((q) => `p${q.numero}`);
  }

  /** Valida solo el paso actual; false si falta algo (y deja los errores a la vista). */
  function pasoCompleto(): boolean {
    intentado = true;
    if (clavesDelPaso(paso).some((k) => errores[k])) {
      toast.error("Completa esta sección para continuar");
      return false;
    }
    return true;
  }

  function cambiarPaso(nuevo: number): void {
    direccion = nuevo > paso ? 1 : -1;
    paso = nuevo;
    intentado = false;
    document.querySelector(".pagina")?.scrollTo({ top: 0, behavior: "smooth" });
  }

  onMount(async () => {
    if (!esCandidato) {
      cargando = false;
      return;
    }
    try {
      const estado = await cargarEstadoPruebaConocimiento();
      if (estado.enviada) enviada = estado;
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible consultar la prueba");
    } finally {
      cargando = false;
    }
  });

  // El servidor no duplica un envío repetido (doble clic o conexión lenta): aquí solo se evita mandarlo dos veces a la vez.
  async function guardar(): Promise<void> {
    if (guardando) return;
    guardando = true;
    try {
      enviada = await enviarPruebaConocimiento({
        fecha: borrador.fecha,
        hora: borrador.hora,
        respuestas: $state.snapshot(borrador.respuestas),
      });
      toast.success("Prueba enviada correctamente");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible enviar la prueba");
    } finally {
      guardando = false;
    }
  }

  function enviar(e: SubmitEvent): void {
    e.preventDefault();
    if (!pasoCompleto()) return;
    if (!esUltimo) {
      cambiarPaso(paso + 1);
      return;
    }
    guardar();
  }
</script>

{#if cargando}
<div class="pagina estado-carga" aria-busy="true">
  <span class="girando" aria-hidden="true"></span>
  <p>Cargando tu prueba…</p>
</div>
{:else if enviada}
<div class="pagina enviada" in:fly={{ y: 16, duration: reducido ? 0 : 320 }}>
  <div class="marca" aria-hidden="true">
    <HugeiconsIcon icon={Tick02Icon} size={28} strokeWidth={3} />
  </div>
  <h2>Prueba enviada</h2>
  <p>Recibimos tus respuestas el {fechaEnvio}. No necesitas enviarla de nuevo.</p>
</div>
{:else}
<form class="pagina" onsubmit={enviar} novalidate aria-busy={guardando} out:fade={{ duration: reducido ? 0 : 150 }}>
  <header class="encabezado">
    <span class="etiqueta">FORMATO PRUEBA DE CONOCIMIENTO</span>
    <h2>{prueba.titulo}</h2>
    <p class="instructor">Instructor evaluador: <strong>{prueba.instructor}</strong></p>
    <p class="instrucciones">Señor candidato: {prueba.instrucciones}</p>
  </header>

  <nav class="pasos" aria-label="Secciones de la prueba">
    <span class="pasos-texto">Sección {paso + 1} de {totalPasos}: <b>{titulos[paso]}</b></span>
    <div class="pasos-barra" aria-hidden="true">
      {#each titulos as _, i (i)}<span class:hecho={i <= paso}></span>{/each}
    </div>
  </nav>

  {#key paso}
  <div class="paso" in:fly={entrada} out:fade={salida}>
  {#if paso === 0}
  <section class="tarjeta datos">
    {#each [["fecha", "Fecha", "date"], ["hora", "Hora", "time"], ["nombre", "Nombre", "text"], ["cedula", "Cédula", "text"]] as [campo, etiqueta, tipo] (campo)}
      <label class="campo">
        <span>{etiqueta}</span>
        <input
          type={tipo}
          inputmode={campo === "cedula" ? "numeric" : undefined}
          bind:value={borrador[campo as "fecha" | "hora" | "nombre" | "cedula"]}
          readonly={campo === "fecha" || campo === "hora" || esCandidato}
          class:bloqueado={campo === "fecha" || campo === "hora" || esCandidato}
          class:invalido={visibles[campo]}
        />
        {#if visibles[campo]}<small class="error">{visibles[campo]}</small>{/if}
      </label>
    {/each}
  </section>
  {/if}

  {#each prueba.secciones as seccion, i (seccion.titulo)}
    {#if paso === i + 1}
    <section class="tarjeta">
      <h3>{seccion.titulo}</h3>
      {#each seccion.preguntas as pregunta (pregunta.numero)}
        <fieldset class="pregunta" class:invalido={visibles[`p${pregunta.numero}`]}>
          <legend><b>{pregunta.numero}.</b> {pregunta.enunciado}</legend>
          {#each pregunta.opciones as opcion (opcion.letra)}
            <label class="opcion">
              <input
                type="radio"
                name={`p${pregunta.numero}`}
                value={opcion.letra}
                bind:group={borrador.respuestas[pregunta.numero]}
              />
              <span class="caja" aria-hidden="true">
                <HugeiconsIcon icon={Tick02Icon} size={12} strokeWidth={3.2} />
              </span>
              <b>{opcion.letra}</b>
              {#if opcion.imagen}
                <img class="imagen-opcion" src={opcion.imagen} alt={opcion.texto} />
              {:else}
                <span>{opcion.texto}</span>
              {/if}
            </label>
          {/each}
          {#if visibles[`p${pregunta.numero}`]}
            <small class="error">{visibles[`p${pregunta.numero}`]}</small>
          {/if}
        </fieldset>
      {/each}
    </section>
    {/if}
  {/each}
  </div>
  {/key}

  <div class="navegacion-pasos">
    {#if paso > 0}
      <button type="button" class="anterior" onclick={() => cambiarPaso(paso - 1)} disabled={guardando}>Anterior</button>
    {/if}
    <button type="submit" class="boton-premium enviar" disabled={guardando}>
      {#if guardando}<span class="girando" aria-hidden="true"></span>Guardando…{:else}{esUltimo ? "Enviar prueba" : "Siguiente"}{/if}
    </button>
  </div>
</form>
{/if}

<style>
  .pagina {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 24px;
    max-width: 880px;
    width: 100%;
    margin: 0 auto;
    overflow-y: auto;
    scroll-behavior: smooth;
    overscroll-behavior: contain;
    scrollbar-width: thin;
    scrollbar-color: rgba(var(--vs-primary-raw), 0.45) transparent;
  }

  .pagina::-webkit-scrollbar {
    width: 8px;
  }

  .pagina::-webkit-scrollbar-thumb {
    border-radius: 999px;
    background: rgba(var(--vs-primary-raw), 0.4);
  }

  .pagina::-webkit-scrollbar-track {
    background: transparent;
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
    margin-bottom: 12px;
  }

  .instructor,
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

  .datos {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
    gap: 14px;
  }

  .campo {
    display: flex;
    flex-direction: column;
    gap: 5px;
    font-size: 11.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .campo input {
    padding: 9px 12px;
    border-radius: 10px;
    border: 1.5px solid var(--color-fondo-soft);
    font: inherit;
    font-weight: 500;
  }

  .campo input:focus {
    outline: none;
    border-color: var(--color-primario);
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

  .paso {
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .pasos-barra span.hecho {
    background: var(--color-primario);
  }

  .navegacion-pasos {
    display: flex;
    justify-content: space-between;
    gap: 12px;
  }

  .campo input.bloqueado {
    background: var(--color-fondo-soft);
    cursor: default;
  }

  .campo input.bloqueado:focus {
    border-color: var(--color-fondo-soft);
  }

  .pregunta {
    border: none;
    padding: 0;
    margin: 0 0 18px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .pregunta legend {
    font-size: 13px;
    line-height: 1.5;
    color: var(--color-texto-dark);
    margin-bottom: 6px;
  }

  .opcion {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 8px 10px;
    border-radius: 10px;
    font-size: 12.5px;
    color: #475569;
    cursor: pointer;
  }

  .opcion:hover {
    background: var(--color-fondo-soft);
  }

  .imagen-opcion {
    height: 84px;
    width: auto;
    object-fit: contain;
  }

  /* El radio real queda accesible por teclado pero invisible; la caja es la misma de CasillaPersonalizada. */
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

  .opcion:has(input:checked) {
    background: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
  }

  .campo input.invalido {
    border-color: #ef4444;
  }

  .pregunta.invalido legend {
    color: #ef4444;
  }

  .error {
    color: #ef4444;
    font-size: 11px;
    font-weight: 600;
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

  .anterior:disabled {
    opacity: 0.5;
    cursor: not-allowed;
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

  .enviada {
    align-items: center;
    justify-content: center;
    min-height: 320px;
    text-align: center;
  }

  .enviada p {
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
</style>
