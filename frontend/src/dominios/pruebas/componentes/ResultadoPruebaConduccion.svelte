<script lang="ts">
  import type { PersonaCitada } from "../servicios/personasPruebaConduccion";
  import type { PruebaConduccion } from "../servicios/pruebaTecnicaConduccion";

  interface Propiedades {
    prueba: PruebaConduccion;
    persona: PersonaCitada;
    alVolver: () => void;
  }

  let { prueba, persona, alVolver }: Propiedades = $props();

  const fechaLarga = (iso: string) =>
    new Date(`${iso}T00:00:00`).toLocaleDateString("es-CO", { day: "numeric", month: "long", year: "numeric" });

  const diligenciada = $derived(
    new Date(prueba.registrada_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" }),
  );

  const cumple = $derived(prueba.criterios.filter((c) => c.resultado === "SI").length);

  const experiencia = $derived.by(() => {
    const meses = prueba.anos_experiencia;
    return `${meses} ${meses === 1 ? "año" : "años"}`;
  });
</script>

<section class="pagina" aria-labelledby="titulo-resultado">
  <header class="encabezado">
    <span class="etiqueta">PRUEBAS PESV</span>
    <h2 id="titulo-resultado">Formato prueba técnica de conducción</h2>
    <p class="nota">Diligenciado el {diligenciada}</p>
    <button type="button" class="volver" onclick={alVolver}>← Cambiar persona</button>
  </header>

  <section class="tarjeta">
    <h3>Datos del aspirante</h3>
    <dl>
      <div><dt>Nombres y apellidos</dt><dd>{prueba.nombres}</dd></div>
      <div><dt>Cédula</dt><dd>{persona.cedula}</dd></div>
      <div><dt>Teléfono</dt><dd>{prueba.telefono}</dd></div>
      <div><dt>Edad</dt><dd>{prueba.edad} años</dd></div>
      <div><dt>Fecha de prueba</dt><dd>{fechaLarga(prueba.fecha_prueba)}</dd></div>
      <div><dt>Licencia</dt><dd>{prueba.categoria_licencia} · vence {fechaLarga(prueba.vencimiento_licencia)}</dd></div>
      <div><dt>Experiencia como conductor</dt><dd>{experiencia}</dd></div>
      <div class="ancho"><dt>Empresas que certifican su conducción</dt><dd>{prueba.empresas}</dd></div>
      <div class="ancho"><dt>Vehículos con los que adquirió la experiencia</dt><dd>{prueba.vehiculos}</dd></div>
    </dl>
  </section>

  <section class="tarjeta">
    <div class="cabecera-seccion">
      <h3>Criterios de evaluación</h3>
      <span class="resumen">Cumple {cumple} de {prueba.criterios.length}</span>
    </div>
    <ul class="criterios">
      {#each prueba.criterios as criterio (criterio.numero)}
        <li>
          <span class="numero">{criterio.numero}</span>
          <span class="texto">{criterio.texto}</span>
          <span class="chip" class:si={criterio.resultado === "SI"}>{criterio.resultado}</span>
        </li>
      {/each}
    </ul>
  </section>

  <section class="tarjeta">
    <h3>Estado emocional a simple vista</h3>
    {#if prueba.estado_emocional.length === 0}
      <p class="nota">No se marcó ningún estado.</p>
    {:else}
      <div class="estados">
        {#each prueba.estado_emocional as estado (estado)}
          <span class="estado">{estado}</span>
        {/each}
      </div>
    {/if}
  </section>
</section>

<style>
  .pagina {
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: 24px;
    max-width: 880px;
    width: 100%;
    margin: 0 auto;
    overflow-y: auto;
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
    margin: 4px 0 6px;
  }

  h3 {
    font-size: 14px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .nota {
    font-size: 12.5px;
    color: var(--color-texto-grey);
  }

  .volver {
    align-self: flex-start;
    margin-top: 8px;
    font-size: 12px;
    font-weight: 700;
    color: var(--color-primario);
    cursor: pointer;
  }

  .tarjeta {
    background: #ffffff;
    border-radius: 20px;
    padding: 20px 22px;
    box-shadow: 0 4px 16px -6px rgba(0, 0, 0, 0.1);
  }

  .cabecera-seccion {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: 12px;
  }

  .resumen {
    font-size: 12px;
    font-weight: 700;
    color: var(--color-primario);
  }

  dl {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px 24px;
    margin: 14px 0 0;
  }

  dl .ancho {
    grid-column: 1 / -1;
  }

  dt {
    font-size: 11px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  dd {
    margin: 2px 0 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--color-texto-dark);
    overflow-wrap: anywhere;
  }

  .criterios {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
  }

  .criterios li {
    display: grid;
    grid-template-columns: 26px 1fr auto;
    align-items: center;
    gap: 10px;
    padding: 9px 0;
    font-size: 12.5px;
    color: var(--color-texto-dark);
  }

  .criterios li + li {
    border-top: 1px solid var(--color-fondo-soft);
  }

  .numero {
    font-weight: 700;
    color: var(--color-texto-grey);
  }

  .chip {
    padding: 3px 10px;
    border-radius: 10px;
    font-size: 11px;
    font-weight: 700;
    background: rgba(239, 68, 68, 0.1);
    color: #dc2626;
  }

  .chip.si {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .estados {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 10px;
  }

  .estado {
    padding: 5px 12px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-dark);
  }

  @media (max-width: 560px) {
    dl {
      grid-template-columns: 1fr;
    }
  }
</style>
