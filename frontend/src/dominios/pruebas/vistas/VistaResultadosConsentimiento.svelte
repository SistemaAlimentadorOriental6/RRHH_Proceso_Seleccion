<script lang="ts">
  import { onMount } from "svelte";
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Download04Icon, ViewIcon } from "@hugeicons/core-free-icons";
  import { descargarPdfConsentimiento } from "../../candidatos/servicios/clienteRrhh";
  import { cargarResultadosConsentimiento, type ConsentimientoGuardado } from "../servicios/consentimientoInformado";

  let consentimientos = $state<ConsentimientoGuardado[]>([]);
  let cargando = $state(true);
  let busqueda = $state("");
  let abriendo = $state<string | null>(null);
  let descargando = $state<string | null>(null);

  async function verPdf(c: ConsentimientoGuardado): Promise<void> {
    abriendo = c.id;
    try {
      const pdf = await descargarPdfConsentimiento(c.id);
      const url = URL.createObjectURL(pdf);
      window.open(url, "_blank", "noopener,noreferrer");
      setTimeout(() => URL.revokeObjectURL(url), 60_000);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible abrir el PDF");
    } finally {
      abriendo = null;
    }
  }

  async function descargar(c: ConsentimientoGuardado): Promise<void> {
    descargando = c.id;
    try {
      const pdf = await descargarPdfConsentimiento(c.id);
      const enlace = document.createElement("a");
      enlace.href = URL.createObjectURL(pdf);
      enlace.download = `FT-RH-04 Consentimiento informado - ${c.nombre}.pdf`;
      enlace.click();
      setTimeout(() => URL.revokeObjectURL(enlace.href), 10_000);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible descargar el PDF");
    } finally {
      descargando = null;
    }
  }

  const fechaCorta = (iso: string) =>
    new Date(`${iso}T00:00:00`).toLocaleDateString("es-CO", { day: "2-digit", month: "short", year: "numeric" });
  const momento = (iso: string) =>
    new Date(iso).toLocaleString("es-CO", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

  const visibles = $derived.by(() => {
    const q = busqueda.trim().toLowerCase();
    if (!q) return consentimientos;
    return consentimientos.filter((c) => c.nombre.toLowerCase().includes(q) || c.cedula.includes(q));
  });

  onMount(async () => {
    try {
      consentimientos = await cargarResultadosConsentimiento();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer los consentimientos");
    } finally {
      cargando = false;
    }
  });
</script>

<section class="pagina">
  <header>
    <div>
      <span class="etiqueta">CONSENTIMIENTO INFORMADO</span>
      <h2>Resultados</h2>
    </div>
    <div class="acciones">
      <span class="total">{visibles.length} de {consentimientos.length}</span>
      <input type="search" placeholder="Buscar por nombre o cédula" bind:value={busqueda} aria-label="Buscar" />
    </div>
  </header>

  {#if cargando}
    <p class="vacio">Cargando…</p>
  {:else if consentimientos.length === 0}
    <p class="vacio">Todavía nadie ha firmado el consentimiento.</p>
  {:else if visibles.length === 0}
    <p class="vacio">Ninguna persona coincide con la búsqueda.</p>
  {:else}
    <div class="tabla-envoltorio">
      <table>
        <thead>
          <tr>
            <th>Nombre</th>
            <th>Cédula</th>
            <th>Lugar y fecha</th>
            <th>Requisito para</th>
            <th>Firmado</th>
            <th><span class="sr-only">Documento</span></th>
          </tr>
        </thead>
        <tbody>
          {#each visibles as c (c.id)}
            <tr>
              <td class="nombre">{c.nombre}</td>
              <td>{c.cedula}</td>
              <td>{c.lugar}, {fechaCorta(c.fecha)}</td>
              <td>{c.proposito === "ingreso" ? "Estudio de ingreso laboral" : `Otro: ${c.proposito_otro ?? ""}`}</td>
              <td class="tenue">{momento(c.firmado_en)}</td>
              <td class="celda-acciones">
                <button
                  type="button"
                  class="descargar"
                  onclick={() => verPdf(c)}
                  disabled={abriendo !== null || descargando !== null}
                  title="Visualizar formato FT-RH-04 en PDF"
                >
                  <HugeiconsIcon icon={ViewIcon} size={15} strokeWidth={2.2} />
                  {abriendo === c.id ? "Abriendo…" : "Ver PDF"}
                </button>
                <button
                  type="button"
                  class="descargar"
                  onclick={() => descargar(c)}
                  disabled={abriendo !== null || descargando !== null}
                  title="Descargar formato FT-RH-04 en PDF"
                >
                  <HugeiconsIcon icon={Download04Icon} size={15} strokeWidth={2.2} />
                  {descargando === c.id ? "Descargando…" : "PDF"}
                </button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

<style>
  .pagina {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 24px;
    width: 100%;
    max-width: 1180px;
    margin: 0 auto;
    overflow-y: auto;
    scrollbar-width: thin;
  }

  header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px;
  }

  .etiqueta {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.06em;
    color: var(--color-primario);
  }

  h2 {
    font-size: 20px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .acciones {
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .total {
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  input {
    width: 260px;
    max-width: 100%;
    padding: 10px 16px;
    border-radius: 14px;
    font: inherit;
    font-size: 13px;
  }

  .vacio {
    padding: 40px 0;
    text-align: center;
    font-size: 13px;
    color: var(--color-texto-grey);
  }

  .tabla-envoltorio {
    overflow-x: auto;
    border-radius: 18px;
    background: #ffffff;
    box-shadow: 0 4px 16px -6px rgba(0, 0, 0, 0.1);
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
    color: var(--color-texto-dark);
  }

  th {
    text-align: left;
    padding: 12px 14px;
    font-size: 11px;
    font-weight: 700;
    color: var(--color-texto-grey);
    background: #fafbfc;
    white-space: nowrap;
  }

  td {
    padding: 10px 14px;
    border-top: 1px solid var(--color-fondo-soft);
    white-space: nowrap;
    vertical-align: middle;
  }

  tbody tr {
    transition: background-color 0.15s ease;
  }

  tbody tr:hover {
    background: rgba(var(--vs-primary-raw), 0.04);
  }

  .nombre {
    font-weight: 600;
  }

  .tenue {
    color: var(--color-texto-grey);
  }

  .celda-acciones {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .descargar {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 7px 12px;
    border-radius: 10px;
    background: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
    font: inherit;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .descargar:hover:not(:disabled) {
    background: var(--color-primario);
    color: #ffffff;
  }

  .descargar:disabled {
    opacity: 0.6;
    cursor: progress;
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }
</style>
