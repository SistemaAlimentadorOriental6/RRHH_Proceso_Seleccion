import { pedirJson } from '../../candidatos/servicios/clienteRrhh';
import type { PersonaCitada } from '../../pruebas/servicios/personasPruebaConduccion';
import type { EstadoEtapa } from '../modelos/etapasValidacion';
import type { PruebaPsicosensometrica } from './psicosensometrica';

export interface EtapaApi {
  estado: EstadoEtapa;
  detalle?: string;
}

/** Una persona confirmada con el estado de cada etapa, tal como lo calcula el servidor. */
export interface PersonaValidacion extends PersonaCitada {
  fecha: string; // AAAA-MM-DD, la de su cita
  etapas: Record<string, EtapaApi>;
  psico: PruebaPsicosensometrica | null;
  /** El rol de la sesión ya hizo lo que le toca con esta persona. */
  mi_parte_lista?: boolean;
}

export type SeccionValidacion = 'entrevista' | 'consentimiento' | 'conocimiento' | 'tecnica' | 'psicosensometrica';

const rutaPersona = (postulacionId: string) => `/api/postulaciones/${encodeURIComponent(postulacionId)}/validacion`;

/** Las personas confirmadas de la semana (lunes a domingo) de esa fecha. */
export function cargarSemana(fecha: string): Promise<PersonaValidacion[]> {
  return pedirJson<PersonaValidacion[]>(`/api/validacion-personal/semanas/${fecha}`);
}

/** Cuántas personas confirmaron por día entre dos fechas; los días sin nadie no vienen. */
export function cargarConteos(desde: string, hasta: string): Promise<Record<string, number>> {
  return pedirJson<Record<string, number>>(`/api/validacion-personal/conteos?desde=${desde}&hasta=${hasta}`);
}

/** Una persona con teléfono, licencias y el estado de cada etapa. */
export function cargarPersonaValidacion(postulacionId: string): Promise<PersonaValidacion> {
  return pedirJson<PersonaValidacion>(rutaPersona(postulacionId));
}

export type TipoCorreo = 'predilabor' | 'sies24';

const RUTA_CORREO: Record<TipoCorreo, string> = {
  predilabor: '/api/validacion-personal/solicitar-atencion',
  sies24: '/api/validacion-personal/enviar-sies24'
};

/**
 * Envía por correo a las personas elegidas; solo la cuenta rrhh puede.
 * predilabor: tabla cédula, nombre y cargo. sies24: resultado del estudio de seguridad de cada una.
 */
export function enviarCorreoPersonas(tipo: TipoCorreo, postulacionIds: string[]): Promise<{ enviadas: number; destino: string }> {
  return pedirJson<{ enviadas: number; destino: string }>(RUTA_CORREO[tipo], {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ personas: postulacionIds })
  });
}

export interface EstadoLoteSies24 {
  pendientes: number;
  ultimo_envio: string | null;
  destino_configurado: boolean;
}

/** Cuántas personas faltan por enviar a SIES24 en el lote diario. */
export function cargarLoteSies24(): Promise<EstadoLoteSies24> {
  return pedirJson<EstadoLoteSies24>('/api/validacion-personal/sies24-lote');
}

/** Envío manual del lote diario: solo las personas aún no enviadas; solo la cuenta rrhh puede. */
export function enviarLoteSies24(): Promise<{ enviadas: number; destino?: string }> {
  return pedirJson<{ enviadas: number; destino?: string }>('/api/validacion-personal/sies24-lote', { method: 'POST' });
}

/** Lo de una pestaña del detalle, con la misma forma que las pantallas de resultados; null si aún no hay. */
export function cargarSeccion<T>(postulacionId: string, seccion: SeccionValidacion): Promise<T | null> {
  return pedirJson<T | null>(`${rutaPersona(postulacionId)}/${seccion}`);
}
