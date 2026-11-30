import { pedirJson } from '../../candidatos/servicios/clienteRrhh';
import type { Consentimiento } from '../modelos/consentimientoInformado';

/** Consentimiento ya firmado, tal como lo devuelve el servidor. */
export interface ConsentimientoGuardado {
  id: string;
  lugar: string;
  fecha: string; // AAAA-MM-DD
  nombre: string;
  cedula: string;
  proposito: 'ingreso' | 'otro';
  proposito_otro?: string;
  url_pdf?: string; // URL del PDF en Amazon S3
  firma?: string; // solo registros heredados previos a S3
  firmado_en: string;
}

export interface EstadoConsentimiento {
  firmado: boolean;
  consentimiento?: ConsentimientoGuardado;
}

/** Todos los consentimientos firmados (solo RRHH), los más recientes primero. */
export function cargarResultadosConsentimiento(): Promise<ConsentimientoGuardado[]> {
  return pedirJson<ConsentimientoGuardado[]>('/api/consentimiento-informado/resultados');
}

/** Si la persona de la sesión ya firmó (solo se sabe cuando la cuenta tiene cédula, como la de candidato). */
export function cargarConsentimiento(): Promise<EstadoConsentimiento> {
  return pedirJson<EstadoConsentimiento>('/api/consentimiento-informado');
}

export function enviarConsentimiento(c: Consentimiento): Promise<EstadoConsentimiento> {
  return pedirJson<EstadoConsentimiento>('/api/consentimiento-informado', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      fecha: c.fecha,
      nombre: c.nombre,
      cedula: c.cedula,
      proposito: c.proposito,
      proposito_otro: c.propositoOtro,
      acepta: c.acepta,
      firma: c.firma,
    }),
  });
}
