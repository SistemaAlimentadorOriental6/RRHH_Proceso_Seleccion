import { describe, expect, it, vi } from 'vitest';
import { ErrorApi } from '../../../../compartido/servicios/clienteHttp';
import {
  descargarArchivoZip,
  descargarPdfConsentimiento,
  urlCaptura,
  urlCapturaPsicosensometrica,
  urlExportarAptos,
  urlExportarCandidato
} from '../clienteDescargasHttp';

describe('clienteDescargasHttp', () => {
  it('construye URLs de capturas y exportacion codificadas', () => {
    expect(urlCaptura('a/b c.png')).toBe('/api/captura?ruta=a%2Fb%20c.png');
    expect(urlCapturaPsicosensometrica('p1', '2')).toBe('/api/postulaciones/p1/psicosensometrica/captura?v=2');
    expect(urlExportarAptos(['V1', 'V2'], ['datos', 'hoja'])).toBe('/api/aptos/exportar?ids=V1,V2&incluir=datos,hoja');
    expect(urlExportarCandidato(['V1'], 'https://ct/1?x=1')).toBe('/api/candidatos/exportar?ids=V1&ficha=https%3A%2F%2Fct%2F1%3Fx%3D1');
  });

  it('descarga ZIP con credentials include y extrae nombre desde Content-Disposition', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(new Blob(['zipdata']), {
        status: 200,
        headers: {
          'Content-Type': 'application/zip',
          'Content-Disposition': "attachment; filename*=UTF-8''aptos%20final.zip"
        }
      })
    );
    vi.stubGlobal('fetch', fetchMock);

    const res = await descargarArchivoZip('/api/aptos/exportar?ids=V1', 'respaldo.zip');
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/aptos/exportar?ids=V1',
      expect.objectContaining({ credentials: 'include' })
    );
    expect(res?.nombreArchivo).toBe('aptos final.zip');
  });

  it('rechaza respuestas no zip lanzando ErrorApi y descarga PDF de consentimiento', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response('html', { status: 200, headers: { 'Content-Type': 'text/html' } })
        )
        .mockResolvedValueOnce(
          new Response(new Blob(['pdf']), { status: 200, headers: { 'Content-Type': 'application/pdf' } })
        )
    );

    await expect(descargarArchivoZip('/api/aptos/exportar?ids=V2', 'respaldo.zip')).rejects.toBeInstanceOf(
      ErrorApi
    );
    const pdf = await descargarPdfConsentimiento('c1');
    expect(pdf.size).toBeGreaterThan(0);
  });
});
