import { describe, expect, it, vi } from 'vitest';
import type {
  ControladorStream,
  MonitorAnalisisEnVivo,
  ObservadoresCambiosSse,
  ObservadoresJobSse
} from '../../contratos/MonitorAnalisisEnVivo';
import { RESUMEN_KPIS_VACIO } from '../../dominio/calculoKpis';
import {
  AlmacenCandidatosVacante,
  type ConsultorCatalogoVacantes
} from '../almacenCandidatosVacante.svelte';
import {
  AlmacenEjecucionAnalisis,
  type ActualizadorCatalogoVacantes,
  type NotificadorAnalisis
} from '../almacenEjecucionAnalisis.svelte';

function crearContextoPrueba() {
  let obsJob: ObservadoresJobSse = {};
  let obsCambios: ObservadoresCambiosSse = {};

  const monitor: MonitorAnalisisEnVivo = {
    iniciarAnalisisVacante: vi.fn().mockResolvedValue({
      creado: true,
      job: {
        id: 'job-forzado-1',
        oferta_id: 'VAC-1',
        titulo: 'Operador 1',
        estado: 'en_curso'
      }
    }),
    iniciarAnalisisGrupo: vi.fn(),
    detenerJob: vi.fn().mockResolvedValue(undefined),
    listarJobs: vi.fn().mockResolvedValue([]),
    obtenerJob: vi.fn(),
    conectarEventosJob: vi.fn((_id, _desde, obs): ControladorStream => {
      obsJob = obs;
      return { cerrar: vi.fn() };
    }),
    conectarCambiosGlobales: vi.fn((obs): ControladorStream => {
      obsCambios = obs;
      return { cerrar: vi.fn() };
    }),
    obtenerColaReanalisis: vi.fn().mockResolvedValue(['post-reanalisis-1']),
    reanalizarDescartados: vi.fn()
  };

  const catalogo: ConsultorCatalogoVacantes & ActualizadorCatalogoVacantes = {
    vacantes: [
      {
        id: 'VAC-1',
        slug: 'operador-1',
        titulo: 'Operador 1',
        esGrupo: false,
        idsMiembros: ['VAC-1'],
        totalInscritos: 10,
        totalCorreo: 0,
        conteosCompletos: true,
        excluida: false,
        procesada: true,
        errorConteo: null,
        resumen: { ...RESUMEN_KPIS_VACIO, postulados: 10 }
      }
    ],
    vacantePorId(id: string) {
      return this.vacantes.find((v) => v.id === id);
    },
    aplicarActualizacionCatalogo: vi.fn().mockResolvedValue(undefined),
    notificarEventoVacantes: vi.fn().mockResolvedValue(undefined)
  };

  const candidatos = new AlmacenCandidatosVacante(undefined, catalogo);
  vi.spyOn(candidatos, 'refrescarActual').mockResolvedValue(undefined);

  const notificador: NotificadorAnalisis = {
    exito: vi.fn(),
    info: vi.fn(),
    error: vi.fn()
  };

  const ejecucion = new AlmacenEjecucionAnalisis({
    monitor,
    candidatos,
    vacantes: catalogo,
    notificador
  });

  return {
    monitor,
    catalogo,
    candidatos,
    notificador,
    ejecucion,
    obtenerObsJob: () => obsJob,
    obtenerObsCambios: () => obsCambios
  };
}

describe('AlmacenEjecucionAnalisis', () => {
  it('unirse resetea explicitamente forzado = false y no borra resultados guardados al descubrir', async () => {
    const ctx = crearContextoPrueba();

    // 1. Inicia primero un análisis con forzar: true y lo detiene/desconecta.
    await ctx.ejecucion.iniciarEnAlcance('VAC-1', { forzar: true });
    expect(ctx.monitor.iniciarAnalisisVacante).toHaveBeenCalledTimes(1);
    ctx.ejecucion.desconectar();

    // Sembramos un candidato ya completo en memoria.
    ctx.candidatos.aplicarParcheEnVivo('candidato.completo', {
      identidad_estable: 'post:uuid-ana',
      postulacion_id: 'uuid-ana',
      oferta_id: 'VAC-1',
      indice: 1,
      nombre: 'Ana Gómez',
      cedula: '1037000111',
      url_detalle: 'https://empresa.co.computrabajo.com/ficha?oi=1&ims=ANA',
      es_apto: true
    });
    expect(ctx.candidatos.obtenerPorIdentificador('uuid-ana')?.fase).toBe('completo');

    // 2. Se une a otro job activo (sin POST); forzado debe haber vuelto a false.
    ctx.ejecucion.unirse('job-externo-2', 'VAC-1');
    expect(ctx.monitor.iniciarAnalisisVacante).toHaveBeenCalledTimes(1);

    ctx.obtenerObsJob().alEventoJob?.(
      'candidato.descubierto',
      {
        identidad_estable: 'post:uuid-ana',
        postulacion_id: 'uuid-ana',
        oferta_id: 'VAC-1',
        indice: 4,
        nombre: 'Ana Gómez',
        url_detalle: 'https://empresa.co.computrabajo.com/ficha?oi=1&ims=ANA',
        cache: false
      },
      10
    );

    const ana = ctx.candidatos.obtenerPorIdentificador('uuid-ana')!;
    expect(ana.fase).toBe('completo');
    expect(ana.indice).toBe(4);
  });

  it('aplica parches por identidadEstable sin colisionar cuando dos candidatos comparten indice y refresca en resync_requerido', async () => {
    const ctx = crearContextoPrueba();
    ctx.ejecucion.conectarCambios();
    ctx.ejecucion.unirse('job-vivo-3', 'VAC-1');

    ctx.obtenerObsJob().alEventoJob?.(
      'candidato.descubierto',
      {
        identidad_estable: 'ficha:cand-a',
        oferta_id: 'VAC-1',
        indice: 1,
        nombre: 'Persona A',
        url_detalle: 'correo:cand-a'
      },
      1
    );
    ctx.obtenerObsJob().alEventoJob?.(
      'candidato.descubierto',
      {
        identidad_estable: 'ficha:cand-b',
        oferta_id: 'VAC-1',
        indice: 1,
        nombre: 'Persona B',
        url_detalle: 'correo:cand-b'
      },
      2
    );

    expect(ctx.candidatos.candidatos).toHaveLength(2);

    ctx.obtenerObsCambios().alResyncRequerido?.();
    expect(ctx.ejecucion.versionCambios).toBe(1);
    expect(ctx.catalogo.aplicarActualizacionCatalogo).toHaveBeenCalledTimes(1);
    expect(ctx.candidatos.refrescarActual).toHaveBeenCalledTimes(1);
  });

  it('reanalizarUno revalida con datos guardados: envia solo_local true junto a solo_ficha y forzar', async () => {
    const ctx = crearContextoPrueba();
    const urlFicha = 'https://empresa.co.computrabajo.com/ficha?oi=1&ims=ANA';

    await ctx.ejecucion.reanalizarUno('VAC-1', urlFicha);

    expect(ctx.monitor.iniciarAnalisisVacante).toHaveBeenCalledWith('VAC-1', {
      limite: 0,
      forzar: true,
      solo_ficha: urlFicha,
      solo_local: true
    });
    ctx.ejecucion.desconectar();
  });

  it('un analisis de vacante completo no marca solo_local', async () => {
    const ctx = crearContextoPrueba();

    await ctx.ejecucion.iniciarEnAlcance('VAC-1', { limite: 0, forzar: true });

    const opciones = vi.mocked(ctx.monitor.iniciarAnalisisVacante).mock.calls[0][1];
    expect(opciones.solo_local).toBeUndefined();
    ctx.ejecucion.desconectar();
  });
});
