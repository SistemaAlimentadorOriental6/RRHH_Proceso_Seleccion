<script lang="ts">
  import { HugeiconsIcon } from "@hugeicons/svelte";
  import {
    Activity01Icon,
    Cancel01Icon,
    Tick02Icon,
  } from "@hugeicons/core-free-icons";
  import { diaYHoraColombia } from "../../../dominios/candidatos/dominio/formatoVentanasComputrabajo";
  import { pedirJson } from "../../servicios/clienteHttp";
  import MenuMorph from "./MenuMorph.svelte";

  interface Conexion {
    id: string;
    nombre: string;
    estado: "activo" | "desactivado" | "sin_configurar" | "error";
    detalle: string;
    leido_en?: string;
  }

  const ETIQUETA_ESTADO = {
    activo: "Activo",
    desactivado: "Apagado",
    sin_configurar: "Sin configurar",
    error: "Con fallo",
  } as const;

  let conexiones = $state<Conexion[]>([]);

  async function consultar(): Promise<void> {
    try {
      const datos = await pedirJson<Conexion[]>("/api/conexiones");
      conexiones = Array.isArray(datos) ? datos : [];
    } catch {
      conexiones = []; // sin respuesta no se deja en pantalla un estado viejo
    }
  }

  $effect(() => {
    void consultar();
    const temporizador = setInterval(consultar, 60_000);
    return () => clearInterval(temporizador);
  });

  // El detalle lo redacta el servidor (en Computrabajo incluye el horario programado); aquí solo se
  // añade cuándo fue la última lectura, con día: un corte puede haber sido ayer o el viernes.
  function descripcion(c: Conexion): string {
    const leido = c.leido_en ? Date.parse(c.leido_en) : NaN;
    if (Number.isNaN(leido)) return c.detalle;
    return `${c.detalle} · Última lectura: ${diaYHoraColombia(leido, Date.now()).toLowerCase()}`;
  }
</script>

{#if conexiones.length > 0}
  <MenuMorph
    etiqueta="Status"
    subtitulo="Estado de las conexiones"
    titulo="Estado de las conexiones"
    icono={Activity01Icon}
  >
    {#snippet opciones()}
      {#each conexiones as c (c.id)}
        <div class="tarjeta-opcion-morph tarjeta-conexion estado-{c.estado}" data-cascada>
          <span class="marca" aria-hidden="true">
            <HugeiconsIcon
              icon={c.estado === "activo" ? Tick02Icon : Cancel01Icon}
              size={18}
              strokeWidth={2.4}
            />
          </span>
          <div class="cuerpo-opcion-morph">
            <span class="etiqueta-opcion-morph">{c.nombre}</span>
            <span class="descripcion-opcion-morph">{descripcion(c)}</span>
          </div>
          <span class="texto-estado">{ETIQUETA_ESTADO[c.estado]}</span>
        </div>
      {/each}
    {/snippet}
  </MenuMorph>
{/if}

<style>
  /* Son informativas: se ven como las opciones de Configuración, pero no se pulsan. */
  .tarjeta-conexion {
    --color-estado: #5c6b7a;
    --fondo-estado: #e9edf1;
    cursor: default;
  }

  .marca {
    width: 38px;
    height: 38px;
    border-radius: 13px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    background: var(--fondo-estado);
    color: var(--color-estado);
  }

  .texto-estado {
    font-size: 11px;
    font-weight: 700;
    color: var(--color-estado);
    white-space: nowrap;
  }

  .estado-activo {
    --color-estado: #1f7a2e;
    --fondo-estado: #e8f8ea;
  }

  .estado-sin_configurar {
    --color-estado: #8a5a00;
    --fondo-estado: #fff4e0;
  }

  .estado-error {
    --color-estado: #a12622;
    --fondo-estado: #fdecec;
  }
</style>
