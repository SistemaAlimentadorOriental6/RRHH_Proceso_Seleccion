import { describe, expect, it, vi } from 'vitest';
import { ClienteCandidatosHttp } from '../clienteCandidatosHttp';

describe('ClienteCandidatosHttp', () => {
  it('consulta candidatos de grupo paginados y filtrados en /api/v2/grupos/{slug}/candidatos', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          alcance: { tipo: 'grupo', id: 'grupo-operador-conductor', titulo: 'Operador / Conductor' },
          paginacion: { total: 42, limite: 50, offset: 0, hay_mas: false },
          kpis: { postulados: 42, aptos: 6, semilleros: 5, pendientes: 3, no_aptos: 28 },
          items: [
            {
              identidad_estable: 'post:uuid-1',
              postulacion_id: 'uuid-1',
              slug_unico: 'uuid1-carlos',
              indice: 1,
              nombre: 'Carlos',
              cedula: '1037000111',
              url_detalle: 'https://ct/1',
              es_apto: true
            }
          ]
        }),
        { status: 200, headers: { 'Content-Type': 'application/json', ETag: '"g1"' } }
      )
    );
    vi.stubGlobal('fetch', fetchMock);

    const cliente = new ClienteCandidatosHttp();
    const resp = await cliente.listarPorGrupo('grupo-operador-conductor', {
      filtro: 'reclutamiento',
      deduplicar_persona: true,
      orden: 'mayor_score',
      busqueda: 'carlos',
      limite: 50,
      offset: 0
    });

    const [url] = fetchMock.mock.calls[0] as [string];
    expect(url).toContain('/api/v2/grupos/grupo-operador-conductor/candidatos?');
    expect(url).toContain('filtro=reclutamiento');
    expect(url).toContain('deduplicar_persona=1');
    expect(url).toContain('orden=mayor_score');
    expect(url).toContain('busqueda=carlos');
    expect(resp.paginacion.total).toBe(42);
    expect(resp.items[0].postulacion_id).toBe('uuid-1');
  });

  it('carga detalle directo desde /api/v2/postulaciones/{id}', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          identidad_estable: 'post:uuid-77',
          postulacion_id: 'uuid-77',
          indice: 2,
          nombre: 'Mario',
          cedula: '71222333',
          url_detalle: 'correo:77',
          es_apto: true
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } }
      )
    );
    vi.stubGlobal('fetch', fetchMock);

    const cliente = new ClienteCandidatosHttp();
    const candidato = await cliente.obtenerPorIdentificador('uuid-77', true);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v2/postulaciones/uuid-77?incluir_cv=1',
      expect.objectContaining({ credentials: 'include', cache: 'no-store' })
    );
    expect(candidato.postulacion_id).toBe('uuid-77');
  });
});
