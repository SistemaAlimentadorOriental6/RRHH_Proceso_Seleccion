<script lang="ts">
  import { fade } from "svelte/transition";
  import {
    CLAVE_RESPUESTAS,
    PRUEBA_CONOCIMIENTO as prueba,
    calificarPrueba,
  } from "../modelos/pruebaConocimiento";
  import type { ResultadoPruebaConocimiento } from "../servicios/pruebaConocimiento";

  interface Propiedades {
    resultado: ResultadoPruebaConocimiento;
    alCerrar: () => void;
  }

  let { resultado, alCerrar }: Propiedades = $props();

  let seccion = $state<"perfil" | "respuestas">("perfil");

  const preguntas = prueba.secciones.flatMap((s) => s.preguntas);
  const { persona } = $derived(resultado);
  const nota = $derived(calificarPrueba(resultado.respuestas));

  const licencias = $derived(
    persona.licencias.length === 0
      ? "Sin dato"
      : persona.licencias
          .map((l) =>
            l.fecha_vencimiento
              ? `${l.categoria} (vence ${new Date(`${l.fecha_vencimiento}T00:00:00`).toLocaleDateString("es-CO")})`
              : l.categoria,
          )
          .join(", "),
  );

  const experiencia = $derived.by(() => {
    const meses = persona.experiencia_conduccion_meses;
    if (meses === null) return "Sin dato";
    const anos = Math.floor(meses / 12);
    const resto = meses % 12;
    return `${anos} ${anos === 1 ? "año" : "años"} y ${resto} ${resto === 1 ? "mes" : "meses"}`;
  });

  const perfil = $derived<[string, string][]>([
    ["Vacante", persona.vacante_titulo],
    ["Teléfono", persona.telefono ?? "Sin dato"],
    ["Edad", persona.edad === null ? "Sin dato" : `${persona.edad} años`],
    ["Licencia", licencias],
    ["Experiencia conduciendo", experiencia],
    ["Empresas", persona.empresas_conduccion.join(", ") || "Sin dato"],
    ["Prueba enviada", new Date(resultado.enviada_en).toLocaleString("es-CO", { dateStyle: "long", timeStyle: "short" })],
  ]);
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && alCerrar()} />

<!-- svelte-ignore a11y_click_events_have_key_events -->
<div class="fondo-modal" transition:fade={{ duration: 180 }} onclick={alCerrar} role="presentation">
  <div
    class="ventana-modal"
    role="dialog"
    aria-modal="true"
    aria-labelledby="titulo-resultado"
    tabindex="-1"
    onclick={(e) => e.stopPropagation()}
  >
    <header>
      <div class="titulo-bloque">
        <h3 id="titulo-resultado">{persona.nombre}</h3>
        <span class="cedula">C.C. {persona.cedula}</span>
      </div>
      <button type="button" class="boton-cerrar" onclick={alCerrar} aria-label="Cerrar">✕</button>
    </header>

    <div class="cuerpo">
      <div class="veredicto" class:aprueba={nota.aprueba}>
        <strong>{nota.aprueba ? "Sí aprueba" : "No aprueba"}</strong>
        <span>{nota.aciertos} de {nota.total} correctas · {Math.round(nota.porcentaje * 100)}%</span>
      </div>

      <div class="secciones" role="tablist">
        {#each [["perfil", "Perfil"], ["respuestas", "Respuestas"]] as [id, texto] (id)}
          <button type="button" role="tab" aria-selected={seccion === id} class:activa={seccion === id} onclick={() => (seccion = id as typeof seccion)}>
            {texto}
          </button>
        {/each}
      </div>

      {#if seccion === "perfil"}
      <section in:fade={{ duration: 150 }}>
        <dl>
          {#each perfil as [etiqueta, valor] (etiqueta)}
            <dt>{etiqueta}</dt>
            <dd>{valor}</dd>
          {/each}
        </dl>
      </section>

      {:else}
      <section in:fade={{ duration: 150 }}>
        <ol class="preguntas">
          {#each preguntas as p (p.numero)}
            {@const dada = resultado.respuestas[p.numero]}
            <li>
              <p class="enunciado"><b>{p.numero}.</b> {p.enunciado}</p>
              <ul class="opciones">
                {#each p.opciones as o (o.letra)}
                  {@const marcada = dada === o.letra}
                  {@const correcta = CLAVE_RESPUESTAS[p.numero] === o.letra}
                  <li class:marcada class:correcta>
                    <span class="letra">{o.letra}</span>
                    {#if o.imagen}
                      <img src={o.imagen} alt={o.texto} />
                    {:else}
                      <span class="texto">{o.texto}</span>
                    {/if}
                    {#if correcta}
                      <span class="marca-opcion">Correcta</span>
                    {:else if marcada}
                      <span class="marca-opcion">Marcó</span>
                    {/if}
                  </li>
                {/each}
              </ul>
            </li>
          {/each}
        </ol>
      </section>
      {/if}
    </div>
  </div>
</div>

<style>
  .fondo-modal {
    position: fixed;
    inset: 0;
    z-index: 210;
    background: rgba(0, 0, 0, 0.4);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px;
  }

  .ventana-modal {
    width: min(860px, 100%);
    max-height: 100%;
    background: #ffffff;
    border-radius: 28px;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    box-shadow:
      0 25px 50px -12px rgba(0, 0, 0, 0.25),
      0 15px 30px -5px rgba(0, 0, 0, 0.2);
    animation: modalIn 0.4s var(--curva-elastica);
  }

  header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding: 24px 24px 12px;
  }

  h3 {
    font-size: 18px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .cedula {
    font-size: 12px;
    color: var(--color-texto-grey);
  }

  .boton-cerrar {
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: 12px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 14px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-cerrar:hover {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .cuerpo {
    display: flex;
    flex-direction: column;
    gap: 20px;
    min-height: 360px;
    padding: 0 24px 24px;
    overflow-y: auto;
    scrollbar-width: thin;
  }

  .secciones {
    display: flex;
    gap: 6px;
    padding: 4px;
    border-radius: 14px;
    background: var(--color-fondo-soft);
    align-self: flex-start;
  }

  .secciones button {
    padding: 7px 18px;
    border-radius: 11px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-texto-grey);
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .secciones button.activa {
    background: #ffffff;
    color: var(--color-primario);
    font-weight: 700;
    box-shadow: 0 2px 8px -2px rgba(0, 0, 0, 0.12);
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

  dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 10px 24px;
    margin: 0;
    font-size: 13px;
  }

  dt {
    color: var(--color-texto-grey);
    font-weight: 500;
  }

  dd {
    margin: 0;
    color: var(--color-texto-dark);
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  .preguntas {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 22px;
  }

  .preguntas > li {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .enunciado {
    margin: 0;
    font-size: 14px;
    font-weight: 600;
    line-height: 1.5;
    color: var(--color-texto-dark);
  }

  .enunciado b {
    font-weight: 700;
    color: var(--color-texto-grey);
  }

  .opciones {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .opciones li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 5px 0;
    font-size: 12.5px;
    color: var(--color-texto-grey);
  }

  .opciones li.marcada,
  .opciones li.correcta {
    color: var(--color-texto-dark);
    font-weight: 600;
  }

  .letra {
    width: 14px;
    flex-shrink: 0;
    font-weight: 700;
    color: var(--color-texto-grey);
  }

  .opciones li.correcta .letra {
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

  .marca-opcion {
    margin-left: auto;
    flex-shrink: 0;
    font-size: 11px;
    font-weight: 600;
    color: var(--color-texto-grey);
  }

  .opciones li.correcta .marca-opcion {
    color: var(--color-primario);
  }

  @media (max-width: 480px) {
    .fondo-modal {
      padding: 12px;
    }

    dl {
      grid-template-columns: 1fr;
      gap: 2px;
    }

    dd {
      margin-bottom: 8px;
    }
  }
</style>
