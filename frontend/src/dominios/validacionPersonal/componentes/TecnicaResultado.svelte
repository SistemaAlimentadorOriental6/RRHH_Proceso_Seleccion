<script lang="ts">
  import type { PersonaCitada } from "../../pruebas/servicios/personasPruebaConduccion";
  import type { PruebaConduccion } from "../../pruebas/servicios/pruebaTecnicaConduccion";
  import { UMBRAL_TECNICA } from "../modelos/etapasValidacion";

  let { prueba, persona }: { prueba: PruebaConduccion; persona: PersonaCitada } = $props();

  const fechaLarga = (iso: string) =>
    new Date(`${iso}T00:00:00`).toLocaleDateString("es-CO", { day: "numeric", month: "long", year: "numeric" });

  const diligenciada = $derived(
    new Date(prueba.registrada_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" }),
  );
  const cumple = $derived(prueba.criterios.filter((c) => c.resultado === "SI").length);
  const total = $derived(prueba.criterios.length);
  const aprueba = $derived(total > 0 && cumple / total >= UMBRAL_TECNICA);

  const datos = $derived<[string, string, boolean?][]>([
    ["Nombres y apellidos", prueba.nombres],
    ["Cédula", persona.cedula],
    ["Teléfono", prueba.telefono],
    ["Edad", `${prueba.edad} años`],
    ["Fecha de prueba", fechaLarga(prueba.fecha_prueba)],
    ["Licencia", `${prueba.categoria_licencia} · vence ${fechaLarga(prueba.vencimiento_licencia)}`],
    ["Experiencia como conductor", `${prueba.anos_experiencia} ${prueba.anos_experiencia === 1 ? "año" : "años"}`],
    ["Empresas que certifican su conducción", prueba.empresas, true],
    ["Vehículos con los que adquirió la experiencia", prueba.vehiculos, true],
  ]);
</script>

<div class="tecnica">
  <div class="veredicto" class:aprueba>
    <strong>{aprueba ? "Aprobada" : "Reprobada"}</strong>
    <span>Cumple {cumple} de {total} criterios · mínimo {Math.round(UMBRAL_TECNICA * 100)}%</span>
  </div>
  <span class="enviada">Diligenciado el {diligenciada}</span>

  <section>
    <h4>Datos del aspirante</h4>
    <dl>
      {#each datos as [etiqueta, valor, ancho] (etiqueta)}
        <div class:ancho><dt>{etiqueta}</dt><dd>{valor}</dd></div>
      {/each}
    </dl>
  </section>

  <section>
    <h4>Criterios de evaluación</h4>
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

  <section>
    <h4>Estado emocional a simple vista</h4>
    {#if prueba.estado_emocional.length === 0}
      <p class="enviada">No se marcó ningún estado.</p>
    {:else}
      <div class="estados">
        {#each prueba.estado_emocional as estado (estado)}
          <span class="estado">{estado}</span>
        {/each}
      </div>
    {/if}
  </section>
</div>

<style>
  .tecnica {
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .veredicto {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 2px 12px;
    padding: 14px 18px;
    border-radius: 18px;
    background: rgba(239, 68, 68, 0.08);
    color: #dc2626;
  }

  .veredicto.aprueba {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .veredicto strong {
    font-size: 15px;
    font-weight: 700;
  }

  .veredicto span {
    font-size: 12px;
    font-weight: 500;
  }

  .enviada {
    font-size: 11.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  h4 {
    margin-bottom: 10px;
    padding-bottom: 8px;
    border-bottom: 1px solid var(--color-fondo-soft);
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--color-texto-grey);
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

  dl div.ancho {
    grid-column: 1 / -1;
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

  .criterios {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
    gap: 8px;
  }

  .criterios li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 14px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
    font-size: 12.5px;
    color: var(--color-texto-dark);
  }

  .numero {
    width: 18px;
    flex-shrink: 0;
    font-weight: 700;
    color: var(--color-texto-grey);
  }

  .texto {
    flex: 1;
    line-height: 1.4;
  }

  .chip {
    padding: 3px 10px;
    border-radius: 999px;
    background: rgba(239, 68, 68, 0.1);
    color: #dc2626;
    font-size: 11px;
    font-weight: 700;
  }

  .chip.si {
    background: rgba(var(--vs-primary-raw), 0.14);
    color: var(--color-primario);
  }

  .estados {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .estado {
    padding: 5px 12px;
    border-radius: 999px;
    background: var(--color-fondo-soft);
    font-size: 12px;
    font-weight: 600;
    color: var(--color-texto-dark);
  }
</style>
