import { describe, expect, it } from 'vitest';
import type { CandidatoApi } from '../../contratos/modelosCandidatos';
import {
  candidatoDesdeApi,
  etapasDesdeResultado,
  etiquetaEstadoAnalisis,
  filtrarYOrdenarCandidatos,
  resumenEstadoCandidato,
  veredictoDe
} from '../evaluacionEtapas';

function crearApi(parcial: Partial<CandidatoApi> = {}): CandidatoApi {
  return {
    indice: 1,
    nombre: 'Carlos Alberto Ruiz',
    cedula: '1037000111',
    url_detalle: 'https://empresa.co.computrabajo.com/ficha?oi=1&ims=2',
    es_apto: true,
    postulacion_id: 'post-1',
    slug_unico: 'post1-carlos-alberto-ruiz',
    evaluacion_idoneidad: {
      es_apto: true,
      genero: 'Hombre',
      cumple_genero: true,
      cumple_eps: true,
      detalle_eps: 'EPS Sura activa',
      cumple_runt: true,
      detalle_runt: 'C2 vigente',
      cumple_simit: true,
      detalle_simit: 'Sin multas',
      motivos_descarte: null,
      clasificacion: 'reclutado_p1',
      regla_version: 3
    },
    ...parcial
  };
}

describe('evaluacionEtapas', () => {
  it('clasifica correctamente veredictos apto, semillero, pendiente y no_apto', () => {
    const apto = candidatoDesdeApi(crearApi());
    const semillero = candidatoDesdeApi(
      crearApi({
        postulacion_id: 'post-2',
        es_apto: false,
        evaluacion_idoneidad: {
          ...crearApi().evaluacion_idoneidad!,
          es_apto: false,
          cumple_simit: false,
          detalle_simit: 'Acuerdo $1.500.000',
          clasificacion: 'semillero',
          semillero: ['simit']
        }
      })
    );
    const pendiente = candidatoDesdeApi(
      crearApi({
        postulacion_id: 'post-3',
        es_apto: false,
        evaluacion_idoneidad: {
          ...crearApi().evaluacion_idoneidad!,
          es_apto: false,
          verificacion_pendiente: true,
          clasificacion: 'descartado'
        }
      })
    );

    expect(veredictoDe(apto)).toBe('apto');
    expect(veredictoDe(semillero)).toBe('semillero');
    expect(veredictoDe(pendiente)).toBe('pendiente');
    expect(etiquetaEstadoAnalisis('en_curso')).toBe('Analizando en vivo');
  });

  it('conserva tiempos observados en vivo al reconstruir etapas desde resultado final', () => {
    const etapas = etapasDesdeResultado(
      crearApi({
        capturas: { adres: 'capturas/adres.png' },
        evaluacion_ia: {
          score_total: 88,
          score_experiencia: 28,
          score_conduccion_normativo: 26,
          score_estabilidad: 18,
          score_afinidad: 16,
          dictamen: 'Excelente perfil'
        }
      }),
      {
        adres: { estado: 'ok', detalle: 'ADRES vivo', ms: 420, reintentos: 1 }
      }
    );

    expect(etapas.adres?.ms).toBe(420);
    expect(etapas.adres?.reintentos).toBe(1);
    expect(etapas.ia?.estado).toBe('ok');
    expect(etapas.runt?.estado).toBe('ok');
  });

  it('ordena por último análisis tanto en vivo como guardado y deja al final a quien no tiene fecha', () => {
    const historico = candidatoDesdeApi(crearApi({ analizado_en: '2026-12-01T10:00:00Z' }));
    const enVivo = candidatoDesdeApi(crearApi({}));
    enVivo.terminadoEn = Date.parse('2026-12-01T11:00:00Z');
    const sinFecha = candidatoDesdeApi(crearApi({}));
    expect(filtrarYOrdenarCandidatos([sinFecha, historico, enVivo], { orden: 'ultimo_analisis' }))
      .toEqual([enVivo, historico, sinFecha]);
  });

  it('filtra por busqueda y ordena por score de IA (mayor_score / menor_score)', () => {
    const c1 = candidatoDesdeApi(
      crearApi({
        postulacion_id: 'p1',
        nombre: 'Andrés Baja',
        evaluacion_ia: {
          score_total: 62,
          score_experiencia: 15,
          score_conduccion_normativo: 20,
          score_estabilidad: 15,
          score_afinidad: 12,
          dictamen: 'Medio'
        }
      })
    );
    const c2 = candidatoDesdeApi(
      crearApi({
        postulacion_id: 'p2',
        nombre: 'Bernardo Alta',
        evaluacion_ia: {
          score_total: 94,
          score_experiencia: 29,
          score_conduccion_normativo: 28,
          score_estabilidad: 19,
          score_afinidad: 18,
          dictamen: 'Alto'
        }
      })
    );

    const mayor = filtrarYOrdenarCandidatos([c1, c2], { orden: 'mayor_score' });
    expect(mayor.map((c) => c.postulacionId)).toEqual(['p2', 'p1']);

    const buscado = filtrarYOrdenarCandidatos([c1, c2], { busqueda: 'baja' });
    expect(buscado.map((c) => c.postulacionId)).toEqual(['p1']);
    expect(resumenEstadoCandidato(c1).tipo).toBe('apto');
  });
});
