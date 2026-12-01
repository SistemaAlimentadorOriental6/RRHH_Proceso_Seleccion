<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Cancel01Icon, File01Icon } from "@hugeicons/core-free-icons";
  import { fade } from "svelte/transition";
  import { backOut, cubicOut } from "svelte/easing";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import { pedirBlob } from "../../../compartido/servicios/clienteHttp";
  import { pedirJson } from "../../candidatos/servicios/clienteRrhh";
  import { cargarDocumentos } from "../../seleccion/servicios/documentosCandidato";
  import { SECCIONES_DOCUMENTOS, formatearBytes, type DocumentoCargado } from "../../seleccion/modelos/documentosCandidato";

  let { postulacionId }: { postulacionId: string } = $props();

  let documentos = $state<DocumentoCargado[]>([]);
  let cargando = $state(true);
  let seleccionado = $state<DocumentoCargado | null>(null);
  let vistasPorId = $state<Record<string, string>>({});
  let cargandoBlobs = $state<Record<string, boolean>>({});

  // Entrada corta: sube y crece con un leve rebote; la salida es más rápida.
  const emerger = (_nodo: Element, { duration = 260, salida = false } = {}) => ({
    duration,
    easing: salida ? cubicOut : backOut,
    css: (t: number) =>
      `opacity:${Math.min(1, t * 1.6)};transform:translateY(${(1 - t) * 22}px) scale(${0.92 + 0.08 * t})`,
  });

  const secciones = $derived(
    SECCIONES_DOCUMENTOS.map((s) => ({ ...s, archivos: documentos.filter((d) => d.tipo === s.tipo) }))
  );
  const urlVista = $derived(seleccionado ? (vistasPorId[seleccionado.id] ?? "") : "");
  const cargandoVista = $derived(seleccionado ? Boolean(cargandoBlobs[seleccionado.id]) : false);
  const rutaArchivo = (d: DocumentoCargado) =>
    `/api/postulaciones/${encodeURIComponent(postulacionId)}/documentos-candidato/${encodeURIComponent(d.id)}/archivo`;

  function soltarTodasLasVistas(): void {
    for (const url of Object.values(vistasPorId)) {
      URL.revokeObjectURL(url);
    }
    vistasPorId = {};
  }

  async function precargarDocumento(d: DocumentoCargado, notificarError = false): Promise<void> {
    if (vistasPorId[d.id] || cargandoBlobs[d.id]) return;
    cargandoBlobs = { ...cargandoBlobs, [d.id]: true };
    try {
      const { blob } = await pedirBlob(rutaArchivo(d));
      // Si el documento fue eliminado mientras descargaba, no retenemos el blob.
      if (!documentos.some((doc) => doc.id === d.id)) return;
      vistasPorId = { ...vistasPorId, [d.id]: URL.createObjectURL(blob) };
    } catch (error) {
      if (notificarError) {
        if (seleccionado?.id === d.id) seleccionado = null;
        toast.error(error instanceof Error ? error.message : "No fue posible abrir el documento");
      }
    } finally {
      const { [d.id]: _omitido, ...resto } = cargandoBlobs;
      cargandoBlobs = resto;
    }
  }

  async function actualizar(): Promise<void> {
    cargando = true;
    try {
      const nuevos = (await cargarDocumentos(postulacionId)).documentos;
      documentos = nuevos;
      const idsVigentes = new Set(nuevos.map((d) => d.id));
      const siguientesVistas: Record<string, string> = {};
      for (const [id, url] of Object.entries(vistasPorId)) {
        if (idsVigentes.has(id)) siguientesVistas[id] = url;
        else URL.revokeObjectURL(url);
      }
      vistasPorId = siguientesVistas;
      if (seleccionado && !idsVigentes.has(seleccionado.id)) cerrarVista();
      void Promise.allSettled(nuevos.map((d) => precargarDocumento(d)));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer los documentos");
    } finally {
      cargando = false;
    }
  }

  let copiando = $state(false);

  async function copiarAHistoria(): Promise<void> {
    if (copiando) return;
    copiando = true;
    try {
      const r = await pedirJson<{ copiados: number; existentes: number; fallidos: number }>(
        `/api/postulaciones/${encodeURIComponent(postulacionId)}/documentos-candidato/copiar-historia-laboral`,
        { method: "POST" },
      );
      const resumen = `Copiados: ${r.copiados}. Ya estaban: ${r.existentes}.`;
      if (r.fallidos > 0) toast.error(`${resumen} No se pudieron copiar: ${r.fallidos}.`);
      else toast.success(resumen);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible copiar a historia laboral");
    } finally {
      copiando = false;
    }
  }

  function ver(d: DocumentoCargado): void {
    if (seleccionado?.id === d.id) return;
    seleccionado = d;
    if (!vistasPorId[d.id]) {
      void precargarDocumento(d, true);
    }
  }

  function cerrarVista(): void {
    seleccionado = null;
  }

  onMount(actualizar);
  onDestroy(soltarTodasLasVistas);
</script>

<section class="documentos">
  <div class="cabecera">
    <div class="texto">
      <span class="etiqueta">Documentos cargados</span>
      <p>
        {#if cargando && documentos.length === 0}Consultando…{:else}{documentos.length}
          {documentos.length === 1 ? "archivo" : "archivos"} de la persona.{/if}
      </p>
    </div>
    <div class="acciones">
      <button type="button" class="boton-secundario" disabled={copiando || documentos.length === 0} aria-busy={copiando} onclick={copiarAHistoria}>
        {copiando ? "Copiando…" : "Copiar a historia laboral"}
      </button>
      <button type="button" class="boton-secundario" disabled={cargando} onclick={actualizar}>
        {cargando ? "Actualizando…" : "Actualizar"}
      </button>
    </div>
  </div>

  {#if cargando && documentos.length === 0}
    <div class="esq" aria-busy="true" aria-label="Cargando documentos">
      <Esqueleto alto="44px" radio="12px" />
      <Esqueleto alto="44px" radio="12px" />
    </div>
  {:else}
    <ul class="lista">
      {#each secciones as s (s.tipo)}
        <li class="seccion">
          <span class="titulo">{s.titulo}</span>
          {#if s.archivos.length === 0}
            <span class="falta">{s.opcional ? "No cargado (opcional)" : "Pendiente"}</span>
          {:else}
            {#each s.archivos as d (d.id)}
              <button type="button" class="archivo" class:activo={seleccionado?.id === d.id} onclick={() => ver(d)}>
                <span class="nombre">{d.nombre}</span>
                <span class="meta">{formatearBytes(d.bytes)}</span>
              </button>
            {/each}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}

  {#if seleccionado}
    <div class="capa-morph">
      <button type="button" class="tinte-fondo" aria-label="Cerrar vista previa" onclick={cerrarVista} transition:fade={{ duration: 180 }}></button>
      <div class="ventana-morph" in:emerger out:emerger={{ duration: 150, salida: true }} role="dialog" aria-modal="true" aria-label={`Vista previa de ${seleccionado.nombre}`}>
        <div class="contenido-morph">
          <div class="cabecera-morph">
            <div class="identidad">
              <span class="insignia-icono"><HugeiconsIcon icon={File01Icon} size={19} strokeWidth={2.1} /></span>
              <div class="textos-cabecera">
                <span class="titulo-modal">{seleccionado.nombre}</span>
                <span class="subtitulo-modal">{formatearBytes(seleccionado.bytes)}</span>
              </div>
            </div>
            <div class="acciones">
              {#if urlVista}
                <a class="boton-secundario" href={urlVista} download={seleccionado.nombre}>Descargar</a>
              {/if}
              <button type="button" class="boton-cerrar" onclick={cerrarVista} aria-label="Cerrar vista previa">
                <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
              </button>
            </div>
          </div>
          {#if cargandoVista || !urlVista}
            <Esqueleto alto="100%" radio="20px" />
          {:else}
            <iframe title={`Vista previa de ${seleccionado.nombre}`} src={urlVista}></iframe>
          {/if}
        </div>
      </div>
    </div>
  {/if}
</section>

<svelte:window onkeydown={(e) => e.key === "Escape" && seleccionado && cerrarVista()} />

<style>
  .documentos {
    width: 100%;
    margin-top: 12px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 16px;
    border-radius: 22px;
    background: var(--color-fondo-soft);
  }

  .cabecera {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
  }

  .texto {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .etiqueta {
    font-size: 12px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  p {
    margin: 0;
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .esq,
  .lista {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .lista {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  .seccion {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 10px 12px;
    border-radius: 14px;
    background: #ffffff;
  }

  .titulo {
    font-size: 11.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .falta {
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .archivo {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 8px 10px;
    border: 0;
    border-radius: 10px;
    background: var(--color-fondo-soft);
    cursor: pointer;
    text-align: left;
    transition: background-color 0.15s ease;
  }

  .archivo:hover,
  .archivo.activo {
    background: rgba(var(--vs-primary-raw), 0.14);
  }

  .nombre {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 12.5px;
    font-weight: 600;
    color: var(--color-texto-dark);
  }

  .meta {
    flex: none;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .capa-morph {
    position: fixed;
    inset: 0;
    z-index: 900;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .tinte-fondo {
    position: fixed;
    inset: 0;
    width: 100%;
    height: 100%;
    background: rgba(15, 23, 42, 0.18);
    border: none;
    cursor: default;
  }

  .ventana-morph {
    position: relative;
    width: min(760px, calc(100vw - 24px));
    height: min(78vh, 760px);
    background-color: #ffffff;
    border-radius: 30px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    transform-origin: 0 0;
    will-change: width, height, transform, border-radius;
    z-index: 910;
  }

  .contenido-morph {
    width: 100%;
    height: 100%;
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    box-sizing: border-box;
    transform-origin: top right;
    will-change: transform, opacity, filter;
  }

  .cabecera-morph {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 2px 4px;
  }

  .identidad {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
  }

  .insignia-icono {
    width: 38px;
    height: 38px;
    border-radius: 13px;
    background-color: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .textos-cabecera {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .titulo-modal {
    font-size: 15px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: -0.02em;
    line-height: 1.1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .subtitulo-modal {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .acciones {
    display: flex;
    align-items: center;
    gap: 8px;
    flex: none;
  }

  .boton-cerrar {
    width: 32px;
    height: 32px;
    border-radius: 999px;
    background-color: var(--color-fondo-soft);
    color: #64748b;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease,
      transform 0.2s ease;
  }

  .boton-cerrar:hover {
    background-color: #e2e8f0;
    color: var(--color-texto-dark);
    transform: scale(1.06);
  }

  .boton-secundario {
    padding: 8px 16px;
    border: 0;
    border-radius: var(--radio-boton);
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 12.5px;
    font-weight: 600;
    text-decoration: none;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-secundario:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  iframe {
    width: 100%;
    flex: 1;
    min-height: 0;
    border: 0;
    border-radius: 20px;
    background: var(--color-fondo-soft);
  }
</style>
