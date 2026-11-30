import { describe, expect, it } from 'vitest';
import { ejecutarConConcurrencia } from '../colaConcurrencia';

describe('colaConcurrencia', () => {
  it('limita la cantidad maxima de tareas simultaneas y conserva el orden de resultados', async () => {
    let activas = 0;
    let maximoObservado = 0;

    const entrada = [10, 20, 30, 40, 50, 60];
    const resultados = await ejecutarConConcurrencia(entrada, 2, async (valor) => {
      activas++;
      maximoObservado = Math.max(maximoObservado, activas);
      await new Promise((r) => setTimeout(r, 10));
      activas--;
      return valor * 2;
    });

    expect(maximoObservado).toBeLessThanOrEqual(2);
    expect(resultados).toEqual([20, 40, 60, 80, 100, 120]);
  });

  it('retorna arreglo vacio cuando no hay elementos', async () => {
    const resultados = await ejecutarConConcurrencia([], 2, async () => 1);
    expect(resultados).toEqual([]);
  });
});
