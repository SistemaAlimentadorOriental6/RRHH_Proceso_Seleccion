<script lang="ts">
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { ChevronLeftIcon, ChevronRightIcon } from "@hugeicons/core-free-icons";
  import { claveDia } from "../../configuracion/modelos/agendaCitaciones";
  import {
    cargarAsistentes,
    cargarCitadosContrato,
    claveRutaAsistente,
    type Asistente,
  } from "../servicios/almacenAsistencia";
  import { slugCandidato } from "../dominio/identidadCandidato";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";

  interface Propiedades {
    alAbrirFlujoCandidato: (idVacante: string, slugCandidato: string) => void;
    /** "contrato": los citados a firma de contrato en vez de los que confirmaron su cita. */
    modo?: "asistencia" | "contrato";
  }

  let { alAbrirFlujoCandidato, modo = "asistencia" }: Propiedades = $props();

  // Derivados: al pasar de un calendario a otro desde la barra lateral el componente se reutiliza.
  const esContrato = $derived(modo === "contrato");
  const cargarLista = $derived(esContrato ? cargarCitadosContrato : cargarAsistentes);
  const titulo = $derived(esContrato ? "Asistencia Firma contrato" : "Asistencia Entrevista / Pruebas");
  const nota = $derived(
    esContrato
      ? "Personas a las que se les envió la citación a firma de contrato. Toca una para abrir su flujo."
      : "Personas que confirmaron por WhatsApp el día en que vienen. Toca una para abrir su flujo.",
  );
  const textoPersonas = (n: number) =>
    esContrato
      ? `${n} ${n === 1 ? "persona citada" : "personas citadas"} esta semana`
      : `${n} ${n === 1 ? "persona asistirá" : "personas asistirán"} esta semana`;

  // La semana empieza en lunes, como en Colombia.
  const DIAS_SEMANA = ["Lun", "Mar", "Mié", "Jue", "Vie", "Sáb", "Dom"];
  const MESES = [
    "enero", "febrero", "marzo", "abril", "mayo", "junio",
    "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
  ];

  function inicioDelDia(fecha: Date): Date {
    return new Date(fecha.getFullYear(), fecha.getMonth(), fecha.getDate());
  }

  function lunesDe(fecha: Date): Date {
    const dia = inicioDelDia(fecha);
    dia.setDate(dia.getDate() - ((dia.getDay() + 6) % 7));
    return dia;
  }

  // Filas fantasma por columna (lun–dom) mientras llega la semana.
  const FILAS_ESQUELETO = [2, 3, 2, 3, 2, 1, 1];

  const hoy = inicioDelDia(new Date());
  let inicioSemana = $state(lunesDe(hoy));
  let asistentes = $state<Asistente[]>([]);
  let cargando = $state(false);
  let solicitud = 0; // descarta la respuesta de una semana que ya no es la mostrada

  const dias = $derived(
    Array.from({ length: 7 }, (_, i) => {
      const dia = new Date(inicioSemana);
      dia.setDate(dia.getDate() + i);
      return dia;
    }),
  );

  const porDia = $derived.by(() => {
    const mapa: Record<string, Asistente[]> = {};
    for (const a of asistentes) (mapa[a.fecha] ??= []).push(a);
    return mapa;
  });

  const textoRango = $derived.by(() => {
    const [ini, fin] = [dias[0], dias[6]];
    const mesIni = ini.getMonth() === fin.getMonth() ? "" : ` ${MESES[ini.getMonth()].slice(0, 3)}`;
    return `${ini.getDate()}${mesIni} – ${fin.getDate()} ${MESES[fin.getMonth()]} ${fin.getFullYear()}`;
  });

  async function cargarSemana(desde: Date): Promise<void> {
    const mia = ++solicitud;
    const hasta = new Date(desde);
    hasta.setDate(hasta.getDate() + 6);
    cargando = true;
    try {
      const lista = await cargarLista(claveDia(desde), claveDia(hasta));
      if (mia === solicitud) asistentes = lista;
    } catch (e) {
      if (mia === solicitud) {
        asistentes = [];
        toast.error(e instanceof Error ? e.message : "No se pudo leer la asistencia de la base de datos.");
      }
    } finally {
      if (mia === solicitud) cargando = false;
    }
  }

  $effect(() => {
    void cargarSemana(inicioSemana);
  });

  function moverSemanas(delta: number): void {
    const nueva = new Date(inicioSemana);
    nueva.setDate(nueva.getDate() + delta * 7);
    inicioSemana = nueva;
  }

  function nombreMostrado(a: Asistente): string {
    return a.nombre.trim() || "Sin nombre";
  }
</script>

<div class="contenedor-calendario">
  <header class="encabezado">
    <span class="insignia-modulo">Candidatos</span>
    <h2 class="titulo-seccion">{titulo}</h2>
    <p class="nota">{nota}</p>
  </header>

  <section class="tarjeta-calendario" aria-label="Asistencia de la semana">
    <div class="barra-semana">
      <button type="button" class="boton-navegar" onclick={() => moverSemanas(-1)} aria-label="Semana anterior">
        <HugeiconsIcon icon={ChevronLeftIcon} size={16} strokeWidth={2.2} />
      </button>

      <div class="titulo-semana">
        <strong>{textoRango}</strong>
        {#if cargando}
          <Esqueleto ancho="170px" alto="12px" />
        {:else}
          <span>{textoPersonas(asistentes.length)}</span>
        {/if}
      </div>

      <div class="acciones-semana">
        <button
          type="button"
          class="boton-hoy"
          onclick={() => (inicioSemana = lunesDe(hoy))}
          disabled={inicioSemana.getTime() === lunesDe(hoy).getTime()}
        >
          Hoy
        </button>
        <button type="button" class="boton-navegar" onclick={() => moverSemanas(1)} aria-label="Semana siguiente">
          <HugeiconsIcon icon={ChevronRightIcon} size={16} strokeWidth={2.2} />
        </button>
      </div>
    </div>

    <div class="rejilla-semana" role="group" aria-label="Días de la semana">
      {#each dias as dia, i (i)}
        {@const lista = porDia[claveDia(dia)] ?? []}
        {@const finDeSemana = i >= 5}
        <section
          class="columna-dia"
          class:columna-hoy={dia.getTime() === hoy.getTime()}
          class:columna-fin-semana={finDeSemana}
          aria-label={`${DIAS_SEMANA[i]} ${dia.getDate()} de ${MESES[dia.getMonth()]}`}
        >
          <header class="cabecera-dia">
            <span class="nombre-dia">{DIAS_SEMANA[i]}</span>
            <span class="numero-dia">{dia.getDate()}</span>
            {#if cargando}
              <Esqueleto ancho="76px" alto="20px" radio="999px" />
            {:else}
              <span class="conteo-dia" class:conteo-vacio={lista.length === 0}>
                {lista.length}
                {lista.length === 1 ? "asistente" : "asistentes"}
              </span>
            {/if}
          </header>

          {#if cargando}
            <ul class="lista-asistentes" aria-busy="true" aria-label="Cargando asistentes">
              {#each Array(FILAS_ESQUELETO[i]) as _, k (k)}
                <li class="esq-asistente">
                  <Esqueleto ancho="38%" alto="10px" />
                  <Esqueleto ancho="85%" />
                  <Esqueleto ancho="60%" alto="9px" />
                </li>
              {/each}
            </ul>
          {:else}
          <ul class="lista-asistentes">
            {#each lista as a (a.postulacion_id)}
              <li>
                <button
                  type="button"
                  class="asistente"
                  title={`${nombreMostrado(a)} · ${a.vacante_titulo}`}
                  onclick={() =>
                    alAbrirFlujoCandidato(
                      a.vacante_id,
                      claveRutaAsistente(a) || slugCandidato(a.indice, a.nombre),
                    )}
                >
                  <span class="hora-asistente">{a.hora}</span>
                  <span class="nombre-asistente">{nombreMostrado(a)}</span>
                </button>
              </li>
            {:else}
              <li class="sin-asistentes">Sin asistentes</li>
            {/each}
          </ul>
          {/if}
        </section>
      {/each}
    </div>
  </section>
</div>

<style>
  .contenedor-calendario {
    display: flex;
    flex-direction: column;
    gap: 20px;
    width: 100%;
    max-width: 1280px;
    margin: 0 auto;
    padding: 4px;
  }

  .encabezado {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    gap: 4px;
  }

  .insignia-modulo {
    display: inline-flex;
    padding: 4px 11px;
    border-radius: 999px;
    background-color: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
    font-size: 11px;
    font-weight: 700;
  }

  .titulo-seccion {
    font-size: 22px;
    font-weight: 800;
    color: var(--color-texto-dark);
  }

  .nota {
    font-size: 12.5px;
    color: var(--color-texto-grey);
  }

  .tarjeta-calendario {
    background: #ffffff;
    border-radius: 24px;
    padding: 24px;
    display: flex;
    flex-direction: column;
    gap: 16px;
    box-shadow: 0 18px 40px -24px rgba(44, 62, 80, 0.25);
  }

  .barra-semana {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .titulo-semana {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
  }

  .titulo-semana strong {
    font-size: 18px;
    font-weight: 800;
    color: var(--color-texto-dark);
    text-transform: capitalize;
  }

  .titulo-semana span {
    font-size: 12px;
    font-weight: 600;
    color: var(--color-primario);
  }

  .acciones-semana {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .boton-navegar,
  .boton-hoy {
    height: 38px;
    border-radius: 14px;
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    display: flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-navegar {
    width: 38px;
  }

  .boton-hoy {
    padding: 0 14px;
    font-size: 12px;
    font-weight: 700;
  }

  .boton-hoy:disabled {
    opacity: 0.35;
    cursor: default;
  }

  .boton-navegar:focus-visible,
  .boton-hoy:focus-visible,
  .asistente:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .rejilla-semana {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 10px;
  }

  .columna-dia {
    min-height: 460px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px 6px;
    border-radius: 16px;
    background-color: var(--color-fondo-soft);
  }

  .columna-dia.columna-fin-semana {
    background-color: color-mix(in srgb, var(--color-fondo-soft) 45%, #ffffff);
  }

  /* Hoy se marca con un tinte del color de la marca, sin borde. */
  .columna-dia.columna-hoy {
    background-color: rgba(var(--vs-primary-raw), 0.1);
  }

  .esq-asistente {
    display: flex;
    flex-direction: column;
    gap: 7px;
    padding: 10px;
    border-radius: 12px;
    background-color: #ffffff;
  }

  .cabecera-dia {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
  }

  .nombre-dia {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--color-texto-grey);
  }

  .numero-dia {
    font-size: 22px;
    font-weight: 800;
    line-height: 1;
    color: var(--color-texto-dark);
  }

  .conteo-dia {
    padding: 3px 9px;
    border-radius: 999px;
    background-color: var(--color-primario);
    color: #ffffff;
    font-size: 10px;
    font-weight: 700;
    white-space: nowrap;
  }

  .conteo-dia.conteo-vacio {
    background-color: var(--color-fondo-soft);
    color: var(--color-texto-grey);
  }

  .lista-asistentes {
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 3px;
    padding: 0;
    margin: 0;
  }

  /* Una línea por persona (hora y nombre); la vacante queda en el tooltip. Caben 30 o más sin recorrer la pantalla. */
  .asistente {
    width: 100%;
    display: flex;
    align-items: baseline;
    gap: 6px;
    padding: 4px 8px;
    border-radius: 8px;
    background-color: #ffffff;
    color: var(--color-texto-dark);
    text-align: left;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .asistente:hover {
    background-color: rgba(var(--vs-primary-raw), 0.14);
  }

  .hora-asistente {
    flex: none;
    font-size: 10px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    color: var(--color-primario);
  }

  .nombre-asistente {
    min-width: 0;
    font-size: 11.5px;
    font-weight: 600;
    line-height: 1.25;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .sin-asistentes {
    text-align: center;
    font-size: 11.5px;
    color: #b8c1ca;
    padding-top: 8px;
  }

  @media (max-width: 960px) {
    .rejilla-semana {
      grid-template-columns: minmax(0, 1fr);
    }

    .columna-dia {
      min-height: 0;
    }

    .cabecera-dia {
      flex-direction: row;
      justify-content: flex-start;
      gap: 10px;
    }
  }

  @media (max-width: 640px) {
    .tarjeta-calendario {
      padding: 16px;
      border-radius: 20px;
    }

    .titulo-semana strong {
      font-size: 15px;
    }
  }
</style>
