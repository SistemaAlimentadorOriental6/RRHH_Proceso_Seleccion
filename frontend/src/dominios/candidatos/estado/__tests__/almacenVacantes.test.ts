import { describe, expect, it, vi } from 'vitest';
import type { CatalogoVacantesRespuesta } from '../../contratos/modelosCandidatos';
import type { RepositorioVacantes } from '../../contratos/RepositorioVacantes';
import { ID_GRUPO_OPERADOR_CONDUCTOR } from '../../dominio/calculoKpis';
import { AlmacenVacantes } from '../almacenVacantes.svelte';

function crearCatalogo(incluirTerceraEnGrupo = false): CatalogoVacantesRespuesta {
  const vacantes = [
    {
      id: 'VAC-OP-1',
      id_clave: 'VAC-OP-1',
      slug: 'operador-buses-1',
      titulo: 'Operador de buses 1',
      origen: 'computrabajo' as const,
      url_candidatos: 'https://ct/1',
      activa_portal: true,
      excluida: false,
      procesada: true,
      total_inscritos_portal: 20,
      estado_conteo: 'ok',
      error_conteo: null,
      ultima_sincronizacion_en: '2026-11-17T10:00:00Z',
      resumen: {
        postulados: 20,
        aptos: 4,
        semilleros: 3,
        pendientes: 1,
        no_aptos: 12
      }
    },
    {
      id: 'CORREOHOJASDEVIDA',
      id_clave: 'CORREOHOJASDEVIDA',
      slug: 'correo-hojas',
      titulo: 'Hojas de vida por correo',
      origen: 'correo' as const,
      url_candidatos: '',
      activa_portal: true,
      excluida: false,
      procesada: true,
      total_inscritos_portal: null,
      estado_conteo: 'pendiente',
      error_conteo: null,
      ultima_sincronizacion_en: null,
      resumen: {
        postulados: 5,
        aptos: 1,
        semilleros: 2,
        pendientes: 0,
        no_aptos: 2
      }
    }
  ];

  const idsMiembros = ['VAC-OP-1', 'CORREOHOJASDEVIDA'];
  if (incluirTerceraEnGrupo) {
    vacantes.push({
      id: 'VAC-OP-2',
      id_clave: 'VAC-OP-2',
      slug: 'conductor-padron-2',
      titulo: 'Conductor padrón 2',
      origen: 'computrabajo',
      url_candidatos: 'https://ct/2',
      activa_portal: true,
      excluida: false,
      procesada: true,
      total_inscritos_portal: 15,
      estado_conteo: 'ok',
      error_conteo: null,
      ultima_sincronizacion_en: '2026-11-17T10:05:00Z',
      resumen: {
        postulados: 15,
        aptos: 3,
        semilleros: 1,
        pendientes: 1,
        no_aptos: 10
      }
    });
    idsMiembros.push('VAC-OP-2');
  }

  return {
    vacantes,
    grupos: [
      {
        slug: ID_GRUPO_OPERADOR_CONDUCTOR,
        titulo: 'Operador / Conductor',
        ids_miembros: idsMiembros,
        total_vacantes: idsMiembros.length,
        total_inscritos_portal: incluirTerceraEnGrupo ? 35 : 20,
        conteos_completos: false,
        resumen: {
          postulados: incluirTerceraEnGrupo ? 40 : 25,
          personas_unicas: incluirTerceraEnGrupo ? 36 : 23,
          aptos: incluirTerceraEnGrupo ? 8 : 5,
          semilleros: incluirTerceraEnGrupo ? 6 : 5,
          pendientes: incluirTerceraEnGrupo ? 2 : 1,
          no_aptos: incluirTerceraEnGrupo ? 24 : 14
        }
      }
    ],
    sincronizacion: {
      en_curso: false,
      ultima_en: '2026-11-17T10:05:00Z',
      error: null
    },
    etag: incluirTerceraEnGrupo ? '"v2"' : '"v1"',
    sinCambios: false
  };
}

describe('AlmacenVacantes', () => {
  it('se recupera tras un fallo inicial en asegurarCargado sin quedar bloqueado', async () => {
    const obtenerCatalogo = vi
      .fn()
      .mockRejectedValueOnce(new Error('MySQL no disponible'))
      .mockResolvedValueOnce(crearCatalogo(false));

    const repo: RepositorioVacantes = {
      obtenerCatalogo,
      obtenerResumenGrupo: vi.fn(),
      sincronizarComputrabajo: vi.fn(),
      obtenerEstadoSincronizacion: vi.fn()
    };

    const almacen = new AlmacenVacantes(repo);
    await almacen.asegurarCargado();

    expect(almacen.estadoCarga).toBe('error');
    expect(almacen.error).toBe('MySQL no disponible');
    expect(almacen.vacantes).toHaveLength(0);

    // El segundo asegurarCargado reintenta porque promesaEnVuelo quedó limpia en finally.
    await almacen.asegurarCargado();
    expect(almacen.estadoCarga).toBe('listo');
    expect(almacen.error).toBeNull();
    expect(almacen.vacantes).toHaveLength(1);
    expect(obtenerCatalogo).toHaveBeenCalledTimes(2);
  });

  it('actualiza dinamicamente los miembros de grupo-operador-conductor sin closure congelado y conserva conteoParcial', async () => {
    const obtenerCatalogo = vi
      .fn()
      .mockResolvedValueOnce(crearCatalogo(false))
      .mockResolvedValueOnce(crearCatalogo(true));

    const repo: RepositorioVacantes = {
      obtenerCatalogo,
      obtenerResumenGrupo: vi.fn(),
      sincronizarComputrabajo: vi.fn(),
      obtenerEstadoSincronizacion: vi.fn()
    };

    const almacen = new AlmacenVacantes(repo);
    await almacen.asegurarCargado();

    expect(
      almacen.miembrosDe(ID_GRUPO_OPERADOR_CONDUCTOR).map((m) => m.id)
    ).toEqual(['VAC-OP-1', 'CORREOHOJASDEVIDA']);
    expect(almacen.totalesGlobales.conteoParcial).toBe(true);
    expect(almacen.vacantePorId('VAC-OP-1')?.resumen.semilleros).toBe(5);

    await almacen.aplicarActualizacionCatalogo();

    expect(
      almacen.miembrosDe(ID_GRUPO_OPERADOR_CONDUCTOR).map((m) => m.id)
    ).toEqual(['VAC-OP-1', 'CORREOHOJASDEVIDA', 'VAC-OP-2']);
    expect(almacen.vacantePorId('VAC-OP-2')?.id).toBe(
      ID_GRUPO_OPERADOR_CONDUCTOR
    );
    expect(almacen.vacantePorId(ID_GRUPO_OPERADOR_CONDUCTOR)?.resumen.semilleros).toBe(6);
  });

  function crearRepo(catalogo: CatalogoVacantesRespuesta) {
    return {
      obtenerCatalogo: vi.fn().mockResolvedValue(catalogo),
      obtenerResumenGrupo: vi.fn(),
      sincronizarComputrabajo: vi
        .fn()
        .mockResolvedValue({ en_curso: true, ultima_en: null, error: null }),
      obtenerEstadoSincronizacion: vi.fn()
    } satisfies RepositorioVacantes;
  }

  const SINCRONIZACION_PROGRAMADA = {
    en_curso: false,
    ultima_en: '2026-11-26T13:02:00Z',
    error: null,
    modo: 'programado',
    en_ventana: true,
    ventana_actual: '12:00',
    proxima_ventana_en: '2026-11-26T22:00:00Z',
    horarios: ['08:00', '12:00', '17:00'],
    dias_habiles: ['lunes', 'martes', 'miercoles', 'jueves', 'viernes'],
    zona_horaria: 'America/Bogota',
    permite_manual: false
  };

  it('recargar(false) solo relee el catalogo desde la BD y nunca dispara /computrabajo/sincronizar', async () => {
    const repo = crearRepo(crearCatalogo(false));
    const almacen = new AlmacenVacantes(repo);

    await almacen.asegurarCargado();
    await almacen.recargar(false);
    await almacen.recargar();

    expect(repo.obtenerCatalogo).toHaveBeenCalledTimes(3);
    expect(repo.sincronizarComputrabajo).not.toHaveBeenCalled();
    expect(almacen.estadoCarga).toBe('listo');
  });

  it('en modo programado ni siquiera recargar(true) sincroniza Computrabajo a mano', async () => {
    const repo = crearRepo({
      ...crearCatalogo(false),
      sincronizacion: SINCRONIZACION_PROGRAMADA
    });
    const almacen = new AlmacenVacantes(repo);
    await almacen.asegurarCargado();

    expect(almacen.modoProgramado).toBe(true);
    expect(almacen.permiteManual).toBe(false);

    await almacen.recargar(true);

    expect(repo.sincronizarComputrabajo).not.toHaveBeenCalled();
    expect(repo.obtenerCatalogo).toHaveBeenCalledTimes(2);
  });

  it('expone el estado de las ventanas programadas que informa el backend', async () => {
    const almacen = new AlmacenVacantes(
      crearRepo({ ...crearCatalogo(false), sincronizacion: SINCRONIZACION_PROGRAMADA })
    );
    await almacen.asegurarCargado();

    expect(almacen.ultimaSincronizacionEn).toBe(Date.parse('2026-11-26T13:02:00Z'));
    expect(almacen.proximaVentanaEn).toBe(Date.parse('2026-11-26T22:00:00Z'));
    expect(almacen.enVentana).toBe(true);
    expect(almacen.ventanaActual).toBe('12:00');
    expect(almacen.horarios).toEqual(['08:00', '12:00', '17:00']);
    expect(almacen.diasHabiles).toHaveLength(5);
  });

  it('si sincronizacion.ultima_en viene nulo usa la sincronizacion mas reciente entre las vacantes', async () => {
    const catalogo = crearCatalogo(true);
    const almacen = new AlmacenVacantes(
      crearRepo({
        ...catalogo,
        sincronizacion: { en_curso: false, ultima_en: null, error: null, modo: 'programado' }
      })
    );
    await almacen.asegurarCargado();

    // Vacantes: 10:00, null (correo) y 10:05 → gana la más reciente.
    expect(almacen.ultimaSincronizacionEn).toBe(Date.parse('2026-11-17T10:05:00Z'));
    // Sin permite_manual explícito, el modo programado lo cierra por defecto.
    expect(almacen.permiteManual).toBe(false);
    expect(almacen.proximaVentanaEn).toBeNull();
    expect(almacen.horarios).toEqual(['08:00', '12:00', '17:00']);

    almacen.reiniciar();
    expect(almacen.ultimaSincronizacionEn).toBeNull();
  });

  it('un backend sin modo programado conserva el disparo manual', async () => {
    const repo = crearRepo(crearCatalogo(false));
    const almacen = new AlmacenVacantes(repo);
    await almacen.asegurarCargado();

    expect(almacen.permiteManual).toBe(true);
    await almacen.recargar(true);
    expect(repo.sincronizarComputrabajo).toHaveBeenCalledTimes(1);
  });
});
