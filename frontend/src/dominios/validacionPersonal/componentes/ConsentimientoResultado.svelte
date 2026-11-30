<script lang="ts">
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Download04Icon } from "@hugeicons/core-free-icons";
  import { descargarPdfConsentimiento } from "../../candidatos/servicios/clienteRrhh";
  import type { ConsentimientoGuardado } from "../../pruebas/servicios/consentimientoInformado";

  let { consentimiento }: { consentimiento: ConsentimientoGuardado } = $props();

  let descargando = $state(false);

  // El PDF se genera en el servidor (tarda unos segundos): se pide al abrir y se muestra en el visor.
  let urlPdf = $state<string | null>(null);
  let errorPdf = $state("");
  let pdfActual: Blob | null = null;
  $effect(() => {
    const id = consentimiento.id;
    let activo = true;
    let url: string | null = null;
    urlPdf = null;
    errorPdf = "";
    descargarPdfConsentimiento(id)
      .then((pdf) => {
        pdfActual = pdf;
        if (activo) urlPdf = url = URL.createObjectURL(pdf);
      })
      .catch((error) => {
        if (activo) errorPdf = error instanceof Error ? error.message : "No fue posible generar el PDF";
      });
    return () => {
      activo = false;
      if (url) URL.revokeObjectURL(url);
    };
  });

  const fechaLarga = (iso: string) =>
    new Date(`${iso}T00:00:00`).toLocaleDateString("es-CO", { day: "numeric", month: "long", year: "numeric" });
  const firmado = $derived(
    new Date(consentimiento.firmado_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" }),
  );

  async function descargar(): Promise<void> {
    descargando = true;
    try {
      const pdf = pdfActual ?? (await descargarPdfConsentimiento(consentimiento.id));
      const enlace = document.createElement("a");
      enlace.href = URL.createObjectURL(pdf);
      enlace.download = `FT-RH-04 Consentimiento informado - ${consentimiento.nombre}.pdf`;
      enlace.click();
      setTimeout(() => URL.revokeObjectURL(enlace.href), 10_000);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible descargar el PDF");
    } finally {
      descargando = false;
    }
  }
</script>

<div class="consentimiento">
  <div class="cabecera">
    <span class="firmado">Firmado el {firmado}</span>
    <button type="button" class="descargar" onclick={descargar} disabled={descargando} title="Descargar formato FT-RH-04 en PDF">
      <HugeiconsIcon icon={Download04Icon} size={15} strokeWidth={2.2} />
      {descargando ? "Descargando PDF…" : "Descargar PDF"}
    </button>
  </div>

  <dl>
    <div><dt>Nombre</dt><dd>{consentimiento.nombre}</dd></div>
    <div><dt>Cédula</dt><dd>{consentimiento.cedula}</dd></div>
    <div><dt>Lugar y fecha</dt><dd>{consentimiento.lugar}, {fechaLarga(consentimiento.fecha)}</dd></div>
    <div>
      <dt>Requisito para</dt>
      <dd>{consentimiento.proposito === "ingreso" ? "Estudio de ingreso laboral" : `Otro: ${consentimiento.proposito_otro ?? ""}`}</dd>
    </div>
  </dl>

  <div class="marco" class:vacio={!urlPdf}>
    {#if urlPdf}
      <iframe title="Consentimiento informado FT-RH-04" src={urlPdf}></iframe>
    {:else}
      <p>{errorPdf || "Cargando el PDF del consentimiento…"}</p>
    {/if}
  </div>
</div>

<style>
  .consentimiento {
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .cabecera {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }

  .firmado {
    font-size: 11.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .descargar {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 8px 14px;
    border-radius: 12px;
    background: rgba(var(--vs-primary-raw), 0.1);
    color: var(--color-primario);
    font: inherit;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
  }

  .descargar:disabled {
    opacity: 0.6;
    cursor: progress;
  }

  dl {
    margin: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    gap: 8px;
  }

  dl div {
    padding: 10px 14px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
    min-width: 0;
  }

  dt {
    font-size: 9.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  dd {
    margin: 3px 0 0;
    font-size: 12.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
    overflow-wrap: anywhere;
  }

  .marco {
    height: 80vh;
    min-height: 480px;
    border-radius: 14px;
    overflow: hidden;
    background: #ffffff;
    box-shadow: 0 6px 20px -10px rgba(44, 62, 80, 0.25);
  }

  .marco iframe {
    display: block;
    width: 100%;
    height: 100%;
    border: 0;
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

  .marco p {
    margin: 0;
    font-size: 13px;
    color: var(--color-texto-grey);
  }
</style>
