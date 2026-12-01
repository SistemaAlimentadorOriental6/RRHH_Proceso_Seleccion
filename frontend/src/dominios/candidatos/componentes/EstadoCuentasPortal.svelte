<script lang="ts">
  /** Estado de cada cuenta de Computrabajo (captcha, enfriamiento) y acción para reanudar el análisis. */
  import { pedirJson } from "../../../compartido/servicios/clienteHttp";

  interface CuentaPortal {
    cuenta: number;
    usuario?: string;
    estado: "activo" | "resolviendo_captcha" | "en_enfriamiento" | "requiere_atencion";
    motivo?: string;
    hasta?: string;
    reintentos: number;
    reintentos_max: number;
  }

  interface Propiedades {
    /** Cambia cuando el servidor avisa por SSE: vuelve a leer las cuentas. */
    version: number;
    /** Hay un análisis corriendo: se muestra «completado»/«activo» según corresponda y se bloquea Reanudar. */
    analisisActivo: boolean;
    /** El último análisis terminó bien (para rotular la cuenta como completada). */
    analisisCompletado: boolean;
    /** Lanza el análisis del grupo una vez habilitada la cuenta. */
    alReanudar: () => void;
  }

  let { version, analisisActivo, analisisCompletado, alReanudar }: Propiedades = $props();

  let cuentas = $state<CuentaPortal[]>([]);
  let ahora = $state(Date.now());
  let habilitando = $state<number | null>(null);
  let error = $state<string | null>(null);

  const ETIQUETA: Record<CuentaPortal["estado"], string> = {
    activo: "Activa",
    resolviendo_captcha: "Resolviendo captcha",
    en_enfriamiento: "En enfriamiento",
    requiere_atencion: "Requiere atención",
  };

  async function cargar(): Promise<void> {
    try {
      cuentas = (await pedirJson<{ cuentas: CuentaPortal[] }>("/api/v2/computrabajo/cuentas")).cuentas ?? [];
    } catch {
      /* El siguiente aviso del servidor vuelve a intentarlo. */
    }
  }

  $effect(() => {
    void version;
    void cargar();
  });

  const hayCuentaRegresiva = $derived(cuentas.some((c) => c.estado === "en_enfriamiento" && c.hasta));

  $effect(() => {
    if (!hayCuentaRegresiva) return;
    const reloj = setInterval(() => {
      ahora = Date.now();
      // Vencido el enfriamiento el servidor reanuda solo: se relee por si el aviso se perdió.
      if (cuentas.some((c) => c.hasta && Date.parse(c.hasta) + 3000 < ahora)) void cargar();
    }, 1000);
    return () => clearInterval(reloj);
  });

  function restante(hasta: string): string {
    const seg = Math.max(0, Math.round((Date.parse(hasta) - ahora) / 1000));
    return `${Math.floor(seg / 60)}:${String(seg % 60).padStart(2, "0")}`;
  }

  function etiqueta(c: CuentaPortal): string {
    if (c.estado === "activo" && analisisCompletado && !analisisActivo) return "Completado";
    return ETIQUETA[c.estado];
  }

  async function reanudar(c: CuentaPortal): Promise<void> {
    habilitando = c.cuenta;
    error = null;
    try {
      await pedirJson(`/api/v2/computrabajo/cuentas/${c.cuenta}/habilitar`, { method: "POST" });
      await cargar();
      alReanudar();
    } catch (e) {
      error = e instanceof Error ? e.message : "No se pudo habilitar la cuenta";
    } finally {
      habilitando = null;
    }
  }
</script>

{#if cuentas.length > 0}
  <section class="cuentas-portal" aria-label="Estado de las cuentas de Computrabajo">
    {#each cuentas as c (c.cuenta)}
      <div class="cuenta estado-{c.estado}" role={c.estado === "activo" ? undefined : "alert"}>
        <div class="cabecera">
          <strong>Cuenta {c.cuenta}{c.usuario ? ` · ${c.usuario}` : ""}</strong>
          <span class="chip">
            {etiqueta(c)}{#if c.estado === "en_enfriamiento" && c.hasta}
              · se reanuda sola en {restante(c.hasta)}{/if}
          </span>
        </div>
        {#if c.estado !== "activo"}
          {#if c.motivo}<p>{c.motivo}</p>{/if}
          {#if c.reintentos_max > 0 && c.estado !== "resolviendo_captcha"}
            <p class="detalle">Reintentos automáticos: {c.reintentos} de {c.reintentos_max}</p>
          {/if}
          {#if c.estado !== "resolviendo_captcha"}
            <button
              type="button"
              disabled={habilitando !== null || analisisActivo}
              title="Úselo cuando ya haya completado la verificación en Computrabajo con esta cuenta"
              onclick={() => void reanudar(c)}
            >
              {habilitando === c.cuenta ? "Habilitando…" : "Ya verifiqué · Reanudar análisis"}
            </button>
          {/if}
        {/if}
      </div>
    {/each}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
{/if}

<style>
  .cuentas-portal {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }

  .cuenta {
    flex: 1 1 260px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 10px 16px;
    border-radius: 18px;
    background: var(--color-fondo-soft);
    color: var(--color-texto-dark);
    font-size: 13px;
  }

  .cabecera {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .chip {
    padding: 3px 10px;
    border-radius: 999px;
    background: rgba(34, 197, 94, 0.14);
    color: #166534;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  .estado-resolviendo_captcha,
  .estado-en_enfriamiento {
    background: rgba(245, 158, 11, 0.1);
    color: #92590b;
  }

  .estado-requiere_atencion {
    background: rgba(239, 68, 68, 0.08);
    color: #b42323;
  }

  .cuenta:not(.estado-activo) .chip {
    background: rgba(0, 0, 0, 0.07);
    color: inherit;
  }

  p {
    line-height: 1.45;
    overflow-wrap: anywhere;
  }

  .detalle {
    opacity: 0.8;
  }

  button {
    align-self: flex-start;
    padding: 8px 14px;
    border: 0;
    border-radius: 14px;
    background: var(--color-texto-dark);
    color: #fff;
    font-weight: 600;
    cursor: pointer;
  }

  button:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .error {
    flex-basis: 100%;
    color: #b42323;
  }
</style>
