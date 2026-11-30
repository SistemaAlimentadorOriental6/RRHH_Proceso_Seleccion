/** Formateo puro de las ventanas programadas de Computrabajo (siempre en hora de Colombia). */

export const ZONA_HORARIA_COLOMBIA = 'America/Bogota';
export const HORARIOS_POR_DEFECTO: readonly string[] = ['08:00', '12:00', '17:00'];
export const DIAS_HABILES_POR_DEFECTO: readonly string[] = [
  'lunes',
  'martes',
  'miercoles',
  'jueves',
  'viernes'
];

export const TEXTO_SIN_SINCRONIZAR = 'Aún sin sincronizar';

const MS_MINUTO = 60_000;
const MS_DIA = 86_400_000;

const formatoFecha = new Intl.DateTimeFormat('en-CA', {
  timeZone: ZONA_HORARIA_COLOMBIA,
  year: 'numeric',
  month: '2-digit',
  day: '2-digit'
});
const formatoHora = new Intl.DateTimeFormat('es-CO', {
  timeZone: ZONA_HORARIA_COLOMBIA,
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23'
});
const formatoDiaSemana = new Intl.DateTimeFormat('es-CO', {
  timeZone: ZONA_HORARIA_COLOMBIA,
  weekday: 'long'
});
const formatoDiaMes = new Intl.DateTimeFormat('es-CO', {
  timeZone: ZONA_HORARIA_COLOMBIA,
  day: 'numeric',
  month: 'short'
});

/** Número de día calendario en Colombia: permite restar fechas sin depender de la zona del navegador. */
function diaCalendarioColombia(ms: number): number {
  const [anio, mes, dia] = formatoFecha.format(ms).split('-').map(Number);
  return Date.UTC(anio, mes - 1, dia) / MS_DIA;
}

function capitalizar(texto: string): string {
  return texto.charAt(0).toUpperCase() + texto.slice(1);
}

/** "Hoy 12:00", "Mañana 08:00", "Ayer 17:02", "Lunes 08:00" o "17 nov 08:00" si está a más de una semana. */
export function diaYHoraColombia(momento: number, ahora: number): string {
  const diferencia = diaCalendarioColombia(momento) - diaCalendarioColombia(ahora);
  const dia =
    diferencia === 0
      ? 'Hoy'
      : diferencia === 1
        ? 'Mañana'
        : diferencia === -1
          ? 'Ayer'
          : Math.abs(diferencia) < 7
            ? capitalizar(formatoDiaSemana.format(momento))
            : formatoDiaMes.format(momento);
  return `${dia} ${formatoHora.format(momento)}`;
}

/** "hace un momento", "hace 5 min", "hace 3 h", "hace 2 días". */
export function tiempoTranscurrido(momento: number, ahora: number): string {
  const minutos = Math.floor((ahora - momento) / MS_MINUTO);
  if (minutos < 1) return 'hace un momento';
  if (minutos < 60) return `hace ${minutos} min`;
  const horas = Math.floor(minutos / 60);
  if (horas < 24) return `hace ${horas} h`;
  const dias = Math.floor(horas / 24);
  return `hace ${dias} ${dias === 1 ? 'día' : 'días'}`;
}

/** "en menos de 1 min", "en 25 min", "en 4 h 57 min", "en 2 días 15 h". Si ya pasó: "en breve". */
export function cuentaRegresiva(momento: number, ahora: number): string {
  const restante = momento - ahora;
  if (restante <= 0) return 'en breve';
  const minutos = Math.ceil(restante / MS_MINUTO);
  if (minutos <= 1) return 'en menos de 1 min';
  if (minutos < 60) return `en ${minutos} min`;
  const horas = Math.floor(minutos / 60);
  if (horas < 24) {
    const resto = minutos % 60;
    return resto ? `en ${horas} h ${resto} min` : `en ${horas} h`;
  }
  const dias = Math.floor(horas / 24);
  const restoHoras = horas % 24;
  const textoDias = `${dias} ${dias === 1 ? 'día' : 'días'}`;
  return restoHoras ? `en ${textoDias} ${restoHoras} h` : `en ${textoDias}`;
}

export function formatearUltimaSincronizacion(ultimaEn: number | null, ahora: number): string {
  if (ultimaEn === null) return TEXTO_SIN_SINCRONIZAR;
  return `${diaYHoraColombia(ultimaEn, ahora)} · ${tiempoTranscurrido(ultimaEn, ahora)}`;
}

/** Devuelve null si el backend no informó la próxima ventana: quien llama decide el texto de respaldo. */
export function formatearProximaVentana(proximaEn: number | null, ahora: number): string | null {
  if (proximaEn === null) return null;
  return `${diaYHoraColombia(proximaEn, ahora)} · ${cuentaRegresiva(proximaEn, ahora)}`;
}

/** "Cortes 08:00 · 12:00 · 17:00". */
export function etiquetaCortes(horarios: readonly string[] = HORARIOS_POR_DEFECTO): string {
  return `Cortes ${horarios.join(' · ')}`;
}

function listaEnEspanol(elementos: readonly string[]): string {
  if (elementos.length <= 1) return elementos.join('');
  return `${elementos.slice(0, -1).join(', ')} y ${elementos[elementos.length - 1]}`;
}

/** "lunes a viernes a las 08:00, 12:00 y 17:00". */
export function describirHorarioProgramado(
  horarios: readonly string[] = HORARIOS_POR_DEFECTO,
  diasHabiles: readonly string[] = DIAS_HABILES_POR_DEFECTO
): string {
  const dias =
    diasHabiles.length > 2
      ? `${diasHabiles[0]} a ${diasHabiles[diasHabiles.length - 1]}`
      : listaEnEspanol(diasHabiles);
  return `${dias} a las ${listaEnEspanol(horarios)}`;
}
