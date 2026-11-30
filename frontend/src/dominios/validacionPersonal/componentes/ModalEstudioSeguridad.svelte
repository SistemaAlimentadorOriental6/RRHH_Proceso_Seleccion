<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { CancelCircleIcon, CheckmarkCircle02Icon, File01Icon, Note01Icon, SecurityCheckIcon } from "@hugeicons/core-free-icons";
  import { fly, slide } from "svelte/transition";
  import toast from "svelte-french-toast";
  import { ErrorApi } from "../../../compartido/servicios/clienteHttp";
  import { cubicOut } from "svelte/easing";
  import { morphDesdeOrigen } from "../../../compartido/animaciones/morphDesdeOrigen";
  import { guardarEstudioSeguridad, type EstudioSeguridad } from "../servicios/estudioSeguridad";

  interface Propiedades {
    postulacionId: string;
    nombre: string;
    inicial: EstudioSeguridad;
    /** Botón del que nace el modal y al que regresa al cerrar. */
    origen: HTMLElement | null;
    alGuardar: (estudio: EstudioSeguridad) => void;
    alCerrar: () => void;
    /** El backend dijo 409: ya había un resultado registrado. */
    alConflicto?: () => void;
    /** Para reutilizar el modal con otra validación (p. ej. SST): cómo guardar y qué textos mostrar. */
    guardarFn?: (
      postulacionId: string,
      admisible: "si" | "no",
      conclusiones: string,
      archivo?: File,
    ) => Promise<EstudioSeguridad>;
    /** Si se indica, hay que adjuntar un PDF de máximo estos MB para poder guardar. */
    pdfMaxMb?: number;
    textos?: Partial<Textos>;
  }

  interface Textos {
    insignia: string;
    pregunta: string;
    pistaSi: string;
    pistaNo: string;
    campo: string;
    marcador: string;
    sinElegir: string;
    falloGuardar: string;
  }

  const TEXTOS_SIES24: Textos = {
    insignia: "SIES24 · Estudio de Seguridad",
    pregunta: "El evento está clasificado como admisible por el cliente",
    pistaSi: "El cliente clasificó el evento como admisible.",
    pistaNo: "El cliente no lo clasificó como admisible.",
    campo: "Conclusiones del estudio",
    marcador: "Escribe las conclusiones del estudio",
    sinElegir: "Indica si el evento es admisible por el cliente.",
    falloGuardar: "No fue posible guardar el estudio de seguridad.",
  };

  let {
    postulacionId, nombre, inicial, origen, alGuardar, alCerrar, alConflicto,
    guardarFn = guardarEstudioSeguridad, textos: textosPropios = {}, pdfMaxMb,
  }: Propiedades = $props();
  const t: Textos = $derived({ ...TEXTOS_SIES24, ...textosPropios });

  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => origen,
    ventana: ".ventana-modal",
    contenido: ".contenido-modal",
  });

  const OPCIONES = [
    { valor: "si", etiqueta: "Sí", icono: CheckmarkCircle02Icon },
    { valor: "no", etiqueta: "No", icono: CancelCircleIcon },
  ] as const;

  // Borrador local: nada se guarda hasta pulsar Guardar.
  // svelte-ignore state_referenced_locally
  let admisible = $state<"" | "si" | "no">(inicial.admisible);
  // svelte-ignore state_referenced_locally
  let conclusiones = $state(inicial.conclusiones);
  let error = $state("");
  let archivo = $state<File | null>(null);
  let errorArchivo = $state("");

  // El servidor vuelve a validar tipo y tamaño; aquí es para avisar antes de subir.
  function elegirArchivo(entrada: HTMLInputElement): void {
    const elegido = entrada.files?.[0];
    entrada.value = ""; // permite volver a elegir el mismo archivo
    if (!elegido) return;
    confirmando = false;
    error = "";
    errorArchivo = "";
    if (!elegido.name.toLowerCase().endsWith(".pdf")) errorArchivo = "El archivo debe ser un PDF.";
    else if (elegido.size > (pdfMaxMb ?? 0) * 1024 * 1024) errorArchivo = `El PDF supera los ${pdfMaxMb} MB.`;
    archivo = errorArchivo ? null : elegido;
  }

  const tamano = (bytes: number) =>
    bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  let guardando = $state(false);
  // El resultado se escribe una sola vez: se pide confirmación explícita antes de enviar.
  let confirmando = $state(false);
  // La píldora solo se desliza entre Sí y No; la primera elección aparece sin recorrido.
  let pildoraAnimada = $state(false);
  const pista = $derived(admisible === "si" ? t.pistaSi : admisible === "no" ? t.pistaNo : "Elige una opción.");

  function elegir(valor: "si" | "no"): void {
    pildoraAnimada = admisible !== "";
    admisible = valor;
    confirmando = false;
    error = "";
  }

  function intentarCerrar(): void {
    if (guardando) return;
    alCerrar();
  }

  async function guardar(): Promise<void> {
    if (guardando) return;
    if (!admisible) {
      error = t.sinElegir;
      return;
    }
    if (pdfMaxMb && !archivo) {
      error = "Adjunta el PDF de soporte: es obligatorio.";
      return;
    }
    error = "";
    if (!confirmando) {
      confirmando = true;
      return;
    }
    guardando = true;
    try {
      const texto = conclusiones.trim();
      alGuardar(
        await (archivo
          ? guardarFn(postulacionId, admisible, texto, archivo)
          : guardarFn(postulacionId, admisible, texto)),
      );
    } catch (e) {
      confirmando = false;
      if (e instanceof ErrorApi && e.codigo === 409) {
        alConflicto?.();
        return;
      }
      if (e instanceof ErrorApi && e.codigo === 403) toast.error("Tu cuenta no tiene permiso para registrar este resultado.");
      error = e instanceof Error ? e.message : "No fue posible guardar el estudio de seguridad.";
    } finally {
      guardando = false;
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && intentarCerrar()} />

<!-- svelte-ignore a11y_click_events_have_key_events -->
<div class="fondo-modal" in:morphApertura out:morphCierre onclick={intentarCerrar} role="presentation">
  <div
    class="ventana-modal"
    role="dialog"
    aria-modal="true"
    aria-labelledby="titulo-modal-sies24"
    tabindex="-1"
    onclick={(e) => e.stopPropagation()}
  >
    <div class="contenido-modal">
      <header class="cabecera-modal" data-cascada>
        <div class="titulo-bloque">
          <span class="insignia-modal">
            <HugeiconsIcon icon={SecurityCheckIcon} size={13} strokeWidth={2.2} />
            <span>{t.insignia}</span>
          </span>
          <h3 id="titulo-modal-sies24">{nombre}</h3>
        </div>
        <button type="button" class="boton-cerrar" disabled={guardando} onclick={intentarCerrar} aria-label="Cerrar">✕</button>
      </header>

      <fieldset class="bloque" data-cascada disabled={guardando}>
        <legend class="etiqueta-campo">{t.pregunta}</legend>
        <div class="segmentos" class:hay-eleccion={admisible !== ""}>
          <span
            class="pildora"
            class:animada={pildoraAnimada}
            class:pildora-no={admisible === "no"}
            aria-hidden="true"
          ></span>
          {#each OPCIONES as opcion (opcion.valor)}
            {@const activa = admisible === opcion.valor}
            <button type="button" class="segmento" class:activa aria-pressed={activa} onclick={() => elegir(opcion.valor)}>
              <HugeiconsIcon icon={opcion.icono} size={16} strokeWidth={activa ? 2.4 : 1.9} />
              <span>{opcion.etiqueta}</span>
            </button>
          {/each}
        </div>
        <div class="pista">
          {#key admisible}
            <p in:fly={{ y: 6, duration: 220, easing: cubicOut }}>{pista}</p>
          {/key}
        </div>
      </fieldset>

      <label class="campo-conclusiones input-premium" data-cascada>
        <span class="fila-etiqueta">
          <span class="etiqueta-campo">
            <HugeiconsIcon icon={Note01Icon} size={14} strokeWidth={2} />
            {t.campo}
          </span>
          <span class="contador">{conclusiones.length}/4000</span>
        </span>
        <textarea
          rows="5"
          maxlength="4000"
          placeholder={t.marcador}
          bind:value={conclusiones}
          disabled={guardando}
        ></textarea>
      </label>

      {#if pdfMaxMb}
        <div class="campo-archivo" data-cascada>
          <span class="etiqueta-campo" aria-hidden="true">PDF de soporte (obligatorio, máx. {pdfMaxMb} MB)</span>
          <label class="selector-archivo" class:con-archivo={archivo} class:deshabilitado={guardando}>
            <input
              type="file"
              accept="application/pdf,.pdf"
              aria-label="PDF de soporte (obligatorio, máximo {pdfMaxMb} MB)"
              aria-required="true"
              disabled={guardando}
              onchange={(e) => elegirArchivo(e.currentTarget)}
            />
            <HugeiconsIcon icon={archivo ? CheckmarkCircle02Icon : File01Icon} size={18} strokeWidth={2} />
            <span class="nombre-archivo">{archivo ? archivo.name : "Seleccionar PDF"}</span>
            {#if archivo}
              <span class="peso-archivo">{tamano(archivo.size)} · Cambiar</span>
            {/if}
          </label>
          {#if errorArchivo}
            <p class="mensaje-error" role="alert">{errorArchivo}</p>
          {/if}
        </div>
      {/if}

      {#if error}
        <p class="mensaje-error" role="alert" transition:slide={{ duration: 200 }}>{error}</p>
      {/if}

      {#if confirmando}
        <p class="mensaje-error" role="alert">Una vez guardado no podrá modificarse. ¿Confirmas el registro?</p>
      {/if}

      <footer class="acciones-modal" data-cascada>
        <button type="button" class="boton-secundario" disabled={guardando} onclick={intentarCerrar}>Cancelar</button>
        <button type="button" class="boton-premium boton-guardar" disabled={guardando} aria-busy={guardando} onclick={guardar}>
          {guardando ? (archivo ? "Subiendo PDF…" : "Guardando…") : confirmando ? "Confirmar y guardar" : "Guardar"}
        </button>
      </footer>
    </div>
  </div>
</div>

<style>
  .fondo-modal {
    position: fixed;
    inset: 0;
    z-index: 210;
    /* Solo captura el clic fuera del modal; sin oscurecer el fondo. */
    background: transparent;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px;
  }

  .ventana-modal {
    width: min(460px, 100%);
    background-color: #ffffff;
    border-radius: var(--radio-modal);
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    max-height: calc(100vh - 32px);
    overflow: hidden auto;
    contain: layout paint;
  }

  .contenido-modal {
    padding: 24px;
    display: flex;
    flex-direction: column;
    gap: 18px;
    box-sizing: border-box;
    will-change: transform, opacity;
  }

  .cabecera-modal {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }

  .titulo-bloque {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
  }

  .insignia-modal {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    align-self: flex-start;
    padding: 4px 11px;
    border-radius: 999px;
    background-color: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-size: 11px;
    font-weight: 600;
  }

  h3 {
    font-size: 18px;
    font-weight: 800;
    color: var(--color-texto-dark);
    text-transform: uppercase;
    letter-spacing: -0.01em;
  }

  .boton-cerrar {
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: 12px;
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 14px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .bloque {
    display: flex;
    flex-direction: column;
    gap: 10px;
    margin: 0;
    padding: 14px 16px;
    border: 0;
    border-radius: 18px;
    background-color: var(--color-fondo-soft);
  }

  .etiqueta-campo {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 0;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  /* Pista blanca con una píldora que se desliza hasta la opción elegida (como la de las pestañas). */
  .segmentos {
    position: relative;
    display: grid;
    grid-template-columns: 1fr 1fr;
    padding: 4px;
    border-radius: 16px;
    background: #ffffff;
  }

  .pildora {
    position: absolute;
    top: 4px;
    bottom: 4px;
    left: 4px;
    width: calc(50% - 4px);
    border-radius: 12px;
    background: var(--color-primario);
    box-shadow: 0px 8px 16px -8px rgba(var(--vs-primary-raw), 0.6);
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.2s ease;
  }

  .hay-eleccion .pildora {
    opacity: 1;
  }

  .pildora.pildora-no {
    transform: translateX(100%);
    background: #ef4444;
    box-shadow: 0px 8px 16px -8px rgba(239, 68, 68, 0.6);
  }

  .pildora.animada {
    transition:
      transform 0.38s cubic-bezier(0.32, 0.72, 0, 1),
      background-color 0.3s ease,
      box-shadow 0.3s ease,
      opacity 0.2s ease;
  }

  .segmento {
    position: relative;
    z-index: 1;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    padding: 10px 12px;
    border-radius: 12px;
    color: var(--color-texto-dark);
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
    transition: color 0.25s ease;
  }

  .segmento:hover:not(.activa) {
    color: var(--color-primario);
  }

  .segmento.activa {
    color: #ffffff;
  }

  .segmento:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .pista {
    min-height: 16px;
    padding: 0 4px;
  }

  .pista p {
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .campo-conclusiones {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 12px 14px;
    cursor: text;
  }

  .fila-etiqueta {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .contador {
    font-size: 10.5px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  textarea {
    width: 100%;
    padding: 0;
    border: 0;
    background: transparent;
    font: inherit;
    font-size: 13px;
    font-weight: 500;
    line-height: 1.5;
    color: var(--color-texto-dark);
    resize: none;
    outline: none;
  }

  textarea::placeholder {
    color: var(--color-texto-grey);
  }

  .campo-archivo {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .selector-archivo {
    position: relative;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 14px;
    border-radius: 18px;
    border: 1.5px dashed #cbd5e1;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 13px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .selector-archivo:hover:not(.deshabilitado),
  .selector-archivo.con-archivo {
    border-color: var(--color-primario);
    color: var(--color-primario);
  }

  .selector-archivo:focus-within {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .selector-archivo.deshabilitado {
    opacity: 0.55;
    cursor: not-allowed;
  }

  /* Oculto a la vista, pero sigue recibiendo el foco del teclado. */
  .selector-archivo input {
    position: absolute;
    width: 1px;
    height: 1px;
    opacity: 0;
  }

  .nombre-archivo {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .peso-archivo {
    flex-shrink: 0;
    font-size: 11px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .mensaje-error {
    font-size: 12px;
    font-weight: 600;
    color: #ef4444;
  }

  .acciones-modal {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    margin-top: 2px;
  }

  .boton-secundario {
    padding: 11px 18px;
    border-radius: var(--radio-boton);
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-guardar {
    padding: 11px 22px;
    font-size: 13px;
    font-weight: 700;
  }

  .boton-cerrar:disabled,
  .boton-secundario:disabled,
  .boton-guardar:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  .boton-cerrar:focus-visible,
  .boton-secundario:focus-visible,
  .boton-guardar:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  @media (max-width: 480px) {
    .fondo-modal {
      padding: 16px;
    }

    .contenido-modal {
      padding: 20px;
    }
  }
</style>
