import { describe, expect, it, vi } from 'vitest';
import { EVENTO_SESION_EXPIRADA } from '../../../dominios/autenticacion/servicios/servicioAutenticacion';
import { ErrorApi, pedirBlob, pedirJson, pedirPublico } from '../clienteHttp';

describe('clienteHttp', () => {
  it('emite evento de sesion expirada en 401 fuera de /api/auth/', async () => {
    const receptor = vi.fn();
    window.addEventListener(EVENTO_SESION_EXPIRADA, receptor);

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: { codigo: 'NO_AUTENTICADO', mensaje: 'Venció' } }), {
          status: 401,
          headers: { 'Content-Type': 'application/json' }
        })
      )
    );

    await expect(pedirJson('/api/v2/vacantes')).rejects.toBeInstanceOf(ErrorApi);
    expect(receptor).toHaveBeenCalledTimes(1);

    window.removeEventListener(EVENTO_SESION_EXPIRADA, receptor);
  });

  it('no emite sesion expirada cuando falla /api/auth/yo con 401', async () => {
    const receptor = vi.fn();
    window.addEventListener(EVENTO_SESION_EXPIRADA, receptor);

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: 'Sin sesión' }), { status: 401 }))
    );

    await expect(pedirJson('/api/auth/yo')).rejects.toMatchObject({ codigo: 401 });
    expect(receptor).not.toHaveBeenCalled();

    window.removeEventListener(EVENTO_SESION_EXPIRADA, receptor);
  });

  it('soporta errores publicos sin lanzar en pedirPublico y descarga blobs con credenciales', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ estado: 'vencida', error: 'Enlace vencido' }), { status: 410 })
        )
        .mockResolvedValueOnce(
          new Response(new Blob(['pdf-bin']), {
            status: 200,
            headers: { 'Content-Type': 'application/pdf' }
          })
        )
    );

    const pub = await pedirPublico<{ estado: string }>('/api/validar-datos/tok1');
    expect(pub.codigo).toBe(410);
    expect(pub.cuerpo.estado).toBe('vencida');

    const { blob } = await pedirBlob('/api/consentimiento-informado/1/pdf');
    expect(blob.size).toBeGreaterThan(0);
  });
});
