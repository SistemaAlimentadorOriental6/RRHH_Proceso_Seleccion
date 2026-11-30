import { pedirJson } from '../../candidatos/servicios/clienteRrhh';

export type PruebaValorable = 'conocimiento' | 'tecnica';

/** Dictamen y observación guardados de una prueba; sin registro llegan vacíos. */
export interface ValoracionPrueba {
  postulacion_id: string;
  prueba: PruebaValorable;
  dictamen: '' | 'apto' | 'no_apto';
  observacion: string;
  actualizada_en: string;
}

const ruta = (postulacionId: string, prueba: PruebaValorable) =>
  `/api/postulaciones/${encodeURIComponent(postulacionId)}/valoracion/${prueba}`;

export function cargarValoracionPrueba(postulacionId: string, prueba: PruebaValorable): Promise<ValoracionPrueba> {
  return pedirJson<ValoracionPrueba>(ruta(postulacionId, prueba));
}

export function guardarValoracionPrueba(
  postulacionId: string,
  prueba: PruebaValorable,
  dictamen: 'apto' | 'no_apto',
  observacion: string
): Promise<ValoracionPrueba> {
  return pedirJson<ValoracionPrueba>(ruta(postulacionId, prueba), {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ dictamen, observacion })
  });
}
