import { pedirJson } from '../../../compartido/servicios/clienteHttp';

/** Quien confirmó su cita (respondió Sí, o eligió una fecha al reagendar), tal como lo devuelve la base. */
export interface Asistente {
  postulacion_id: string;
  slug_unico?: string;
  fecha: string;
  hora: string;
  nombre: string;
  indice: number;
  vacante_id: string;
  vacante_titulo: string;
}

export function claveRutaAsistente(asistente: Pick<Asistente, 'postulacion_id' | 'slug_unico'>): string {
  return asistente.slug_unico || asistente.postulacion_id;
}

/** A quienes se les envió la citación a firma de contrato; misma forma que Asistente. */
export function cargarCitadosContrato(desde: string, hasta: string): Promise<Asistente[]> {
  return pedirJson<Asistente[]>(`/api/citaciones/firma-contrato?desde=${desde}&hasta=${hasta}`);
}

export function cargarAsistentes(desde: string, hasta: string): Promise<Asistente[]> {
  return pedirJson<Asistente[]>(`/api/citaciones/asistencia?desde=${desde}&hasta=${hasta}`);
}
