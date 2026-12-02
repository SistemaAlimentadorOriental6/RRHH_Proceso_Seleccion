<script lang="ts">
  import { pedirJson } from "../../../compartido/servicios/clienteHttp";

  interface Propiedades {
    alCargar?: () => void;
  }
  let { alCargar }: Propiedades = $props();

  interface Resultado {
    agregadas: number;
    repetidas: number;
    sin_leer?: string[];
  }

  let dialogo = $state<HTMLDialogElement>();
  let modo = $state<"archivos" | "manual">("archivos");
  let archivos = $state<File[]>([]);
  let campos = $state({ nombre: "", cedula: "", telefono: "", correo: "", texto: "" });
  let enviando = $state(false);
  let error = $state("");
  let resultado = $state<Resultado | null>(null);

  const puedeEnviar = $derived(
    !enviando &&
      (modo === "archivos"
        ? archivos.length > 0
        : (campos.nombre + campos.texto).trim() !== ""),
  );

  async function enviar(): Promise<void> {
    enviando = true;
    error = "";
    resultado = null;
    const datos = new FormData();
    if (modo === "archivos") archivos.forEach((f) => datos.append("archivos", f));
    else Object.entries(campos).forEach(([k, v]) => datos.append(k, v));
    try {
      resultado = await pedirJson<Resultado>("/api/hojas-de-vida", {
        method: "POST",
        body: datos,
      });
      archivos = [];
      campos = { nombre: "", cedula: "", telefono: "", correo: "", texto: "" };
      alCargar?.();
    } catch (e) {
      error = e instanceof Error ? e.message : "No se pudo cargar";
    } finally {
      enviando = false;
    }
  }
</script>

<section class="panel-carga">
  <button type="button" class="boton-secundario" onclick={() => dialogo?.showModal()}>
    Cargar hojas de vida
  </button>

  <dialog bind:this={dialogo} class="dialogo" onclick={(e) => e.target === dialogo && dialogo?.close()}>
    <div class="cuerpo">
      <div class="cabecera-dialogo">
        <strong>Cargar hojas de vida</strong>
        <button type="button" class="boton-secundario" onclick={() => dialogo?.close()}>Cerrar</button>
      </div>
      <div class="pestanas" role="tablist">
        <button type="button" role="tab" aria-selected={modo === "archivos"} class:activa={modo === "archivos"} onclick={() => (modo = "archivos")}>
          Subir PDF / Word
        </button>
        <button type="button" role="tab" aria-selected={modo === "manual"} class:activa={modo === "manual"} onclick={() => (modo = "manual")}>
          Carga manual
        </button>
      </div>

      {#if modo === "archivos"}
        <label class="campo">
          <span>Una hoja de vida por archivo (PDF o DOCX, máx. 15 MB c/u)</span>
          <input
            type="file"
            multiple
            accept=".pdf,.doc,.docx"
            onchange={(e) => (archivos = Array.from(e.currentTarget.files ?? []))}
          />
        </label>
        {#if archivos.length === 1}
          <p class="nota">Con un solo archivo puedes completar o corregir datos en «Carga manual» antes de enviarlo.</p>
        {/if}
      {:else}
        <div class="rejilla">
          <label class="campo"><span>Nombre completo</span><input bind:value={campos.nombre} /></label>
          <label class="campo"><span>Cédula</span><input bind:value={campos.cedula} inputmode="numeric" /></label>
          <label class="campo"><span>Teléfono</span><input bind:value={campos.telefono} inputmode="tel" /></label>
          <label class="campo"><span>Correo</span><input type="email" bind:value={campos.correo} /></label>
        </div>
        <label class="campo">
          <span>Texto de la hoja de vida (experiencia, estudios, licencia…)</span>
          <textarea rows="6" bind:value={campos.texto}></textarea>
        </label>
      {/if}

      <button type="button" class="boton-secundario" disabled={!puedeEnviar} onclick={() => void enviar()}>
        {enviando ? "Cargando…" : "Cargar y analizar"}
      </button>

      {#if error}<p class="error" role="alert">{error}</p>{/if}
      {#if resultado}
        <p role="status">
          {resultado.agregadas} nueva(s) en análisis, {resultado.repetidas} ya existían.
          {#if resultado.sin_leer?.length}
            No se pudo leer el texto de: {resultado.sin_leer.join(", ")} (revisar a mano).
          {/if}
        </p>
      {/if}
    </div>
  </dialog>
</section>

<style>
  .dialogo { margin: auto; width: min(640px, 92vw); padding: 0; border: 0; border-radius: 20px; background: #fff; color: var(--color-texto-dark); }
  .dialogo::backdrop { background: rgba(20, 30, 40, 0.45); }
  .cuerpo { display: grid; gap: 12px; padding: 20px; }
  .cabecera-dialogo { display: flex; align-items: center; justify-content: space-between; }
  .pestanas { display: flex; gap: 8px; }
  .pestanas button { padding: 6px 12px; border-radius: 10px; font-size: 12px; font-weight: 600; cursor: pointer; background: transparent; color: var(--color-texto-dark); }
  .pestanas button.activa { background: rgba(var(--vs-primary-raw), 0.14); }
  .rejilla { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 10px; }
  .campo { display: grid; gap: 4px; font-size: 12px; }
  .campo input, .campo textarea { padding: 8px 10px; border-radius: 10px; border: 1px solid rgba(128, 128, 128, 0.3); background: transparent; color: inherit; font: inherit; }
  .nota { font-size: 12px; opacity: 0.7; }
  .error { color: var(--color-error, #d33); font-size: 12px; }
  .boton-secundario { display: inline-flex; width: fit-content; padding: 9px 15px; border-radius: 14px; background: var(--color-fondo-soft); color: var(--color-texto-dark); font-size: 12px; font-weight: 600; cursor: pointer; }
  .boton-secundario:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
