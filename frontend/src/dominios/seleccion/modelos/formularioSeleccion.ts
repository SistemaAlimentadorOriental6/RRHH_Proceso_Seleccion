import type { DivisionPolitica, Opcion } from "../servicios/divisionPolitica";

/** Tipos de respuesta: texto libre, número, fecha, lista desplegable o botones de una sola opción. */
export type TipoCampo = 'texto' | 'numero' | 'fecha' | 'seleccion' | 'opcion';

/** El campo solo se pregunta si `campo` tiene uno de estos `valores`. */
export interface Condicion {
  campo: string;
  valores: string[];
}

export interface Campo {
  clave: string;
  etiqueta: string;
  tipo: TipoCampo;
  requerido?: boolean;
  /** Opciones fijas del formulario. */
  opciones?: string[];
  /** Opciones que vienen de la lista de DIVIPOLA: departamentos, o municipios del departamento `depende`. */
  origen?: 'departamentos' | 'municipios';
  depende?: string;
  minimo?: number;
  maximo?: number;
  patron?: RegExp;
  mensajePatron?: string;
  si?: Condicion;
  /** Ocupa las dos columnas del formulario. */
  ancho?: boolean;
}

export interface Seccion {
  titulo: string;
  campos: Campo[];
}

const SI_NO = ['Sí', 'No'];
const OTRO = 'Otro';
const CORREO = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const CELULAR = /^\+?\d{7,15}$/;

/** Campo de detalle: aparece solo cuando la respuesta del padre es alguna de `valores`. */
const detalle = (clave: string, etiqueta: string, padre: string, valores: string[] = ['Sí']): Campo => ({
  clave,
  etiqueta,
  tipo: 'texto',
  si: { campo: padre, valores }
});

/** Par departamento + municipio: el municipio solo ofrece los del departamento elegido. */
const ubicacion = (claveDepto: string, etiquetaDepto: string, claveMunicipio: string, etiquetaMunicipio: string): Campo[] => [
  { clave: claveDepto, etiqueta: etiquetaDepto, tipo: 'seleccion', requerido: true, origen: 'departamentos' },
  { clave: claveMunicipio, etiqueta: etiquetaMunicipio, tipo: 'seleccion', requerido: true, origen: 'municipios', depende: claveDepto }
];

export const SECCIONES: Seccion[] = [
  {
    titulo: 'Identificación',
    campos: [
      { clave: 'numero_identificacion', etiqueta: 'Número de identificación', tipo: 'texto', requerido: true, patron: /^\d{5,12}$/, mensajePatron: 'Solo números (5 a 12 dígitos)' },
      ...ubicacion('departamento_expedicion', 'Departamento de expedición de la cédula', 'ciudad_expedicion', 'Ciudad de expedición de la cédula'),
      { clave: 'fecha_expedicion', etiqueta: 'Fecha de expedición', tipo: 'fecha', requerido: true },
      { clave: 'fecha_nacimiento', etiqueta: 'Fecha de nacimiento', tipo: 'fecha', requerido: true },
      { clave: 'edad', etiqueta: '¿Qué edad tiene?', tipo: 'numero', requerido: true, minimo: 16, maximo: 99 },
      ...ubicacion('departamento_nacimiento', 'Departamento de nacimiento', 'ciudad_nacimiento', 'Ciudad de nacimiento'),
      { clave: 'rh', etiqueta: 'RH (tipo de sangre)', tipo: 'seleccion', requerido: true, opciones: ['A+', 'A-', 'B+', 'B-', 'AB+', 'AB-', 'O+', 'O-'] }
    ]
  },
  {
    titulo: 'Datos personales',
    campos: [
      { clave: 'primer_apellido', etiqueta: 'Primer apellido', tipo: 'texto', requerido: true },
      { clave: 'segundo_apellido', etiqueta: 'Segundo apellido', tipo: 'texto' },
      { clave: 'primer_nombre', etiqueta: 'Primer nombre', tipo: 'texto', requerido: true },
      { clave: 'segundo_nombre', etiqueta: 'Segundo nombre', tipo: 'texto' },
      { clave: 'nombres_completos', etiqueta: 'Apellidos y nombres completos (primero apellidos y después nombres)', tipo: 'texto', requerido: true, ancho: true },
      { clave: 'estado_civil', etiqueta: 'Estado civil', tipo: 'seleccion', requerido: true, opciones: ['Soltero(a)', 'Casado(a)', 'Unión libre', 'Divorciado(a)', 'Viudo(a)'] },
      { clave: 'genero', etiqueta: 'Género', tipo: 'seleccion', requerido: true, opciones: ['Femenino', 'Masculino', 'No binario', 'Trans'] },
      { clave: 'orientacion', etiqueta: 'Orientación sexual', tipo: 'seleccion', requerido: true, opciones: ['Heterosexual', 'Homosexual', 'Bisexual', 'Prefiero no responder', OTRO] },
      detalle('orientacion_otro', 'Orientación sexual (otra)', 'orientacion', [OTRO]),
      { clave: 'victima_conflicto', etiqueta: '¿Es víctima del conflicto armado?', tipo: 'opcion', requerido: true, opciones: ['Sí', 'No', 'Prefiero no responder'] },
      { clave: 'grupo_etnico', etiqueta: '¿Se reconoce como parte de algún grupo étnico?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      detalle('grupo_etnico_cual', '¿Cuál?', 'grupo_etnico'),
      { clave: 'discapacidad', etiqueta: '¿Presenta alguna discapacidad?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      { clave: 'discapacidad_tipo', etiqueta: 'Tipo de discapacidad', tipo: 'seleccion', opciones: ['Física', 'Sensorial', 'Intelectual', 'Psicosocial', 'Múltiple', OTRO], si: { campo: 'discapacidad', valores: ['Sí'] } },
      detalle('discapacidad_otro', 'Tipo de discapacidad (otro)', 'discapacidad_tipo', [OTRO]),
      { clave: 'certificado_discapacidad', etiqueta: '¿Cuenta con certificado de discapacidad?', tipo: 'opcion', opciones: SI_NO, si: { campo: 'discapacidad', valores: ['Sí'] } }
    ]
  },
  {
    titulo: 'Cargo y contacto',
    campos: [
      { clave: 'cargo', etiqueta: 'Cargo al que se postula', tipo: 'seleccion', requerido: true, ancho: true, opciones: [
        'APRENDIZ ALMACEN', 'APRENDIZ MANTENIMIENTO', 'APRENDIZ OPERACIONES', 'APRENDIZ RECURSOS HUMANOS',
        'APRENDIZ SISTEMA DE GESTION INTEGRAL', 'AUXILIAR DE ALMACEN', 'AUXILIAR DE FLOTA', 'AUXILIAR DE INTEGRACION',
        'AUXILIAR DE MANTENIMIENTO Y RECEPCION DE FLOTA', 'AUXILIAR DE SERVICIO', 'AUXILIAR DE SERVICIOS',
        'AUXILIAR DE SERVICIOS GENERALES', 'FIBRERO', 'INSPECTOR DE CALIDAD', 'LAVADOR', 'LIDER DE MANTENIMIENTO',
        'LIDER DE SERVICIO', 'OFICIAL', 'OPERADOR', 'OPERADOR DE ALISTAMIENTO', 'OPERADOR DE DIAGNOSTICO',
        'OPERADOR EN FORMACION', 'OPERADOR MASTER', 'PRACTICANTE', 'PROMOTOR', 'REGULADOR VIA', 'TECNICO CARROCERO',
        'TECNICO CARROCERO SOLDADOR', 'TECNICO CMO SENIOR', 'TECNICO ELECTRICO Y ELECTRONICO', 'TECNICO ELECTROMECANICO',
        'TECNICO EN FORMACION', 'TECNICO EN LLANTAS', 'TECNICO NEUMATICO Y DE FRENOS', 'TECNICO REMANUFACTURA',
        'SEMILLERO', OTRO
      ] },
      detalle('cargo_otro', 'Cargo (otro)', 'cargo', [OTRO]),
      { clave: 'celular', etiqueta: 'Número de celular (si tiene un número adicional, agréguelo)', tipo: 'texto', requerido: true, patron: CELULAR, mensajePatron: 'Solo números, con 7 a 15 dígitos' },
      { clave: 'correo', etiqueta: 'Correo personal (e-mail)', tipo: 'texto', requerido: true, patron: CORREO, mensajePatron: 'Escribe un correo válido' },
      { clave: 'direccion', etiqueta: 'Dirección de residencia', tipo: 'texto', requerido: true, ancho: true },
      { clave: 'barrio', etiqueta: 'Barrio de residencia', tipo: 'texto', requerido: true },
      { clave: 'estrato', etiqueta: 'Estrato socioeconómico', tipo: 'seleccion', requerido: true, opciones: ['1', '2', '3', '4', '5', '6'] },
      ...ubicacion('departamento_residencia', 'Departamento de residencia', 'ciudad_residencia', 'Ciudad de residencia')
    ]
  },
  {
    titulo: 'Formación, transporte y licencia',
    campos: [
      { clave: 'formacion', etiqueta: '¿Qué formación académica tiene?', tipo: 'seleccion', requerido: true, opciones: ['Primaria', 'Bachillerato', 'Técnico', 'Tecnólogo', 'Profesional', 'Especialización o posgrado', 'Ninguna'] },
      { clave: 'estudia', etiqueta: '¿Estudia actualmente?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      detalle('estudia_detalle', '¿Qué estudia y en qué horario?', 'estudia', ['Sí']),
      { clave: 'transporte', etiqueta: '¿Qué medio de transporte tiene?', tipo: 'seleccion', requerido: true, opciones: ['Bicicleta', 'Moto', 'Carro', 'Transporte público'] },
      { clave: 'licencia', etiqueta: '¿Tiene licencia de conducción?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      { clave: 'tipo_licencia', etiqueta: '¿Qué tipo de licencia tiene?', tipo: 'seleccion', requerido: true, opciones: ['C2', 'C3', OTRO], si: { campo: 'licencia', valores: ['Sí'] } },
      detalle('tipo_licencia_otro', 'Tipo de licencia (otra)', 'tipo_licencia', [OTRO]),
      { clave: 'vigencia_licencia', etiqueta: 'Vigencia de la licencia (solo si tiene C2 o C3)', tipo: 'fecha', si: { campo: 'tipo_licencia', valores: ['C2', 'C3'] } },
      { clave: 'comparendos', etiqueta: '¿Tiene comparendos?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      { clave: 'cuanto_debe', etiqueta: '¿Cuánto debe en comparendos?', tipo: 'seleccion', requerido: true, opciones: ['Más de un millón', 'Menos de un millón', 'No aplica'] },
      { clave: 'acuerdo_pago', etiqueta: '¿Cuenta con acuerdo de pago?', tipo: 'seleccion', requerido: true, opciones: ['Sí', 'No', 'No aplica'] }
    ]
  },
  {
    titulo: 'Hogar y oferta',
    campos: [
      { clave: 'con_quien_vive', etiqueta: '¿Con quién vive?', tipo: 'texto', requerido: true, ancho: true },
      { clave: 'tiene_hijos', etiqueta: '¿Tiene hijos?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      { clave: 'cuantos_hijos', etiqueta: '¿Cuántos hijos tiene?', tipo: 'numero', requerido: true, minimo: 1, maximo: 20, si: { campo: 'tiene_hijos', valores: ['Sí'] } },
      { clave: 'como_se_entero', etiqueta: '¿Cómo se enteró de la oferta?', tipo: 'seleccion', requerido: true, ancho: true, opciones: ['Recomendado por alguien', 'Redes sociales', 'Portal de empleo', 'Página web de SAO6', OTRO] },
      detalle('como_se_entero_otro', '¿Cómo se enteró? (otro)', 'como_se_entero', [OTRO]),
      { clave: 'recomendado_por', etiqueta: 'Si es recomendado, ¿quién lo recomendó? (nombre completo)', tipo: 'texto', requerido: true, ancho: true, si: { campo: 'como_se_entero', valores: ['Recomendado por alguien'] } }
    ]
  },
  {
    titulo: 'Salud, dotación y familia',
    campos: [
      { clave: 'eps', etiqueta: '¿Qué EPS tiene?', tipo: 'seleccion', requerido: true, opciones: ['SURA', 'NUEVA EPS', 'SALUD TOTAL', 'SANITAS', 'COOSALUD', 'MUTUALSER', OTRO] },
      detalle('eps_otro', 'EPS (otra)', 'eps', [OTRO]),
      { clave: 'fondo_pension', etiqueta: '¿Qué fondo de pensión tiene?', tipo: 'seleccion', requerido: true, opciones: ['PROTECCION', 'PORVENIR', 'COLFONDOS', 'COLPENSIONES', 'APRENDIZ', 'SKANDIA', 'NO TIENE AFP'] },
      { clave: 'enfermedad', etiqueta: '¿Padece de alguna enfermedad?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      detalle('enfermedad_cual', '¿Cuál enfermedad padece?', 'enfermedad'),
      { clave: 'medicamento', etiqueta: '¿Toma algún medicamento?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      detalle('medicamento_cual', '¿Cuál medicamento toma?', 'medicamento'),
      { clave: 'cirugia', etiqueta: '¿Le han realizado alguna cirugía?', tipo: 'opcion', requerido: true, opciones: SI_NO },
      detalle('cirugia_cual', '¿Qué cirugía le han realizado?', 'cirugia'),
      { clave: 'talla_camisa', etiqueta: 'Talla de camisa', tipo: 'seleccion', requerido: true, opciones: ['XS', 'S', 'M', 'L', 'XL', 'XXL'] },
      { clave: 'talla_pantalon', etiqueta: 'Talla de pantalón', tipo: 'numero', requerido: true, minimo: 20, maximo: 60 },
      { clave: 'talla_botas', etiqueta: 'Talla de botas', tipo: 'numero', requerido: true, minimo: 30, maximo: 50 },
      { clave: 'familiares_sao6', etiqueta: '¿Tiene familiares que laboren en SAO6?', tipo: 'opcion', requerido: true, opciones: SI_NO }
    ]
  }
];

const todosLosCampos = SECCIONES.flatMap((s) => s.campos);
const porClave = new Map(todosLosCampos.map((c) => [c.clave, c]));

/** Un campo se muestra si su condición se cumple y, si depende de otro, ese también se muestra. */
export function esVisible(campo: Campo, respuestas: Record<string, string>): boolean {
  if (!campo.si) return true;
  const padre = porClave.get(campo.si.campo);
  return !!padre && esVisible(padre, respuestas) && campo.si.valores.includes(respuestas[campo.si.campo] ?? '');
}

export function camposVisibles(campos: Campo[], respuestas: Record<string, string>): Campo[] {
  return campos.filter((c) => esVisible(c, respuestas));
}

const normalizarTexto = (texto: string) =>
  texto.normalize('NFD').replace(/[̀-ͯ]/g, '').toUpperCase();

/**
 * Traduce la EPS que reporta ADRES (p. ej. "EPS SURA S.A.") a una opción del formulario.
 * Si ninguna coincide, la EPS va en "Otro" con el nombre tal como llegó.
 */
export function epsParaFormulario(eps: string): Record<string, string> {
  const nombre = normalizarTexto(eps);
  const opcion = porClave.get('eps')?.opciones?.find((o) => o !== OTRO && nombre.includes(normalizarTexto(o)));
  return opcion ? { eps: opcion } : { eps: OTRO, eps_otro: eps };
}

/** Opciones que se ofrecen en un campo de selección o de botones. Las de DIVIPOLA llegan cuando se carga la lista. */
export function opcionesDe(campo: Campo, respuestas: Record<string, string>, division: DivisionPolitica | null): Opcion[] {
  if (campo.origen === 'departamentos') return division?.departamentos ?? [];
  if (campo.origen === 'municipios') {
    const departamento = respuestas[campo.depende ?? ''] ?? '';
    if (!departamento) return [];
    return (division?.municipios ?? [])
      .filter((m) => m.codigo.startsWith(departamento))
      .map((m) => ({ valor: m.codigo, etiqueta: m.nombre }));
  }
  return (campo.opciones ?? []).map((o) => ({ valor: o, etiqueta: o }));
}

/** Errores de los campos dados (solo los que se muestran); clave = campo. */
export function erroresDeCampos(
  campos: Campo[],
  respuestas: Record<string, string>,
  division: DivisionPolitica | null
): Record<string, string> {
  const errores: Record<string, string> = {};
  for (const campo of camposVisibles(campos, respuestas)) {
    const error = errorDe(campo, respuestas[campo.clave], opcionesDe(campo, respuestas, division));
    if (error) errores[campo.clave] = error;
  }
  return errores;
}

function errorDe(campo: Campo, valor: string | undefined, opciones: Opcion[]): string | null {
  // Los campos numéricos llegan como número desde el input: se trabaja siempre con texto.
  const texto = String(valor ?? '').trim();
  if (!texto) return campo.requerido ? 'Responde esta pregunta' : null;
  if ((campo.tipo === 'seleccion' || campo.tipo === 'opcion') && !opciones.some((o) => o.valor === texto)) {
    return 'Elige una opción de la lista';
  }
  if (campo.tipo === 'numero') {
    const n = Number(texto);
    if (!Number.isInteger(n) || n < (campo.minimo ?? 0) || n > (campo.maximo ?? Infinity)) {
      return `Escribe un número entre ${campo.minimo ?? 0} y ${campo.maximo ?? '∞'}`;
    }
  }
  if (campo.tipo === 'fecha' && Number.isNaN(Date.parse(texto))) return 'Fecha no válida';
  if (campo.patron && !campo.patron.test(texto)) return campo.mensajePatron ?? 'Revisa este dato';
  return null;
}
