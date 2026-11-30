import * as v from 'valibot';
import { LICENCIAS_DISPONIBLES } from '../../configuracion/modelos/parametrosAceptacion';

export const PISTA_PRUEBA_CONDUCCION =
  'La siguiente pista de obstáculos tiene como nombre trenza o Zig-Zag, la cual tiene unas medidas de 10 m de largo x 4 m de ancho entre delineadores de cada sección. El objetivo de la prueba es pasar la unidad (bus Runner) hacia adelante y en reversa, según el trazado, sin derribar los delineadores. El tiempo para la prueba será 5 minutos.';

export const CRITERIOS_EVALUACION = [
  'Asume y Conserva una postura adecuada para operar.',
  'Utiliza siempre el cinturón de seguridad.',
  'Aplica apertura y cierre de puertas oportunamente',
  'Arranca el vehículo sin dejarlo devolver.',
  'Arranca el vehículo sin dejarlo apagar.',
  'Ubica y mantiene las manos correctamente sobre el volante de dirección (9:15 - 10:10)',
  'Efectúa aceleraciones suaves, progresivas y constantes.',
  'Realiza cambios progresivos y regresivos correctamente',
  'Los movimientos del volante de dirección son realizados con oportunidad.',
  'Conserva la velocidad adecuada según el tramo y/o Estado del patio (VEL MAX. 5KM/H)',
  'Usa los espejos internos y externos de manera adecuada y constante.',
  'Efectúa un frenado suave.',
  'Aproxima a los delineadores con una distancia y alineación correctas.',
  'Utiliza la señal acústica del vehículo (pito) sólo cuando es estrictamente necesario.',
  'Evita las arrancadas fuertes en cercanía de obstáculos.',
  'Efectúa maniobras en reversa correctamente utilizando adecuadamente los espejos retrovisores.',
  'Obedece correctamente a las Indicaciones del Instructor.',
  'Uso correcto del lenguaje de luces (direccionales, intermitentes).',
  'Aplica el freno de estacionamiento siempre que se va a levantar de la silla del operador.'
];

// El estado emocional se observa a simple vista: no se califica, solo se registra.
export const ESTADOS_EMOCIONALES = [
  'Ansioso',
  'Cansado',
  'Confiado',
  'Nervioso',
  'Desconcentrado',
  'Inseguro',
  'Desatento',
  'Normal'
];

const numeroEntre = (etiqueta: string, minimo: number, maximo: number) =>
  v.pipe(
    v.nullable(v.number()),
    v.check(
      (n) => n !== null && Number.isInteger(n) && n >= minimo && n <= maximo,
      `${etiqueta} entre ${minimo} y ${maximo}`
    )
  );

export const RegistroPruebaTecnicaSchema = v.object({
  nombres: v.pipe(v.string(), v.trim(), v.minLength(3, 'Escribe nombres y apellidos')),
  fechaPrueba: v.pipe(v.string(), v.minLength(1, 'Indica la fecha de prueba')),
  telefono: v.pipe(v.string(), v.trim(), v.regex(/^\+?[\d\s()-]{7,20}$/, 'Teléfono no válido')),
  cedula: v.pipe(v.string(), v.trim(), v.regex(/^\d{5,12}$/, 'Cédula: solo números (5 a 12 dígitos)')),
  // Se exige mayoría de edad: es una suposición para la licencia de conducción, confirmar con RRHH.
  edad: numeroEntre('Edad', 18, 99),
  categoriaLicencia: v.pipe(
    v.string(),
    v.check((c) => LICENCIAS_DISPONIBLES.includes(c), 'Selecciona la categoría')
  ),
  fechaVencimientoLicencia: v.pipe(v.string(), v.minLength(1, 'Indica el vencimiento de la licencia')),
  anosExperiencia: numeroEntre('Años de experiencia', 0, 60),
  empresas: v.pipe(v.string(), v.trim(), v.minLength(3, 'Indica las empresas')),
  vehiculos: v.pipe(v.string(), v.trim(), v.minLength(3, 'Indica marca, año y tipología')),
  criterios: v.record(v.string(), v.picklist(['SI', 'NO'])),
  estadoEmocional: v.array(v.picklist(ESTADOS_EMOCIONALES))
});

export type RegistroPruebaTecnica = v.InferOutput<typeof RegistroPruebaTecnicaSchema>;
export type ErroresRegistro = Record<string, string>;

/** Errores por campo; `c<n>` marca el criterio n sin responder. */
export function validarRegistroPruebaTecnica(borrador: RegistroPruebaTecnica): ErroresRegistro {
  const errores: ErroresRegistro = {};
  const resultado = v.safeParse(RegistroPruebaTecnicaSchema, borrador);
  if (!resultado.success) {
    for (const issue of resultado.issues) {
      const clave = issue.path?.[0]?.key;
      if (typeof clave === 'string' && clave !== 'criterios') errores[clave] ??= issue.message;
    }
  }
  CRITERIOS_EVALUACION.forEach((_, indice) => {
    if (!borrador.criterios[indice + 1]) errores[`c${indice + 1}`] = 'Marca SI o NO';
  });
  return errores;
}
