import { pedirJson } from '../../candidatos/servicios/clienteRrhh';
import type { PersonaCitada } from './personasPruebaConduccion';

/** Lo que el candidato manda al terminar: sus respuestas y cuándo entró a la prueba. */
export interface EnvioPruebaConocimiento {
  fecha: string; // AAAA-MM-DD
  hora: string; // HH:MM
  respuestas: Record<string, string>; // número de pregunta -> letra
}

/** Si la cuenta ya envió su prueba y cuándo (hora del servidor, en UTC). */
export interface EstadoPruebaConocimiento {
  enviada: boolean;
  enviada_en?: string;
}

/** Una prueba enviada con el perfil de quien la presentó (GET /api/prueba-conocimiento/resultados). */
export interface ResultadoPruebaConocimiento {
  persona: PersonaCitada;
  fecha: string; // AAAA-MM-DD
  hora: string; // HH:MM
  enviada_en: string;
  respuestas: Record<string, string>;
}

export function cargarResultadosPruebaConocimiento(): Promise<ResultadoPruebaConocimiento[]> {
  return pedirJson<ResultadoPruebaConocimiento[]>('/api/prueba-conocimiento/resultados');
}

export function cargarEstadoPruebaConocimiento(): Promise<EstadoPruebaConocimiento> {
  return pedirJson<EstadoPruebaConocimiento>('/api/prueba-conocimiento');
}

export function enviarPruebaConocimiento(envio: EnvioPruebaConocimiento): Promise<EstadoPruebaConocimiento> {
  return pedirJson<EstadoPruebaConocimiento>('/api/prueba-conocimiento', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(envio)
  });
}
