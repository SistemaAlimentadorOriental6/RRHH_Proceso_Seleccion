import { describe, expect, it } from 'vitest';
import type { CandidatoApi } from '../../contratos/modelosCandidatos';
import { etapasDesdeResultado, resumenEstadoCandidato, veredictoDe } from '../evaluacionEtapas';

const resultado = {
  indice: 1,
  nombre: 'Carlos Pérez',
  cedula: '1037000111',
  es_apto: false,
  omision: { motivo: 'validacion_previa', fecha: '2026-11-02T15:00:00Z', oferta_titulo: 'Conductor C2' }
} as CandidatoApi;

describe('candidato omitido por cédula ya registrada', () => {
  it('no se muestra como descartado y explica por qué', () => {
    const c = { fase: 'completo' as const, resultado };
    expect(veredictoDe(c)).toBe('omitido');
    const { texto } = resumenEstadoCandidato({ ...c, etapas: {} } as never);
    expect(texto).toContain('Omitido por validación previa');
    expect(texto).toContain('Conductor C2');
    expect(texto).toContain('2/11/2026');
  });

  it('marca todas las etapas como omitidas, sin inventar consultas', () => {
    const etapas = Object.values(etapasDesdeResultado(resultado));
    expect(etapas.length).toBeGreaterThan(0);
    expect(etapas.every((e) => e.estado === 'omitida')).toBe(true);
  });
});
