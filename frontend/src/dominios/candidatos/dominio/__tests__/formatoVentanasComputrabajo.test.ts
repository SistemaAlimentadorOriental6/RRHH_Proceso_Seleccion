import { describe, expect, it } from 'vitest';
import {
  cuentaRegresiva,
  describirHorarioProgramado,
  diaYHoraColombia,
  etiquetaCortes,
  formatearProximaVentana,
  formatearUltimaSincronizacion,
  tiempoTranscurrido
} from '../formatoVentanasComputrabajo';

// Colombia es UTC-5 todo el año: 2026-11-26 (jueves) 11:35 en Bogotá.
const AHORA = Date.parse('2026-11-26T16:35:00Z');
const enBogota = (fecha: string, hora: string) => Date.parse(`${fecha}T${hora}:00-05:00`);

describe('formatoVentanasComputrabajo', () => {
  it('indica que aún no se ha sincronizado cuando no hay marca de tiempo', () => {
    expect(formatearUltimaSincronizacion(null, AHORA)).toBe('Aún sin sincronizar');
  });

  it('muestra la última sincronización en hora de Colombia con tiempo relativo', () => {
    expect(formatearUltimaSincronizacion(enBogota('2026-11-26', '08:02'), AHORA)).toBe(
      'Hoy 08:02 · hace 3 h'
    );
    expect(formatearUltimaSincronizacion(enBogota('2026-11-25', '17:01'), AHORA)).toBe(
      'Ayer 17:01 · hace 18 h'
    );
  });

  it('describe la próxima ventana del mismo día con cuenta regresiva', () => {
    expect(formatearProximaVentana(enBogota('2026-11-26', '12:00'), AHORA)).toBe(
      'Hoy 12:00 · en 25 min'
    );
  });

  it('describe la ventana de mañana cuando ya pasó el corte de las 17:00', () => {
    const jueves1730 = enBogota('2026-11-26', '17:30');
    expect(formatearProximaVentana(enBogota('2026-11-27', '08:00'), jueves1730)).toBe(
      'Mañana 08:00 · en 14 h 30 min'
    );
  });

  it('salta el fin de semana: el viernes en la tarde la próxima ventana es el lunes', () => {
    const viernes1730 = enBogota('2026-11-27', '17:30');
    expect(formatearProximaVentana(enBogota('2026-11-30', '08:00'), viernes1730)).toBe(
      'Lunes 08:00 · en 2 días 14 h'
    );
  });

  it('usa el día calendario de Colombia y no el del navegador ni UTC', () => {
    // 23:30 del jueves en Bogotá ya es viernes en UTC: la ventana del viernes sigue siendo "Mañana".
    const jueves2330 = enBogota('2026-11-26', '23:30');
    expect(diaYHoraColombia(enBogota('2026-11-27', '08:00'), jueves2330)).toBe('Mañana 08:00');
  });

  it('devuelve null si el backend no informa la próxima ventana y no rompe si ya pasó', () => {
    expect(formatearProximaVentana(null, AHORA)).toBeNull();
    expect(cuentaRegresiva(AHORA - 1000, AHORA)).toBe('en breve');
  });

  it('formatea tiempos relativos en los límites', () => {
    expect(tiempoTranscurrido(AHORA - 20_000, AHORA)).toBe('hace un momento');
    expect(tiempoTranscurrido(AHORA - 5 * 60_000, AHORA)).toBe('hace 5 min');
    expect(tiempoTranscurrido(AHORA - 26 * 3_600_000, AHORA)).toBe('hace 1 día');
    expect(cuentaRegresiva(AHORA + 30_000, AHORA)).toBe('en menos de 1 min');
    expect(cuentaRegresiva(AHORA + 2 * 3_600_000, AHORA)).toBe('en 2 h');
    expect(cuentaRegresiva(AHORA + 24 * 3_600_000, AHORA)).toBe('en 1 día');
  });

  it('describe los cortes y el horario programado', () => {
    expect(etiquetaCortes()).toBe('Cortes 08:00 · 12:00 · 17:00');
    expect(describirHorarioProgramado()).toBe('lunes a viernes a las 08:00, 12:00 y 17:00');
    expect(describirHorarioProgramado(['09:00'], ['lunes', 'jueves'])).toBe(
      'lunes y jueves a las 09:00'
    );
  });
});
