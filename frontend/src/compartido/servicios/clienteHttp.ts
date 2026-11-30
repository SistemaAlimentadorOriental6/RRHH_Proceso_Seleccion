import { EVENTO_SESION_EXPIRADA } from '../../dominios/autenticacion/servicios/servicioAutenticacion';

export const BASE_API: string = (import.meta.env.VITE_API_URL as string | undefined) ?? '';

export class ErrorApi extends Error {
  constructor(
    mensaje: string,
    readonly codigo: number,
    readonly codigoNegocio?: string,
    readonly detalles?: unknown
  ) {
    super(mensaje);
    this.name = 'ErrorApi';
  }
}

export interface RespuestaHttp<T> {
  datos: T;
  cabeceras: Headers;
  sinCambios: boolean;
}

interface CuerpoErrorV2 {
  error?: string | { codigo?: string; mensaje?: string; detalles?: unknown };
}

async function extraerErrorApi(respuesta: Response): Promise<ErrorApi> {
  let mensaje = `El servidor respondió ${respuesta.status}`;
  let codigoNegocio: string | undefined;
  let detalles: unknown;

  try {
    const cuerpo = (await respuesta.json()) as CuerpoErrorV2;
    if (typeof cuerpo.error === 'string' && cuerpo.error.trim()) {
      mensaje = cuerpo.error;
    } else if (cuerpo.error && typeof cuerpo.error === 'object') {
      if (cuerpo.error.mensaje) mensaje = cuerpo.error.mensaje;
      if (cuerpo.error.codigo) codigoNegocio = cuerpo.error.codigo;
      if (cuerpo.error.detalles !== undefined) detalles = cuerpo.error.detalles;
    }
  } catch {
    /* cuerpo no JSON: se mantiene el mensaje por estado HTTP */
  }

  return new ErrorApi(mensaje, respuesta.status, codigoNegocio, detalles);
}

function notificarSesionExpirada(ruta: string): void {
  if (typeof window === 'undefined') return;
  if (ruta.startsWith('/api/auth/')) return;
  window.dispatchEvent(new Event(EVENTO_SESION_EXPIRADA));
}

export async function pedirJsonConCabeceras<T>(ruta: string, init?: RequestInit): Promise<RespuestaHttp<T>> {
  let respuesta: Response;
  try {
    respuesta = await fetch(`${BASE_API}${ruta}`, { credentials: 'include', ...init });
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error;
    throw new ErrorApi('No hay conexión con el servidor RRHH', 0);
  }

  if (respuesta.status === 304) {
    return { datos: null as T, cabeceras: respuesta.headers, sinCambios: true };
  }

  if (!respuesta.ok) {
    if (respuesta.status === 401) notificarSesionExpirada(ruta);
    throw await extraerErrorApi(respuesta);
  }

  return {
    datos: (await respuesta.json()) as T,
    cabeceras: respuesta.headers,
    sinCambios: false
  };
}

export async function pedirJson<T>(ruta: string, init?: RequestInit): Promise<T> {
  return (await pedirJsonConCabeceras<T>(ruta, init)).datos;
}

export async function pedirPublico<T>(ruta: string, init?: RequestInit): Promise<{ codigo: number; cuerpo: T }> {
  let respuesta: Response;
  try {
    respuesta = await fetch(`${BASE_API}${ruta}`, init);
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error;
    throw new ErrorApi('No hay conexión con el servidor', 0);
  }

  let cuerpo: T;
  try {
    cuerpo = (await respuesta.json()) as T;
  } catch {
    cuerpo = {} as T;
  }
  return { codigo: respuesta.status, cuerpo };
}

export async function pedirBlob(ruta: string, init?: RequestInit): Promise<{ blob: Blob; cabeceras: Headers }> {
  let respuesta: Response;
  try {
    respuesta = await fetch(`${BASE_API}${ruta}`, { credentials: 'include', ...init });
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error;
    throw new ErrorApi('No hay conexión con el servidor RRHH', 0);
  }

  if (!respuesta.ok) {
    if (respuesta.status === 401) notificarSesionExpirada(ruta);
    const tipo = respuesta.headers.get('Content-Type') ?? '';
    if (tipo.includes('application/json')) throw await extraerErrorApi(respuesta);
    const texto = (await respuesta.text().catch(() => '')).trim();
    throw new ErrorApi(texto || `El servidor respondió ${respuesta.status}`, respuesta.status);
  }

  return { blob: await respuesta.blob(), cabeceras: respuesta.headers };
}
