<script lang="ts">
  import { CLAVE_RESPUESTAS, PRUEBA_CONOCIMIENTO, calificarPrueba } from "../../pruebas/modelos/pruebaConocimiento";
  import type { ResultadoPruebaConocimiento } from "../../pruebas/servicios/pruebaConocimiento";

  let { resultado }: { resultado: ResultadoPruebaConocimiento } = $props();

  const preguntas = PRUEBA_CONOCIMIENTO.secciones.flatMap((s) => s.preguntas);
  const nota = $derived(calificarPrueba(resultado.respuestas));
  const enviada = $derived(
    new Date(resultado.enviada_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" }),
  );
</script>

<div class="conocimiento">
  <div class="veredicto" class:aprueba={nota.aprueba}>
    <strong>{nota.aprueba ? "Sí aprueba" : "No aprueba"}</strong>
    <span>{nota.aciertos} de {nota.total} correctas · {Math.round(nota.porcentaje * 100)}%</span>
  </div>
  <span class="enviada">Prueba enviada el {enviada}</span>

  <ol class="preguntas">
    {#each preguntas as p (p.numero)}
      {@const dada = resultado.respuestas[p.numero]}
      <li>
        <p class="enunciado"><b>{p.numero}.</b> {p.enunciado}</p>
        <ul class="opciones">
          {#each p.opciones as o (o.letra)}
            {@const marcada = dada === o.letra}
            {@const correcta = CLAVE_RESPUESTAS[p.numero] === o.letra}
            <li class:marcada class:correcta class:fallida={marcada && !correcta}>
              <span class="letra">{o.letra}</span>
              {#if o.imagen}
                <img src={o.imagen} alt={o.texto} />
              {:else}
                <span class="texto">{o.texto}</span>
              {/if}
              {#if correcta}
                <span class="marca">Correcta</span>
              {:else if marcada}
                <span class="marca">Marcó</span>
              {/if}
            </li>
          {/each}
        </ul>
      </li>
    {/each}
  </ol>
</div>

<style>
  .conocimiento {
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 14px;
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

  .preguntas {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
    gap: 10px;
  }

  .preguntas > li {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 14px 16px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
  }

  .enunciado {
    margin: 0;
    font-size: 13px;
    font-weight: 600;
    line-height: 1.5;
    color: var(--color-texto-dark);
  }

  .enunciado b {
    color: var(--color-texto-grey);
  }

  .opciones {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .opciones li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 3px 0;
    font-size: 12px;
    color: var(--color-texto-grey);
  }

  .opciones li.marcada,
  .opciones li.correcta {
    color: var(--color-texto-dark);
    font-weight: 600;
  }

  .opciones li.fallida {
    color: #dc2626;
  }

  .letra {
    width: 14px;
    flex-shrink: 0;
    font-weight: 700;
  }

  .opciones li.correcta .letra,
  .opciones li.correcta .marca {
    color: var(--color-primario);
  }

  .texto {
    flex: 1;
    line-height: 1.4;
  }

  .opciones img {
    height: 48px;
    width: auto;
    object-fit: contain;
    margin-right: auto;
  }

  .marca {
    margin-left: auto;
    flex-shrink: 0;
    font-size: 11px;
    font-weight: 600;
  }
</style>
