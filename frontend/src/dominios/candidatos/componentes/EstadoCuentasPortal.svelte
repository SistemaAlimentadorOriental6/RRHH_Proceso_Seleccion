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

  let { version, analisisActivo, alReanudar }: Propiedades = $props();

  let cuentas = $state<CuentaPortal[]>([]);
  let ahora = $state(Date.now());
  let habilitando = $state<number | null>(null);
  let error = $state<string | null>(null);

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

  const pausadas = $derived(cuentas.filter((c) => c.estado !== "activo"));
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

{#if pausadas.length > 0}
  <section class="aviso-portal" aria-label="Estado de la sincronización con Computrabajo">
    {#each pausadas as c (c.cuenta)}
      <span
        class="pastilla estado-{c.estado}"
        role="status"
        title="Cuenta {c.cuenta}{c.usuario ? ` · ${c.usuario}` : ''}: {c.motivo ?? ''}{c.reintentos_max > 0 ? ` · reintento ${c.reintentos} de ${c.reintentos_max}` : ''}"
      >
        <span class="punto" aria-hidden="true"></span>
        {#if c.estado === "resolviendo_captcha"}
          Verificando con el portal…
        {:else if c.estado === "en_enfriamiento" && c.hasta}
          Sincronización en pausa · se reanuda sola en {restante(c.hasta)}
        {:else}
          Sincronización en pausa
          <button
            type="button"
            class="reanudar"
            disabled={habilitando !== null || analisisActivo}
            onclick={() => void reanudar(c)}
          >
            {habilitando === c.cuenta ? "Reanudando…" : "Reanudar"}
          </button>
        {/if}
      </span>
    {/each}
    {#if error}<span class="error" role="alert">{error}</span>{/if}
  </section>
{/if}

<style>
  .aviso-portal {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .pastilla {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 3px 10px;
    border-radius: 999px;
    background: rgba(245, 158, 11, 0.12);
    color: #92590b;
    font-size: 11.5px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  .punto {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: #f0a020;
  }

  .estado-requiere_atencion {
    background: rgba(239, 68, 68, 0.1);
    color: #b42323;
  }

  .estado-requiere_atencion .punto {
    background: #ef4444;
  }

  .reanudar {
    padding: 1px 8px;
    border-radius: 999px;
    background: #ffffff;
    color: inherit;
    font-size: 11px;
    font-weight: 700;
    cursor: pointer;
  }

  .reanudar:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .error {
    font-size: 11.5px;
    color: #b42323;
  }
</style>
