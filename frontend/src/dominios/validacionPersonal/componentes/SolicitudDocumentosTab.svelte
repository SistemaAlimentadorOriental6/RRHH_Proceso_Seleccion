<script lang="ts">
  import toast from "svelte-french-toast";
  import DocumentosCargados from "./DocumentosCargados.svelte";
  import { pedirJson } from "../../candidatos/servicios/clienteRrhh";

  let { postulacionId, nombre }: { postulacionId: string; nombre: string } = $props();

  type EstadoEnvio = {
    estado: "sin_cola" | "pendiente" | "enviando" | "enviado" | "fallido";
    intentos: number;
    enviado_en: string | null;
    error: string;
    modo_prueba: boolean;
  };
  // La cola responde también la firma de contrato; esta pestaña solo usa la solicitud de documentos.
  type Cola = { solicitar_documentos?: EstadoEnvio };

  const MAX_CONSULTAS = 40;

  let enviando = $state(false);
  let reintentando = $state(false);
  let cola = $state<Cola | null>(null);
  let secuencia = 0;
  let consultas = 0;
  let sondeoParado = $state(false);
  const envio = $derived(cola?.solicitar_documentos);
  const trabajando = $derived(envio?.estado === "pendiente" || envio?.estado === "enviando");

  const rutaPersona = () => `/api/postulaciones/${encodeURIComponent(postulacionId)}`;

  async function cargarCola(): Promise<boolean> {
    const mia = ++secuencia;
    try {
      const r = await pedirJson<Cola>(`${rutaPersona()}/notificaciones-cola`);
      if (mia === secuencia) cola = r;
      return true;
    } catch {
      return false; // informativo: no rompe la pestaña
    }
  }

  $effect(() => {
    rutaPersona(); // dependencia: cambio de persona
    cola = null;
    consultas = 0;
    sondeoParado = false;
    void cargarCola();
    return () => {
      secuencia++;
    };
  });

  // Sondea solo mientras la cola trabaja y con tope.
  $effect(() => {
    if (!trabajando || sondeoParado) return;
    const t = setInterval(async () => {
      consultas++;
      if (!(await cargarCola()) || consultas >= MAX_CONSULTAS) sondeoParado = true;
    }, 15_000);
    return () => clearInterval(t);
  });

  async function reintentar(): Promise<void> {
    if (reintentando) return;
    reintentando = true;
    try {
      const mia = ++secuencia;
      const r = await pedirJson<Cola>(`${rutaPersona()}/notificaciones-cola/solicitar_documentos/reintentar`, {
        method: "POST",
      });
      if (mia === secuencia) cola = r;
      consultas = 0;
      sondeoParado = false;
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible reintentar el envío");
      await cargarCola(); // p. ej. 409: otro proceso ya lo cambió
    } finally {
      reintentando = false;
    }
  }

  function fechaLocal(iso: string | null): string {
    const d = iso ? new Date(iso) : null;
    return d && !isNaN(d.getTime()) ? d.toLocaleString("es-CO") : "";
  }

  async function solicitar(): Promise<void> {
    if (enviando) return;
    enviando = true;
    try {
      await pedirJson(`${rutaPersona()}/solicitar-documentos`, { method: "POST" });
      toast.success("Solicitud de documentos enviada");
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "No fue posible enviar la solicitud");
    } finally {
      enviando = false;
    }
  }
</script>

<section class="notificacion">
  <div class="texto">
    <span class="etiqueta">Solicitar documentos</span>
    <p>Envía por WhatsApp a {nombre} el enlace para cargar sus documentos de contratación.</p>
    <div aria-live="polite" class="auto">
      {#if envio?.estado === "pendiente"}
        <span class="insignia">En cola</span>
      {:else if envio?.estado === "enviando"}
        <span class="insignia">Enviando…</span>
      {:else if envio?.estado === "enviado"}
        <span class="insignia">Enviado automáticamente{fechaLocal(envio.enviado_en) ? ` el ${fechaLocal(envio.enviado_en)}` : ""}</span>
      {:else if envio?.estado === "fallido"}
        <span class="insignia fallo">Falló tras {envio.intentos} intentos{envio.error ? `: ${envio.error}` : ""}</span>
        <button type="button" class="reintentar" disabled={reintentando} aria-busy={reintentando} onclick={reintentar}>
          {reintentando ? "Reintentando…" : "Reintentar"}
        </button>
      {/if}
    </div>
    {#if envio?.modo_prueba}
      <small class="nota">Modo de prueba: el mensaje se envía a un número de pruebas</small>
    {/if}
  </div>
  <button type="button" class="boton-premium enviar" disabled={enviando} aria-busy={enviando} onclick={solicitar}>
    {enviando ? "Enviando…" : envio?.estado === "enviado" ? "Reenviar" : "Solicitar documentos"}
  </button>
</section>

<DocumentosCargados {postulacionId} />

<style>
  .notificacion {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 14px;
    padding: 16px;
    border-radius: 22px;
    background: var(--color-fondo-soft);
  }

  .texto {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
    flex: 1 1 260px;
  }

  .etiqueta {
    font-size: 12px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  p {
    margin: 0;
    font-size: 13px;
    font-weight: 500;
    color: var(--color-texto-grey);
  }

  .auto {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }

  .insignia {
    font-size: 12px;
    font-weight: 700;
    color: var(--color-texto-dark);
  }

  .insignia.fallo {
    color: #b42318;
  }

  .reintentar {
    padding: 4px 12px;
    font-size: 12px;
    font-weight: 700;
    cursor: pointer;
  }

  .reintentar:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  .nota {
    font-size: 11.5px;
    color: var(--color-texto-grey);
  }

  .enviar {
    padding: 10px 22px;
    font-size: 12.5px;
    font-weight: 700;
  }

  .enviar:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
</style>
