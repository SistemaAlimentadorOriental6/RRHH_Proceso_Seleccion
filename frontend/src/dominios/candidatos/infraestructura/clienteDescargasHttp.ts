import { BASE_API, ErrorApi, pedirBlob } from '../../../compartido/servicios/clienteHttp';

const descargasEnCurso = new Set<string>();

export function urlCaptura(ruta: string): string {
  return `${BASE_API}/api/captura?ruta=${encodeURIComponent(ruta)}`;
}

export function urlCapturaPsicosensometrica(postulacionId: string, version: string): string {
  return `${BASE_API}/api/postulaciones/${encodeURIComponent(postulacionId)}/psicosensometrica/captura?v=${encodeURIComponent(version)}`;
}

export function urlExportarAptos(idsVacantes: string[], incluir?: string[]): string {
  const piezas = incluir ? `&incluir=${incluir.join(',')}` : '';
  return `${BASE_API}/api/aptos/exportar?ids=${idsVacantes.map(encodeURIComponent).join(',')}${piezas}`;
}

export function urlExportarCandidato(
  idsVacantes: string[],
  urlFicha: string,
  incluir?: string[]
): string {
  const piezas = incluir ? `&incluir=${incluir.join(',')}` : '';
  return `${BASE_API}/api/candidatos/exportar?ids=${idsVacantes.map(encodeURIComponent).join(',')}&ficha=${encodeURIComponent(urlFicha)}${piezas}`;
}

export function descargarPdfConsentimiento(id: string): Promise<Blob> {
  return pedirBlob(`/api/consentimiento-informado/${encodeURIComponent(id)}/pdf`).then(
    (r) => r.blob
  );
}

function extraerNombreArchivo(disposicion: string, respaldo: string): string {
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(disposicion)?.[1];
  const simple = /filename="?([^";]+)"?/i.exec(disposicion)?.[1];
  return decodeURIComponent(utf8 ?? simple ?? respaldo);
}

export async function descargarArchivoZip(
  url: string,
  nombreRespaldo: string
): Promise<{ blob: Blob; nombreArchivo: string } | null> {
  if (descargasEnCurso.has(url)) return null;
  descargasEnCurso.add(url);
  try {
    const rutaRelativa = BASE_API && url.startsWith(BASE_API) ? url.slice(BASE_API.length) : url;
    const { blob, cabeceras } = await pedirBlob(rutaRelativa);
    const tipo = cabeceras.get('Content-Type') ?? '';
    if (!tipo.includes('zip')) {
      throw new ErrorApi('El servidor no devolvió un archivo ZIP válido.', 500);
    }
    const nombreArchivo = extraerNombreArchivo(
      cabeceras.get('Content-Disposition') ?? '',
      nombreRespaldo
    );
    return { blob, nombreArchivo };
  } finally {
    descargasEnCurso.delete(url);
  }
}
