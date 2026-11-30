import { describe, expect, it, vi } from 'vitest';
import type { RepositorioVacantes } from '../../contratos/RepositorioVacantes';
import { ID_GRUPO_OPERADOR_CONDUCTOR } from '../../dominio/calculoKpis';
import { AlmacenContadoresNavegacion } from '../almacenContadoresNavegacion.svelte';
import { AlmacenVacantes } from '../almacenVacantes.svelte';

describe('AlmacenContadoresNavegacion', () => {
  it('deriva conteos consistentes incluyendo semilleros y bandera cargando desde almacenVacantes', async () => {
    let resolverCatalogo!: () => void;
    const espera = new Promise<void>((resolve) => {
      resolverCatalogo = resolve;
    });

    const repo: RepositorioVacantes = {
      obtenerCatalogo: vi.fn().mockImplementation(async () => {
        await espera;
        return {
          vacantes: [
            {
              id: 'VAC-IND',
              id_clave: 'VAC-IND',
              slug: 'tecnico-electricista',
              titulo: 'Técnico Electricista',
              origen: 'computrabajo',
              url_candidatos: 'https://ct/ind',
              activa_portal: true,
              excluida: false,
              procesada: true,
              total_inscritos_portal: 10,
              estado_conteo: 'ok',
              error_conteo: null,
              ultima_sincronizacion_en: '2026-11-17T10:00:00Z',
              resumen: {
                postulados: 10,
                aptos: 2,
                semilleros: 1,
                pendientes: 1,
                no_aptos: 6
              }
            }
          ],
          grupos: [
            {
              slug: ID_GRUPO_OPERADOR_CONDUCTOR,
              titulo: 'Operador / Conductor',
              ids_miembros: ['VAC-OP-1', 'CORREOHOJASDEVIDA'],
              total_vacantes: 2,
              total_inscritos_portal: 40,
              conteos_completos: true,
              resumen: {
                postulados: 40,
                personas_unicas: 36,
                aptos: 7,
                semilleros: 5,
                pendientes: 3,
                no_aptos: 25
              }
            }
          ],
          sincronizacion: { en_curso: false, ultima_en: null, error: null }
        };
      }),
      obtenerResumenGrupo: vi.fn(),
      sincronizarComputrabajo: vi.fn(),
      obtenerEstadoSincronizacion: vi.fn()
    };

    const almacenVac = new AlmacenVacantes(repo);
    const contadores = new AlmacenContadoresNavegacion(almacenVac);

    const promesa = almacenVac.asegurarCargado();
    expect(contadores.cargando).toBe(true);
    expect(contadores.conteos).toEqual({
      'validacion-logs': 0,
      semillero: 0,
      pendientes: 0,
      descartados: 0
    });

    resolverCatalogo();
    await promesa;

    expect(contadores.cargando).toBe(false);
    expect(contadores.conteos).toEqual({
      'validacion-logs': 9,
      semillero: 6,
      pendientes: 4,
      descartados: 31
    });
  });
});
