import { pedirJson } from '../../candidatos/servicios/clienteRrhh';

/** Guarda el formulario de selección (POST /api/formulario-seleccion). El servidor valida y calcula la edad. */
/** Lo que la cuenta de candidato ya envió (GET /api/formulario-seleccion). */
export interface FormularioEnviado {
  enviado: boolean;
  registrado_en?: string;
  respuestas?: Record<string, string>;
}

/** Un formulario enviado, visto por RRHH (GET /api/formulario-seleccion/resultados). */
export interface FormularioRegistrado {
  id: string;
  registrado_en: string;
  respuestas: Record<string, string>;
}

export function cargarResultadosFormularioSeleccion(): Promise<FormularioRegistrado[]> {
  return pedirJson<FormularioRegistrado[]>('/api/formulario-seleccion/resultados');
}

export function cargarFormularioSeleccion(): Promise<FormularioEnviado> {
  return pedirJson<FormularioEnviado>('/api/formulario-seleccion');
}

export function enviarFormularioSeleccion(respuestas: Record<string, unknown>): Promise<{ id: string }> {
  // El servidor espera texto en todas las respuestas; los números de los inputs se pasan a texto.
  const textos = Object.fromEntries(Object.entries(respuestas).map(([clave, valor]) => [clave, String(valor ?? '')]));
  return pedirJson<{ id: string }>('/api/formulario-seleccion', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ respuestas: textos })
  });
}
