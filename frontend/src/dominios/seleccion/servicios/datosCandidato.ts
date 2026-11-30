import { pedirJson } from '../../candidatos/servicios/clienteRrhh';

/** Lo que ya sabemos de la cuenta de candidato (GET /api/candidato/datos-seleccion). Los vacíos no se inventan. */
export interface DatosCandidato {
  cedula: string;
  nombre: string;
  correo: string;
  telefono: string;
  /** EPS que reportó ADRES; vacía si no hay una consulta válida. */
  eps: string;
}

export function cargarDatosCandidato(): Promise<DatosCandidato> {
  return pedirJson<DatosCandidato>('/api/candidato/datos-seleccion');
}
