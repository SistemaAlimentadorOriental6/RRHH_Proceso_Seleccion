<script lang="ts">
  import { onMount } from "svelte";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { Calendar03Icon, Cancel01Icon, ChevronDownIcon, UserGroupIcon } from "@hugeicons/core-free-icons";
  import { morphDesdeOrigen, type ParCompartido } from "../../../compartido/animaciones/morphDesdeOrigen";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import { cargarAgenda } from "../../configuracion/servicios/almacenAgenda";
  import { claveDia, lunesDe } from "../../configuracion/modelos/agendaCitaciones";
  import { cargarConteos } from "../servicios/validacionPersonal";

  // fechas: los días habilitados de la semana elegida (AAAA-MM-DD). Arranca con el día de la URL y,
  // cuando llega la agenda, se completa con los días habilitados de esa semana.
  let { fechas = $bindable() }: { fechas: string[] } = $props();

  // Días ya pasados y por venir que se consultan en la agenda de citaciones.
  const DIAS_ATRAS = 60;
  const DIAS_ADELANTE = 120;
  const DIAS = ["Lun", "Mar", "Mié", "Jue", "Vie", "Sáb", "Dom"];
  const MESES = ["ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"];

  let abierto = $state(false);
  let raiz: HTMLDivElement | undefined = $state();
  let disparador: HTMLButtonElement | undefined = $state();
  let lista: HTMLDivElement | undefined = $state();
  let iconoRef: HTMLSpanElement | undefined = $state();
  let textoRef: HTMLSpanElement | undefined = $state();
  let habilitados = $state<{ fecha: string; hora: string }[]>([]);
  let cargandoDias = $state(true);
  let errorDias = $state(false);
  // Personas confirmadas por día; undefined mientras se consulta.
  let conteos = $state<Record<string, number | undefined>>({});

  const aFecha = (f: string) => new Date(`${f}T00:00:00`);
  const corto = (f: string) => {
    const d = aFecha(f);
    return `${DIAS[(d.getDay() + 6) % 7]} ${d.getDate()}`;
  };

  function etiquetaSemana(lunes: string): string {
    const ini = aFecha(lunes);
    const fin = new Date(ini.getFullYear(), ini.getMonth(), ini.getDate() + 6);
    const mesIni = ini.getMonth() === fin.getMonth() ? "" : ` ${MESES[ini.getMonth()]}`;
    return `${ini.getDate()}${mesIni} – ${fin.getDate()} ${MESES[fin.getMonth()]}`;
  }

  // La semana que se está viendo siempre aparece, aunque sus días ya no estén habilitados.
  const diasVisibles = $derived.by(() => {
    const fuera = fechas.filter((f) => !habilitados.some((h) => h.fecha === f)).map((f) => ({ fecha: f, hora: "" }));
    return [...habilitados, ...fuera].sort((a, b) => a.fecha.localeCompare(b.fecha));
  });

  const semanas = $derived.by(() => {
    const porSemana = new Map<string, { fecha: string; hora: string }[]>();
    for (const d of diasVisibles) {
      const lunes = lunesDe(d.fecha);
      porSemana.set(lunes, [...(porSemana.get(lunes) ?? []), d]);
    }
    return [...porSemana].map(([lunes, items]) => ({
      lunes,
      etiqueta: etiquetaSemana(lunes),
      items,
      total: items.reduce((suma, d) => suma + (conteos[d.fecha] ?? 0), 0),
      pendiente: items.some((d) => conteos[d.fecha] === undefined),
    }));
  });

  const lunesElegido = $derived(fechas[0] ? lunesDe(fechas[0]) : "");
  const elegida = $derived(semanas.find((s) => s.lunes === lunesElegido));
  const tituloSemana = $derived(`Semana ${lunesElegido ? etiquetaSemana(lunesElegido) : "…"}`);

  async function cargar(): Promise<void> {
    const hoy = new Date();
    const desde = new Date(hoy.getFullYear(), hoy.getMonth(), hoy.getDate() - DIAS_ATRAS);
    const hasta = new Date(hoy.getFullYear(), hoy.getMonth(), hoy.getDate() + DIAS_ADELANTE);
    try {
      const agenda = await cargarAgenda(claveDia(desde), claveDia(hasta));
      habilitados = agenda.filter((d) => d.habilitado).map((d) => ({ fecha: d.fecha, hora: d.hora }));
      // Completa la semana de la URL con todos sus días habilitados.
      const deLaSemana = habilitados.filter((d) => lunesDe(d.fecha) === lunesElegido).map((d) => d.fecha).sort();
      if (deLaSemana.length > 0 && deLaSemana.join() !== fechas.join()) fechas = deLaSemana;
    } catch {
      errorDias = true;
    } finally {
      cargandoDias = false;
    }
    // Una sola consulta cuenta todos los días. Si falla queda en 0: el badge es informativo, no bloquea elegir la semana.
    const dias = diasVisibles.map((d) => d.fecha);
    const porDia = dias.length ? await cargarConteos(dias[0], dias[dias.length - 1]).catch(() => ({})) : {};
    for (const d of dias) conteos[d] = (porDia as Record<string, number>)[d] ?? 0;
  }

  onMount(() => void cargar());

  // Igual que "Configuración" en el encabezado: el botón se convierte en el panel y vuelve a plegarse
  // en él; el icono y el título viajan de uno a otro.
  const { apertura: morphApertura, cierre: morphCierre } = morphDesdeOrigen({
    origen: () => disparador ?? null,
    ventana: ".ventana-dias",
    contenido: ".contenido-dias",
    compartidos: (nodo) => {
      const pares: ParCompartido[] = [];
      const svgOrigen = iconoRef?.querySelector("svg") as HTMLElement | null;
      const svgDestino = nodo.querySelector('[data-shared="icono"] svg') as HTMLElement | null;
      if (svgOrigen && svgDestino) pares.push({ origen: svgOrigen, destino: svgDestino });
      const tituloDestino = nodo.querySelector('[data-shared="titulo"]') as HTMLElement | null;
      if (textoRef && tituloDestino) pares.push({ origen: textoRef, destino: tituloDestino });
      return pares;
    },
  });

  function cerrar(devolverFoco = true): void {
    abierto = false;
    if (devolverFoco) disparador?.focus();
  }

  function elegir(items: { fecha: string }[]): void {
    cerrar();
    const nuevas = items.map((d) => d.fecha);
    if (nuevas.join() !== fechas.join()) fechas = nuevas;
  }

  // Al abrir, la semana elegida queda a la vista.
  $effect(() => {
    if (abierto) lista?.querySelector('[aria-current="true"]')?.scrollIntoView({ block: "center" });
  });
</script>

<svelte:window
  onkeydown={(e) => e.key === "Escape" && abierto && cerrar()}
  onpointerdown={(e) => abierto && raiz && !raiz.contains(e.target as Node) && cerrar(false)}
/>

<div class="selector" class:selector-abierto={abierto} bind:this={raiz}>
  <button
    bind:this={disparador}
    type="button"
    class="disparador"
    class:abierto
    aria-haspopup="dialog"
    aria-expanded={abierto}
    onclick={() => (abierto ? cerrar(false) : (abierto = true))}
  >
    <span class="icono-origen" bind:this={iconoRef}>
      <HugeiconsIcon icon={Calendar03Icon} size={15} strokeWidth={2.1} />
    </span>
    <span class="texto-fecha" bind:this={textoRef}>{tituloSemana}</span>
    <span class="badge" class:vacio={elegida && !elegida.pendiente && elegida.total === 0}>
      {#if !elegida || elegida.pendiente}…{:else}{elegida.total}{/if}
    </span>
    <span class="flecha" class:girada={abierto} aria-hidden="true">
      <HugeiconsIcon icon={ChevronDownIcon} size={14} strokeWidth={2} />
    </span>
  </button>

  {#if abierto}
    <div class="capa-dias" in:morphApertura out:morphCierre>
      <div class="ventana-dias" role="dialog" aria-label="Semanas de citación">
        <div class="contenido-dias">
          <div class="cabecera-dias">
            <div class="identidad-dias">
              <span class="insignia-icono" data-shared="icono">
                <HugeiconsIcon icon={Calendar03Icon} size={19} strokeWidth={2.1} />
              </span>
              <div class="textos-cabecera">
                <span class="titulo-dias" data-shared="titulo">{tituloSemana}</span>
                <span class="subtitulo-dias">Elige la semana de citaciones</span>
              </div>
            </div>
            <button type="button" class="boton-cerrar" onclick={() => cerrar()} aria-label="Cerrar selector de semanas">
              <HugeiconsIcon icon={Cancel01Icon} size={15} strokeWidth={2.2} />
            </button>
          </div>

          <div class="lista-semanas" bind:this={lista}>
            {#if cargandoDias}
              {#each Array(3) as _, i (i)}
                <div class="fila-esq">
                  <Esqueleto ancho="38px" alto="38px" radio="13px" />
                  <div class="esq-textos"><Esqueleto ancho="50%" alto="13px" /><Esqueleto ancho="75%" alto="10px" /></div>
                  <Esqueleto ancho="28px" alto="20px" radio="999px" />
                </div>
              {/each}
            {:else if errorDias && habilitados.length === 0}
              <p class="aviso">No se pudo leer la agenda de citaciones.</p>
            {:else if semanas.length === 0}
              <p class="aviso">No hay días habilitados en la agenda.</p>
            {:else}
              {#each semanas as semana, s (semana.lunes)}
                <button
                  type="button"
                  class="tarjeta-semana"
                  class:elegida={semana.lunes === lunesElegido}
                  aria-current={semana.lunes === lunesElegido ? "true" : undefined}
                  data-cascada={s < 5 ? "" : undefined}
                  onclick={() => elegir(semana.items)}
                >
                  <span class="icono-semana">
                    <HugeiconsIcon icon={UserGroupIcon} size={18} strokeWidth={semana.lunes === lunesElegido ? 2.2 : 1.9} />
                  </span>
                  <span class="cuerpo-semana">
                    <span class="etiqueta-semana">Semana {semana.etiqueta}</span>
                    <span class="descripcion-semana">
                      {#each semana.items as d, k (d.fecha)}{k > 0 ? " · " : ""}{corto(d.fecha)}{#if conteos[d.fecha] !== undefined} ({conteos[d.fecha]}){/if}{/each}
                    </span>
                  </span>
                  <span class="badge" class:vacio={!semana.pendiente && semana.total === 0}>
                    {semana.pendiente ? "…" : semana.total}
                  </span>
                </button>
              {/each}
            {/if}
          </div>
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .selector {
    position: relative;
    isolation: isolate;
  }

  .selector.selector-abierto {
    z-index: 30;
  }

  .disparador {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 0 14px;
    height: 40px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-grey);
    font: inherit;
    font-size: 12.5px;
    font-weight: 600;
    cursor: pointer;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .disparador:hover,
  .disparador.abierto {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .disparador:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .icono-origen {
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }

  .texto-fecha {
    line-height: 1;
    color: var(--color-texto-dark);
    font-weight: 700;
  }

  .flecha {
    display: inline-flex;
    transition: transform 0.2s ease;
  }

  .flecha.girada {
    transform: rotate(180deg);
  }

  .badge {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    min-width: 22px;
    justify-content: center;
    padding: 2px 8px;
    border-radius: 999px;
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
    font-size: 10.5px;
    font-weight: 700;
  }

  .badge.vacio {
    background: #ffffff;
    color: var(--color-texto-grey);
  }

  .capa-dias {
    display: contents;
  }

  /* El panel nace en el sitio del botón (esquina superior derecha) y crece hacia abajo y a la izquierda. */
  .ventana-dias {
    position: absolute;
    z-index: 2;
    top: 0;
    right: 0;
    width: 348px;
    max-width: calc(100vw - 24px);
    background: #ffffff;
    border-radius: 30px;
    box-shadow: 0 16px 36px -10px rgba(15, 23, 42, 0.22);
    overflow: hidden;
    contain: layout paint;
    will-change: width, height, transform, border-radius;
  }

  .contenido-dias {
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    box-sizing: border-box;
    transform-origin: top right;
    will-change: transform, opacity;
  }

  .cabecera-dias {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 2px 4px;
  }

  .identidad-dias {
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

  .titulo-dias {
    font-size: 16px;
    font-weight: 800;
    color: var(--color-texto-dark);
    letter-spacing: -0.02em;
    line-height: 1.1;
    display: inline-block;
    /* Mismo motivo que en el encabezado: sin esto el fantasma del título se escala contra el ancho del subtítulo. */
    align-self: flex-start;
  }

  .subtitulo-dias {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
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
      color 0.2s ease,
      transform 0.2s ease;
  }

  .boton-cerrar:hover {
    background-color: #e2e8f0;
    color: var(--color-texto-dark);
    transform: scale(1.06);
  }

  .lista-semanas {
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-height: 340px;
    overflow-y: auto;
    scrollbar-width: thin;
    /* Deja sitio a la sombra de la tarjeta al subir en hover. */
    padding: 2px;
    margin: -2px;
  }

  .tarjeta-semana {
    width: 100%;
    padding: 13px 14px;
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

  /* Hover apenas perceptible: solo un tono más claro, sin elevar ni sombra. */
  .tarjeta-semana:hover:not(.elegida) {
    background-color: #f3f6f9;
  }

  .tarjeta-semana:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .tarjeta-semana.elegida {
    background-color: rgba(var(--vs-primary-raw), 0.1);
  }

  .icono-semana {
    width: 38px;
    height: 38px;
    border-radius: 13px;
    background-color: #ffffff;
    color: #475569;
    box-shadow: 0 2px 6px rgba(15, 23, 42, 0.05);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    transition:
      background-color 0.2s ease,
      color 0.2s ease;
  }

  .tarjeta-semana.elegida .icono-semana {
    background-color: var(--color-primario);
    color: #ffffff;
  }

  .cuerpo-semana {
    display: flex;
    flex-direction: column;
    gap: 2px;
    flex: 1;
    min-width: 0;
  }

  .etiqueta-semana {
    font-size: 13px;
    font-weight: 700;
    color: var(--color-texto-dark);
    line-height: 1.25;
  }

  .tarjeta-semana.elegida .etiqueta-semana {
    color: var(--color-primario);
  }

  .descripcion-semana {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
    line-height: 1.35;
  }

  .fila-esq {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 13px 14px;
    border-radius: 20px;
    background-color: #f8fafc;
  }

  .esq-textos {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 7px;
  }

  .aviso {
    margin: 0;
    padding: 14px 8px;
    font-size: 12.5px;
    color: var(--color-texto-grey);
  }
</style>
