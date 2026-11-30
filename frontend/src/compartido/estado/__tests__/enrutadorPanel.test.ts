import { describe, expect, it, vi } from 'vitest';
import {
  RUTA_BASE_PRUEBA_CONOCIMIENTO,
  RUTA_BASE_VALIDACION_CANDIDATOS,
  RUTA_BASE_VALIDACION_PERSONAL
} from '../../configuracion/navegacion.config';
import {
  EnrutadorPanel,
  esRutaDeCandidato,
  esRutaDeArea,
  parsearRutaPanel
} from '../enrutadorPanel.svelte';

describe('EnrutadorPanel', () => {
  it('detecta esRutaDetalleCandidato y esVistaResultados en recarga directa del grupo o vacante', () => {
    const enrutador = new EnrutadorPanel({
      obtenerRutaActual: () =>
        '/dashboard/candidatos/validacion-logs/grupo-operador-conductor/0199a1b2-carlos-perez',
      reemplazarHistorial: vi.fn(),
      empujarHistorial: vi.fn()
    });

    expect(enrutador.estadoRutaSegmentada).toEqual({
      esDashboard: true,
      modulo: 'candidatos_validacion',
      slugVacante: 'grupo-operador-conductor',
      slugCandidato: '0199a1b2-carlos-perez'
    });
    expect(enrutador.esRutaDetalleCandidato).toBe(true);
    expect(enrutador.esVistaResultados).toBe(false);
    expect(enrutador.claveVista).toBe(
      'candidatos_validacion|grupo-operador-conductor|detalle'
    );

    enrutador.navegarHacia(
      '/dashboard/candidatos/validacion-logs/grupo-operador-conductor/0199a1b2-carlos-perez/resultados'
    );
    expect(enrutador.esRutaDetalleCandidato).toBe(true);
    expect(enrutador.esVistaResultados).toBe(true);
    expect(enrutador.claveVista).toBe(
      'candidatos_validacion|grupo-operador-conductor|resultados'
    );
    expect(enrutador.direccionPagina).toBe(1);
  });

  it('parsea rutas de validacion personal, modulos transversales y migas de pan sin perder segmentos', () => {
    const segPersonal = parsearRutaPanel(
      `${RUTA_BASE_VALIDACION_PERSONAL}/2026-11-17/post-77/fisioterapia`
    );
    expect(segPersonal).toEqual({
      esDashboard: true,
      modulo: 'validacion_personal',
      slugVacante: '2026-11-17',
      slugCandidato: 'post-77'
    });

    const empujar = vi.fn();
    const reemplazar = vi.fn();
    const enrutador = new EnrutadorPanel({
      obtenerRutaActual: () => '/dashboard',
      reemplazarHistorial: reemplazar,
      empujarHistorial: empujar
    });

    const desmontar = enrutador.inicializar();
    expect(enrutador.rutaNavegador).toBe(RUTA_BASE_VALIDACION_CANDIDATOS);
    expect(reemplazar).toHaveBeenCalledWith(RUTA_BASE_VALIDACION_CANDIDATOS);

    enrutador.navegarHacia(
      `${RUTA_BASE_VALIDACION_PERSONAL}/2026-11-17/post-77/psicosensometrica`
    );
    expect(enrutador.seccionValidacionPersonal).toBe('psicosensometrica');
    expect(enrutador.direccionPagina).toBe(0);

    enrutador.navegarHacia(
      '/dashboard/candidatos/validacion-logs/grupo-operador-conductor/post-77/resultados'
    );
    const migas = enrutador.migasDePan({
      idVacante: 'grupo-operador-conductor',
      tituloVacante: 'Operador / Conductor',
      nombreCandidato: 'Carlos Pérez'
    });
    expect(migas.map((m) => m.etiqueta)).toEqual([
      'Dashboard',
      'Candidatos',
      'Reclutamiento',
      'Operador / Conductor',
      'Carlos Pérez — Resultados'
    ]);
    expect(
      enrutador.tituloEncabezado({
        tituloVacante: 'Operador / Conductor',
        nombreCandidato: 'Carlos Pérez'
      })
    ).toBe('Resultados — Carlos Pérez');
    expect(esRutaDeCandidato(RUTA_BASE_PRUEBA_CONOCIMIENTO)).toBe(true);
    expect(esRutaDeCandidato(RUTA_BASE_VALIDACION_CANDIDATOS)).toBe(false);

    desmontar();
  });

  it('la cuenta PESV solo abre la prueba técnica de conducción y las pruebas teórica y técnica de validación personal', () => {
    const persona = `${RUTA_BASE_VALIDACION_PERSONAL}/2026-11-16/01a1c7b4-0be5-7e2b-b61a-b320bafc9e05`;
    expect(esRutaDeArea('pesv', '/dashboard/pruebas-pesv/tecnica-conduccion')).toBe(true);
    expect(esRutaDeArea('pesv', RUTA_BASE_VALIDACION_PERSONAL)).toBe(true);
    expect(esRutaDeArea('pesv', `${RUTA_BASE_VALIDACION_PERSONAL}/2026-11-16`)).toBe(true);
    expect(esRutaDeArea('pesv', persona)).toBe(true);
    expect(esRutaDeArea('pesv', `${persona}/prueba-conocimiento`)).toBe(true);
    expect(esRutaDeArea('pesv', `${persona}/prueba-tecnica`)).toBe(true);
    expect(esRutaDeArea('pesv', `${persona}/entrevista`)).toBe(false);
    expect(esRutaDeArea('pesv', `${persona}/resumen`)).toBe(false);
    expect(esRutaDeArea('pesv', RUTA_BASE_VALIDACION_CANDIDATOS)).toBe(false);
    expect(esRutaDeArea('fisioterapeuta', `${persona}/fisioterapeuta`)).toBe(true);
    expect(esRutaDeArea('fisioterapeuta', `${persona}/prueba-tecnica`)).toBe(false);
    expect(esRutaDeArea('fisioterapeuta', '/dashboard/pruebas-pesv/tecnica-conduccion')).toBe(false);
    expect(esRutaDeArea('sies24', `${persona}/sies24`)).toBe(true);
    expect(esRutaDeArea('sies24', `${persona}/fisioterapeuta`)).toBe(false);
    expect(esRutaDeArea('sst', `${persona}/validacion-sst`)).toBe(true);
    expect(esRutaDeArea('sst', `${persona}/sies24`)).toBe(false);
    expect(esRutaDeArea('pesv', RUTA_BASE_PRUEBA_CONOCIMIENTO)).toBe(false);
  });
});
