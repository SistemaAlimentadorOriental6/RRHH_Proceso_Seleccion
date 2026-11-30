import { describe, expect, it, vi } from 'vitest';
import { ErrorApi } from '../../../../compartido/servicios/clienteHttp';
import type { CitacionApi, EstadoSolicitudApi } from '../../contratos/modelosCandidatos';
import type { RepositorioCandidatos } from '../../contratos/RepositorioCandidatos';
import { ServicioFlujoEnVivo } from '../servicioFlujoEnVivo.svelte';

function crearRepoFlujo(parcial: Partial<RepositorioCandidatos> = {}): RepositorioCandidatos {
  return {
    listarPorGrupo: vi.fn(),
    listarPorVacante: vi.fn(),
    obtenerPorIdentificador: vi.fn(),
    obtenerEstadoSolicitud: vi.fn(),
    obtenerCitacion: vi.fn(),
    citarPostulacion: vi.fn(),
    obtenerConversacion: vi.fn(),
    obtenerContactoPrueba: vi.fn(),
    solicitarDatosPrueba: vi.fn(),
    consultarSolicitudPublica: vi.fn(),
    enviarSolicitudPublica: vi.fn(),
    ...parcial
  };
}

describe('ServicioFlujoEnVivo', () => {
  it('limpia inmediatamente contactoDetectado y citacionDetectada al cambiar postulacionId e ignora respuestas obsoletas', async () => {
    let resolverCitaLentaA!: (c: CitacionApi) => void;
    const citaLentaA = new Promise<CitacionApi>((resolve) => {
      resolverCitaLentaA = resolve;
    });

    const repo = crearRepoFlujo({
      obtenerEstadoSolicitud: vi
        .fn()
        .mockResolvedValueOnce({
          existe: true,
          correo: 'ana@correo.com',
          telefono: '3001112233',
          envio_correo: 'enviada',
          envio_whatsapp: 'enviada',
          completada: true,
          cedula: '1037000111',
          edad: 30
        } satisfies EstadoSolicitudApi),
      obtenerCitacion: vi
        .fn()
        .mockResolvedValueOnce({
          id: 'cita-ana',
          estado: 'invitada',
          fechaTexto: 'Lunes 18 Nov',
          horaTexto: '08:00 AM'
        } satisfies CitacionApi)
        .mockReturnValueOnce(citaLentaA)
        .mockRejectedValueOnce(new ErrorApi('Sin citación', 404))
    });

    const flujo = new ServicioFlujoEnVivo(repo);

    // 1. Carga candidato A con contacto y citación lista.
    await flujo.cargarParaCandidato('post-ana', { consultarSolicitud: true });
    expect(flujo.contactoDetectado).toMatchObject({
      estado: 'listo',
      correo: 'ana@correo.com'
    });
    expect(flujo.citacionLista?.id).toBe('cita-ana');

    // 2. Cambia a candidato B (lento, sin solicitud de datos): el estado de Ana se limpia de inmediato.
    const promesaB = flujo.cargarParaCandidato('post-beto', {
      consultarSolicitud: false
    });
    expect(flujo.postulacionActivaId).toBe('post-beto');
    expect(flujo.contactoDetectado).toBeUndefined();
    expect(flujo.citacionDetectada).toEqual({ estado: 'cargando' });
    expect(flujo.citacionLista).toBeNull();

    // 3. Antes de que termine B, cambia a candidato C (404 sin citación).
    await flujo.cargarParaCandidato('post-carlos', {
      consultarSolicitud: false
    });
    expect(flujo.citacionDetectada).toEqual({ estado: 'sin_citacion' });

    // 4. La respuesta tardía de B llega después y es descartada por el token.
    resolverCitaLentaA({
      id: 'cita-beto-tardia',
      estado: 'confirmada',
      fechaTexto: 'Martes 19 Nov',
      horaTexto: '09:00 AM'
    });
    await promesaB;

    expect(flujo.postulacionActivaId).toBe('post-carlos');
    expect(flujo.citacionDetectada).toEqual({ estado: 'sin_citacion' });
  });
});
