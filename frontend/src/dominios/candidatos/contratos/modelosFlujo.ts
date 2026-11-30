import type { CitacionApi } from './modelosCandidatos';

export type EstadoNodoValidacion =
  | 'pendiente'
  | 'ejecutando'
  | 'reintentando'
  | 'completado'
  | 'detenido_error'
  | 'semillero'
  | 'omitido';

export type ModoSimulacionNodo =
  | 'exito_directo'
  | 'recuperar_en_reintento'
  | 'fallo_definitivo';

export interface CampoDestacadoNodo {
  etiqueta: string;
  valorExito: string;
  valorError: string;
}

export interface EvidenciaVisualNodo {
  entidadOficial: string;
  portalUrl: string;
  codigoRadicado: string;
  tituloCertificado: string;
  selloExito: string;
  selloError: string;
  observacionLegal: string;
}

export interface DefinicionNodoValidacion {
  id: string;
  orden: number;
  codigo: string;
  titulo: string;
  subtitulo: string;
  categoria: string;
  claveIcono: string;
  colorAcento: string;
  posicionX: number;
  posicionY: number;
  maxIntentos: number;
  duracionBaseMs: number;
  modoSimulacion: ModoSimulacionNodo;
  estado: EstadoNodoValidacion;
  intentoActual: number;
  duracionRealMs: number;
  resumenSalida: string;
  mensajeErrorTransitorio: string;
  mensajeFalloDefinitivo: string;
  camposDestacados: CampoDestacadoNodo[];
  evidenciaVisual: EvidenciaVisualNodo;
  payloadSalidaExito: Record<string, unknown>;
  payloadSalidaError: Record<string, unknown>;
  etiquetaEstadoVivo?: string;
  capturaUrl?: string;
  esCondicional?: boolean;
  esRama?: boolean;
}

export interface DatosCandidatoEscenario {
  nombre: string;
  cedula: string;
  edad: number;
  genero: string;
  licencia: string;
  experienciaAnios: number;
  fotoUrl: string;
  municipio: string;
  telefono: string;
  correo: string;
  eps: string;
  regimenEps: string;
  archivoHojaVida: string;
  urlHojaVida?: string;
  archivoPerfil: string;
  resumenPerfil: string;
  empresasPrevias: string[];
}

export type EnvioCorreo =
  | { estado: 'enviando' }
  | { estado: 'enviado'; yaEnviado: boolean }
  | { estado: 'error'; mensaje: string };

export type ContactoDetectado =
  | { estado: 'cargando' }
  | {
      estado: 'listo';
      correo?: string;
      telefono?: string;
      envio?: EnvioCorreo;
      envioWhatsapp?: EnvioCorreo;
      formulario?: { completado: boolean; cedula?: string; edad?: number };
    }
  | { estado: 'error'; mensaje: string };

export type CitacionNodo =
  | { estado: 'cargando' }
  | { estado: 'sin_citacion' }
  | { estado: 'bloqueada'; motivoBloqueo: string }
  | { estado: 'lista'; citacion: CitacionApi }
  | { estado: 'error'; mensaje: string };
