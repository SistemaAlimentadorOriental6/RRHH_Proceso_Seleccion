import { pedirJson } from '../../candidatos/servicios/clienteRrhh';

/** Resultado de registrar a la persona en SIMA, tal como lo devuelve el servidor. */
export interface PruebaPsicosensometrica {
  id: string;
  postulacion_id: string;
  fecha_prueba: string; // AAAA-MM-DD: el día de su cita
  estado: 'completado' | 'error';
  mensaje: string;
  url_sima?: string;
  tiene_captura: boolean;
  /** Se completó cargando el PDF del resultado, sin SIMA. */
  pdf_cargado?: boolean;
  registrada_en: string;
}

/** Resultados de SIMA de las personas confirmadas para la fecha (AAAA-MM-DD). */
export function cargarPsicosensometricasDelDia(fecha: string): Promise<PruebaPsicosensometrica[]> {
  return pedirJson<PruebaPsicosensometrica[]>(`/api/pruebas-psicosensometricas?fecha=${fecha}`);
}

const BASE_API: string = (import.meta.env.VITE_API_URL as string | undefined) ?? '';
const rutaInforme =(postulacionId: string) => `/api/postulaciones/${encodeURIComponent(postulacionId)}/psicosensometrica/informe`;

/** URL del PDF del informe de SIMA; `version` evita servir uno anterior desde la caché. */
export const urlInformePsicosensometrica = (postulacionId: string, version: number) =>
  `${BASE_API}${rutaInforme(postulacionId)}?v=${version}`;

/** ¿Ya se trajo el informe de SIMA de esta persona? */
export async function existeInformePsicosensometrica(postulacionId: string): Promise<boolean> {
  const r = await fetch(`${BASE_API}${rutaInforme(postulacionId)}`, { method: 'HEAD', credentials: 'include' });
  return r.ok;
}

/** Pide al servidor que descargue de SIMA el PDF del informe. Tarda: recorre SIMA con un navegador. */
export async function traerInformePsicosensometrica(postulacionId: string): Promise<void> {
  await pedirJson<null>(rutaInforme(postulacionId), { method: 'POST' });
}

const rutaPdf = (postulacionId: string) => `/api/postulaciones/${encodeURIComponent(postulacionId)}/psicosensometrica/pdf`;

/** URL del PDF cargado; `version` evita ver el anterior desde la caché al reemplazarlo. */
export const urlPdfPsicosensometrica = (postulacionId: string, version: string) =>
  `${BASE_API}${rutaPdf(postulacionId)}?v=${encodeURIComponent(version)}`;

/** Completa la prueba con el PDF del resultado, que el servidor guarda en S3. */
export function cargarPdfPsicosensometrica(postulacionId: string, archivo: File): Promise<PruebaPsicosensometrica> {
  const datos = new FormData();
  datos.append('archivo', archivo);
  return pedirJson<PruebaPsicosensometrica>(rutaPdf(postulacionId), { method: 'POST', body: datos });
}

/** Registra a la persona en SIMA con su formulario de selección. Tarda: el servidor recorre SIMA con un navegador. */
export function realizarPsicosensometrica(postulacionId: string): Promise<PruebaPsicosensometrica> {
  return pedirJson<PruebaPsicosensometrica>(`/api/postulaciones/${encodeURIComponent(postulacionId)}/psicosensometrica`, {
    method: 'POST'
  });
}
