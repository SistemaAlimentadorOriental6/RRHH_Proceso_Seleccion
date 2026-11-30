import type {
  CatalogoVacantesRespuesta,
  EstadoSincronizacion,
  GrupoVacantesCatalogo,
  JobAnalisisApi
} from './modelosCandidatos';

export interface RepositorioVacantes {
  obtenerCatalogo(opciones?: {
    etag?: string | null;
    senal?: AbortSignal;
    origen?: 'todos' | 'computrabajo' | 'correo';
    incluirExcluidas?: boolean;
  }): Promise<CatalogoVacantesRespuesta>;

  obtenerResumenGrupo(
    slugGrupo: string,
    senal?: AbortSignal
  ): Promise<{ grupo: GrupoVacantesCatalogo; job_activo?: JobAnalisisApi | null }>;

  sincronizarComputrabajo(contar?: boolean, senal?: AbortSignal): Promise<EstadoSincronizacion>;

  obtenerEstadoSincronizacion(senal?: AbortSignal): Promise<EstadoSincronizacion>;
}
