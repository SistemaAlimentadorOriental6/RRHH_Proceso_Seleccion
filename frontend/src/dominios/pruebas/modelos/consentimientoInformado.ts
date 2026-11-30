/** Formato de consentimiento informado de SAO6 para validar la información del proceso de selección. */

export const LUGAR_CONSENTIMIENTO = 'Medellín';

/** Texto de autorización; el nombre y la cédula se insertan donde corresponde. */
export const autorizacionConsentimiento = (nombre: string, cedula: string) =>
  `Yo, ${nombre || '________________'}, identificado(a) con Cédula de Ciudadanía N° ${cedula || '__________'}, siendo consciente del contenido del art. 15 de la C.P.C., del artículo 62 - Numeral 1 "Código Sustantivo del Trabajo", ley 1581 de 2012 y decreto 1377 de 2013, de manera libre y voluntaria, sin ningún tipo de presión indebida autorizo a la compañía SAO6 S.A.S. y a quien ella autorice (persona natural y/o jurídica), a validar la veracidad de la información suministrada documental y/o verbal durante el proceso de selección en el cual me encuentro participando. Además manifiesto igualmente que se dieron a conocer mis derechos y obligaciones durante el proceso y por tanto refiero estar totalmente de acuerdo en dar continuidad al mismo. La validación referente a: bases públicas, semipúblicas y privadas.`;

/** El numeral 1 es el propósito que se marca en el formato; aquí van del 2 en adelante. */
export const NUMERALES_CONSENTIMIENTO = [
  'Que los resultados de los estudios son totalmente confidenciales y solo serán conocidos por quien realiza el proceso y por quien en calidad de jefe directo designe la compañía. Salvo requerimiento de autoridad competente, NO autorizo la publicación de estos estudios ni resultados con terceros no partícipes del proceso sin mi conocimiento y consentimiento.',
  'Que SAO6 S.A.S. no realiza procedimientos judiciales, únicamente pruebas técnicas de verificación, partiendo del análisis de la información recopilada de quien aporta.',
  'SAO6 S.A.S. me ha informado que los resultados de este estudio serán manipulados con absoluta reserva, prevaleciendo los derechos fundamentales de la persona evaluada en cuanto a su dignidad y privacidad, por lo cual no procede la publicación de forma total o parcial de los resultados SIN LA RESPECTIVA AUTORIZACIÓN QUE TRATA EL NUMERAL DOS DE ESTE DOCUMENTO.',
  'Que de acuerdo a la ley 1581 de 2012 esta información tendrá tratamiento de datos sensibles y será albergada en un espacio controlado durante mi permanencia en la organización y hasta dos años después de mi retiro de la misma.',
  'He sido informado que, para la realización de este proceso de seguridad, es necesario mi autorización para que sean verificados los datos personales, laborales y de referencia que he aportado a la compañía y así mismo todos los datos que con mi nombre y cédula registren en bases de datos públicas, semipúblicas y privadas.',
];

export type PropositoConsentimiento = 'ingreso' | 'otro';

export interface Consentimiento {
  fecha: string; // AAAA-MM-DD
  nombre: string;
  cedula: string;
  proposito: PropositoConsentimiento;
  propositoOtro: string;
  acepta: boolean;
  firma: string; // imagen PNG en data URL; vacía si no ha firmado
}

/** Errores por campo; vacío si el formato está completo. */
export function validarConsentimiento(c: Consentimiento): Record<string, string> {
  const errores: Record<string, string> = {};
  if (!c.fecha) errores.fecha = 'Indica la fecha';
  if (c.nombre.trim().length < 3) errores.nombre = 'Escribe el nombre completo';
  if (!/^\d{5,12}$/.test(c.cedula.trim())) errores.cedula = 'Cédula: solo números (5 a 12 dígitos)';
  if (c.proposito === 'otro' && c.propositoOtro.trim().length < 3) errores.propositoOtro = 'Indica cuál';
  if (!c.acepta) errores.acepta = 'Debes aceptar para continuar';
  if (!c.firma) errores.firma = 'Firma en el recuadro';
  return errores;
}
