/** Una sección de la página de carga de documentos. */
export interface SeccionDocumento {
  tipo: string;
  titulo: string;
  ayuda: string;
  /** La persona puede subir varios archivos (si no, subir otro reemplaza el anterior). */
  multiple: boolean;
  /** No bloquea el avance si falta. */
  opcional?: boolean;
}

/** El orden y los textos son los de la solicitud de RRHH; los `tipo` son los que acepta el servidor. */
export const SECCIONES_DOCUMENTOS: readonly SeccionDocumento[] = [
  { tipo: 'cedula', titulo: 'Cédula de ciudadanía', ayuda: 'Por ambos lados, escaneada al 150 % o al 100 %.', multiple: false },
  {
    tipo: 'certificados_laborales',
    titulo: 'Certificados laborales',
    ayuda: 'De tus últimos empleos. Si tu experiencia es independiente, anexa la matrícula de propiedad del vehículo.',
    multiple: true
  },
  {
    tipo: 'certificados_estudio',
    titulo: 'Certificaciones de estudios',
    ayuda: 'Primaria, bachiller, técnico, profesional, cursos y seminarios.',
    multiple: true
  },
  {
    tipo: 'eps',
    titulo: 'Certificado de afiliación a la EPS',
    ayuda: 'No es válido el certificado ADRES.',
    multiple: false
  },
  {
    tipo: 'afp',
    titulo: 'Certificado de afiliación a fondo de pensiones (AFP)',
    ayuda: 'Si nunca has cotizado pensión, no es necesario.',
    multiple: false,
    opcional: true
  },
  {
    tipo: 'semanas_cotizadas',
    titulo: 'Certificado de semanas cotizadas',
    ayuda: 'El que expide tu fondo de pensión.',
    multiple: false
  },
  { tipo: 'licencia', titulo: 'Licencia de conducción', ayuda: 'Por ambos lados.', multiple: false },
  { tipo: 'hoja_vida', titulo: 'Hoja de vida', ayuda: 'Actualizada y en PDF.', multiple: false },
  {
    tipo: 'referencia_personal',
    titulo: 'Carta de referencia personal',
    ayuda: 'De una persona particular que te conozca y pueda recomendarte.',
    multiple: false
  },
  {
    tipo: 'referencia_familiar',
    titulo: 'Carta de referencia familiar',
    ayuda: 'De un pariente cercano que pueda recomendarte.',
    multiple: false
  }
];

export const MAX_BYTES_DOCUMENTO = 40 * 1024 * 1024;

/** Lo que devuelve el servidor por cada archivo cargado. */
export interface DocumentoCargado {
  id: string;
  tipo: string;
  nombre: string;
  bytes: number;
  subido_en: string;
}

/** Tamaño legible: "2,4 MB". */
export function formatearBytes(bytes: number): string {
  if (bytes < 1024 * 1024) return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  return `${(bytes / (1024 * 1024)).toLocaleString('es-CO', { maximumFractionDigits: 1 })} MB`;
}

/** Mensaje si el archivo no se puede subir; vacío si está bien. El servidor vuelve a validar. */
export function errorDeArchivo(archivo: File): string {
  if (archivo.type !== 'application/pdf' && !archivo.name.toLowerCase().endsWith('.pdf')) return 'El archivo debe ser un PDF.';
  if (archivo.size > MAX_BYTES_DOCUMENTO) return 'El archivo supera los 40 MB.';
  if (archivo.size === 0) return 'El archivo está vacío.';
  return '';
}
