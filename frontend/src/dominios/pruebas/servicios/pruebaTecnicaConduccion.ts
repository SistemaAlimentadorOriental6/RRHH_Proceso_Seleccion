import { pedirJson } from '../../candidatos/servicios/clienteRrhh';

/** Lo que RRHH registra del formato de una persona citada (POST /api/pruebas-conduccion). */
export interface EnvioPruebaConduccion {
  postulacion_id: string;
  nombres: string;
  fecha_prueba: string; // AAAA-MM-DD
  telefono: string;
  cedula: string;
  edad: number;
  categoria_licencia: string;
  vencimiento_licencia: string; // AAAA-MM-DD
  anos_experiencia: number;
  empresas: string;
  vehiculos: string;
  criterios: Record<string, 'SI' | 'NO'>; // número de criterio -> respuesta
  estado_emocional: string[];
}

export interface CriterioPruebaConduccion {
  numero: number;
  texto: string;
  resultado: 'SI' | 'NO';
}

/** Un formato ya diligenciado, tal como lo devuelve el servidor. */
export interface PruebaConduccion {
  id: string;
  postulacion_id: string;
  nombres: string;
  fecha_prueba: string;
  telefono: string;
  edad: number;
  categoria_licencia: string;
  vencimiento_licencia: string;
  anos_experiencia: number;
  empresas: string;
  vehiculos: string;
  registrada_en: string;
  criterios: CriterioPruebaConduccion[];
  estado_emocional: string[];
}

/** Formatos ya diligenciados de las personas confirmadas para la fecha (AAAA-MM-DD). */
export function cargarPruebasConduccionDelDia(fecha: string): Promise<PruebaConduccion[]> {
  return pedirJson<PruebaConduccion[]>(`/api/pruebas-conduccion?fecha=${fecha}`);
}

export function enviarPruebaConduccion(envio: EnvioPruebaConduccion): Promise<PruebaConduccion> {
  return pedirJson<PruebaConduccion>('/api/pruebas-conduccion', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(envio)
  });
}
