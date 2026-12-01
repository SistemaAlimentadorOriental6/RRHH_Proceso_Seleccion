import toast from 'svelte-french-toast';
import {
  BASE_API,
  ErrorApi,
  pedirJson,
  pedirJsonConCabeceras
} from '../../../compartido/servicios/clienteHttp';
import type {
  CandidatoApi,
  CitacionApi,
  EstadoCitacionApi,
  ContactoCandidatoApi,
  DatosCandidatoEnvio,
  EstadoSolicitudApi,
  MensajeConversacionApi,
  RespuestaEnvioDatos,
  SolicitudDatosApi,
  SolicitudDatosPublica
} from '../contratos/modelosCandidatos';
import { clienteAnalisisSsePorDefecto } from '../infraestructura/clienteAnalisisSse';
import { clienteCandidatosHttpPorDefecto } from '../infraestructura/clienteCandidatosHttp';
import {
  descargarArchivoZip,
  descargarPdfConsentimiento,
  urlCaptura,
  urlCapturaPsicosensometrica,
  urlExportarAptos,
  urlExportarCandidato
} from '../infraestructura/clienteDescargasHttp';

// Fachada de compatibilidad para consumidores externos y módulos legacy durante la transición a API v2.
export { ErrorApi, pedirJson };
export {
  descargarPdfConsentimiento,
  urlCaptura,
  urlCapturaPsicosensometrica,
  urlExportarAptos,
  urlExportarCandidato
};
export type {
  CitacionApi,
  ContactoCandidatoApi,
  DatosCandidatoEnvio,
  EstadoSolicitudApi,
  MensajeConversacionApi,
  RespuestaEnvioDatos,
  SolicitudDatosApi,
  SolicitudDatosPublica
};

export async function listarCandidatosGuardados(
  idVacante: string,
  etag?: string | null,
  senal?: AbortSignal
): Promise<{ candidatos: CandidatoApi[] | null; etag: string | null }> {
  const { datos, cabeceras } = await pedirJsonConCabeceras<CandidatoApi[] | null>(
    `/api/computrabajo/vacantes/${encodeURIComponent(idVacante)}/candidatos`,
    { signal: senal, cache: 'no-store', headers: etag ? { 'If-None-Match': etag } : undefined }
  );
  return { candidatos: datos, etag: cabeceras.get('ETag') ?? etag ?? null };
}

export function obtenerContactoCandidato(
  idVacante: string,
  candidato: string,
  senal?: AbortSignal
): Promise<ContactoCandidatoApi> {
  return clienteCandidatosHttpPorDefecto.obtenerContactoPrueba(idVacante, candidato, senal);
}

export function solicitarDatosFaltantes(
  idVacante: string,
  candidato: string,
  senal?: AbortSignal
): Promise<SolicitudDatosApi> {
  return clienteCandidatosHttpPorDefecto.solicitarDatosPrueba(idVacante, candidato, senal);
}

export function obtenerEstadoSolicitud(
  postulacionId: string,
  senal?: AbortSignal
): Promise<EstadoSolicitudApi> {
  return clienteCandidatosHttpPorDefecto.obtenerEstadoSolicitud(postulacionId, senal);
}

export function obtenerCitacion(postulacionId: string, senal?: AbortSignal): Promise<EstadoCitacionApi> {
  return clienteCandidatosHttpPorDefecto.obtenerCitacion(postulacionId, senal);
}

export function obtenerConversacion(
  postulacionId: string,
  senal?: AbortSignal
): Promise<MensajeConversacionApi[]> {
  return clienteCandidatosHttpPorDefecto.obtenerConversacion(postulacionId, senal);
}

export function citarPostulacion(postulacionId: string): Promise<CitacionApi> {
  return clienteCandidatosHttpPorDefecto.citarPostulacion(postulacionId);
}

export function urlEventosJob(idJob: string, desde = 0): string {
  return `${BASE_API}/api/jobs/${encodeURIComponent(idJob)}/eventos${desde > 0 ? `?desde=${desde}` : ''}`;
}

export async function descargarZip(url: string, nombreRespaldo: string): Promise<void> {
  try {
    const resultado = await descargarArchivoZip(url, nombreRespaldo);
    if (!resultado) return;
    const enlace = document.createElement('a');
    enlace.href = URL.createObjectURL(resultado.blob);
    enlace.download = resultado.nombreArchivo;
    document.body.appendChild(enlace);
    enlace.click();
    enlace.remove();
    setTimeout(() => URL.revokeObjectURL(enlace.href), 10_000);
  } catch (error) {
    toast.error(error instanceof Error ? error.message : 'No se pudo descargar');
  }
}

export function urlCambios(): string {
  return `${BASE_API}/api/cambios`;
}

export function cancelarJob(idJob: string): Promise<void> {
  return clienteAnalisisSsePorDefecto.detenerJob(idJob);
}

export async function jobActivo(): Promise<{ id: string; oferta_id: string; titulo: string } | null> {
  const jobs = await clienteAnalisisSsePorDefecto.listarJobs();
  return jobs.find((j) => j.estado === 'en_curso') ?? null;
}

export function estadoJob(idJob: string): Promise<{ estado: string }> {
  return clienteAnalisisSsePorDefecto.obtenerJob(idJob);
}

export function consultarSolicitudDatos(token: string, senal?: AbortSignal) {
  return clienteCandidatosHttpPorDefecto.consultarSolicitudPublica(token, senal);
}

export function enviarDatosSolicitud(token: string, datos: DatosCandidatoEnvio, senal?: AbortSignal) {
  return clienteCandidatosHttpPorDefecto.enviarSolicitudPublica(token, datos, senal);
}
