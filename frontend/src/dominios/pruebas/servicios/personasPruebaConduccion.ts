import { pedirJson } from '../../candidatos/servicios/clienteRrhh';

export interface LicenciaCategoria {
  categoria: string;
  fecha_vencimiento?: string; // AAAA-MM-DD
}

/** Quien confirmó su cita para un día, tal como lo devuelve /api/citaciones/asistencia/dia. */
export interface PersonaCitada {
  postulacion_id: string;
  hora: string; // HH:MM
  nombre: string;
  cedula: string;
  telefono?: string;
  edad: number | null;
  foto_url?: string;
  licencias: LicenciaCategoria[];
  experiencia_conduccion_meses: number | null;
  empresas_conduccion: string[];
  vacante_id: string;
  vacante_titulo: string;
}

/** Personas que confirmaron su cita en la fecha (AAAA-MM-DD). */
export function cargarPersonasDelDia(fecha: string): Promise<PersonaCitada[]> {
  return pedirJson<PersonaCitada[]>(`/api/citaciones/asistencia/dia?fecha=${fecha}`);
}
