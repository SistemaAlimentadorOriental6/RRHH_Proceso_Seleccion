import { describe, expect, it } from 'vitest';
import type { CatalogoVacantesRespuesta } from '../../contratos/modelosCandidatos';
import {
  ID_GRUPO_OPERADOR_CONDUCTOR,
  adaptarCatalogoParaVista,
  calcularKpisNavegacion,
  resumenTarjetasVacante
} from '../calculoKpis';

function crearCatalogoBase(): CatalogoVacantesRespuesta {
  return {
    vacantes: [
      {
        id: 'VAC-OP-1',
        id_clave: 'VAC-OP-1',
        slug: 'operador-buses-alimentadores',
        titulo: 'Operador(a) de buses alimentadores',
        origen: 'computrabajo',
        url_candidatos: 'https://ct/1',
        activa_portal: true,
        excluida: false,
        procesada: true,
        total_inscritos_portal: 30,
        estado_conteo: 'ok',
        error_conteo: null,
        ultima_sincronizacion_en: '2026-11-17T10:00:00Z',
        resumen: {
          postulados: 30,
          personas_unicas: 30,
          aptos: 5,
          semilleros: 4,
          pendientes: 2,
          no_aptos: 19
        }
      },
      {
        id: 'CORREOHOJASDEVIDA',
        id_clave: 'CORREOHOJASDEVIDA',
        slug: 'hojas-de-vida-correo',
        titulo: 'Hojas de vida por correo',
        origen: 'correo',
        url_candidatos: '',
        activa_portal: true,
        excluida: false,
        procesada: true,
        total_inscritos_portal: null, // Un miembro sin conteo NO debe anular todo el grupo
        estado_conteo: 'pendiente',
        error_conteo: null,
        ultima_sincronizacion_en: null,
        resumen: {
          postulados: 8,
          personas_unicas: 8,
          aptos: 1,
          semilleros: 2,
          pendientes: 1,
          no_aptos: 4
        }
      },
      {
        id: 'VAC-OTRA',
        id_clave: 'VAC-OTRA',
        slug: 'auxiliar-mantenimiento',
        titulo: 'Auxiliar de mantenimiento',
        origen: 'computrabajo',
        url_candidatos: 'https://ct/2',
        activa_portal: true,
        excluida: false,
        procesada: true,
        total_inscritos_portal: 12,
        estado_conteo: 'ok',
        error_conteo: null,
        ultima_sincronizacion_en: '2026-11-17T10:00:00Z',
        resumen: {
          postulados: 12,
          personas_unicas: 12,
          aptos: 2,
          semilleros: 1,
          pendientes: 1,
          no_aptos: 8
        }
      }
    ],
    grupos: [
      {
        slug: ID_GRUPO_OPERADOR_CONDUCTOR,
        titulo: 'Operador / Conductor',
        ids_miembros: ['VAC-OP-1', 'CORREOHOJASDEVIDA'],
        total_vacantes: 2,
        total_inscritos_portal: 30,
        conteos_completos: false,
        resumen: {
          postulados: 38,
          personas_unicas: 34,
          aptos: 6,
          reclutados_p1: 6,
          semilleros: 6,
          pendientes: 3,
          en_pausa: 1,
          no_aptos: 23
        }
      }
    ],
    sincronizacion: {
      en_curso: false,
      ultima_en: '2026-11-17T10:00:00Z',
      error: null
    }
  };
}

describe('calculoKpis', () => {
  it('conserva semilleros y no anula totalInscritos del grupo cuando un miembro tiene null', () => {
    const { elementos, totalesGlobales } = adaptarCatalogoParaVista(crearCatalogoBase());

    expect(elementos).toHaveLength(2);
    const grupo = elementos.find((e) => e.id === ID_GRUPO_OPERADOR_CONDUCTOR)!;
    expect(grupo.esGrupo).toBe(true);
    expect(grupo.totalInscritos).toBe(30);
    expect(grupo.conteosCompletos).toBe(false);
    expect(grupo.resumen.semilleros).toBe(6);
    expect(grupo.resumen.aptos).toBe(6);
    expect(grupo.resumen.personas_unicas).toBe(34);

    expect(totalesGlobales.vacantes).toBe(2);
    expect(totalesGlobales.personasTotal).toBe(42);
    expect(totalesGlobales.conteoParcial).toBe(true);
  });

  it('suma contadores de barra lateral incluyendo semilleros sin depender de listas parciales', () => {
    const { elementos } = adaptarCatalogoParaVista(crearCatalogoBase());
    const contadores = calcularKpisNavegacion(elementos);

    expect(contadores).toEqual({
      'validacion-logs': 8,
      semillero: 7,
      pendientes: 4,
      descartados: 31
    });
  });

  it('usa resumen autoritativo en tarjetas de vacante y no cae a cero si no hay analisis activo', () => {
    const { elementos } = adaptarCatalogoParaVista(crearCatalogoBase());
    const grupo = elementos[0];

    expect(resumenTarjetasVacante(grupo, null, false)).toEqual({
      postulados: 38,
      aceptados: 6,
      semilleros: 6,
      rechazados: 23,
      pendientes: 3
    });
  });
});
