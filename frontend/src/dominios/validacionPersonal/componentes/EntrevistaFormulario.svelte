<script lang="ts">
  import { SECCIONES, camposVisibles, type Campo } from "../../seleccion/modelos/formularioSeleccion";
  import type { FormularioRegistrado } from "../../seleccion/servicios/formularioSeleccion";
  import type { DivisionPolitica } from "../../seleccion/servicios/divisionPolitica";

  let { formulario, division }: { formulario: FormularioRegistrado; division: DivisionPolitica | null } = $props();

  const respuestas = $derived(formulario.respuestas);
  const enviado = $derived(
    new Date(formulario.registrado_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" }),
  );

  // Departamento y ciudad se guardan como código DIVIPOLA; si la lista no cargó se muestra el código.
  function valorLegible(campo: Campo, valor: string): string {
    if (campo.origen === "departamentos") return division?.departamentos.find((d) => d.valor === valor)?.etiqueta ?? valor;
    if (campo.origen === "municipios") return division?.municipios.find((m) => m.codigo === valor)?.nombre ?? valor;
    if (campo.tipo === "fecha" && /^\d{4}-\d{2}-\d{2}$/.test(valor)) {
      return new Date(`${valor}T00:00:00`).toLocaleDateString("es-CO", { day: "numeric", month: "long", year: "numeric" });
    }
    return valor;
  }

  const secciones = $derived(
    SECCIONES.map((seccion) => ({
      titulo: seccion.titulo,
      filas: camposVisibles(seccion.campos, respuestas)
        .filter((campo) => respuestas[campo.clave])
        .map((campo) => ({ campo, valor: valorLegible(campo, respuestas[campo.clave]) })),
    })).filter((seccion) => seccion.filas.length > 0),
  );

  const destacados = $derived(
    [
      ["Cargo", respuestas.cargo === "Otro" ? respuestas.cargo_otro : respuestas.cargo],
      ["Celular", respuestas.celular],
      ["Correo", respuestas.correo],
      ["Licencia", respuestas.licencia === "Sí" ? (respuestas.tipo_licencia === "Otro" ? respuestas.tipo_licencia_otro : respuestas.tipo_licencia) : "Sin licencia"],
    ].filter(([, valor]) => valor),
  );
</script>

<div class="entrevista">
  <div class="resumen">
    <span class="enviado">Formulario enviado el {enviado}</span>
    <div class="destacados">
      {#each destacados as [etiqueta, valor] (etiqueta)}
        <div class="destacado"><span>{etiqueta}</span><strong title={valor}>{valor}</strong></div>
      {/each}
    </div>
  </div>

  {#each secciones as seccion (seccion.titulo)}
    <section class="seccion">
      <h4>{seccion.titulo}</h4>
      <dl>
        {#each seccion.filas as { campo, valor } (campo.clave)}
          <div class:ancho={campo.ancho}>
            <dt>{campo.etiqueta}</dt>
            <dd>{valor}</dd>
          </div>
        {/each}
      </dl>
    </section>
  {/each}
</div>

<style>
  .entrevista {
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 22px;
  }

  .resumen {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .enviado {
    font-size: 11.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .destacados {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
    gap: 10px;
  }

  .destacado {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 10px 14px;
    border-radius: 14px;
    background: rgba(var(--vs-primary-raw), 0.1);
    min-width: 0;
  }

  .destacado span {
    font-size: 9.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .destacado strong {
    font-size: 12.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .seccion h4 {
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
    line-height: 1.35;
    color: var(--color-texto-grey);
  }

  dd {
    margin: 3px 0 0;
    font-size: 12.5px;
    font-weight: 700;
    color: var(--color-texto-dark);
    overflow-wrap: anywhere;
  }
</style>
