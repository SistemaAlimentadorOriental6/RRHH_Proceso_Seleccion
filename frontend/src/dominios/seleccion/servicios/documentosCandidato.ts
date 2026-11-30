import { BASE_API, ErrorApi, pedirJson } from '../../../compartido/servicios/clienteHttp';
import type { DocumentoCargado } from '../modelos/documentosCandidato';

export interface EstadoDocumentos {
  nombre: string;
  documentos: DocumentoCargado[];
  max_por_tipo: number;
}

const ruta = (usuario: string) => `/api/documentos-candidato/${encodeURIComponent(usuario)}`;

export function cargarDocumentos(usuario: string): Promise<EstadoDocumentos> {
  return pedirJson<EstadoDocumentos>(ruta(usuario));
}

export function borrarDocumento(usuario: string, documentoId: string): Promise<{ ok: boolean }> {
  return pedirJson<{ ok: boolean }>(`${ruta(usuario)}/${encodeURIComponent(documentoId)}`, { method: 'DELETE' });
}

/** Un intento de subida con XMLHttpRequest, porque fetch no informa el avance y son archivos de hasta 40 MB. */
function subirUnaVez(
  usuario: string,
  tipo: string,
  archivo: File,
  alAvanzar: (porcentaje: number) => void
): Promise<DocumentoCargado> {
  return new Promise((resolver, rechazar) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', `${BASE_API}${ruta(usuario)}?tipo=${encodeURIComponent(tipo)}`);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) alAvanzar(Math.round((e.loaded / e.total) * 100));
    };
    xhr.onerror = () => rechazar(new ErrorApi('No hay conexión con el servidor. Revisa tu internet e inténtalo de nuevo.', 0));
    xhr.onload = () => {
      let cuerpo: { error?: string } & Partial<DocumentoCargado> = {};
      try {
        cuerpo = JSON.parse(xhr.responseText);
      } catch {
        /* sin JSON: queda el mensaje por estado */
      }
      if (xhr.status >= 200 && xhr.status < 300) resolver(cuerpo as DocumentoCargado);
      else rechazar(new ErrorApi(cuerpo.error ?? `El servidor respondió ${xhr.status}`, xhr.status));
    };
    const datos = new FormData();
    datos.append('archivo', archivo);
    xhr.send(datos);
  });
}

const ESPERAS_REINTENTO_MS = [1500, 4000];

/** Errores que suelen pasar solos: sin conexión o servidor ocupado. Un 4xx (PDF inválido, muy grande) no se reintenta. */
const esTransitorio = (e: unknown) => e instanceof ErrorApi && (e.codigo === 0 || e.codigo === 502 || e.codigo === 503 || e.codigo === 504);

/** Sube un PDF; si la red falla o el servidor está ocupado, reintenta hasta 2 veces más con espera creciente. */
export async function subirDocumento(
  usuario: string,
  tipo: string,
  archivo: File,
  alAvanzar: (porcentaje: number) => void
): Promise<DocumentoCargado> {
  for (let intento = 0; ; intento++) {
    try {
      return await subirUnaVez(usuario, tipo, archivo, alAvanzar);
    } catch (error) {
      if (!esTransitorio(error) || intento >= ESPERAS_REINTENTO_MS.length) throw error;
      alAvanzar(0);
      await new Promise((r) => setTimeout(r, ESPERAS_REINTENTO_MS[intento]));
    }
  }
}
