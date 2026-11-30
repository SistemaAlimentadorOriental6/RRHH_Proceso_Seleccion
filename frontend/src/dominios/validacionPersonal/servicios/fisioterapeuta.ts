import { pedirJson } from '../../candidatos/servicios/clienteRrhh';

export type DictamenFisioterapeuta = 'pendiente' | 'apto' | 'no_apto';

/** Dictamen del fisioterapeuta sobre una persona; sin registro previo llega como pendiente y sin observación. */
export interface ValoracionFisioterapeuta {
  postulacion_id: string;
  dictamen: DictamenFisioterapeuta;
  observacion: string;
  actualizada_en: string;
}

export function cargarValoracionFisioterapeuta(postulacionId: string): Promise<ValoracionFisioterapeuta> {
  return pedirJson<ValoracionFisioterapeuta>(`/api/postulaciones/${encodeURIComponent(postulacionId)}/fisioterapeuta`);
}

export function guardarValoracionFisioterapeuta(
  postulacionId: string,
  dictamen: DictamenFisioterapeuta,
  observacion: string
): Promise<ValoracionFisioterapeuta> {
  return pedirJson<ValoracionFisioterapeuta>(`/api/postulaciones/${encodeURIComponent(postulacionId)}/fisioterapeuta`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ dictamen, observacion })
  });
}
