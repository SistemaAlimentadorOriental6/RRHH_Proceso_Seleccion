<script lang="ts">
  import toast from "svelte-french-toast";
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import { ChevronLeftIcon, ChevronRightIcon } from "@hugeicons/core-free-icons";
  import Esqueleto from "../../../compartido/componentes/Esqueleto.svelte";
  import ModalDiaCitacion from "../componentes/ModalDiaCitacion.svelte";
  import {
    CONFIGURACION_DIA_VACIA,
    claveDia,
    type ConfiguracionDia,
  } from "../modelos/agendaCitaciones";
  import { almacenAgenda as almacenCitaciones, type RepositorioAgenda } from "../servicios/almacenAgenda.svelte";

  interface Propiedades {
    /** Agenda que se edita; por defecto la de citaciones. */
    almacenAgenda?: RepositorioAgenda;
    titulo?: string;
    nota?: string;
    /** Pide también los participantes por fecha. */
    conCupo?: boolean;
  }

  let {
    almacenAgenda = almacenCitaciones,
    titulo = "Parámetros citaciones",
    nota = "Toca un día hábil para habilitarlo y definir la hora de llegada.",
    conCupo = true,
  }: Propiedades = $props();

  // La semana empieza en lunes, como en Colombia.
  const DIAS_SEMANA = ["Lun", "Mar", "Mié", "Jue", "Vie", "Sáb", "Dom"];
  const MESES = [
    "enero", "febrero", "marzo", "abril", "mayo", "junio",
    "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre",
  ];

  function inicioDelDia(fecha: Date): Date {
    return new Date(fecha.getFullYear(), fecha.getMonth(), fecha.getDate());
  }

  function textoFecha(fecha: Date): string {
    return `${DIAS_SEMANA[(fecha.getDay() + 6) % 7]} ${fecha.getDate()} de ${MESES[fecha.getMonth()]} de ${fecha.getFullYear()}`;
  }

  const hoy = inicioDelDia(new Date());
  // 0 = mes actual; no se puede ir a meses anteriores.
  let mesesDesdeHoy = $state(0);
  let diaSeleccionado = $state<Date | null>(null);
  let diaEnEdicion = $state<Date | null>(null);
  // Celda pulsada: de ella nace el modal y a ella regresa al cerrar.
  let celdaOrigen = $state<HTMLElement | null>(null);
  let solicitudMes = 0;

  function configuracionDe(dia: Date): ConfiguracionDia {
    return almacenAgenda.dias[claveDia(dia)] ?? CONFIGURACION_DIA_VACIA;
  }

  const mostrado = $derived(new Date(hoy.getFullYear(), hoy.getMonth() + mesesDesdeHoy, 1));
  const mesCargado = $derived(almacenAgenda.mesEstaCargado(mostrado));
  const errorCarga = $derived(almacenAgenda.obtenerErrorMes(mostrado));
  const cargandoMes = $derived(
    !mesCargado && (!errorCarga || almacenAgenda.estaCargandoMes(mostrado)),
  );

  async function cargarMesActual(mesObjetivo: Date, forzar = false): Promise<void> {
    const token = ++solicitudMes;
    try {
      await almacenAgenda.asegurarMes(mesObjetivo, forzar ? { forzar: true } : undefined);
      // Evita precargar el mes siguiente si el usuario ya cambió de mes o salió de la vista.
      if (token === solicitudMes) {
        almacenAgenda.precargarMesSiguiente(mesObjetivo);
      }
    } catch {
      // El error de carga queda reflejado en almacenAgenda.obtenerErrorMes(mostrado).
    }
  }

  $effect(() => {
    const mesObjetivo = mostrado;
    void cargarMesActual(mesObjetivo);
    return () => {
      solicitudMes++;
    };
  });

  async function guardarDia(configuracion: ConfiguracionDia): Promise<void> {
    if (!diaEnEdicion) return;
    const dia = diaEnEdicion;
    try {
      const guardado = await almacenAgenda.guardarDia(claveDia(dia), configuracion);
      diaEnEdicion = null;
      toast.success(
        guardado.habilitado
          ? `${textoFecha(dia)} habilitado a las ${guardado.hora}.`
          : `${textoFecha(dia)} sin habilitar.`,
      );
    } catch (e) {
      const mensaje = e instanceof Error ? e.message : "No se pudo guardar el día en la base de datos.";
      toast.error(mensaje);
      throw e instanceof Error ? e : new Error(mensaje);
    }
  }

  // Celdas del mes: null rellena los huecos antes del día 1 y después del último día.
  const celdas = $derived.by(() => {
    const anio = mostrado.getFullYear();
    const mes = mostrado.getMonth();
    const huecosInicio = (mostrado.getDay() + 6) % 7;
    const diasDelMes = new Date(anio, mes + 1, 0).getDate();
    const lista: (Date | null)[] = Array.from({ length: huecosInicio }, () => null);
    for (let dia = 1; dia <= diasDelMes; dia++) lista.push(new Date(anio, mes, dia));
    while (lista.length % 7 !== 0) lista.push(null);
    return lista;
  });

  const habilitadosDelMes = $derived(
    celdas.filter((dia) => dia !== null && configuracionDe(dia).habilitado).length,
  );

  function esPasado(dia: Date): boolean {
    return dia.getTime() < hoy.getTime();
  }

  function esFinDeSemana(dia: Date): boolean {
    return dia.getDay() === 0 || dia.getDay() === 6;
  }

  function sePuedeElegir(dia: Date): boolean {
    return !esPasado(dia) && !esFinDeSemana(dia);
  }

  function esMismoDia(a: Date | null, b: Date): boolean {
    return a !== null && a.getTime() === b.getTime();
  }

  function cambiarMes(delta: number): void {
    mesesDesdeHoy = Math.max(0, mesesDesdeHoy + delta);
  }
</script>

<div class="contenedor-calendario">
  <header class="encabezado">
    <span class="insignia-modulo">Configuración</span>
    <h2 class="titulo-seccion">{titulo}</h2>
    <p class="nota">{nota}</p>
  </header>

  <section class="tarjeta-calendario" aria-label="Calendario de agendamiento">
    <div class="barra-mes">
      <button
        type="button"
        class="boton-navegar"
        onclick={() => cambiarMes(-1)}
        disabled={mesesDesdeHoy === 0}
        aria-label="Mes anterior"
      >
        <HugeiconsIcon icon={ChevronLeftIcon} size={16} strokeWidth={2.2} />
      </button>

      <div class="titulo-mes">
        <strong>{MESES[mostrado.getMonth()]} {mostrado.getFullYear()}</strong>
        {#if cargandoMes}
          <span class="estado-mes" aria-hidden="true">
            <Esqueleto ancho="130px" alto="14px" radio="999px" />
          </span>
        {:else if errorCarga}
          <span class="estado-mes estado-mes-error">No se pudo cargar el mes</span>
        {:else}
          <span class="estado-mes">
            {habilitadosDelMes} {habilitadosDelMes === 1 ? "día habilitado" : "días habilitados"}
          </span>
        {/if}
      </div>

      <button type="button" class="boton-navegar" onclick={() => cambiarMes(1)} aria-label="Mes siguiente">
        <HugeiconsIcon icon={ChevronRightIcon} size={16} strokeWidth={2.2} />
      </button>
    </div>

    {#if !cargandoMes && errorCarga}
      <div class="aviso-error" role="alert">
        <p>{errorCarga}</p>
        <button
          type="button"
          class="boton-reintentar"
          onclick={() => void cargarMesActual(mostrado, true)}
        >
          Reintentar
        </button>
      </div>
    {:else}
      <ul class="leyenda" aria-hidden="true">
        <li><i class="punto punto-habilitado"></i>Habilitado</li>
        <li><i class="punto punto-hoy"></i>Hoy</li>
        <li><i class="punto punto-inhabil"></i>No disponible</li>
      </ul>

      <div class="rejilla-dias" aria-hidden="true">
        {#each DIAS_SEMANA as nombre (nombre)}
          <span class="nombre-dia" class:nombre-fin-semana={nombre === "Sáb" || nombre === "Dom"}>{nombre}</span>
        {/each}
      </div>

      <div
        class="rejilla-dias"
        role="group"
        aria-label={cargandoMes ? "Cargando configuración de días" : "Días del mes"}
        aria-busy={cargandoMes ? "true" : undefined}
      >
        {#each celdas as dia, i (i)}
          {#if dia === null}
            <span class="hueco" aria-hidden="true"></span>
          {:else}
            {@const elegible = sePuedeElegir(dia)}
            {@const esCargandoDia = cargandoMes && elegible}
            {@const config = configuracionDe(dia)}
            {@const seleccionado = !cargandoMes && esMismoDia(diaSeleccionado, dia)}
            <button
              type="button"
              class="dia"
              class:dia-hoy={dia.getTime() === hoy.getTime()}
              class:dia-cargando={esCargandoDia}
              class:dia-habilitado={!cargandoMes && config.habilitado}
              class:dia-inhabil={!elegible}
              class:dia-seleccionado={seleccionado}
              disabled={cargandoMes || !elegible}
              aria-pressed={seleccionado}
              aria-label={esCargandoDia
                ? `${textoFecha(dia)}, cargando configuración`
                : config.habilitado
                  ? `${textoFecha(dia)}, habilitado a las ${config.hora}`
                  : textoFecha(dia)}
              onclick={(e) => {
                celdaOrigen = e.currentTarget;
                diaSeleccionado = dia;
                diaEnEdicion = dia;
              }}
            >
              <span class="numero-dia">{dia.getDate()}</span>
              {#if esCargandoDia}
                <span class="esqueletos-dia" aria-hidden="true">
                  <Esqueleto ancho="min(68px, 82%)" alto="15px" radio="999px" />
                  <Esqueleto ancho="min(38px, 50%)" alto="10px" radio="6px" />
                </span>
              {:else if config.habilitado}
                <span class="etiqueta-habilitado">Habilitado</span>
                <span class="hora-dia">{config.hora}{conCupo ? ` · ${config.cupo} pers.` : ""}</span>
              {/if}
            </button>
          {/if}
        {/each}
      </div>

      <p class="seleccion">
        {#if diaSeleccionado}
          {@const configSeleccionada = configuracionDe(diaSeleccionado)}
          <span>{textoFecha(diaSeleccionado)}</span>
          {#if configSeleccionada.habilitado}
            <strong>· Habilitado a las {configSeleccionada.hora}{conCupo ? `, hasta ${configSeleccionada.cupo} participantes` : ""}</strong>
          {:else}
            <span>· Sin habilitar</span>
          {/if}
        {:else}
          Elige un día para configurarlo.
        {/if}
      </p>
    {/if}
  </section>
</div>

{#if diaEnEdicion}
  <ModalDiaCitacion
    fecha={textoFecha(diaEnEdicion)}
    configuracion={configuracionDe(diaEnEdicion)}
    {conCupo}
    origen={celdaOrigen}
    alGuardar={guardarDia}
    alCerrar={() => (diaEnEdicion = null)}
  />
{/if}

<style>
  .contenedor-calendario {
    display: flex;
    flex-direction: column;
    gap: 20px;
    width: 100%;
    max-width: 960px;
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
    border: 1px solid var(--color-fondo-soft);
    border-radius: 24px;
    padding: 24px;
    display: flex;
    flex-direction: column;
    gap: 16px;
    box-shadow: 0 18px 40px -24px rgba(44, 62, 80, 0.25);
  }

  .barra-mes {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .titulo-mes {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
  }

  .titulo-mes strong {
    font-size: 18px;
    font-weight: 800;
    color: var(--color-texto-dark);
    text-transform: capitalize;
  }

  .titulo-mes > span {
    min-height: 18px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-primario);
  }

  .titulo-mes > span.estado-mes-error {
    color: #b42323;
  }

  .boton-navegar {
    width: 38px;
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

  .boton-navegar:focus-visible,
  .dia:focus-visible,
  .boton-reintentar:focus-visible {
    outline: 2px solid var(--color-primario);
    outline-offset: 2px;
  }

  .boton-navegar:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }

  .aviso-error {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 12px;
    padding: 16px 18px;
    border-radius: 18px;
    background: rgba(239, 68, 68, 0.08);
    color: #b42323;
    font-size: 13px;
    font-weight: 500;
  }

  .aviso-error p {
    flex: 1 1 220px;
  }

  .boton-reintentar {
    padding: 9px 15px;
    border-radius: 14px;
    background: #ffffff;
    color: var(--color-texto-dark);
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .boton-reintentar:hover {
    background: rgba(var(--vs-primary-raw), 0.12);
    color: var(--color-primario);
  }

  .leyenda {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 16px;
    list-style: none;
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .leyenda li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  .punto {
    width: 9px;
    height: 9px;
    border-radius: 999px;
    display: inline-block;
  }

  .punto-habilitado {
    background-color: var(--color-primario);
  }

  .punto-hoy {
    border: 2px solid var(--color-primario);
  }

  .punto-inhabil {
    background-color: #dfe5ea;
  }

  .rejilla-dias {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 8px;
  }

  .nombre-dia {
    text-align: center;
    font-size: 11px;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--color-texto-grey);
  }

  .nombre-dia.nombre-fin-semana {
    color: #cbd2d9;
  }

  .hueco {
    min-height: 92px;
  }

  .dia {
    min-height: 92px;
    padding: 10px 6px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: flex-start;
    gap: 6px;
    border-radius: 16px;
    background-color: #ffffff;
    border: 1px solid #e8edf1;
    color: var(--color-texto-dark);
    cursor: pointer;
    transition: var(--transicion-vuesax);
  }

  .numero-dia {
    font-size: 18px;
    font-weight: 800;
    line-height: 1;
  }

  .dia.dia-inhabil {
    background-color: var(--color-fondo-soft);
    border-color: transparent;
    color: #b8c1ca;
    cursor: not-allowed;
  }

  .dia.dia-cargando {
    cursor: progress;
    border-color: #edf1f4;
  }

  .esqueletos-dia {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    width: 100%;
  }

  .dia.dia-hoy {
    box-shadow: inset 0 0 0 2px var(--color-primario);
  }

  .dia.dia-habilitado {
    background-color: rgba(var(--vs-primary-raw), 0.1);
    border-color: rgba(var(--vs-primary-raw), 0.45);
  }

  .etiqueta-habilitado {
    padding: 3px 9px;
    border-radius: 999px;
    background-color: var(--color-primario);
    color: #ffffff;
    font-size: 10px;
    font-weight: 700;
    white-space: nowrap;
  }

  .hora-dia {
    font-size: 12.5px;
    font-weight: 700;
    color: var(--color-primario);
  }

  .dia.dia-seleccionado {
    background-color: var(--color-primario);
    border-color: var(--color-primario);
    color: #ffffff;
    box-shadow: 0 12px 24px -12px rgba(var(--vs-primary-raw), 0.9);
  }

  .dia.dia-seleccionado .etiqueta-habilitado {
    background-color: #ffffff;
    color: var(--color-primario);
  }

  .dia.dia-seleccionado .hora-dia {
    color: #ffffff;
  }

  .seleccion {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
    font-size: 12.5px;
    color: var(--color-texto-grey);
    text-align: center;
  }

  .seleccion strong {
    color: var(--color-primario);
    font-weight: 700;
  }

  @media (max-width: 640px) {
    .tarjeta-calendario {
      padding: 16px;
      border-radius: 20px;
    }

    .rejilla-dias {
      gap: 5px;
    }

    .hueco,
    .dia {
      min-height: 64px;
      padding: 6px 2px;
    }

    .numero-dia {
      font-size: 15px;
    }

    .etiqueta-habilitado {
      font-size: 8px;
      padding: 2px 5px;
    }

    .hora-dia {
      font-size: 10.5px;
    }

    .esqueletos-dia {
      gap: 4px;
    }
  }
</style>
