/** verde = aprobado o completado, rojo = reprobado, gris = pendiente. */
export type EstadoEtapa = 'aprobado' | 'reprobado' | 'completo' | 'pendiente';

export interface Etapa {
  clave: string;
  etiqueta: string;
  estado: EstadoEtapa;
  detalle?: string;
}

// shortcut: umbral de la prueba técnica supuesto igual al de la teórica (80%); confirmar con RRHH. El servidor
// (almacen/validacion_personal.go, umbralAprobacion) usa el mismo valor para el estado de la lista.
export const UMBRAL_TECNICA = 0.8;

// La psicotécnica no cuenta como etapa mientras la prueba no exista.
const ETAPAS = [
  ['consentimiento', 'Consentimiento informado'],
  ['entrevista', 'Formulario datos candidato'],
  ['fisioterapeuta', 'Evaluación Fisioterapeuta'],
  ['psicosensometrica', 'Prueba Psicosensométrica'],
  ['conocimiento', 'Prueba Teórica'],
  ['tecnica', 'Prueba Técnica'],
] as const;

/** Las etapas de una persona, en el orden de la validación, a partir de lo que calcula el servidor. */
export function etapasDe(estados: Record<string, { estado: EstadoEtapa; detalle?: string }>): Etapa[] {
  return ETAPAS.map(([clave, etiqueta]) => ({ clave, etiqueta, estado: estados[clave]?.estado ?? 'pendiente', detalle: estados[clave]?.detalle }));
}
