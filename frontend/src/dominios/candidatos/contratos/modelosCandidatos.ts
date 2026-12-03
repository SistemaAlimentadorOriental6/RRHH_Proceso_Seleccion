export type EstadoCarga = 'inicial' | 'cargando' | 'listo' | 'error';

export type IdEtapa =
  | 'perfil'
  | 'genero'
  | 'reintegro'
  | 'runt'
  | 'simit'
  | 'adres'
  | 'procuraduria'
  | 'sarlaft'
  | 'ofac'
  | 'ia';

export const ORDEN_ETAPAS: readonly IdEtapa[] = [
  'perfil',
  'genero',
  'reintegro',
  'adres',
  'runt',
  'simit',
  'procuraduria',
  'sarlaft',
  'ofac',
  'ia'
];

export const ETAPAS_NUCLEO: readonly IdEtapa[] = ['genero', 'reintegro', 'adres', 'runt', 'simit'];

export const ETIQUETA_ETAPA: Record<IdEtapa, string> = {
  perfil: 'Perfil y hoja de vida',
  genero: 'Género',
  reintegro: 'Reintegro',
  runt: 'RUNT',
  simit: 'SIMIT',
  adres: 'EPS (ADRES)',
  procuraduria: 'Procuraduría',
  sarlaft: 'SARLAFT ONU',
  ofac: 'OFAC',
  ia: 'Validación con IA'
};

export type EstadoEtapa =
  | 'ejecutando'
  | 'reintentando'
  | 'ok'
  | 'rechazado'
  | 'semillero'
  | 'alerta'
  | 'error'
  | 'omitida';

export type FaseCandidato = 'en_cola' | 'analizando' | 'completo';
export type Clasificacion = 'reclutado_p1' | 'semillero' | 'descartado';
export type Veredicto =
  | 'en_cola'
  | 'analizando'
  | 'apto'
  | 'semillero'
  | 'no_apto'
  | 'pendiente'
  | 'omitido';

/** Por qué no se consultó ninguna fuente: la cédula ya estaba registrada. */
export interface OmisionApi {
  motivo: 'postulacion_previa' | 'validacion_previa' | 'validacion_en_curso';
  fecha: string;
  postulacion_id?: string;
  oferta_titulo?: string;
}
export type FiltroCandidatos = 'todos' | 'reclutamiento' | 'aptos' | 'semilleros' | 'pendientes' | 'no_aptos';
export type OrdenCandidatos = 'defecto' | 'ultimo_analisis' | 'mayor_score' | 'menor_score' | 'reciente' | 'indice' | 'nombre';

export interface ResumenKpis {
  postulados: number;
  personas_unicas?: number;
  aptos: number;
  reclutados_p1?: number;
  semilleros: number;
  pendientes: number;
  en_pausa?: number;
  no_aptos: number;
}

export interface VacanteCatalogo {
  id: string;
  id_clave: string;
  slug: string;
  titulo: string;
  origen: 'computrabajo' | 'correo' | 'carpeta';
  url_candidatos: string;
  activa_portal: boolean;
  excluida: boolean;
  procesada: boolean;
  total_inscritos_portal: number | null;
  estado_conteo: 'pendiente' | 'ok' | 'error' | string;
  error_conteo: string | null;
  ultima_sincronizacion_en: string | null;
  resumen: ResumenKpis | null;
}

export interface GrupoVacantesCatalogo {
  slug: string;
  titulo: string;
  ids_miembros: string[];
  total_vacantes: number;
  total_inscritos_portal: number | null;
  conteos_completos: boolean;
  resumen: ResumenKpis;
}

export interface EstadoSincronizacion {
  en_curso: boolean;
  iniciada_en?: string | null;
  ultima_en?: string | null;
  error?: string | null;
  // Ventanas programadas: solo Computrabajo está sujeto a ellas (correo y validadores siguen 24/7).
  modo?: string; // "programado"
  en_ventana?: boolean;
  ventana_actual?: string | null;
  proxima_ventana_en?: string | null; // ISO UTC
  horarios?: string[]; // ["08:00", "12:00", "17:00"]
  dias_habiles?: string[]; // ["lunes", ..., "viernes"]
  zona_horaria?: string; // "America/Bogota"
  permite_manual?: boolean; // false en modo estricto
}

export interface CatalogoVacantesRespuesta {
  vacantes: VacanteCatalogo[];
  grupos: GrupoVacantesCatalogo[];
  sincronizacion: EstadoSincronizacion;
  etag?: string | null;
  sinCambios?: boolean;
}

/** Representación unificada en el catálogo visual (vacante real o grupo). */
export interface ElementoCatalogoVista {
  id: string;
  slug: string;
  titulo: string;
  esGrupo: boolean;
  origen?: 'computrabajo' | 'correo' | 'carpeta';
  idsMiembros: string[];
  totalInscritos: number | null;
  totalCorreo: number;
  conteosCompletos: boolean;
  excluida: boolean;
  procesada: boolean;
  errorConteo: string | null;
  resumen: ResumenKpis;
}

export interface EvaluacionIaApi {
  score_total: number;
  score_experiencia: number;
  score_conduccion_normativo: number;
  score_estabilidad: number;
  score_afinidad: number;
  dictamen: string;
  por_que_es_el_hombre?: string;
  fortalezas?: string[];
  alerta?: string;
  nivel_educativo?: string;
  anos_experiencia?: number;
  habilidades?: string[];
  observaciones?: string;
  just_experiencia?: string;
  just_normativo?: string;
  just_estabilidad?: string;
  just_afinidad?: string;
  inconsistencias?: string[];
  experiencia?: { empresa: string; cargo: string; periodo?: string; duracion?: string; descripcion?: string }[];
  modelo?: string;
  evaluado_en?: string;
}

export interface PostulacionRelacionada {
  postulacion_id: string;
  oferta_id: string;
  oferta_titulo: string;
  origen: 'computrabajo' | 'correo' | 'carpeta';
  clasificacion?: Clasificacion;
  estado_proceso?: string;
}

export interface CandidatoApi {
  analizado_en?: string;
  identidad_estable?: string;
  postulacion_id?: string;
  persona_id?: string;
  /** Marca del usuario actual: ya revisó a esta persona. */
  visto?: boolean;
  /** Citación a entrevista por WhatsApp (ausente si aún no se crea). */
  citacion?: { estado: string; invitada_en?: string; comunicada: boolean };
  oferta_id?: string;
  oferta_titulo?: string;
  origen?: 'computrabajo' | 'correo' | 'carpeta';
  indice: number;
  slug_unico?: string;
  slug?: string;
  nombre: string;
  cedula: string;
  url_detalle: string;
  foto_url?: string;
  ruta_pdf?: string;
  ruta_cv_original?: string;
  ruta_perfil_pdf?: string;
  genero?: string;
  edad?: number;
  sarlaft_onu?: { alerta: boolean; detalles: string } & Record<string, unknown>;
  ofac?: { alerta: boolean; estado: string; detalles?: string } & Record<string, unknown>;
  procuraduria?: { alerta: boolean; estado: string; detalles?: string } & Record<string, unknown>;
  adres?: ({ eps: string; regimen: string; municipio: string; departamento: string } & Record<string, unknown>) | null;
  runt?: ({ categorias_activas?: string[] | null } & Record<string, unknown>) | null;
  simit?: Record<string, unknown> | null;
  reintegro?: {
    estado: string;
    alerta: boolean;
    detalles?: string;
    estado_empleado?: string;
    cargo?: string;
    fecha_ingreso?: string;
    fecha_retiro?: string;
    sanciones?: string;
    registros?: number;
  } | null;
  capturas?: Partial<Record<IdEtapa, string>>;
  es_apto: boolean;
  clasificacion?: Clasificacion;
  omision?: OmisionApi | null;
  error_proceso?: string;
  tipo_error_proceso?: 'transitorio' | 'datos_revision' | '';
  reintentos_tecnicos?: number;
  proximo_reintento_en?: string | null;
  estado_proceso?:
    | 'esperando_datos'
    | 'sin_contacto'
    | 'datos_recibidos'
    | 'solicitud_vencida'
    | 'identidad_en_revision';
  evaluacion_idoneidad?: {
    es_apto: boolean;
    genero: string;
    cumple_genero: boolean;
    cumple_eps: boolean;
    detalle_eps: string;
    cumple_runt: boolean;
    detalle_runt: string;
    cumple_simit: boolean;
    detalle_simit: string;
    motivos_descarte: string[] | null;
    descarte_temprano?: boolean;
    verificacion_pendiente?: boolean;
    regla_version?: number;
    clasificacion?: Clasificacion;
    semillero?: ('edad' | 'adres' | 'runt' | 'simit')[];
  };
  evaluacion_ia?: EvaluacionIaApi;
  postulaciones_relacionadas?: PostulacionRelacionada[];
  cache?: boolean;
}

export interface EtapaCandidato {
  estado: EstadoEtapa;
  detalle?: string;
  ms?: number;
  reintentos: number;
  captura?: string;
}

export type NivelLinea = 'info' | 'ok' | 'warn' | 'error';

export interface LineaRegistro {
  id: number;
  hora: string;
  etapa: IdEtapa | 'general';
  nivel: NivelLinea;
  texto: string;
}

export interface CandidatoEnVivo {
  identidadEstable: string;
  postulacionId: string | null;
  slugUnico: string;
  slugLegacy: string;
  ofertaId: string;
  ofertaTitulo: string;
  origen: 'computrabajo' | 'correo' | 'carpeta';
  indice: number;
  nombre: string;
  cedula: string;
  urlDetalle: string;
  fotoUrl: string;
  fase: FaseCandidato;
  etapas: Partial<Record<IdEtapa, EtapaCandidato>>;
  registro: LineaRegistro[];
  resultado: CandidatoApi | null;
  desdeCache: boolean;
  terminadoEn: number | null;
}

export type FiltroVisto = 'todos' | 'no_vistos' | 'vistos';
export type FiltroComunicado = 'todos' | 'comunicados' | 'sin_comunicar';

export interface ConsultaCandidatosParams {
  filtro?: FiltroCandidatos;
  deduplicar_persona?: boolean;
  busqueda?: string;
  orden?: OrdenCandidatos;
  limite?: number;
  offset?: number;
  incluir_cv?: boolean;
  visto?: FiltroVisto;
  comunicado?: FiltroComunicado;
}

export interface PaginaCandidatosRespuesta {
  alcance: { tipo: 'vacante' | 'grupo' | 'global' | 'transversal'; id: string; titulo: string };
  paginacion: { total: number; limite: number; offset: number; hay_mas: boolean };
  kpis: ResumenKpis;
  items: CandidatoApi[];
  etag: string | null;
  sinCambios: boolean;
}

export type EstadoAnalisis =
  | 'inactivo'
  | 'conectando'
  | 'en_espera'
  | 'en_curso'
  | 'reconectando'
  | 'completado'
  | 'cancelado'
  | 'error';

export interface ResumenAnalisis {
  descubiertos: number;
  procesados: number;
  cache: number;
  aptos: number;
  no_aptos: number;
  semilleros: number;
  errores: number;
  pendientes: number;
  descartes_tempranos: number;
  omitidos?: number;
  listado_completo: boolean;
}

export const RESUMEN_VACIO: ResumenAnalisis = {
  descubiertos: 0,
  procesados: 0,
  cache: 0,
  aptos: 0,
  no_aptos: 0,
  semilleros: 0,
  errores: 0,
  pendientes: 0,
  descartes_tempranos: 0,
  listado_completo: false
};

export interface JobAnalisisApi {
  id: string;
  oferta_id: string;
  titulo: string;
  estado: 'en_curso' | 'completado' | 'cancelado' | 'error';
  resumen?: Partial<ResumenAnalisis>;
}

export interface OpcionesIniciarAnalisis {
  forzar?: boolean;
  completo?: boolean;
  limite?: number;
  solo_ficha?: string;
  /** Revalida con los datos y la hoja de vida ya guardados (BD/S3), sin abrir Computrabajo. */
  solo_local?: boolean;
  clave_idempotencia?: string;
}

export interface ResultadoInicioAnalisis {
  creado: boolean;
  job: JobAnalisisApi;
  pendientes_ofertas?: string[];
}

export interface ContactoCandidatoApi {
  correo?: string;
  telefono?: string;
}

export interface SolicitudDatosApi extends ContactoCandidatoApi {
  correo_enviado: boolean;
  ya_enviado?: boolean;
  whatsapp_enviado?: boolean;
  whatsapp_ya_enviado?: boolean;
  whatsapp_error?: string;
  mensaje: string;
}

export interface EstadoSolicitudApi {
  existe: boolean;
  estado?: string;
  correo?: string;
  telefono?: string;
  envio_correo?: 'enviada' | 'fallida' | 'pendiente';
  envio_whatsapp?: 'enviada' | 'fallida' | 'pendiente';
  completada: boolean;
  cedula?: string;
  edad?: number;
}

export type EstadoCitacionApi = CitacionApi | { estado: 'sin_citacion'; motivoBloqueo?: string };

export interface CitacionApi {
  motivoBloqueo?: string;
  id: string;
  estado: string;
  fechaTexto: string;
  horaTexto: string;
}

export interface MensajeConversacionApi {
  sentido: 'saliente' | 'entrante';
  tipo: 'plantilla' | 'texto' | 'boton';
  texto: string;
  creadoEn: string;
}

export interface SolicitudDatosPublica {
  estado: 'pendiente' | 'completada' | 'vencida' | 'invalida';
  nombre?: string;
  correo?: string;
  cargo?: string;
  vence_en?: string;
  politica_version?: string;
  edad_minima?: number;
  error?: string;
}

export interface DatosCandidatoEnvio {
  cedula: string;
  fecha_nacimiento: string;
  autoriza: boolean;
  politica_version: string;
}

export interface RespuestaEnvioDatos {
  ok?: boolean;
  estado?: string;
  error?: string;
  campos?: Record<string, string>;
}

export interface ResumenReanalisis {
  version: number;
  total: number;
  reanalizar: { postulacion_id: string; nombre: string; regla_version: number; motivo: string }[];
  omitidos: { motivo: string; cantidad: number }[];
  simulado: boolean;
  encolados: number;
}
