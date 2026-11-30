<script lang="ts">
  import { onMount } from "svelte";
  import toast from "svelte-french-toast";
  import ModalFormularioSeleccion from "../componentes/ModalFormularioSeleccion.svelte";
  import {
    cargarResultadosFormularioSeleccion,
    type FormularioRegistrado,
  } from "../servicios/formularioSeleccion";

  let formularios = $state<FormularioRegistrado[]>([]);
  let cargando = $state(true);
  let busqueda = $state("");
  let abierto = $state<FormularioRegistrado | null>(null);

  const fecha = (iso: string) =>
    new Date(iso).toLocaleString("es-CO", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

  const visibles = $derived.by(() => {
    const q = busqueda.trim().toLowerCase();
    if (!q) return formularios;
    return formularios.filter(
      (f) =>
        (f.respuestas.nombres_completos ?? "").toLowerCase().includes(q) ||
        (f.respuestas.numero_identificacion ?? "").includes(q),
    );
  });

  onMount(async () => {
    try {
      formularios = await cargarResultadosFormularioSeleccion();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible leer los formularios");
    } finally {
      cargando = false;
    }
  });
</script>

<section class="pagina">
  <header class="encabezado">
    <div>
      <span class="etiqueta">FORMULARIO DE SELECCIÓN</span>
      <h2>Resultados</h2>
    </div>
    <div class="acciones">
      <span class="total">{visibles.length} de {formularios.length}</span>
      <input type="search" placeholder="Buscar por nombre o cédula" bind:value={busqueda} aria-label="Buscar" />
    </div>
  </header>

  {#if cargando}
    <p class="vacio">Cargando…</p>
  {:else if formularios.length === 0}
    <p class="vacio">Todavía nadie ha enviado el formulario.</p>
  {:else if visibles.length === 0}
    <p class="vacio">Ninguna persona coincide con la búsqueda.</p>
  {:else}
    <div class="tabla-envoltorio">
      <table>
        <thead>
          <tr>
            <th>Nombre</th>
            <th>Cédula</th>
            <th>Cargo</th>
            <th>Celular</th>
            <th>Ciudad de residencia</th>
            <th>EPS</th>
            <th>Enviado</th>
          </tr>
        </thead>
        <tbody>
          {#each visibles as formulario (formulario.id)}
            <tr tabindex="0" onclick={() => (abierto = formulario)} onkeydown={(e) => e.key === "Enter" && (abierto = formulario)}>
              <td class="nombre">{formulario.respuestas.nombres_completos}</td>
              <td>{formulario.respuestas.numero_identificacion}</td>
              <td>{formulario.respuestas.cargo}</td>
              <td>{formulario.respuestas.celular}</td>
              <td>{formulario.respuestas.ciudad_residencia}</td>
              <td>{formulario.respuestas.eps}</td>
              <td class="fecha">{fecha(formulario.registrado_en)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

{#if abierto}
  <ModalFormularioSeleccion formulario={abierto} alCerrar={() => (abierto = null)} />
{/if}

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
    padding: 12px 14px;
    border-top: 1px solid var(--color-fondo-soft);
    white-space: nowrap;
  }

  tbody tr {
    cursor: pointer;
    transition: background-color 0.15s ease;
  }

  tbody tr:hover,
  tbody tr:focus-visible {
    background: rgba(var(--vs-primary-raw), 0.06);
    outline: none;
  }

  .nombre {
    font-weight: 600;
  }

  .fecha {
    color: var(--color-texto-grey);
  }
</style>
