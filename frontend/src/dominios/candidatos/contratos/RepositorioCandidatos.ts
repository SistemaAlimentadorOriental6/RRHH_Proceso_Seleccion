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
} from './modelosCandidatos';

export interface RepositorioCandidatos {
  listarPorGrupo(
    slugGrupo: string,
    params?: ConsultaCandidatosParams,
    etag?: string | null,
    senal?: AbortSignal
  ): Promise<PaginaCandidatosRespuesta>;

  listarPorVacante(
    idVacante: string,
    params?: ConsultaCandidatosParams,
    etag?: string | null,
    senal?: AbortSignal
  ): Promise<PaginaCandidatosRespuesta>;

  listarTransversal?(
    params?: ConsultaCandidatosParams,
    etag?: string | null,
    senal?: AbortSignal
  ): Promise<PaginaCandidatosRespuesta>;

  obtenerPorIdentificador(
    identificador: string,
    incluirCv?: boolean,
    senal?: AbortSignal
  ): Promise<CandidatoApi>;

  obtenerEstadoSolicitud(postulacionId: string, senal?: AbortSignal): Promise<EstadoSolicitudApi>;

  obtenerCitacion(postulacionId: string, senal?: AbortSignal): Promise<EstadoCitacionApi>;

  citarPostulacion(postulacionId: string): Promise<CitacionApi>;

  obtenerConversacion(postulacionId: string, senal?: AbortSignal): Promise<MensajeConversacionApi[]>;

  obtenerContactoPrueba(
    idVacante: string,
    candidato: string,
    senal?: AbortSignal
  ): Promise<ContactoCandidatoApi>;

  solicitarDatosPrueba(
    idVacante: string,
    candidato: string,
    senal?: AbortSignal
  ): Promise<SolicitudDatosApi>;

  consultarSolicitudPublica(
    token: string,
    senal?: AbortSignal
  ): Promise<{ codigo: number; cuerpo: SolicitudDatosPublica }>;

  enviarSolicitudPublica(
    token: string,
    datos: DatosCandidatoEnvio,
    senal?: AbortSignal
  ): Promise<{ codigo: number; cuerpo: RespuestaEnvioDatos }>;
}
