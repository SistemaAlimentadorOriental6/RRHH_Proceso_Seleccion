import { describe, expect, it, vi } from 'vitest';
import { ErrorApi } from '../../../../compartido/servicios/clienteHttp';
import { ClienteVacantesHttp } from '../clienteVacantesHttp';

describe('ClienteVacantesHttp', () => {
  it('consulta GET /api/v2/vacantes con ETag y maneja 304 sin cambios', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            vacantes: [],
            grupos: [
              {
                slug: 'grupo-operador-conductor',
                titulo: 'Operador / Conductor',
                ids_miembros: ['V1', 'CORREOHOJASDEVIDA'],
                total_vacantes: 2,
                total_inscritos_portal: 15,
                conteos_completos: true,
                resumen: { postulados: 15, aptos: 4, semilleros: 2, pendientes: 1, no_aptos: 8 }
              }
            ],
            sincronizacion: { en_curso: false, ultima_en: null, error: null }
          }),
          { status: 200, headers: { 'Content-Type': 'application/json', ETag: '"v1"' } }
        )
      )
      .mockResolvedValueOnce(new Response(null, { status: 304, headers: { ETag: '"v1"' } }));

    vi.stubGlobal('fetch', fetchMock);
    const cliente = new ClienteVacantesHttp();

    const primero = await cliente.obtenerCatalogo();
    expect(primero.sinCambios).toBe(false);
    expect(primero.etag).toBe('"v1"');
    expect(primero.grupos).toHaveLength(1);
    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      '/api/v2/vacantes',
      expect.objectContaining({ credentials: 'include', cache: 'no-store' })
    );

    const segundo = await cliente.obtenerCatalogo({ etag: '"v1"' });
    expect(segundo.sinCambios).toBe(true);
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      '/api/v2/vacantes',
      expect.objectContaining({ headers: { 'If-None-Match': '"v1"' } })
    );
  });

  it('propaga errores estructurados v2 sin silenciarlos', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            error: { codigo: 'BASE_DATOS_NO_DISPONIBLE', mensaje: 'MySQL no responde' }
          }),
          { status: 503, headers: { 'Content-Type': 'application/json' } }
        )
      )
    );

    const cliente = new ClienteVacantesHttp();
    await expect(cliente.obtenerCatalogo()).rejects.toMatchObject({
      name: 'ErrorApi',
      codigo: 503,
      codigoNegocio: 'BASE_DATOS_NO_DISPONIBLE',
      message: 'MySQL no responde'
    } satisfies Partial<ErrorApi>);
  });

  it('dispara sincronizacion explicita via POST /api/v2/computrabajo/sincronizar', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ en_curso: true, ultima_en: null, error: null }), {
        status: 202,
        headers: { 'Content-Type': 'application/json' }
      })
    );
    vi.stubGlobal('fetch', fetchMock);

    const cliente = new ClienteVacantesHttp();
    const estado = await cliente.sincronizarComputrabajo(true);
    expect(estado.en_curso).toBe(true);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v2/computrabajo/sincronizar',
      expect.objectContaining({ method: 'POST', body: JSON.stringify({ contar: true }) })
    );
  });
});
