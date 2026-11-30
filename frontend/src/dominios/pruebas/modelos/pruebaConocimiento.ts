import * as v from 'valibot';

const LETRAS = ['A', 'B', 'C', 'D'] as const;

const OpcionSchema = v.object({
  letra: v.picklist(LETRAS),
  texto: v.pipe(v.string(), v.minLength(1)),
  imagen: v.optional(v.string())
});

const PreguntaSchema = v.object({
  numero: v.pipe(v.number(), v.integer(), v.minValue(1)),
  enunciado: v.pipe(v.string(), v.minLength(1)),
  opciones: v.pipe(v.array(OpcionSchema), v.length(LETRAS.length))
});

const SeccionSchema = v.object({
  titulo: v.pipe(v.string(), v.minLength(1)),
  preguntas: v.pipe(v.array(PreguntaSchema), v.minLength(1))
});

export const PruebaConocimientoSchema = v.object({
  titulo: v.string(),
  instructor: v.string(),
  instrucciones: v.string(),
  secciones: v.pipe(v.array(SeccionSchema), v.minLength(1))
});

/** Datos que diligencia la persona + una letra por pregunta. */
export const RespuestaPruebaSchema = v.object({
  fecha: v.pipe(v.string(), v.minLength(1, 'Indica la fecha')),
  hora: v.pipe(v.string(), v.minLength(1, 'Indica la hora')),
  nombre: v.pipe(v.string(), v.trim(), v.minLength(3, 'Escribe el nombre completo')),
  cedula: v.pipe(v.string(), v.trim(), v.regex(/^\d{5,12}$/, 'Cédula: solo números (5 a 12 dígitos)')),
  respuestas: v.record(v.string(), v.picklist(LETRAS))
});

export type PruebaConocimiento = v.InferOutput<typeof PruebaConocimientoSchema>;
export type RespuestaPrueba = v.InferOutput<typeof RespuestaPruebaSchema>;
export type ErroresPrueba = Record<string, string>;

const op = (...textos: string[]) => textos.map((texto, i) => ({ letra: LETRAS[i], texto }));

export const PRUEBA_CONOCIMIENTO: PruebaConocimiento = v.parse(PruebaConocimientoSchema, {
  titulo: 'Evaluación proceso de selección en conocimientos de seguridad vial tránsito y transporte',
  instructor: 'Ricardo Urrea',
  instrucciones:
    'La prueba de conocimiento se conforma por enunciados (textos que describen problemas, situaciones, casos) de los cuales se desprende más de una pregunta, con cuatro opciones de respuesta identificadas con las letras (A, B, C, D); sólo una de estas opciones responde correctamente a la respuesta verdadera.',
  secciones: [
    {
      titulo: 'Conceptos básicos de operación del vehículo',
      preguntas: [
        {
          numero: 1,
          enunciado:
            'Antes de dar ignición al motor de cualquier vehículo sin importar el tipo o marca, con el fin de evitar un accidente o daño grave se debe:',
          opciones: op(
            'Accionar el freno de seguridad, neutro y acelerar.',
            'Abrir el suiwch y dar ignición sin esperar que el sistema sea reconocido.',
            'Verificar que el vehículo este frenado o bloqueado, en neutro, y que nadie se encuentre cerca o debajo del mismo.',
            'Accionar el freno de servicio, el embrague y acelerar el motor, esperar que adquiera la temperatura de operación.'
          )
        },
        {
          numero: 2,
          enunciado:
            'La comprobación y funcionamiento de instrumentos, indicadores y testigos del tablero del vehículo se deben verificar:',
          opciones: op(
            'Después de encender el vehículo, solo al iniciar un recorrido y hacer un desplazamiento.',
            'Antes de iniciar la operación y / o recorridos de ruta.',
            'Al dar ignición al motor, durante la operación del vehículo y al entregar en vía y / o patio.',
            'Al finalizar la ruta de trabajo y entregar el vehículo.'
          )
        },
        {
          numero: 3,
          enunciado: 'En el tablero de instrumentos del vehículo, el indicador de temperatura del fluido refrigerante se denomina:',
          opciones: op('Tacómetro', 'Voltímetro', 'Amperímetro', 'Termómetro')
        },
        {
          numero: 4,
          enunciado: 'Dentro del sistema de lubricación, el aceite de motor se encarga de:',
          opciones: op(
            'Disminuir la fricción, aumentar el desgaste en las partes fijas y móviles.',
            'Lubricar, limpiar, sellar, refrigerar e Informar.',
            'Aumentar la fricción y disminuir la temperatura en las partes fijas y móviles.',
            'Suministrar la energía necesaria para el funcionamiento de las partes fijas y móviles.'
          )
        },
        {
          numero: 5,
          enunciado: 'Antes de iniciar marcha del vehículo, la ruta y /o desplazarse se debe tener en cuenta:',
          opciones: op(
            'Que se ha realizado un chequeo básico en todos sus elementos componentes, funcionamientos y documentación',
            'El nivel de aceite, líquido refrigerante, full de combustible, presión de aire en el sistema neumático y llantas',
            'Que porte, kit de carretera, Botiquín, y funcionen sus mecanismos de seguridad y emergencia.',
            'Todas las anteriores.'
          )
        }
      ]
    },
    {
      titulo: 'Decisiones preventivas',
      preguntas: [
        {
          numero: 6,
          enunciado:
            'Cómo influye el peso bruto vehicular cuando excede la capacidad trasportadora y / o lleva sobre cupo, con respecto a la distancia de frenado:',
          opciones: op(
            'Es menor, porque los frenos están diseñados para detener un peso bruto vehicular mayor.',
            'Es mayor, porque fue aumentado el peso bruto vehicular.',
            'Es igual, porque la suspensión absorbe la fricción del sistema de frenos.',
            'Es normal porque tiene sistemas auxiliares de frenado.'
          )
        },
        {
          numero: 7,
          enunciado: 'Según las topografías geográficas, un vehículo que baje por un descenso, estrecho y / o peligroso:',
          opciones: op(
            'Se puede bajar en un cambio de velocidad, conservando la distancia de seguridad.',
            'Se recomienda bajarlo en un cambio de fuerza, ayudándose en los frenos auxiliares conservando distancia de seguridad',
            'Se recomienda bajarlo a velocidad controlada pisando el freno de servicio y en neutro porque el vehículo es nuevo.',
            'Es a criterio del conductor por la experiencia, por el sistema de los frenos de fabricación y distancia de seguridad'
          )
        },
        {
          numero: 8,
          enunciado: 'Cuando dos vehículos transitan en la vía, uno de ellos invade el carril del otro se debe:',
          opciones: op(
            'Evitar un incidente, usando la bocina, subiendo al andén causando daños menores.',
            'Evadir realizando maniobras peligrosas, que puedan causar otro incidente menor.',
            'Detener por completo la marcha del vehículo, conservando la calma y con medidas de seguridad.',
            'Desviarse a la suerte que no pase nada evitando un incidente.'
          )
        },
        {
          numero: 9,
          enunciado: 'Una de las siguientes señales de tránsito corresponde a la categoría de Informativas, señale cual:',
          // texto sirve de alt de la imagen
          opciones: op('Señal A', 'Señal B', 'Señal C', 'Señal D').map((o) => ({
            ...o,
            imagen: `/señales-${o.letra.toLowerCase()}.png`
          }))
        },
        {
          numero: 10,
          enunciado: 'El operador de vehículo que infrinja la norma, según la ley 769 código nacional de tránsito, será sancionado según las señales:',
          opciones: op('Preventivas', 'Reglamentarias', 'Informativas', 'Todas las anteriores')
        }
      ]
    }
  ]
});

/** Respuesta correcta por número de pregunta. */
export const CLAVE_RESPUESTAS: Record<number, string> = { 1: 'C', 2: 'B', 3: 'D', 4: 'B', 5: 'D', 6: 'B', 7: 'B', 8: 'C', 9: 'C', 10: 'B' };

/** Aprueba con 80% o más de aciertos (shortcut: el formato dice "superior a 0,8"; se toma 8/10 como aprobado). */
export const PORCENTAJE_APROBACION = 0.8;

export function calificarPrueba(respuestas: Record<string, string>) {
  const total = Object.keys(CLAVE_RESPUESTAS).length;
  const aciertos = Object.entries(CLAVE_RESPUESTAS).filter(([n, letra]) => respuestas[n] === letra).length;
  return { aciertos, total, porcentaje: aciertos / total, aprueba: aciertos / total >= PORCENTAJE_APROBACION };
}

/** Errores por campo (clave = campo, o `p<numero>` para una pregunta sin responder). */
export function validarRespuestaPrueba(borrador: unknown): ErroresPrueba {
  const errores: ErroresPrueba = {};
  const resultado = v.safeParse(RespuestaPruebaSchema, borrador);
  if (!resultado.success) {
    for (const issue of resultado.issues) {
      const clave = issue.path?.[0]?.key;
      if (typeof clave === 'string' && clave !== 'respuestas') errores[clave] ??= issue.message;
    }
  }
  const respuestas = (borrador as { respuestas?: Record<string, string> }).respuestas ?? {};
  for (const s of PRUEBA_CONOCIMIENTO.secciones)
    for (const p of s.preguntas) if (!respuestas[p.numero]) errores[`p${p.numero}`] = 'Responde esta pregunta';
  return errores;
}
