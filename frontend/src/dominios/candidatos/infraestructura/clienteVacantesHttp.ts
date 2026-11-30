import { pedirJsonConCabeceras, pedirJson } from '../../../compartido/servicios/clienteHttp';
import type {
  CatalogoVacantesRespuesta,
  EstadoSincronizacion,
  GrupoVacantesCatalogo,
  JobAnalisisApi
} from '../contratos/modelosCandidatos';
import type { RepositorioVacantes } from '../contratos/RepositorioVacantes';

export class ClienteVacantesHttp implements RepositorioVacantes {
  async obtenerCatalogo(
    opciones: {
      etag?: string | null;
      senal?: AbortSignal;
      origen?: 'todos' | 'computrabajo' | 'correo';
      incluirExcluidas?: boolean;
    } = {}
  ): Promise<CatalogoVacantesRespuesta> {
    const consulta = new URLSearchParams();
    if (opciones.origen && opciones.origen !== 'todos') {
      consulta.set('origen', opciones.origen);
    }
    if (opciones.incluirExcluidas !== undefined) {
      consulta.set('incluir_excluidas', opciones.incluirExcluidas ? '1' : '0');
    }
    const qs = consulta.toString();
    const ruta = `/api/v2/vacantes${qs ? `?${qs}` : ''}`;

    const { datos, cabeceras, sinCambios } = await pedirJsonConCabeceras<CatalogoVacantesRespuesta>(ruta, {
      signal: opciones.senal,
      cache: 'no-store',
      headers: opciones.etag ? { 'If-None-Match': opciones.etag } : undefined
    });

    const etag = cabeceras.get('ETag') ?? opciones.etag ?? null;
    if (sinCambios) {
      return {
        vacantes: [],
        grupos: [],
        sincronizacion: { en_curso: false, ultima_en: null, error: null },
        etag,
        sinCambios: true
      };
    }

    return {
      vacantes: datos.vacantes ?? [],
      grupos: datos.grupos ?? [],
      sincronizacion: datos.sincronizacion ?? { en_curso: false, ultima_en: null, error: null },
      etag,
      sinCambios: false
    };
  }

  obtenerResumenGrupo(
    slugGrupo: string,
    senal?: AbortSignal
  ): Promise<{ grupo: GrupoVacantesCatalogo; job_activo?: JobAnalisisApi | null }> {
    return pedirJson<{ grupo: GrupoVacantesCatalogo; job_activo?: JobAnalisisApi | null }>(
      `/api/v2/grupos/${encodeURIComponent(slugGrupo)}/resumen`,
      { signal: senal, cache: 'no-store' }
    );
  }

  sincronizarComputrabajo(contar = true, senal?: AbortSignal): Promise<EstadoSincronizacion> {
    return pedirJson<EstadoSincronizacion>('/api/v2/computrabajo/sincronizar', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ contar }),
      signal: senal
    });
  }

  obtenerEstadoSincronizacion(senal?: AbortSignal): Promise<EstadoSincronizacion> {
    return pedirJson<EstadoSincronizacion>('/api/v2/computrabajo/sincronizacion/estado', {
      signal: senal,
      cache: 'no-store'
    });
  }
}

export const clienteVacantesHttpPorDefecto: RepositorioVacantes = new ClienteVacantesHttp();
