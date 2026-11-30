<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { fly } from "svelte/transition";
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { CheckmarkCircle02Icon, Delete02Icon, SignatureIcon, Tick02Icon, UndoIcon } from "@hugeicons/core-free-icons";
  import type { UsuarioAutenticado } from "../../autenticacion/modelos/credenciales";
  import {
    LUGAR_CONSENTIMIENTO,
    NUMERALES_CONSENTIMIENTO,
    autorizacionConsentimiento,
    validarConsentimiento,
    type Consentimiento,
  } from "../modelos/consentimientoInformado";
  import {
    cargarConsentimiento,
    enviarConsentimiento,
    type ConsentimientoGuardado,
  } from "../servicios/consentimientoInformado";

  let { usuario = null }: { usuario?: UsuarioAutenticado | null } = $props();

  const reducido = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  const esCandidato = $derived(usuario?.rol === "candidato");
  // Nombre y cédula salen de la cuenta con la que se inició sesión (tabla usuarios). Lo que llega ya no se edita;
  // lo que falte (p. ej. la cédula de una cuenta de RRHH, que no la tiene) se escribe a mano.
  const delUsuario = $derived({ nombre: usuario?.nombreCompleto?.trim() ?? "", cedula: usuario?.cedula?.trim() ?? "" });

  const vacio = (): Consentimiento => ({
    fecha: new Date().toLocaleDateString("sv-SE"), // AAAA-MM-DD en hora local
    nombre: delUsuario.nombre,
    cedula: delUsuario.cedula,
    proposito: "ingreso",
    propositoOtro: "",
    acepta: false,
    firma: "",
  });

  let datos = $state<Consentimiento>(vacio());
  // Si la sesión llega después de montar la vista, se completan los campos que sigan vacíos.
  $effect(() => {
    const { nombre, cedula } = delUsuario;
    if (nombre && !untrack(() => datos.nombre)) datos.nombre = nombre;
    if (cedula && !untrack(() => datos.cedula)) datos.cedula = cedula;
  });
  // Los errores se muestran tras el primer intento de enviar; desde ahí se actualizan en vivo.
  let intentado = $state(false);
  let guardando = $state(false);
  let cargando = $state(true);
  // Consentimiento ya firmado (recién enviado o de antes): se muestra en vez del formulario.
  let guardado = $state<ConsentimientoGuardado | null>(null);
  const fechaFirma = $derived(
    guardado?.firmado_en
      ? new Date(guardado.firmado_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" })
      : "",
  );

  onMount(() => {
    cargarConsentimiento()
      .then((e) => (guardado = e.consentimiento ?? null))
      .catch(() => toast.error("No se pudo consultar si ya firmaste el consentimiento"))
      .finally(() => (cargando = false));
  });

  const errores = $derived(validarConsentimiento(datos));
  const visibles = $derived(intentado ? errores : {});

  const fechaLarga = (iso: string) =>
    iso ? new Date(`${iso}T00:00:00`).toLocaleDateString("es-CO", { day: "numeric", month: "long", year: "numeric" }) : "";

  // ---- Firma: se dibuja con mouse, lápiz o dedo. Cada trazo se guarda (en coordenadas 0..1 del recuadro) para poder
  // deshacer y redibujar si cambia el tamaño; al soltar se exporta como PNG.
  type PuntoFirma = { x: number; y: number; grosor: number };
  const TINTA = "#1e3a8a";
  let lienzo = $state<HTMLCanvasElement | null>(null);
  let trazos: PuntoFirma[][] = []; // sin $state: la pantalla solo necesita saber si hay firma (datos.firma)
  let dibujando = false;
  let ultimo = { x: 0, y: 0, t: 0, grosor: 2.4 };

  function contexto() {
    return lienzo?.getContext("2d") ?? null;
  }

  /** Ajusta el lienzo a su tamaño en pantalla (nítido en pantallas de alta densidad) y redibuja la firma. */
  function redibujar() {
    const ctx = contexto();
    if (!lienzo || !ctx) return;
    const escala = window.devicePixelRatio || 1;
    const { width, height } = lienzo.getBoundingClientRect();
    if (lienzo.width !== Math.round(width * escala) || lienzo.height !== Math.round(height * escala)) {
      lienzo.width = Math.round(width * escala);
      lienzo.height = Math.round(height * escala);
    }
    ctx.setTransform(escala, 0, 0, escala, 0, 0);
    ctx.clearRect(0, 0, width, height);
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    ctx.strokeStyle = TINTA;
    ctx.fillStyle = TINTA;
    for (const trazo of trazos) dibujarTrazo(ctx, trazo, width, height);
  }

  /** Une los puntos con curvas que pasan por los puntos medios: el trazo sale suave, sin esquinas. */
  function dibujarTrazo(ctx: CanvasRenderingContext2D, trazo: PuntoFirma[], ancho: number, alto: number) {
    const p = trazo.map((q) => ({ x: q.x * ancho, y: q.y * alto, grosor: q.grosor }));
    if (p.length === 1) {
      ctx.beginPath();
      ctx.arc(p[0].x, p[0].y, p[0].grosor / 2, 0, Math.PI * 2);
      ctx.fill();
      return;
    }
    for (let i = 1; i < p.length; i++) {
      const a = i === 1 ? p[0] : { x: (p[i - 2].x + p[i - 1].x) / 2, y: (p[i - 2].y + p[i - 1].y) / 2 };
      const b = { x: (p[i - 1].x + p[i].x) / 2, y: (p[i - 1].y + p[i].y) / 2 };
      ctx.beginPath();
      ctx.lineWidth = p[i].grosor;
      ctx.moveTo(a.x, a.y);
      ctx.quadraticCurveTo(p[i - 1].x, p[i - 1].y, i === p.length - 1 ? p[i].x : b.x, i === p.length - 1 ? p[i].y : b.y);
      ctx.stroke();
    }
  }

  function puntoDe(e: PointerEvent): PuntoFirma {
    const r = lienzo!.getBoundingClientRect();
    const x = e.clientX - r.left;
    const y = e.clientY - r.top;
    // Más rápido = más delgado, como un bolígrafo; con lápiz óptico manda la presión.
    const ahora = performance.now();
    const velocidad = Math.hypot(x - ultimo.x, y - ultimo.y) / Math.max(ahora - ultimo.t, 1);
    const objetivo =
      e.pointerType === "pen" && e.pressure > 0 ? 1.2 + e.pressure * 3 : Math.min(3.4, Math.max(1.3, 3.4 - velocidad * 1.6));
    const grosor = ultimo.grosor * 0.7 + objetivo * 0.3;
    ultimo = { x, y, t: ahora, grosor };
    return { x: x / r.width, y: y / r.height, grosor };
  }

  function iniciarTrazo(e: PointerEvent) {
    if (!lienzo) return;
    e.preventDefault();
    dibujando = true;
    lienzo.setPointerCapture(e.pointerId);
    const r = lienzo.getBoundingClientRect();
    ultimo = { x: e.clientX - r.left, y: e.clientY - r.top, t: performance.now(), grosor: 2.4 };
    trazos.push([puntoDe(e)]);
    redibujar();
  }

  function moverTrazo(e: PointerEvent) {
    if (!dibujando || !lienzo) return;
    trazos[trazos.length - 1].push(puntoDe(e));
    redibujar();
  }

  function terminarTrazo() {
    if (!dibujando || !lienzo) return;
    dibujando = false;
    datos.firma = lienzo.toDataURL("image/png");
  }

  function deshacerTrazo() {
    trazos.pop();
    redibujar();
    datos.firma = trazos.length && lienzo ? lienzo.toDataURL("image/png") : "";
  }

  function limpiarFirma() {
    trazos = [];
    redibujar();
    datos.firma = "";
  }

  // El lienzo se ajusta a su tamaño al aparecer y cada vez que cambia (rotar el celular, cambiar la ventana).
  $effect(() => {
    if (!lienzo) return;
    const observador = new ResizeObserver(() => redibujar());
    observador.observe(lienzo);
    return () => observador.disconnect();
  });

  async function enviar(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    intentado = true;
    if (guardando) return;
    if (Object.keys(errores).length) {
      toast.error("Revisa los campos marcados");
      return;
    }
    guardando = true;
    try {
      const estado = await enviarConsentimiento($state.snapshot(datos));
      guardado = estado.consentimiento ?? null;
      toast.success("Consentimiento guardado");
      document.querySelector(".area-principal")?.scrollTo({ top: 0, behavior: "smooth" });
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible guardar el consentimiento");
    } finally {
      guardando = false;
    }
  }

  function reiniciar(): void {
    datos = vacio();
    trazos = [];
    intentado = false;
    guardado = null;
  }
</script>

{#if cargando}
  <div class="pagina estado-carga" aria-busy="true">
    <span class="girando" aria-hidden="true"></span>
    <p>Cargando tu consentimiento…</p>
  </div>
{:else if guardado}
  <section class="pagina confirmacion" in:fly={{ y: 16, duration: reducido ? 0 : 320 }}>
    <div class="marca" aria-hidden="true">
      <HugeiconsIcon icon={Tick02Icon} size={28} strokeWidth={3} />
    </div>
    <h2>Consentimiento firmado</h2>
    <p>Recibimos tu consentimiento el {fechaFirma}. No necesitas firmarlo de nuevo.</p>
    {#if !esCandidato}
      <button type="button" class="boton-premium" onclick={reiniciar}>Diligenciar otro consentimiento</button>
    {/if}
  </section>
{:else}
  <form class="pagina" onsubmit={enviar} novalidate>
    <header class="encabezado">
      <span class="etiqueta">CONSENTIMIENTO INFORMADO</span>
      <h2>Formato consentimiento informado</h2>
      <p class="instrucciones">
        {LUGAR_CONSENTIMIENTO}, {fechaLarga(datos.fecha)}. Lea con atención la autorización y firme al final. Los campos con *
        son obligatorios.
      </p>
    </header>

    <section class="tarjeta texto">
      <h3>Autorización</h3>
      <p>{autorizacionConsentimiento(datos.nombre.trim().toUpperCase(), datos.cedula.trim())}</p>

      <h3>Previo conocimiento de los siguientes aspectos</h3>
      <ol class="numerales">
        <li>
          <p>Que no existe ningún tipo de presión o amenaza, en el sentido de que se trata de un requisito para:</p>
          <fieldset class="campo" class:invalido={visibles.propositoOtro}>
            <legend class="sr-only">Requisito para</legend>
            <div class="opciones">
              <label class="opcion">
                <input type="radio" name="proposito" value="ingreso" bind:group={datos.proposito} />
                <span class="caja" aria-hidden="true"><HugeiconsIcon icon={Tick02Icon} size={12} strokeWidth={3.2} /></span>
                <span>Estudio de ingreso laboral</span>
              </label>
              <label class="opcion">
                <input type="radio" name="proposito" value="otro" bind:group={datos.proposito} />
                <span class="caja" aria-hidden="true"><HugeiconsIcon icon={Tick02Icon} size={12} strokeWidth={3.2} /></span>
                <span>Otro</span>
              </label>
            </div>
            {#if datos.proposito === "otro"}
              <label class="cual">
                <span class="etiqueta-campo">¿Cuál?<span class="req"> *</span></span>
                <input type="text" bind:value={datos.propositoOtro} />
              </label>
              {#if visibles.propositoOtro}<small class="error">{visibles.propositoOtro}</small>{/if}
            {/if}
          </fieldset>
        </li>
        {#each NUMERALES_CONSENTIMIENTO as numeral, i (i)}
          <li><p>{numeral}</p></li>
        {/each}
      </ol>
    </section>

    <section class="tarjeta firma-tarjeta">
      <div class="campo" class:invalido={visibles.acepta}>
        <label class="opcion acepto">
          <input type="checkbox" bind:checked={datos.acepta} />
          <span class="caja" aria-hidden="true"><HugeiconsIcon icon={Tick02Icon} size={12} strokeWidth={3.2} /></span>
          <span>He leído y acepto el consentimiento informado<span class="req"> *</span></span>
        </label>
        {#if visibles.acepta}<small class="error">{visibles.acepta}</small>{/if}
      </div>

      <!-- Nombre y cédula salen de la sesión y no se muestran; solo se piden si la cuenta no los tiene (RRHH sin cédula). -->
      {#if !delUsuario.nombre || !delUsuario.cedula}
        <div class="faltantes">
          {#if !delUsuario.nombre}
            <div class="campo" class:invalido={visibles.nombre}>
              <label>
                <span class="etiqueta-campo">Nombre completo<span class="req"> *</span></span>
                <input type="text" bind:value={datos.nombre} />
              </label>
              {#if visibles.nombre}<small class="error">{visibles.nombre}</small>{/if}
            </div>
          {/if}
          {#if !delUsuario.cedula}
            <div class="campo" class:invalido={visibles.cedula}>
              <label>
                <span class="etiqueta-campo">Cédula de Ciudadanía<span class="req"> *</span></span>
                <input type="text" inputmode="numeric" bind:value={datos.cedula} />
              </label>
              {#if visibles.cedula}<small class="error">{visibles.cedula}</small>{/if}
            </div>
          {/if}
        </div>
      {/if}

      <div class="campo" class:invalido={visibles.firma}>
        <div class="firma-cabecera">
          <span class="firma-titulo" id="etiqueta-firma">
            <HugeiconsIcon icon={SignatureIcon} size={18} strokeWidth={2} />
            Firma digital<span class="req"> *</span>
          </span>
          {#if datos.firma}
            <span class="chip-firmado" in:fly={{ y: -4, duration: reducido ? 0 : 160 }}>
              <HugeiconsIcon icon={CheckmarkCircle02Icon} size={14} strokeWidth={2.4} /> Firmado
            </span>
          {/if}
        </div>

        <div class="hoja" class:con-firma={!!datos.firma}>
          <canvas
            bind:this={lienzo}
            class="lienzo"
            aria-labelledby="etiqueta-firma"
            onpointerdown={iniciarTrazo}
            onpointermove={moverTrazo}
            onpointerup={terminarTrazo}
            onpointercancel={terminarTrazo}
          ></canvas>
          {#if !datos.firma}<span class="sugerencia" aria-hidden="true">Firme aquí</span>{/if}
          <span class="linea" aria-hidden="true"><span class="equis">✕</span></span>
          <span class="pie" aria-hidden="true">Firma del aspirante</span>
        </div>

        <div class="firma-acciones">
          <small class="ayuda">Use el mouse, un lápiz o el dedo. Puede deshacer el último trazo.</small>
          <div class="botones-firma">
            <button type="button" class="accion-firma" onclick={deshacerTrazo} disabled={!datos.firma}>
              <HugeiconsIcon icon={UndoIcon} size={15} strokeWidth={2.2} /> Deshacer
            </button>
            <button type="button" class="accion-firma peligro" onclick={limpiarFirma} disabled={!datos.firma}>
              <HugeiconsIcon icon={Delete02Icon} size={15} strokeWidth={2.2} /> Limpiar
            </button>
          </div>
        </div>
        {#if visibles.firma}<small class="error">{visibles.firma}</small>{/if}
      </div>
    </section>

    <div class="navegacion-pasos">
      <button type="submit" class="boton-premium enviar" disabled={guardando}>
        {#if guardando}<span class="girando" aria-hidden="true"></span>Guardando…{:else}Firmar consentimiento{/if}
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

  .campo {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }

  .etiqueta-campo {
    font-size: 11.5px;
    font-weight: 700;
    line-height: 1.45;
    color: var(--color-texto-dark);
  }

  .req {
    color: #ef4444;
  }

  .campo > label:not(.opcion),
  .cual {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  input[type="text"] {
    padding: 9px 12px;
    border-radius: 10px;
    border: 1.5px solid var(--color-fondo-soft);
    background: #ffffff;
    font: inherit;
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-dark);
    transition:
      border-color 0.15s ease,
      box-shadow 0.15s ease;
  }

  input[type="text"]:focus {
    outline: none;
    border-color: var(--color-primario);
    box-shadow: 0 0 0 3px rgba(var(--vs-primary-raw), 0.15);
  }

  .campo.invalido input[type="text"] {
    color: #ef4444;
    border-color: #ef4444;
  }

  .texto p {
    font-size: 12.5px;
    line-height: 1.7;
    color: #334155;
    text-align: justify;
    margin-bottom: 14px;
  }

  .numerales {
    margin: 0;
    padding-left: 20px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 12.5px;
    color: var(--color-texto-dark);
  }

  .numerales li::marker {
    font-weight: 800;
    color: var(--color-primario);
  }

  .numerales p {
    margin-bottom: 8px;
  }

  fieldset {
    border: none;
    padding: 0;
    margin: 0 0 10px;
  }

  .cual {
    max-width: 360px;
    margin-top: 8px;
  }

  .opciones {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  /* El control real queda accesible por teclado pero invisible; la caja imita a CasillaPersonalizada. */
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

  .acepto {
    align-self: flex-start;
    font-weight: 600;
  }

  .campo.invalido .acepto .caja {
    border-color: #ef4444;
  }

  .firma-tarjeta {
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .faltantes {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    gap: 14px 18px;
  }

  .firma-cabecera {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .firma-titulo {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    font-weight: 800;
    color: var(--color-texto-dark);
  }

  .chip-firmado {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 4px 10px;
    border-radius: 999px;
    background: rgba(34, 197, 94, 0.12);
    color: #15803d;
    font-size: 11.5px;
    font-weight: 700;
  }

  /* Hoja de firma: papel blanco con la línea y la ✕ como en un formato impreso. La línea, la ✕ y los textos van
     encima del lienzo pero no capturan el puntero ni salen en el PNG. */
  .hoja {
    position: relative;
    height: 220px;
    border-radius: 14px;
    border: 1.5px solid var(--color-fondo-soft);
    background:
      radial-gradient(circle at 1px 1px, rgba(148, 163, 184, 0.18) 1px, transparent 0) 0 0 / 18px 18px,
      #ffffff;
    box-shadow: inset 0 1px 3px rgba(15, 23, 42, 0.05);
    overflow: hidden;
    transition:
      border-color 0.15s ease,
      box-shadow 0.15s ease;
  }

  .hoja:hover,
  .hoja:focus-within {
    border-color: rgba(var(--vs-primary-raw), 0.5);
  }

  .hoja.con-firma {
    border-color: rgba(34, 197, 94, 0.45);
  }

  .campo.invalido .hoja {
    border-color: #ef4444;
    box-shadow: 0 0 0 3px rgba(239, 68, 68, 0.12);
  }

  .lienzo {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    touch-action: none; /* el dedo dibuja en vez de desplazar la página */
    cursor: crosshair;
  }

  .sugerencia,
  .linea,
  .pie {
    position: absolute;
    pointer-events: none;
  }

  .sugerencia {
    inset: 0 0 56px;
    display: grid;
    place-items: center;
    font-size: 22px;
    font-weight: 600;
    font-style: italic;
    letter-spacing: 0.02em;
    color: #cbd5e1;
  }

  .linea {
    left: 28px;
    right: 28px;
    bottom: 50px;
    border-bottom: 1.5px solid #94a3b8;
  }

  .equis {
    position: absolute;
    left: 0;
    bottom: 4px;
    font-size: 15px;
    font-weight: 700;
    color: #94a3b8;
  }

  .pie {
    left: 28px;
    right: 28px;
    bottom: 22px;
    text-align: center;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #94a3b8;
  }

  .firma-acciones {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }

  .botones-firma {
    display: flex;
    gap: 8px;
  }

  .accion-firma {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 7px 12px;
    border-radius: 10px;
    border: 1.5px solid var(--color-fondo-soft);
    background: #ffffff;
    font: inherit;
    font-size: 12px;
    font-weight: 700;
    color: var(--color-texto-dark);
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .accion-firma:hover:not(:disabled) {
    border-color: var(--color-primario);
    color: var(--color-primario);
  }

  .accion-firma.peligro:hover:not(:disabled) {
    border-color: #ef4444;
    color: #ef4444;
  }

  .accion-firma:disabled {
    opacity: 0.45;
    cursor: default;
  }

  .ayuda {
    font-size: 11px;
    color: var(--color-texto-grey);
  }

  .error {
    color: #ef4444;
    font-size: 11px;
    font-weight: 600;
  }

  .navegacion-pasos {
    display: flex;
    justify-content: flex-end;
  }

  .enviar {
    align-self: flex-end;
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

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }

  @media (max-width: 640px) {
    .pagina {
      padding: 16px 16px 48px;
    }

    .tarjeta {
      padding: 16px;
    }

    .hoja {
      height: 200px;
    }

    .enviar {
      width: 100%;
      text-align: center;
    }
  }
</style>
