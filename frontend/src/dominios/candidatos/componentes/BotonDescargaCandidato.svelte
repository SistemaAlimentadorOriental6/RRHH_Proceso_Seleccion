<script lang="ts">
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Cancel01Icon, Download01Icon, Tick02Icon } from "@hugeicons/core-free-icons";
  import { morphDesdeOrigen, type ParCompartido } from "../../../compartido/animaciones/morphDesdeOrigen";
  import {
    descargarArchivoZip,
    urlExportarAptos,
    urlExportarCandidato,
  } from "../infraestructura/clienteDescargasHttp";

  interface Propiedades {
    /** Nombre de la persona (descarga unitaria) o de la vacante (descarga de aptos). */
    nombre: string;
    idsVacantes: string[];
    /** Ficha de la persona; sin ella se descargan los aptos de las vacantes. */
    urlDetalle?: string;
    /** Con texto, el botón es una píldora con etiqueta en vez de solo el icono. */
    etiquetaBoton?: string;
    /** Cuántos aptos entran, para mostrarlo en el panel. */
    cantidad?: number;
  }

  let { nombre, idsVacantes, urlDetalle, etiquetaBoton, cantidad }: Propiedades = $props();

  const esAptos = $derived(!urlDetalle);

  // La clave es la que entiende el servidor en ?incluir=.
  const PIEZAS = $derived([
    esAptos
      ? { clave: "datos", titulo: "Tabla de aptos", detalle: "aptos.csv: nombre, cédula, teléfono, correo y score" }
      : { clave: "datos", titulo: "Datos de contacto", detalle: "datos.txt: cédula, teléfono, correo y resultado" },
    { clave: "original", titulo: "Hoja de vida original", detalle: esAptos ? "Una carpeta por persona con el archivo original" : "El archivo tal como lo subió la persona" },
    { clave: "hoja", titulo: "Hoja de vida en PDF", detalle: "Versión convertida a PDF" },
    { clave: "perfil", titulo: "Perfil", detalle: esAptos ? "PDF del perfil de cada persona" : "PDF con el perfil de la persona" },
  ]);

  let abierto = $state(false);
  let seleccion = $state(new Set(["datos", "original", "hoja", "perfil"]));
  let descargando = $state(false);
  let raiz: HTMLDivElement | undefined = $state();
  let disparador: HTMLButtonElement | undefined = $state();
  let iconoRef: HTMLSpanElement | undefined = $state();

  const todas = $derived(seleccion.size === PIEZAS.length);

  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => disparador ?? null,
    ventana: ".ventana-descarga",
    contenido: ".contenido-descarga",
    compartidos: (nodo) => {
      const pares: ParCompartido[] = [];
      const svgOrigen = iconoRef?.querySelector("svg") as HTMLElement | null;
      const svgDestino = nodo.querySelector('[data-shared="icono"] svg') as HTMLElement | null;
      if (svgOrigen && svgDestino) pares.push({ origen: svgOrigen, destino: svgDestino });
      return pares;
    },
    duracionApertura: 380,
    duracionCierre: 280,
  });

  function cerrar(devolverFoco = true): void {
    abierto = false;
    if (devolverFoco) disparador?.focus();
  }

  function alternar(clave: string): void {
    const nueva = new Set(seleccion);
    if (!nueva.delete(clave)) nueva.add(clave);
    seleccion = nueva;
  }

  async function descargar(): Promise<void> {
    descargando = true;
    const incluir = todas ? undefined : [...seleccion];
    const url = urlDetalle
      ? urlExportarCandidato(idsVacantes, urlDetalle, incluir)
      : urlExportarAptos(idsVacantes, incluir);
    const respaldo = urlDetalle ? `${nombre}.zip` : "candidatos-aptos.zip";
    try {
      const resultado = await descargarArchivoZip(url, respaldo);
      if (resultado) {
        const objetoUrl = URL.createObjectURL(resultado.blob);
        const a = document.createElement("a");
        a.href = objetoUrl;
        a.download = resultado.nombreArchivo;
        document.body.appendChild(a);
        a.click();
        a.remove();
        setTimeout(() => URL.revokeObjectURL(objetoUrl), 1000);
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "No se pudo descargar el archivo.");
    } finally {
      descargando = false;
      cerrar();
    }
  }
</script>

<svelte:window
  onkeydown={(e) => e.key === "Escape" && abierto && cerrar()}
  onpointerdown={(e) => abierto && raiz && !raiz.contains(e.target as Node) && cerrar(false)}
/>

<div class="raiz" class:raiz-abierta={abierto} bind:this={raiz}>
  <button
    bind:this={disparador}
    type="button"
    class="boton-descargar"
    aria-haspopup="dialog"
    aria-expanded={abierto}
    onclick={() => (abierto ? cerrar(false) : (abierto = true))}
    class:con-texto={!!etiquetaBoton}
    title={esAptos ? "Elegir qué exportar de los aptos" : `Elegir qué descargar de ${nombre}`}
    aria-label={esAptos ? "Exportar aptos" : `Descargar la información de ${nombre}`}
  >
    <span class="icono-origen" bind:this={iconoRef}><HugeiconsIcon icon={Download01Icon} size={etiquetaBoton ? 14 : 15} strokeWidth={2.2} /></span>
    {#if etiquetaBoton}<span>{etiquetaBoton}</span>{/if}
  </button>

  {#if abierto}
    <div class="capa" in:morphApertura out:morphCierre>
      <div class="ventana-descarga" role="dialog" aria-label="Elegir qué descargar">
        <div class="contenido-descarga">
          <div class="cabecera">
            <div class="identidad">
              <span class="insignia-icono" data-shared="icono"><HugeiconsIcon icon={Download01Icon} size={19} strokeWidth={2.1} /></span>
              <div class="textos">
                <span class="titulo">{esAptos ? "Exportar aptos" : "Descargar"}</span>
                <span class="subtitulo" title={nombre}>{esAptos && cantidad !== undefined ? `${cantidad} ${cantidad === 1 ? "apto" : "aptos"} · ${nombre}` : nombre}</span>
              </div>
            </div>
            <button type="button" class="boton-cerrar" onclick={() => cerrar()} aria-label="Cerrar">
              <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
            </button>
          </div>

          <div class="lista">
            {#each PIEZAS as pieza, i (pieza.clave)}
              {@const marcada = seleccion.has(pieza.clave)}
              <button
                type="button"
                class="pieza"
                class:marcada
                role="checkbox"
                aria-checked={marcada}
                data-cascada={i < 5 ? "" : undefined}
                onclick={() => alternar(pieza.clave)}
              >
                <span class="cuerpo">
                  <span class="etiqueta">{pieza.titulo}</span>
                  <span class="detalle">{pieza.detalle}</span>
                </span>
                <span class="casilla" aria-hidden="true"><HugeiconsIcon icon={Tick02Icon} size={13} strokeWidth={3} /></span>
              </button>
            {/each}
          </div>

          <div class="pie" data-cascada>
            <button type="button" class="enlace" onclick={() => (seleccion = new Set(todas ? [] : PIEZAS.map((p) => p.clave)))}>
              {todas ? "Quitar todo" : "Marcar todo"}
            </button>
            <button type="button" class="confirmar" disabled={seleccion.size === 0 || descargando} onclick={descargar}>
              {descargando ? "Descargando…" : "Descargar"}
            </button>
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .raiz {
    position: relative;
    isolation: isolate;
    display: flex;
  }

  .raiz.raiz-abierta {
    z-index: 30;
  }

  .boton-descargar {
    flex-shrink: 0;
    border: 0;
    cursor: pointer;
    display: grid;
    place-items: center;
    width: 36px;
    border-radius: 14px;
    background: #ffffff;
    color: var(--color-texto-dark);
    transition: var(--transicion-vuesax);
  }

  .boton-descargar:hover {
    background: var(--color-primario);
    color: #ffffff;
  }

  /* Variante con texto: igual que los demás botones secundarios de la vacante. */
  .boton-descargar.con-texto {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    width: auto;
    padding: 9px 15px;
    font: inherit;
    font-size: 12px;
    font-weight: 600;
    background: var(--color-fondo-soft);
  }

  .boton-descargar.con-texto:hover {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .boton-descargar:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .icono-origen {
    display: inline-flex;
  }

  .capa {
    display: contents;
  }

  /* El panel nace del botón (abajo a la derecha de la tarjeta) y crece hacia arriba y a la izquierda. */
  .ventana-descarga {
    position: absolute;
    z-index: 2;
    bottom: 0;
    right: 0;
    width: 320px;
    max-width: calc(100vw - 24px);
    background: #ffffff;
    border-radius: 30px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    will-change: width, height, transform, border-radius;
  }

  .contenido-descarga {
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    box-sizing: border-box;
    will-change: transform, opacity;
  }

  .cabecera {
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

  .textos {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .titulo {
    font-size: 16px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: -0.02em;
    line-height: 1.1;
  }

  .subtitulo {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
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
    flex-shrink: 0;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .boton-cerrar:hover {
    background-color: #e2e8f0;
    color: var(--color-texto-dark);
  }

  .lista {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .pieza {
    width: 100%;
    padding: 12px 14px;
    border-radius: 20px;
    background-color: #f8fafc;
    display: flex;
    align-items: center;
    gap: 12px;
    text-align: left;
    font: inherit;
    cursor: pointer;
    transition: background-color 0.2s ease;
  }

  /* Hover apenas perceptible, igual que en el resto de paneles. */
  .pieza:hover:not(.marcada) {
    background-color: #f3f6f9;
  }

  .pieza:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .pieza.marcada {
    background-color: rgba(var(--vs-primary-raw), 0.1);
  }

  .cuerpo {
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex: 1;
    min-width: 0;
  }

  .etiqueta {
    font-size: 13px;
    font-weight: 700;
    color: var(--color-texto-dark);
    line-height: 1.25;
  }

  .pieza.marcada .etiqueta {
    color: var(--color-primario);
  }

  .detalle {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
    line-height: 1.35;
  }

  .casilla {
    width: 22px;
    height: 22px;
    border-radius: 8px;
    background-color: #ffffff;
    box-shadow: inset 0 0 0 1.5px #d5dde5;
    color: transparent;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    transition:
      background-color 0.2s ease,
      color 0.2s ease,
      box-shadow 0.2s ease;
  }

  .pieza.marcada .casilla {
    background-color: var(--color-primario);
    box-shadow: none;
    color: #ffffff;
  }

  .pie {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 0 2px;
  }

  .enlace {
    font: inherit;
    font-size: 12px;
    font-weight: 700;
    color: var(--color-texto-grey);
    cursor: pointer;
    padding: 8px 10px;
    border-radius: 12px;
    transition: background-color 0.2s ease;
  }

  .enlace:hover {
    background-color: var(--color-fondo-soft);
  }

  .confirmar {
    font: inherit;
    font-size: 12.5px;
    font-weight: 700;
    padding: 10px 20px;
    border-radius: 999px;
    background-color: var(--color-primario);
    color: #ffffff;
    cursor: pointer;
    transition: opacity 0.2s ease;
  }

  .confirmar:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
</style>
