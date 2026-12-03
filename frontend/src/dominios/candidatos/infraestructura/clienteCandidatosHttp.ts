import { EVENTO_SESION_EXPIRADA } from '../../autenticacion/servicios/servicioAutenticacion';
import {
  pedirJson,
  pedirJsonConCabeceras,
  ErrorApi,
  pedirPublico
} from '../../../compartido/servicios/clienteHttp';
import { RESUMEN_KPIS_VACIO } from '../dominio/calculoKpis';
import type {
  CandidatoApi,
  CitacionApi,
  EstadoCitacionApi,
  ConsultaCandidatosParams,
  ContactoCandidatoApi,
  DatosCandidatoEnvio,
  EstadoSolicitudApi,
  MensajeConversacionApi,
  PaginaCandidatosRespuesta,
  RespuestaEnvioDatos,
  SolicitudDatosApi,
  SolicitudDatosPublica
} from '../contratos/modelosCandidatos';
import type { RepositorioCandidatos } from '../contratos/RepositorioCandidatos';

function construirQueryCandidatos(params: ConsultaCandidatosParams = {}): string {
  const q = new URLSearchParams();
  if (params.filtro) q.set('filtro', params.filtro);
  if (params.deduplicar_persona !== undefined) {
    q.set('deduplicar_persona', params.deduplicar_persona ? '1' : '0');
  }
  if (params.busqueda?.trim()) q.set('busqueda', params.busqueda.trim());
  if (params.orden) {
    q.set('orden', params.orden === 'defecto' ? 'reciente' : params.orden);
  }
  if (params.visto && params.visto !== 'todos') q.set('visto', params.visto);
  if (params.comunicado && params.comunicado !== 'todos') q.set('comunicado', params.comunicado);
  if (params.limite !== undefined) q.set('limite', String(params.limite));
  if (params.offset !== undefined) q.set('offset', String(params.offset));
  if (params.incluir_cv !== undefined) q.set('incluir_cv', params.incluir_cv ? '1' : '0');
  const qs = q.toString();
  return qs ? `?${qs}` : '';
}

export class ClienteCandidatosHttp implements RepositorioCandidatos {
  private async consultarLista(
    ruta: string,
    alcanceRespaldo: PaginaCandidatosRespuesta['alcance'],
    params: ConsultaCandidatosParams = {},
    etag?: string | null,
    senal?: AbortSignal
  ): Promise<PaginaCandidatosRespuesta> {
    const { datos, cabeceras, sinCambios } = await pedirJsonConCabeceras<
      Omit<PaginaCandidatosRespuesta, 'etag' | 'sinCambios'>
    >(`${ruta}${construirQueryCandidatos(params)}`, {
      signal: senal,
      cache: 'no-store',
      headers: etag ? { 'If-None-Match': etag } : undefined
    });

    const etagFinal = cabeceras.get('ETag') ?? etag ?? null;
    if (sinCambios) {
      return {
        alcance: alcanceRespaldo,
        paginacion: {
          total: 0,
          limite: params.limite ?? 50,
          offset: params.offset ?? 0,
          hay_mas: false
        },
        kpis: { ...RESUMEN_KPIS_VACIO },
        items: [],
        etag: etagFinal,
        sinCambios: true
      };
    }

    return {
      alcance: datos.alcance ?? alcanceRespaldo,
      paginacion: datos.paginacion ?? {
        total: datos.items?.length ?? 0,
        limite: params.limite ?? 50,
        offset: params.offset ?? 0,
        hay_mas: false
      },
      kpis: datos.kpis ?? { ...RESUMEN_KPIS_VACIO },
      items: datos.items ?? [],
      etag: etagFinal,
      sinCambios: false
    };
  }

  listarPorGrupo(
    slugGrupo: string,
    params: ConsultaCandidatosParams = {},
    etag?: string | null,
    senal?: AbortSignal
  ): Promise<PaginaCandidatosRespuesta> {
    return this.consultarLista(
      `/api/v2/grupos/${encodeURIComponent(slugGrupo)}/candidatos`,
      { tipo: 'grupo', id: slugGrupo, titulo: '' },
      params,
      etag,
      senal
    );
  }

  listarPorVacante(
    idVacante: string,
    params: ConsultaCandidatosParams = {},
    etag?: string | null,
    senal?: AbortSignal
  ): Promise<PaginaCandidatosRespuesta> {
    return this.consultarLista(
      `/api/v2/vacantes/${encodeURIComponent(idVacante)}/candidatos`,
      { tipo: 'vacante', id: idVacante, titulo: '' },
      params,
      etag,
      senal
    );
  }

  listarTransversal(
    params: ConsultaCandidatosParams = {},
    etag?: string | null,
    senal?: AbortSignal
  ): Promise<PaginaCandidatosRespuesta> {
    return this.consultarLista(
      '/api/v2/candidatos',
      { tipo: 'global', id: 'todos', titulo: 'Todas las vacantes' },
      params,
      etag,
      senal
    );
  }

  obtenerPorIdentificador(
    identificador: string,
    incluirCv = false,
    senal?: AbortSignal
  ): Promise<CandidatoApi> {
    const ruta = `/api/v2/postulaciones/${encodeURIComponent(identificador)}${incluirCv ? '?incluir_cv=1' : ''}`;
    return pedirJson<CandidatoApi>(ruta, { signal: senal, cache: 'no-store' });
  }

  obtenerEstadoSolicitud(postulacionId: string, senal?: AbortSignal): Promise<EstadoSolicitudApi> {
    return pedirJson<EstadoSolicitudApi>(
      `/api/postulaciones/${encodeURIComponent(postulacionId)}/solicitud`,
      { signal: senal }
    );
  }

  async obtenerCitacion(postulacionId: string, senal?: AbortSignal): Promise<EstadoCitacionApi> {
    const { codigo, cuerpo } = await pedirPublico<EstadoCitacionApi & { error?: string }>(
      `/api/postulaciones/${encodeURIComponent(postulacionId)}/citacion?vista=estado`,
      { signal: senal, credentials: 'include' }
    );
    if (codigo === 401 && typeof window !== 'undefined') {
      window.dispatchEvent(new Event(EVENTO_SESION_EXPIRADA));
    }
    if (codigo < 200 || codigo >= 300) {
      throw new ErrorApi(cuerpo?.error || `El servidor respondió ${codigo}`, codigo, undefined, cuerpo?.motivoBloqueo);
    }
    return cuerpo;
  }

  citarPostulacion(postulacionId: string): Promise<CitacionApi> {
    return pedirJson<CitacionApi>(`/api/postulaciones/${encodeURIComponent(postulacionId)}/citar`, {
      method: 'POST'
    });
  }

  obtenerConversacion(postulacionId: string, senal?: AbortSignal): Promise<MensajeConversacionApi[]> {
    return pedirJson<MensajeConversacionApi[]>(
      `/api/postulaciones/${encodeURIComponent(postulacionId)}/conversacion`,
      { signal: senal }
    );
  }

  obtenerContactoPrueba(
    idVacante: string,
    candidato: string,
    senal?: AbortSignal
  ): Promise<ContactoCandidatoApi> {
    return pedirJson<ContactoCandidatoApi>(
      `/api/computrabajo/vacantes/${encodeURIComponent(idVacante)}/candidatos/${encodeURIComponent(candidato)}/contacto`,
      { signal: senal }
    );
  }

  solicitarDatosPrueba(
    idVacante: string,
    candidato: string,
    senal?: AbortSignal
  ): Promise<SolicitudDatosApi> {
    return pedirJson<SolicitudDatosApi>(
      `/api/computrabajo/vacantes/${encodeURIComponent(idVacante)}/candidatos/${encodeURIComponent(candidato)}/solicitar-datos`,
      { method: 'POST', signal: senal }
    );
  }

  consultarSolicitudPublica(
    token: string,
    senal?: AbortSignal
  ): Promise<{ codigo: number; cuerpo: SolicitudDatosPublica }> {
    return pedirPublico<SolicitudDatosPublica>(`/api/validar-datos/${encodeURIComponent(token)}`, {
      signal: senal
    });
  }

  enviarSolicitudPublica(
    token: string,
    datos: DatosCandidatoEnvio,
    senal?: AbortSignal
  ): Promise<{ codigo: number; cuerpo: RespuestaEnvioDatos }> {
    return pedirPublico<RespuestaEnvioDatos>(`/api/validar-datos/${encodeURIComponent(token)}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(datos),
      signal: senal
    });
  }
}

export const clienteCandidatosHttpPorDefecto: RepositorioCandidatos = new ClienteCandidatosHttp();
