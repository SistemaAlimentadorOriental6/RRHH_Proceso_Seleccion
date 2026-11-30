import type { ResumenReanalisis } from '../contratos/modelosCandidatos';
import { clienteAnalisisSsePorDefecto } from '../infraestructura/clienteAnalisisSse';

export type { ResumenReanalisis };

export function colaReanalisis(): Promise<string[]> {
  return clienteAnalisisSsePorDefecto.obtenerColaReanalisis();
}

export function reanalizarDescartados(simular: boolean): Promise<ResumenReanalisis> {
  return clienteAnalisisSsePorDefecto.reanalizarDescartados(simular);
}
