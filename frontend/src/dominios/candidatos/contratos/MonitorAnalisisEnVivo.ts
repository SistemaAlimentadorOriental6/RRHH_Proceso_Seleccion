import type {
  JobAnalisisApi,
  OpcionesIniciarAnalisis,
  ResultadoInicioAnalisis,
  ResumenReanalisis
} from './modelosCandidatos';

export interface ControladorStream {
  cerrar(): void;
}

export interface ObservadoresJobSse {
  alAbrir?: () => void;
  alTerminarRepeticion?: () => void;
  alEventoJob?: (tipo: string, datos: Record<string, unknown>, ultimoId: number) => void;
  alReconectar?: () => void;
  alCerrarInesperado?: () => void;
}

export interface ObservadoresCambiosSse {
  alAbrir?: (reconectado: boolean) => void;
  alCambioGlobal?: () => void;
  alJobCambiado?: (datos: { id?: string; oferta_id?: string; estado?: string }) => void;
  alVacantesActualizadas?: (datos: { error?: string; parcial?: boolean }) => void;
  alReanudarCandidato?: (tipo: 'candidato.etapa' | 'candidato.completo', datos: Record<string, unknown>) => void;
  alReanudacionFallida?: (datos: { intento?: number; mensaje?: string }) => void;
  alRevision?: (datos: { estado?: string }) => void;
  /** Cambió el estado de una cuenta de Computrabajo (captcha, enfriamiento, habilitada). */
  alCuentaPortal?: () => void;
  alResyncRequerido?: () => void;
  alReconectar?: () => void;
}

export interface MonitorAnalisisEnVivo {
  iniciarAnalisisVacante(
    idVacante: string,
    opciones: OpcionesIniciarAnalisis
  ): Promise<ResultadoInicioAnalisis>;

  iniciarAnalisisGrupo(
    slugGrupo: string,
    opciones: OpcionesIniciarAnalisis
  ): Promise<ResultadoInicioAnalisis>;

  detenerJob(idJob: string): Promise<void>;

  listarJobs(senal?: AbortSignal): Promise<JobAnalisisApi[]>;

  obtenerJob(idJob: string, senal?: AbortSignal): Promise<JobAnalisisApi>;

  conectarEventosJob(
    idJob: string,
    desdeEvento: number,
    observadores: ObservadoresJobSse
  ): ControladorStream;

  conectarCambiosGlobales(observadores: ObservadoresCambiosSse): ControladorStream;

  obtenerColaReanalisis(senal?: AbortSignal): Promise<string[]>;

  reanalizarDescartados(simular: boolean): Promise<ResumenReanalisis>;
}
