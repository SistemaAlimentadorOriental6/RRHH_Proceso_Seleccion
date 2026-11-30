<script lang="ts">
  import { onMount } from "svelte";
  import { fade } from "svelte/transition";
  import toast from "svelte-french-toast";
  import { calificarPrueba } from "../modelos/pruebaConocimiento";
  import ModalResultadoPrueba from "../componentes/ModalResultadoPrueba.svelte";
  import {
    cargarResultadosPruebaConocimiento,
    type ResultadoPruebaConocimiento,
  } from "../servicios/pruebaConocimiento";

  type Filtro = "todos" | "aprueban" | "no_aprueban";

  const iniciales = (nombre: string) =>
    nombre
      .split(" ")
      .slice(0, 2)
      .map((parte) => parte[0])
      .join("")
      .toUpperCase();

  const fecha = (iso: string) =>
    new Date(iso).toLocaleDateString("es-CO", { day: "2-digit", month: "short", year: "numeric" });

  let resultados = $state<ResultadoPruebaConocimiento[]>([]);
  let cargando = $state(true);
  let busqueda = $state("");
  let filtro = $state<Filtro>("todos");
  let abierto = $state<ResultadoPruebaConocimiento | null>(null);

  const filas = $derived(resultados.map((r) => ({ r, nota: calificarPrueba(r.respuestas) })));
  const aprueban = $derived(filas.filter((f) => f.nota.aprueba).length);
  const filtros = $derived<[Filtro, string, number][]>([
    ["todos", "Todos", filas.length],
    ["aprueban", "Aprueban", aprueban],
    ["no_aprueban", "No aprueban", filas.length - aprueban],
  ]);

  const visibles = $derived.by(() => {
    const q = busqueda.trim().toLowerCase();
    return filas.filter(
      ({ r, nota }) =>
        (filtro === "todos" || (filtro === "aprueban") === nota.aprueba) &&
        (!q || r.persona.nombre.toLowerCase().includes(q) || r.persona.cedula.includes(q)),
    );
  });

  onMount(async () => {
    try {
      resultados = await cargarResultadosPruebaConocimiento();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer los resultados");
    } finally {
      cargando = false;
    }
  });
</script>

<section class="pagina">
  <header>
    <h2>Resultados prueba de conocimiento</h2>
    <input class="input-premium" type="search" placeholder="Buscar por nombre o cédula" bind:value={busqueda} aria-label="Buscar" />
  </header>

  <div class="filtros" role="group" aria-label="Filtrar por resultado">
    {#each filtros as [valor, texto, cuenta] (valor)}
      <button type="button" class:activo={filtro === valor} onclick={() => (filtro = valor)}>
        {texto} <span>{cuenta}</span>
      </button>
    {/each}
  </div>

  {#if cargando}
    <p class="vacio">Cargando…</p>
  {:else if visibles.length === 0}
    <p class="vacio">{resultados.length === 0 ? "Aún nadie ha enviado la prueba." : "Ninguna persona coincide."}</p>
  {:else}
    <div class="rejilla">
      {#each visibles as { r, nota } (r.persona.postulacion_id)}
        <button type="button" class="tarjeta" onclick={() => (abierto = r)} in:fade={{ duration: 200 }}>
          <span class="avatar" class:aprueba={nota.aprueba}>{iniciales(r.persona.nombre)}</span>
          <span class="datos">
            <b>{r.persona.nombre}</b>
            <small>C.C. {r.persona.cedula} · {fecha(r.enviada_en)}</small>
          </span>
          <span class="sello" class:aprueba={nota.aprueba}>{nota.aciertos}/{nota.total}</span>
        </button>
      {/each}
    </div>
  {/if}
</section>

{#if abierto}
  <ModalResultadoPrueba resultado={abierto} alCerrar={() => (abierto = null)} />
{/if}

<style>
  .pagina {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 24px;
    width: 100%;
    max-width: 960px;
    margin: 0 auto;
    overflow-y: auto;
    scrollbar-width: thin;
  }

  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  h2 {
    font-size: 20px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  input {
    width: 260px;
    max-width: 100%;
    padding: 10px 16px;
    border-radius: 14px;
    font: inherit;
    font-size: 13px;
  }

  .filtros {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .filtros button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 7px 14px;
    border-radius: 12px;
    background: var(--color-fondo-soft);
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-texto-dark);
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .filtros button span {
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .filtros button.activo {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-weight: 700;
  }

  .filtros button.activo span {
    color: inherit;
  }

  .vacio {
    padding: 40px 0;
    text-align: center;
    font-size: 13px;
    color: var(--color-texto-grey);
  }

  .rejilla {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: 12px;
  }

  .tarjeta {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 14px 16px;
    border-radius: 20px;
    background: #ffffff;
    box-shadow: 0 4px 16px -6px rgba(0, 0, 0, 0.1);
    text-align: left;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .tarjeta:hover,
  .tarjeta:focus-visible {
    box-shadow: 0 10px 24px -8px rgba(var(--vs-primary-raw), 0.3);
    outline: none;
  }

  .avatar {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    flex-shrink: 0;
    border-radius: 14px;
    background: rgba(239, 68, 68, 0.1);
    color: #dc2626;
    font-size: 13px;
    font-weight: 700;
  }

  .avatar.aprueba {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .datos {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
    font-size: 13px;
    color: var(--color-texto-dark);
  }

  .datos b {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  small {
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .sello {
    padding: 4px 10px;
    border-radius: 10px;
    background: rgba(239, 68, 68, 0.1);
    color: #dc2626;
    font-size: 12px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }

  .sello.aprueba {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }
</style>
