/** División político-administrativa de Colombia (DIVIPOLA), del conjunto 82di-kkh9 de datos.gov.co. */
const URL_DIVIPOLA = 'https://www.datos.gov.co/api/v3/views/82di-kkh9/query.json';

export interface Opcion {
  valor: string;
  etiqueta: string;
}

export interface Municipio {
  /** Código DIVIPOLA de 5 dígitos; los 2 primeros son el código del departamento. */
  codigo: string;
  nombre: string;
}

export interface DivisionPolitica {
  /** valor: código del departamento (2 dígitos). */
  departamentos: Opcion[];
  municipios: Municipio[];
}

interface FilaDivipola {
  cod_mpio: string;
  dpto: string;
  nom_mpio: string;
}

const ARTICULOS = new Set(['de', 'del', 'la', 'las', 'los', 'y']);

/** "ANTIOQUIA" -> "Antioquia"; "SANTA FÉ DE ANTIOQUIA" -> "Santa Fé de Antioquia". */
export function formatearNombre(texto: string): string {
  return texto
    .toLowerCase()
    .split(' ')
    .map((palabra, i) => (i > 0 && ARTICULOS.has(palabra) ? palabra : palabra.charAt(0).toUpperCase() + palabra.slice(1)))
    .join(' ');
}

/** Convierte las filas de la API en departamentos y municipios ordenados por nombre. Ignora filas sin código. */
export function dividirDivipola(filas: FilaDivipola[]): DivisionPolitica {
  const departamentos = new Map<string, string>();
  const municipios: Municipio[] = [];
  for (const fila of filas) {
    if (!fila.cod_mpio || !fila.nom_mpio || !fila.dpto) continue;
    const codigo = fila.cod_mpio.padStart(5, '0');
    const departamento = codigo.slice(0, 2);
    if (!departamentos.has(departamento)) departamentos.set(departamento, formatearNombre(fila.dpto));
    municipios.push({ codigo, nombre: formatearNombre(fila.nom_mpio) });
  }
  return {
    departamentos: [...departamentos]
      .map(([valor, etiqueta]) => ({ valor, etiqueta }))
      .sort((a, b) => a.etiqueta.localeCompare(b.etiqueta, 'es')),
    municipios: municipios.sort((a, b) => a.nombre.localeCompare(b.nombre, 'es'))
  };
}

let cache: Promise<DivisionPolitica> | null = null;

/** Descarga la lista una sola vez por carga de página. Si falla, la siguiente llamada vuelve a intentarlo. */
export function cargarDivisionPolitica(): Promise<DivisionPolitica> {
  cache ??= pedirDivipola();
  return cache;
}

async function pedirDivipola(): Promise<DivisionPolitica> {
  try {
    const respuesta = await fetch(URL_DIVIPOLA);
    if (!respuesta.ok) throw new Error(`La lista de municipios respondió ${respuesta.status}`);
    const filas: unknown = await respuesta.json();
    if (!Array.isArray(filas)) throw new Error('La lista de municipios llegó en un formato inesperado');
    return dividirDivipola(filas as FilaDivipola[]);
  } catch (error) {
    cache = null;
    throw error;
  }
}
