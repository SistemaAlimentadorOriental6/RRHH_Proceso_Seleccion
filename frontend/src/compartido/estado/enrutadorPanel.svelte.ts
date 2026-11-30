import {
  GRUPOS_NAVEGACION_SIDEBAR,
  ITEMS_CONFIGURACION_ENCABEZADO,
  RUTA_BASE_CALENDARIO_ASISTENCIA,
  RUTA_BASE_CALENDARIO_FIRMA_CONTRATO,
  RUTA_BASE_CONSENTIMIENTO_INFORMADO,
  RUTA_BASE_DESCARTADOS,
  RUTA_BASE_FIRMAR_CONTRATO,
  RUTA_BASE_FORMULARIO_SELECCION,
  RUTA_BASE_PARAMETROS,
  RUTA_BASE_PARAMETROS_CITACIONES,
  RUTA_BASE_PENDIENTES,
  RUTA_BASE_PRUEBA_CONOCIMIENTO,
  RUTA_BASE_PRUEBA_TECNICA_CONDUCCION,
  RUTA_BASE_RECLUTAMIENTO_VACANTES,
  RUTA_BASE_RESULTADOS_CONSENTIMIENTO,
  RUTA_BASE_RESULTADOS_FORMULARIO_SELECCION,
  RUTA_BASE_RESULTADOS_PRUEBA_CONOCIMIENTO,
  RUTA_BASE_SEMILLERO,
  RUTA_BASE_VALIDACION_CANDIDATOS,
  RUTA_BASE_VALIDACION_PERSONAL,
  type MigaDePan,
  type RolArea,
  type SubItemNavegacion
} from '../configuracion/navegacion.config';

export const RUTA_VALIDACION_DATOS = '/validar-datos';
export const RUTA_CARGA_DOCUMENTOS = '/usuario/carga-documentos';

/** Páginas que abre la persona desde un enlace, sin sesión de RRHH. */
export const esRutaPublica = (ruta: string): boolean =>
  ruta.startsWith(RUTA_VALIDACION_DATOS) || ruta.startsWith(RUTA_CARGA_DOCUMENTOS);

export type ModuloDashboardActivo =
  | 'candidatos_validacion'
  | 'reclutamiento'
  | 'descartados'
  | 'semillero'
  | 'pendientes'
  | 'parametros'
  | 'parametros_citaciones'
  | 'firmar_contrato'
  | 'calendario_asistencia'
  | 'calendario_firma_contrato'
  | 'prueba_conocimiento'
  | 'resultados_prueba_conocimiento'
  | 'formulario_seleccion'
  | 'resultados_formulario_seleccion'
  | 'consentimiento_informado'
  | 'resultados_consentimiento'
  | 'validacion_personal'
  | 'prueba_tecnica_conduccion';

export interface EstadoRutaSegmentada {
  esDashboard: boolean;
  modulo: ModuloDashboardActivo;
  slugVacante: string | null;
  slugCandidato: string | null;
}

export interface ContextoMigasPanel {
  idVacante?: string | null;
  tituloVacante?: string | null;
  nombreCandidato?: string | null;
  vacanteReclutamiento?: { titulo: string; slug: string } | null;
  nombreCandidatoReclutamiento?: string | null;
}

export interface DependenciasEnrutadorPanel {
  obtenerRutaActual?: () => string;
  reemplazarHistorial?: (ruta: string) => void;
  empujarHistorial?: (ruta: string) => void;
}

const ITEM_POR_DEFECTO = GRUPOS_NAVEGACION_SIDEBAR[0].subItems[0];

export function esRutaDeCandidato(ruta: string): boolean {
  return (
    ruta.startsWith(RUTA_BASE_PRUEBA_CONOCIMIENTO) ||
    ruta.startsWith(RUTA_BASE_FORMULARIO_SELECCION) ||
    ruta.startsWith(RUTA_BASE_CONSENTIMIENTO_INFORMADO)
  );
}

const SECCIONES_DE_AREA: Record<RolArea, string[]> = {
  pesv: ['prueba-conocimiento', 'prueba-tecnica'],
  fisioterapeuta: ['fisioterapeuta'],
  sies24: ['sies24'],
  sst: ['validacion-sst']
};

/** Una cuenta de área abre, en validación personal, el listado y solo las pruebas de su área; la PESV además la prueba técnica de conducción. */
export function esRutaDeArea(rol: RolArea, ruta: string): boolean {
  const limpia = limpiarRuta(ruta);
  if (rol === 'pesv' && limpia === RUTA_BASE_PRUEBA_TECNICA_CONDUCCION) return true;
  if (limpia !== RUTA_BASE_VALIDACION_PERSONAL && !limpia.startsWith(`${RUTA_BASE_VALIDACION_PERSONAL}/`)) return false;
  // [fecha, postulación, sección]: sin sección el detalle cae en la primera prueba permitida.
  const partes = limpia.slice(RUTA_BASE_VALIDACION_PERSONAL.length).split('/').filter(Boolean);
  return partes.length <= 2 || (partes.length === 3 && SECCIONES_DE_AREA[rol].includes(partes[2]));
}

function decodificarSegmento(segmento: string | undefined): string | null {
  if (!segmento) return null;
  try {
    return decodeURIComponent(segmento);
  } catch {
    return segmento;
  }
}

function limpiarRuta(ruta: string): string {
  return ruta.split('?')[0].split('#')[0].replace(/\/+$/, '');
}

const RUTAS_EXACTAS_MODULO: ReadonlyArray<[string, ModuloDashboardActivo]> = [
  [RUTA_BASE_PARAMETROS, 'parametros'],
  [RUTA_BASE_PARAMETROS_CITACIONES, 'parametros_citaciones'],
  [RUTA_BASE_FIRMAR_CONTRATO, 'firmar_contrato'],
  [RUTA_BASE_PRUEBA_CONOCIMIENTO, 'prueba_conocimiento'],
  [RUTA_BASE_RESULTADOS_FORMULARIO_SELECCION, 'resultados_formulario_seleccion'],
  [RUTA_BASE_FORMULARIO_SELECCION, 'formulario_seleccion'],
  [RUTA_BASE_CONSENTIMIENTO_INFORMADO, 'consentimiento_informado'],
  [RUTA_BASE_RESULTADOS_CONSENTIMIENTO, 'resultados_consentimiento'],
  [RUTA_BASE_RESULTADOS_PRUEBA_CONOCIMIENTO, 'resultados_prueba_conocimiento'],
  [RUTA_BASE_PRUEBA_TECNICA_CONDUCCION, 'prueba_tecnica_conduccion'],
  [RUTA_BASE_CALENDARIO_ASISTENCIA, 'calendario_asistencia'],
  [RUTA_BASE_CALENDARIO_FIRMA_CONTRATO, 'calendario_firma_contrato'],
  [RUTA_BASE_SEMILLERO, 'semillero'],
  [RUTA_BASE_PENDIENTES, 'pendientes'],
  [RUTA_BASE_DESCARTADOS, 'descartados']
];

export function parsearRutaPanel(ruta: string): EstadoRutaSegmentada {
  const limpia = limpiarRuta(ruta);
  if (!limpia.startsWith('/dashboard')) {
    return {
      esDashboard: false,
      modulo: 'candidatos_validacion',
      slugVacante: null,
      slugCandidato: null
    };
  }

  if (
    limpia === RUTA_BASE_VALIDACION_PERSONAL ||
    limpia.startsWith(`${RUTA_BASE_VALIDACION_PERSONAL}/`)
  ) {
    const partes = limpia
      .slice(RUTA_BASE_VALIDACION_PERSONAL.length)
      .split('/')
      .filter(Boolean);
    return {
      esDashboard: true,
      modulo: 'validacion_personal',
      slugVacante: decodificarSegmento(partes[0]),
      slugCandidato: decodificarSegmento(partes[1])
    };
  }

  for (const [rutaBase, modulo] of RUTAS_EXACTAS_MODULO) {
    if (limpia === rutaBase) {
      return {
        esDashboard: true,
        modulo,
        slugVacante: null,
        slugCandidato: null
      };
    }
  }

  if (
    limpia === '/dashboard/reclutamiento' ||
    limpia === RUTA_BASE_RECLUTAMIENTO_VACANTES
  ) {
    return {
      esDashboard: true,
      modulo: 'reclutamiento',
      slugVacante: null,
      slugCandidato: null
    };
  }

  if (limpia.startsWith(`${RUTA_BASE_RECLUTAMIENTO_VACANTES}/`)) {
    const partes = limpia
      .slice(RUTA_BASE_RECLUTAMIENTO_VACANTES.length + 1)
      .split('/')
      .filter(Boolean);
    return {
      esDashboard: true,
      modulo: 'reclutamiento',
      slugVacante: decodificarSegmento(partes[0]),
      slugCandidato: decodificarSegmento(partes[1])
    };
  }

  if (limpia === '/dashboard' || limpia === RUTA_BASE_VALIDACION_CANDIDATOS) {
    return {
      esDashboard: true,
      modulo: 'candidatos_validacion',
      slugVacante: null,
      slugCandidato: null
    };
  }

  if (limpia.startsWith(`${RUTA_BASE_VALIDACION_CANDIDATOS}/`)) {
    const partes = limpia
      .slice(RUTA_BASE_VALIDACION_CANDIDATOS.length + 1)
      .split('/')
      .filter(Boolean);
    return {
      esDashboard: true,
      modulo: 'candidatos_validacion',
      slugVacante: decodificarSegmento(partes[0]),
      slugCandidato: decodificarSegmento(partes[1])
    };
  }

  return {
    esDashboard: true,
    modulo: 'candidatos_validacion',
    slugVacante: null,
    slugCandidato: null
  };
}

function buscarItemPorRuta(ruta: string): SubItemNavegacion | null {
  for (const grupo of GRUPOS_NAVEGACION_SIDEBAR) {
    for (const sub of grupo.subItems) {
      if (ruta === sub.ruta || ruta.startsWith(`${sub.ruta}/`)) return sub;
    }
  }
  for (const item of ITEMS_CONFIGURACION_ENCABEZADO) {
    if (ruta === item.ruta || ruta.startsWith(`${item.ruta}/`)) return item;
  }
  return null;
}

function rutaInicialPorDefecto(): string {
  if (typeof window === 'undefined') return '/login';
  const actual = window.location.pathname;
  if (actual.startsWith('/dashboard') || esRutaPublica(actual)) {
    return actual;
  }
  return '/login';
}

const MIGAS_ESTATICAS: Partial<Record<ModuloDashboardActivo, MigaDePan[]>> = {
  parametros: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Configuración', ruta: RUTA_BASE_PARAMETROS },
    { etiqueta: 'Parámetros', ruta: RUTA_BASE_PARAMETROS }
  ],
  parametros_citaciones: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Configuración', ruta: RUTA_BASE_PARAMETROS_CITACIONES },
    { etiqueta: 'Parámetros citaciones', ruta: RUTA_BASE_PARAMETROS_CITACIONES }
  ],
  firmar_contrato: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Configuración', ruta: RUTA_BASE_FIRMAR_CONTRATO },
    { etiqueta: 'Firmar contrato', ruta: RUTA_BASE_FIRMAR_CONTRATO }
  ],
  prueba_conocimiento: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Prueba nuevos', ruta: RUTA_BASE_PRUEBA_CONOCIMIENTO },
    { etiqueta: 'Formato prueba de conocimiento', ruta: RUTA_BASE_PRUEBA_CONOCIMIENTO }
  ],
  resultados_formulario_seleccion: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Prueba nuevos', ruta: RUTA_BASE_PRUEBA_CONOCIMIENTO },
    { etiqueta: 'Resultados formulario de selección', ruta: RUTA_BASE_RESULTADOS_FORMULARIO_SELECCION }
  ],
  formulario_seleccion: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Prueba nuevos', ruta: RUTA_BASE_PRUEBA_CONOCIMIENTO },
    { etiqueta: 'Formulario selección', ruta: RUTA_BASE_FORMULARIO_SELECCION }
  ],
  consentimiento_informado: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Prueba nuevos', ruta: RUTA_BASE_PRUEBA_CONOCIMIENTO },
    { etiqueta: 'Consentimiento informado', ruta: RUTA_BASE_CONSENTIMIENTO_INFORMADO }
  ],
  resultados_consentimiento: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Prueba nuevos', ruta: RUTA_BASE_PRUEBA_CONOCIMIENTO },
    { etiqueta: 'Resultados consentimiento informado', ruta: RUTA_BASE_RESULTADOS_CONSENTIMIENTO }
  ],
  resultados_prueba_conocimiento: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Prueba nuevos', ruta: RUTA_BASE_PRUEBA_CONOCIMIENTO },
    { etiqueta: 'Resultados prueba de conocimiento', ruta: RUTA_BASE_RESULTADOS_PRUEBA_CONOCIMIENTO }
  ],
  prueba_tecnica_conduccion: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Pruebas PESV', ruta: RUTA_BASE_PRUEBA_TECNICA_CONDUCCION },
    { etiqueta: 'Formato prueba técnica de conducción', ruta: RUTA_BASE_PRUEBA_TECNICA_CONDUCCION }
  ],
  calendario_asistencia: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Candidatos', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Asistencia Entrevista / Pruebas', ruta: RUTA_BASE_CALENDARIO_ASISTENCIA }
  ],
  calendario_firma_contrato: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Calendario', ruta: RUTA_BASE_CALENDARIO_FIRMA_CONTRATO },
    { etiqueta: 'Asistencia Firma contrato', ruta: RUTA_BASE_CALENDARIO_FIRMA_CONTRATO }
  ],
  semillero: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Candidatos', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Semillero', ruta: RUTA_BASE_SEMILLERO }
  ],
  pendientes: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Candidatos', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Pendientes', ruta: RUTA_BASE_PENDIENTES }
  ],
  descartados: [
    { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Candidatos', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
    { etiqueta: 'Descartados', ruta: RUTA_BASE_DESCARTADOS }
  ]
};

/** Enrutador reactivo del panel administrativo y vistas públicas. */
export class EnrutadorPanel {
  rutaNavegador = $state<string>('/login');
  itemNavegacionActivo = $state<SubItemNavegacion>(ITEM_POR_DEFECTO);
  direccionPagina = $state(0);

  readonly esRutaPublicaValidacion = $derived(
    esRutaPublica(this.rutaNavegador)
  );

  readonly estadoRutaSegmentada = $derived(parsearRutaPanel(this.rutaNavegador));

  readonly esRutaDetalleCandidato = $derived(
    this.estadoRutaSegmentada.modulo === 'candidatos_validacion' &&
      this.estadoRutaSegmentada.slugVacante !== null &&
      this.estadoRutaSegmentada.slugCandidato !== null
  );

  readonly esVistaResultados = $derived(
    this.estadoRutaSegmentada.modulo === 'candidatos_validacion' &&
      Boolean(this.estadoRutaSegmentada.slugCandidato) &&
      /\/resultados$/.test(limpiarRuta(this.rutaNavegador))
  );

  readonly seccionValidacionPersonal = $derived(
    this.estadoRutaSegmentada.modulo === 'validacion_personal'
      ? (limpiarRuta(this.rutaNavegador).split('/')[5] ?? null)
      : null
  );

  readonly claveVista = $derived(
    `${this.estadoRutaSegmentada.modulo}|${this.estadoRutaSegmentada.slugVacante ?? ''}|${
      this.estadoRutaSegmentada.slugCandidato
        ? this.esVistaResultados
          ? 'resultados'
          : this.estadoRutaSegmentada.modulo === 'validacion_personal'
            ? this.estadoRutaSegmentada.slugCandidato // otra persona: la vista se monta de nuevo
            : 'detalle'
        : ''
    }`
  );

  private readonly obtenerRutaActual: () => string;
  private readonly reemplazarHistorial: (ruta: string) => void;
  private readonly empujarHistorial: (ruta: string) => void;

  private profundidadPrevia = 0;
  private moduloPrevio = '';

  constructor(deps: DependenciasEnrutadorPanel = {}) {
    this.obtenerRutaActual = deps.obtenerRutaActual ?? rutaInicialPorDefecto;
    this.reemplazarHistorial =
      deps.reemplazarHistorial ??
      ((ruta) => {
        if (typeof window !== 'undefined') {
          window.history.replaceState({}, '', ruta);
        }
      });
    this.empujarHistorial =
      deps.empujarHistorial ??
      ((ruta) => {
        if (typeof window !== 'undefined') {
          window.history.pushState({}, '', ruta);
        }
      });

    const inicial = this.obtenerRutaActual();
    this.aplicarRutaInterna(inicial);
  }

  inicializar(): () => void {
    const actual = this.obtenerRutaActual();
    if (actual === '/dashboard') {
      this.navegarHacia(RUTA_BASE_VALIDACION_CANDIDATOS, true);
    } else if (actual.startsWith('/dashboard') || esRutaPublica(actual)) {
      this.aplicarRutaInterna(actual);
    } else {
      this.aplicarRutaInterna('/login');
    }

    if (typeof window === 'undefined') return () => {};

    const manejarPopState = () => {
      const rutaActual = this.obtenerRutaActual();
      if (rutaActual === '/dashboard') {
        this.navegarHacia(RUTA_BASE_VALIDACION_CANDIDATOS, true);
      } else {
        this.aplicarRutaInterna(rutaActual);
      }
    };

    window.addEventListener('popstate', manejarPopState);
    return () => window.removeEventListener('popstate', manejarPopState);
  }

  navegarHacia(nuevaRuta: string, reemplazar = false): void {
    const rutaNormalizada =
      nuevaRuta === '/dashboard' ? RUTA_BASE_VALIDACION_CANDIDATOS : nuevaRuta;
    this.aplicarRutaInterna(rutaNormalizada);
    if (reemplazar) {
      this.reemplazarHistorial(rutaNormalizada);
    } else {
      this.empujarHistorial(rutaNormalizada);
    }
  }

  seleccionarItemNavegacion(item: SubItemNavegacion): void {
    this.itemNavegacionActivo = item;
    this.navegarHacia(item.ruta);
  }

  migasDePan(contexto: ContextoMigasPanel = {}): MigaDePan[] {
    const seg = this.estadoRutaSegmentada;

    if (seg.modulo === 'reclutamiento') {
      const migas: MigaDePan[] = [
        { etiqueta: 'Dashboard', ruta: RUTA_BASE_RECLUTAMIENTO_VACANTES },
        { etiqueta: 'Reclutamiento', ruta: RUTA_BASE_RECLUTAMIENTO_VACANTES },
        { etiqueta: 'Vacantes y Ranking IA', ruta: RUTA_BASE_RECLUTAMIENTO_VACANTES }
      ];
      if (contexto.vacanteReclutamiento) {
        migas.push({
          etiqueta: contexto.vacanteReclutamiento.titulo,
          ruta: `${RUTA_BASE_RECLUTAMIENTO_VACANTES}/${contexto.vacanteReclutamiento.slug}`
        });
      }
      if (contexto.nombreCandidatoReclutamiento) {
        migas.push({ etiqueta: contexto.nombreCandidatoReclutamiento });
      }
      return migas;
    }

    if (seg.modulo === 'validacion_personal') {
      return [
        { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
        { etiqueta: 'Validación Personal', ruta: RUTA_BASE_VALIDACION_PERSONAL },
        ...(seg.slugCandidato
          ? [{ etiqueta: 'Detalle de la persona', ruta: this.rutaNavegador }]
          : [])
      ];
    }

    const estatica = MIGAS_ESTATICAS[seg.modulo];
    if (estatica) return estatica;

    const migas: MigaDePan[] = [
      { etiqueta: 'Dashboard', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
      { etiqueta: 'Candidatos', ruta: RUTA_BASE_VALIDACION_CANDIDATOS },
      { etiqueta: 'Reclutamiento', ruta: RUTA_BASE_VALIDACION_CANDIDATOS }
    ];

    if (contexto.tituloVacante) {
      const idRuta = contexto.idVacante ?? seg.slugVacante;
      migas.push({
        etiqueta: contexto.tituloVacante,
        ruta: idRuta ? `${RUTA_BASE_VALIDACION_CANDIDATOS}/${idRuta}` : undefined
      });
    }

    if (contexto.nombreCandidato) {
      migas.push({
        etiqueta: this.esVistaResultados
          ? `${contexto.nombreCandidato} — Resultados`
          : contexto.nombreCandidato
      });
    }

    return migas;
  }

  seccionEncabezado(): string {
    if (this.estadoRutaSegmentada.modulo === 'reclutamiento') {
      return 'Reclutamiento';
    }
    return this.itemNavegacionActivo.seccion;
  }

  tituloEncabezado(contexto: ContextoMigasPanel = {}): string {
    if (this.estadoRutaSegmentada.modulo === 'reclutamiento') {
      if (contexto.nombreCandidatoReclutamiento) {
        return `Expediente — ${contexto.nombreCandidatoReclutamiento}`;
      }
      if (contexto.vacanteReclutamiento) {
        return contexto.vacanteReclutamiento.titulo;
      }
      return 'Vacantes y Ranking IA';
    }

    if (contexto.nombreCandidato) {
      return `${this.esVistaResultados ? 'Resultados' : 'Flujo en vivo'} — ${contexto.nombreCandidato}`;
    }
    if (contexto.tituloVacante) {
      return contexto.tituloVacante;
    }
    return this.itemNavegacionActivo.etiqueta;
  }

  private aplicarRutaInterna(ruta: string): void {
    const parseada = parsearRutaPanel(ruta);
    const profundidad = ruta.split('/').filter(Boolean).length;
    this.direccionPagina =
      this.moduloPrevio && parseada.modulo === this.moduloPrevio
        ? Math.sign(profundidad - this.profundidadPrevia)
        : 0;
    this.profundidadPrevia = profundidad;
    this.moduloPrevio = parseada.modulo;

    this.rutaNavegador = ruta;
    const item = buscarItemPorRuta(ruta);
    if (item) this.itemNavegacionActivo = item;
  }
}

export const enrutadorPanel = new EnrutadorPanel();
