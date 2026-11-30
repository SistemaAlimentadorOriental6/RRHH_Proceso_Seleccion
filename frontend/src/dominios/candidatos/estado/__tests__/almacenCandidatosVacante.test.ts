import { describe, expect, it, vi } from 'vitest';
import { ErrorApi } from '../../../../compartido/servicios/clienteHttp';
import type {
  CandidatoApi,
  PaginaCandidatosRespuesta
} from '../../contratos/modelosCandidatos';
import type { RepositorioCandidatos } from '../../contratos/RepositorioCandidatos';
import { RESUMEN_KPIS_VACIO } from '../../dominio/calculoKpis';
import {
  AlmacenCandidatosVacante,
  type ConsultorCatalogoVacantes
} from '../almacenCandidatosVacante.svelte';

function crearCandidatoApi(parcial: Partial<CandidatoApi> = {}): CandidatoApi {
  return {
    identidad_estable: 'post:uuid-1',
    postulacion_id: 'uuid-1',
    slug_unico: 'uuid1-juan-perez',
    oferta_id: 'VAC-1',
    oferta_titulo: 'Operador 1',
    origen: 'computrabajo',
    indice: 1,
    nombre: 'Juan Pérez',
    cedula: '1037000111',
    url_detalle: 'https://empresa.co.computrabajo.com/ficha?oi=1&ims=A',
    es_apto: true,
    ...parcial
  };
}

function crearPagina(items: CandidatoApi[]): PaginaCandidatosRespuesta {
  return {
    alcance: { tipo: 'vacante', id: 'VAC-1', titulo: 'Operador 1' },
    paginacion: {
      total: items.length,
      limite: 50,
      offset: 0,
      hay_mas: false
    },
    kpis: { ...RESUMEN_KPIS_VACIO, postulados: items.length, aptos: items.length },
    items,
    etag: '"e1"',
    sinCambios: false
  };
}

function crearRepoBase(parcial: Partial<RepositorioCandidatos> = {}): RepositorioCandidatos {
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

const catalogoFalso: ConsultorCatalogoVacantes = {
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
    },
    {
      id: 'VAC-2',
      slug: 'operador-2',
      titulo: 'Operador 2',
      esGrupo: false,
      idsMiembros: ['VAC-2'],
      totalInscritos: 5,
      totalCorreo: 0,
      conteosCompletos: true,
      excluida: false,
      procesada: true,
      errorConteo: null,
      resumen: { ...RESUMEN_KPIS_VACIO, postulados: 5 }
    }
  ],
  vacantePorId(id: string) {
    return this.vacantes.find((v) => v.id === id);
  }
};

describe('AlmacenCandidatosVacante', () => {
  it('fusiona guardados cuando analisisActivo === true conservando candidatos en fase analizando sin pisar por indice', async () => {
    const repo = crearRepoBase({
      listarPorVacante: vi.fn().mockResolvedValue(
        crearPagina([
          crearCandidatoApi({
            identidad_estable: 'post:uuid-guardado',
            postulacion_id: 'uuid-guardado',
            indice: 1,
            nombre: 'Ana Guardada',
            url_detalle: 'https://empresa.co.computrabajo.com/ficha?oi=1&ims=GUARDADA'
          }),
          crearCandidatoApi({
            identidad_estable: 'post:uuid-activo',
            postulacion_id: 'uuid-activo',
            indice: 2,
            nombre: 'Luis En Vivo',
            url_detalle: 'https://empresa.co.computrabajo.com/ficha?oi=1&ims=VIVO'
          })
        ])
      )
    });

    const almacen = new AlmacenCandidatosVacante(repo, catalogoFalso);

    // Llega primero evento en vivo para Luis (mismo índice 1 que Ana tenía guardada) en fase 'analizando'.
    almacen.aplicarParcheEnVivo('candidato.etapa', {
      identidad_estable: 'ficha:/ficha?oi=1&ims=vivo',
      oferta_id: 'VAC-1',
      indice: 1,
      nombre: 'Luis En Vivo',
      url_detalle: 'https://empresa.co.computrabajo.com/ficha?oi=1&ims=VIVO',
      etapa: 'runt',
      estado: 'iniciada',
      detalle: 'Consultando RUNT'
    });

    await almacen.cargarLista('VAC-1', { analisisActivo: true });

    expect(almacen.candidatos).toHaveLength(2);
    const luis = almacen.obtenerPorIdentificador('uuid-activo')!;
    const ana = almacen.obtenerPorIdentificador('uuid-guardado')!;
    expect(luis.fase).toBe('analizando');
    expect(luis.etapas.runt?.estado).toBe('ejecutando');
    expect(ana.fase).toBe('completo');
  });

  it('nunca oculta errorCarga aunque existan resultados parciales en carga transversal o paginacion', async () => {
    const repo = crearRepoBase({
      listarTransversal: vi
        .fn()
        .mockRejectedValue(new ErrorApi('Ruta no disponible', 404)),
      listarPorVacante: vi
        .fn()
        .mockImplementation(async (idVacante: string) => {
          if (idVacante === 'VAC-1') {
            return crearPagina([
              crearCandidatoApi({
                identidad_estable: 'post:desc-1',
                postulacion_id: 'desc-1',
                es_apto: false
              })
            ]);
          }
          throw new Error('Timeout leyendo MySQL en VAC-2');
        })
    });

    const almacen = new AlmacenCandidatosVacante(repo, catalogoFalso);
    await almacen.cargarTransversalPorEstado('descartados');

    expect(almacen.candidatos).toHaveLength(1);
    expect(almacen.candidatos[0].postulacionId).toBe('desc-1');
    expect(almacen.errorCarga).toContain('Timeout leyendo MySQL en VAC-2');
  });

  it('carga detalle directo por postulacion_id sin depender de cargar primero toda la vacante', async () => {
    const repo = crearRepoBase({
      obtenerPorIdentificador: vi.fn().mockResolvedValue(
        crearCandidatoApi({
          identidad_estable: 'post:uuid-directo',
          postulacion_id: 'uuid-directo',
          slug_unico: 'uuiddir-mario-lopez',
          nombre: 'Mario López',
          ruta_cv_original: 'archivos/cv-mario.pdf'
        })
      )
    });

    const almacen = new AlmacenCandidatosVacante(repo, catalogoFalso);
    const detalle = await almacen.cargarDetalle(
      'grupo-operador-conductor',
      'uuid-directo',
      { incluirCv: true }
    );

    expect(almacen.estadoCargaDetalle).toBe('listo');
    expect(almacen.errorDetalle).toBeNull();
    expect(detalle?.postulacionId).toBe('uuid-directo');
    expect(almacen.candidatoDetalle?.nombre).toBe('Mario López');
    expect(almacen.obtenerPorIdentificador('uuiddir-mario-lopez')?.postulacionId).toBe(
      'uuid-directo'
    );
  });
});
