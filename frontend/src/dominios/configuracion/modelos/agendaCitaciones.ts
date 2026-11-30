export interface ConfiguracionDia {
  habilitado: boolean;
  hora: string;
  /** Máximo de participantes citados ese día (1 a 30). */
  cupo: number;
}

export interface RangoFechas {
  desde: string;
  hasta: string;
}

// Clave estable por día (AAAA-MM-DD) usando la fecha local, no UTC.
export function claveDia(fecha: Date): string {
  const mes = String(fecha.getMonth() + 1).padStart(2, '0');
  const dia = String(fecha.getDate()).padStart(2, '0');
  return `${fecha.getFullYear()}-${mes}-${dia}`;
}

/** El lunes (AAAA-MM-DD) de la semana de esa fecha: identifica el grupo de días de la validación de personal. */
export function lunesDe(fecha: string): string {
  const d = new Date(`${fecha}T00:00:00`);
  d.setDate(d.getDate() - ((d.getDay() + 6) % 7));
  return claveDia(d);
}

/** Clave estable de mes (AAAA-MM) usando la fecha local. */
export function claveMes(fecha: Date): string {
  const mes = String(fecha.getMonth() + 1).padStart(2, '0');
  return `${fecha.getFullYear()}-${mes}`;
}

/** Devuelve el primer día del mes desplazado en deltaMeses sin desbordar por días de fin de mes. */
export function desplazarMes(fecha: Date, deltaMeses: number): Date {
  return new Date(fecha.getFullYear(), fecha.getMonth() + deltaMeses, 1);
}

/** Rango completo [primer día, último día] del mes indicado en formato AAAA-MM-DD. */
export function rangoDelMes(fecha: Date): RangoFechas {
  const primero = new Date(fecha.getFullYear(), fecha.getMonth(), 1);
  const ultimo = new Date(fecha.getFullYear(), fecha.getMonth() + 1, 0);
  return { desde: claveDia(primero), hasta: claveDia(ultimo) };
}

/** Rango completo de una ventana consecutiva de meses (al menos 1) desde el mes de inicio. */
export function rangoVentanaMeses(inicio: Date, cantidadMeses: number): RangoFechas {
  const meses = Math.max(1, Math.trunc(cantidadMeses));
  const primero = new Date(inicio.getFullYear(), inicio.getMonth(), 1);
  const ultimo = new Date(inicio.getFullYear(), inicio.getMonth() + meses, 0);
  return { desde: claveDia(primero), hasta: claveDia(ultimo) };
}

/** Lista de meses (día 1 de cada uno) contenidos en una ventana desde inicio. */
export function mesesEnVentana(inicio: Date, cantidadMeses: number): Date[] {
  const meses = Math.max(1, Math.trunc(cantidadMeses));
  return Array.from({ length: meses }, (_, indice) => desplazarMes(inicio, indice));
}

export const CONFIGURACION_DIA_VACIA: ConfiguracionDia = { habilitado: false, hora: '08:00', cupo: 30 };
