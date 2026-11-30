import { pedirJson } from '../../candidatos/servicios/clienteRrhh';
import type { ConfiguracionDia } from '../modelos/agendaCitaciones';

const RUTA = '/api/agenda-citaciones';

/** Un día tal como lo devuelve la base. hora llega vacía si el día no está habilitado. */
export interface DiaAgenda extends ConfiguracionDia {
  fecha: string; // AAAA-MM-DD
}

/** Contrato mínimo de acceso remoto a la agenda (Principio de Inversión de Dependencias). */
export interface FuenteAgenda {
  cargar(desde: string, hasta: string, senal?: AbortSignal): Promise<DiaAgenda[]>;
  guardarDia(fecha: string, configuracion: ConfiguracionDia): Promise<DiaAgenda>;
}

/** Fuente HTTP de una agenda (citaciones o firma de contrato) según su ruta de la API. */
export function crearFuenteAgendaHttp(ruta: string): FuenteAgenda {
  return {
    // Lee de la base los días configurados entre desde y hasta (AAAA-MM-DD, incluidos).
    cargar: (desde, hasta, senal) =>
      pedirJson<DiaAgenda[]>(`${ruta}?desde=${desde}&hasta=${hasta}`, senal ? { signal: senal } : undefined),
    // Guarda un día y devuelve lo que quedó guardado. Lanza un error con el mensaje del servidor si falla.
    guardarDia: (fecha, configuracion) =>
      pedirJson<DiaAgenda>(`${ruta}/${fecha}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(configuracion)
      })
  };
}

export const fuenteAgendaHttp = crearFuenteAgendaHttp(RUTA);
export const cargarAgenda = fuenteAgendaHttp.cargar;
export const fuenteAgendaContratosHttp = crearFuenteAgendaHttp('/api/agenda-contratos');
