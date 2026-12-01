import { BASE_API, pedirJson } from '../../../compartido/servicios/clienteHttp';
import type {
  JobAnalisisApi,
  OpcionesIniciarAnalisis,
  ResultadoInicioAnalisis,
  ResumenReanalisis
} from '../contratos/modelosCandidatos';
import type {
  ControladorStream,
  MonitorAnalisisEnVivo,
  ObservadoresCambiosSse,
  ObservadoresJobSse
} from '../contratos/MonitorAnalisisEnVivo';

export type FabricaEventSource = (url: string) => EventSource;

const fabricaPorDefecto: FabricaEventSource = (url) => new EventSource(url, { withCredentials: true });

const EVENTOS_JOB = [
  'job.iniciado',
  'job.en_espera',
  'correo.leyendo',
  'correo.leido',
  'correo.error',
  'candidato.descubierto',
  'candidato.etapa',
  'candidato.completo',
  'candidato.guardado',
  'candidato.error_guardado',
  'resumen',
  'listado.completo',
  'job.completado',
  'job.cancelado',
  'job.error'
] as const;

function parsearJsonSeguro<T>(evento: Event): T | null {
  try {
    return JSON.parse((evento as MessageEvent<string>).data) as T;
  } catch {
    return null;
  }
}

export class ClienteAnalisisSse implements MonitorAnalisisEnVivo {
  constructor(private readonly crearStream: FabricaEventSource = fabricaPorDefecto) {}

  async iniciarAnalisisVacante(
    idVacante: string,
    opciones: OpcionesIniciarAnalisis
  ): Promise<ResultadoInicioAnalisis> {
    return pedirJson<ResultadoInicioAnalisis>(
      `/api/v2/vacantes/${encodeURIComponent(idVacante)}/analisis`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          forzar: Boolean(opciones.forzar),
          completo: Boolean(opciones.completo),
          limite: opciones.limite ?? 0,
          solo_ficha: opciones.solo_ficha ?? '',
          solo_local: Boolean(opciones.solo_local),
          clave_idempotencia: opciones.clave_idempotencia ?? ''
        })
      }
    );
  }

  async iniciarAnalisisGrupo(
    slugGrupo: string,
    opciones: OpcionesIniciarAnalisis
  ): Promise<ResultadoInicioAnalisis> {
    const resp = await pedirJson<{
      creado?: boolean;
      job?: JobAnalisisApi;
      job_actual?: JobAnalisisApi;
      pendientes_ofertas?: string[];
    }>(`/api/v2/grupos/${encodeURIComponent(slugGrupo)}/analisis`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        forzar: Boolean(opciones.forzar),
        completo: Boolean(opciones.completo),
        limite: opciones.limite ?? 0,
        solo_ficha: opciones.solo_ficha ?? '',
        solo_local: Boolean(opciones.solo_local),
        clave_idempotencia: opciones.clave_idempotencia ?? ''
      })
    });

    const job = resp.job ?? resp.job_actual;
    if (!job) {
      throw new Error('El servidor no devolvió un job válido para el grupo.');
    }

    return {
      creado: Boolean(resp.creado),
      job,
      pendientes_ofertas: resp.pendientes_ofertas
    };
  }

  async detenerJob(idJob: string): Promise<void> {
    await pedirJson(`/api/v2/jobs/${encodeURIComponent(idJob)}`, { method: 'DELETE' });
  }

  listarJobs(senal?: AbortSignal): Promise<JobAnalisisApi[]> {
    return pedirJson<JobAnalisisApi[]>('/api/v2/jobs', { signal: senal, cache: 'no-store' });
  }

  obtenerJob(idJob: string, senal?: AbortSignal): Promise<JobAnalisisApi> {
    return pedirJson<JobAnalisisApi>(`/api/v2/jobs/${encodeURIComponent(idJob)}`, {
      signal: senal,
      cache: 'no-store'
    });
  }

  conectarEventosJob(
    idJob: string,
    desdeEvento: number,
    observadores: ObservadoresJobSse
  ): ControladorStream {
    const url = `${BASE_API}/api/v2/jobs/${encodeURIComponent(idJob)}/eventos${desdeEvento > 0 ? `?desde=${desdeEvento}` : ''}`;
    const origen = this.crearStream(url);
    let cerrado = false;

    origen.onopen = () => {
      if (!cerrado) observadores.alAbrir?.();
    };

    origen.addEventListener('repeticion.fin', () => {
      if (!cerrado) observadores.alTerminarRepeticion?.();
    });

    for (const tipo of EVENTOS_JOB) {
      origen.addEventListener(tipo, (ev) => {
        if (cerrado) return;
        const mensaje = ev as MessageEvent<string>;
        const ultimoId = Number(mensaje.lastEventId) || 0;
        const datos = parsearJsonSeguro<Record<string, unknown>>(ev);
        if (!datos) return;
        observadores.alEventoJob?.(tipo, datos, ultimoId);
      });
    }

    origen.onerror = () => {
      if (cerrado) return;
      if (origen.readyState === EventSource.CONNECTING) {
        observadores.alReconectar?.();
        return;
      }
      observadores.alCerrarInesperado?.();
    };

    return {
      cerrar: () => {
        cerrado = true;
        origen.close();
      }
    };
  }

  conectarCambiosGlobales(observadores: ObservadoresCambiosSse): ControladorStream {
    let cerrado = false;
    let yaAbierto = false;
    let origen: EventSource | null = null;
    let timerReconexion: ReturnType<typeof setTimeout> | undefined;

    const abrir = () => {
      if (cerrado) return;
      const actual = this.crearStream(`${BASE_API}/api/v2/cambios`);
      origen = actual;

      actual.onopen = () => {
        if (cerrado || origen !== actual) return;
        const reconectado = yaAbierto;
        yaAbierto = true;
        observadores.alAbrir?.(reconectado);
      };

      actual.addEventListener('cambio', () => {
        if (!cerrado) observadores.alCambioGlobal?.();
      });

      actual.addEventListener('job', (e) => {
        if (cerrado) return;
        const d = parsearJsonSeguro<{ id?: string; oferta_id?: string; estado?: string }>(e);
        if (d) observadores.alJobCambiado?.(d);
      });

      actual.addEventListener('vacantes', (e) => {
        if (cerrado) return;
        const d = parsearJsonSeguro<{ error?: string; parcial?: boolean }>(e) ?? {};
        observadores.alVacantesActualizadas?.(d);
      });

      for (const tipo of ['candidato.etapa', 'candidato.completo'] as const) {
        actual.addEventListener(tipo, (e) => {
          if (cerrado) return;
          const d = parsearJsonSeguro<Record<string, unknown>>(e);
          if (d) observadores.alReanudarCandidato?.(tipo, d);
        });
      }

      actual.addEventListener('reanudacion.fallida', (e) => {
        if (cerrado) return;
        const d = parsearJsonSeguro<{ intento?: number; mensaje?: string }>(e);
        if (d) observadores.alReanudacionFallida?.(d);
      });

      actual.addEventListener('revision', (e) => {
        if (cerrado) return;
        const d = parsearJsonSeguro<{ estado?: string }>(e);
        if (d) observadores.alRevision?.(d);
      });

      actual.addEventListener('cuenta_portal', () => {
        if (!cerrado) observadores.alCuentaPortal?.();
      });

      actual.addEventListener('resync_requerido', () => {
        if (!cerrado) observadores.alResyncRequerido?.();
      });

      actual.onerror = () => {
        if (cerrado || origen !== actual) return;
        observadores.alReconectar?.();
        if (actual.readyState !== EventSource.CLOSED) return;
        actual.close();
        origen = null;
        clearTimeout(timerReconexion);
        timerReconexion = setTimeout(() => {
          if (!cerrado && !origen) abrir();
        }, 3000);
      };
    };

    abrir();

    return {
      cerrar: () => {
        cerrado = true;
        clearTimeout(timerReconexion);
        origen?.close();
        origen = null;
      }
    };
  }

  async obtenerColaReanalisis(senal?: AbortSignal): Promise<string[]> {
    const res = await pedirJson<{ en_cola: string[] }>('/api/descartados/reanalisis', {
      signal: senal
    });
    return res.en_cola ?? [];
  }

  reanalizarDescartados(simular: boolean): Promise<ResumenReanalisis> {
    return pedirJson<ResumenReanalisis>(
      `/api/descartados/reanalizar${simular ? '?simular=1' : ''}`,
      { method: 'POST' }
    );
  }
}

export const clienteAnalisisSsePorDefecto: MonitorAnalisisEnVivo = new ClienteAnalisisSse();
