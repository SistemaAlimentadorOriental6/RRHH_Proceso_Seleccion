import { BASE_API } from '../../../compartido/servicios/clienteHttp';
import { pedirJson } from '../../candidatos/servicios/clienteRrhh';

/** Resultado del SIES24 de una persona; sin registro llegan vacíos. */
export interface EstudioSeguridad {
  postulacion_id: string;
  admisible: '' | 'si' | 'no';
  conclusiones: string;
  actualizado_en: string;
  /** Solo la validación SST: hay PDF de soporte guardado. */
  pdf_cargado?: boolean;
}

const ruta = (postulacionId: string) => `/api/postulaciones/${encodeURIComponent(postulacionId)}/estudio-seguridad`;

export function cargarEstudioSeguridad(postulacionId: string): Promise<EstudioSeguridad> {
  return pedirJson<EstudioSeguridad>(ruta(postulacionId));
}

export function guardarEstudioSeguridad(
  postulacionId: string,
  admisible: 'si' | 'no',
  conclusiones: string
): Promise<EstudioSeguridad> {
  return pedirJson<EstudioSeguridad>(ruta(postulacionId), {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ admisible, conclusiones })
  });
}

const rutaSST = (postulacionId: string) => `/api/postulaciones/${encodeURIComponent(postulacionId)}/validacion-sst`;

interface ValidacionSSTApi {
  postulacion_id: string;
  aceptado: '' | 'si' | 'no';
  observaciones: string;
  actualizado_en: string;
  pdf_cargado?: boolean;
}

// La validación SST se muestra con el mismo modal que el SIES24: aceptado -> admisible, observaciones -> conclusiones.
const comoEstudio = (v: ValidacionSSTApi): EstudioSeguridad => ({
  postulacion_id: v.postulacion_id,
  admisible: v.aceptado,
  conclusiones: v.observaciones,
  actualizado_en: v.actualizado_en,
  pdf_cargado: v.pdf_cargado
});

export const urlPdfValidacionSST = (postulacionId: string) => `${BASE_API}${rutaSST(postulacionId)}/pdf`;

export async function cargarValidacionSST(postulacionId: string): Promise<EstudioSeguridad> {
  return comoEstudio(await pedirJson<ValidacionSSTApi>(rutaSST(postulacionId)));
}

export async function guardarValidacionSST(
  postulacionId: string,
  aceptado: 'si' | 'no',
  observaciones: string,
  archivo?: File
): Promise<EstudioSeguridad> {
  // La respuesta y el PDF van juntos; el navegador pone el Content-Type multipart.
  const cuerpo = new FormData();
  cuerpo.append('aceptado', aceptado);
  cuerpo.append('observaciones', observaciones);
  if (archivo) cuerpo.append('archivo', archivo);
  return comoEstudio(await pedirJson<ValidacionSSTApi>(rutaSST(postulacionId), { method: 'PUT', body: cuerpo }));
}
