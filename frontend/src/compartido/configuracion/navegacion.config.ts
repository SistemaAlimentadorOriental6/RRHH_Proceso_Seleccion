/** Cuentas de área: solo ven los ítems que las nombran en visiblePara. */
export type RolArea = 'pesv' | 'fisioterapeuta' | 'sies24' | 'sst';

export interface MigaDePan {
  etiqueta: string;
  ruta?: string;
}

export interface SubItemNavegacion {
  id: string;
  etiqueta: string;
  ruta: string;
  seccion: string;
  descripcion: string;
  icono?: string;
  /** Título de la subsección dentro del grupo (p. ej. "Prueba de conocimiento"). */
  subgrupo?: string;
  /** La cuenta de candidato ve este ítem. */
  visibleParaCandidato?: boolean;
  /** Las cuentas de área que ven este ítem. */
  visiblePara?: RolArea[];
}

export interface GrupoNavegacion {
  id: string;
  titulo: string;
  icono: string;
  subItems: SubItemNavegacion[];
}

export const RUTA_BASE_VALIDACION_CANDIDATOS =
  '/dashboard/candidatos/validacion-logs';

export const RUTA_BASE_RECLUTAMIENTO_VACANTES =
  '/dashboard/reclutamiento/vacantes';

export const RUTA_BASE_SEMILLERO = '/dashboard/semillero';
export const RUTA_BASE_DESCARTADOS = '/dashboard/descartados';
export const RUTA_BASE_PENDIENTES = '/dashboard/pendientes';
export const RUTA_BASE_CALENDARIO_ASISTENCIA = '/dashboard/calendario-asistencia';
export const RUTA_BASE_CALENDARIO_FIRMA_CONTRATO = '/dashboard/calendario-firma-contrato';
export const RUTA_BASE_PARAMETROS ='/dashboard/configuracion/parametros';
export const RUTA_BASE_PARAMETROS_CITACIONES = '/dashboard/configuracion/parametros-citaciones';
export const RUTA_BASE_FIRMAR_CONTRATO = '/dashboard/configuracion/firmar-contrato';

export const RUTA_BASE_PRUEBA_CONOCIMIENTO = '/dashboard/pruebas/conocimiento';

export const RUTA_BASE_RESULTADOS_PRUEBA_CONOCIMIENTO = '/dashboard/pruebas/resultados-conocimiento';

export const RUTA_BASE_FORMULARIO_SELECCION = '/dashboard/pruebas/formulario-seleccion';

export const RUTA_BASE_RESULTADOS_FORMULARIO_SELECCION = '/dashboard/pruebas/resultados-formulario-seleccion';

export const RUTA_BASE_CONSENTIMIENTO_INFORMADO = '/dashboard/pruebas/consentimiento-informado';

export const RUTA_BASE_RESULTADOS_CONSENTIMIENTO = '/dashboard/pruebas/resultados-consentimiento-informado';

export const RUTA_BASE_VALIDACION_PERSONAL = '/dashboard/validacion-personal';

export const RUTA_BASE_PRUEBA_TECNICA_CONDUCCION = '/dashboard/pruebas-pesv/tecnica-conduccion';

export const GRUPOS_NAVEGACION_SIDEBAR: GrupoNavegacion[] = [
  {
    id: 'candidatos',
    titulo: 'Candidatos',
    icono: 'candidatos',
    subItems: [
      {
        id: 'validacion-logs',
        etiqueta: 'Reclutamiento',
        ruta: RUTA_BASE_VALIDACION_CANDIDATOS,
        seccion: 'Candidatos',
        descripcion:
          'Vacantes evaluadas y orquestación paso a paso de validaciones estilo n8n',
        icono: 'flujo'
      },
      {
        id: 'semillero',
        etiqueta: 'Semillero',
        ruta: RUTA_BASE_SEMILLERO,
        seccion: 'Candidatos',
        descripcion: 'Candidatos para tener en cuenta en futuras vacantes',
        icono: 'flujo'
      },
      {
        id: 'pendientes',
        etiqueta: 'Pendientes',
        ruta: RUTA_BASE_PENDIENTES,
        seccion: 'Candidatos',
        descripcion: 'Candidatos con verificación pendiente (faltan datos o no se pudo verificar)',
        icono: 'flujo'
      },
      {
        id: 'descartados',
        etiqueta: 'Descartados',
        ruta: RUTA_BASE_DESCARTADOS,
        seccion: 'Candidatos',
        descripcion: 'Candidatos descartados',
        icono: 'flujo'
      }
    ]
  },
  {
    id: 'calendario',
    titulo: 'Calendario',
    icono: 'calendario',
    subItems: [
      {
        id: 'calendario-asistencia',
        etiqueta: 'Asistencia Entrevista / Pruebas',
        ruta: RUTA_BASE_CALENDARIO_ASISTENCIA,
        seccion: 'Calendario',
        descripcion: 'Personas que confirmaron por WhatsApp el día en que asisten',
        icono: 'calendario'
      },
      {
        id: 'calendario-firma-contrato',
        etiqueta: 'Asistencia Firma contrato',
        ruta: RUTA_BASE_CALENDARIO_FIRMA_CONTRATO,
        seccion: 'Calendario',
        descripcion: 'Personas a las que se les envió la citación a firma de contrato',
        icono: 'calendario'
      }
    ]
  },
  {
    id: 'pruebas',
    titulo: 'Prueba nuevos',
    icono: 'pruebas',
    subItems: [
      {
        id: 'prueba-conocimiento',
        etiqueta: 'Formato',
        subgrupo: 'Prueba de conocimiento',
        ruta: RUTA_BASE_PRUEBA_CONOCIMIENTO,
        seccion: 'Prueba nuevos',
        descripcion: 'Evaluación en seguridad vial, tránsito y transporte para personal nuevo',
        icono: 'prueba',
        visibleParaCandidato: true
      },
      {
        id: 'formulario-seleccion',
        etiqueta: 'Formato',
        subgrupo: 'Formulario de selección',
        ruta: RUTA_BASE_FORMULARIO_SELECCION,
        seccion: 'Prueba nuevos',
        descripcion: 'Entrevista de selección por secciones: datos personales, contacto, licencia y salud',
        icono: 'prueba',
        visibleParaCandidato: true
      },
      {
        id: 'consentimiento-informado',
        etiqueta: 'Formato',
        subgrupo: 'Consentimiento informado',
        ruta: RUTA_BASE_CONSENTIMIENTO_INFORMADO,
        seccion: 'Prueba nuevos',
        descripcion: 'Autorización para validar la información del proceso de selección, con firma digital',
        icono: 'prueba',
        visibleParaCandidato: true
      }
    ]
  },
  {
    id: 'validacion-personal',
    titulo: 'Validación Personal',
    icono: 'validacion',
    subItems: [
      {
        id: 'validacion-personal',
        etiqueta: 'Personas confirmadas',
        ruta: RUTA_BASE_VALIDACION_PERSONAL,
        seccion: 'Validación Personal',
        descripcion: 'Entrevista, psicosensométrica, pruebas y fisioterapia de cada persona confirmada',
        icono: 'validacion',
        visiblePara: ['pesv', 'fisioterapeuta', 'sies24', 'sst']
      }
    ]
  },
  {
    id: 'pruebas-pesv',
    titulo: 'Pruebas PESV',
    icono: 'pruebas-pesv',
    subItems: [
      {
        id: 'prueba-tecnica-conduccion',
        etiqueta: 'Formato prueba técnica de conducción',
        ruta: RUTA_BASE_PRUEBA_TECNICA_CONDUCCION,
        seccion: 'Pruebas PESV',
        descripcion: 'Prueba técnica de conducción en pista trenza o zig-zag',
        icono: 'prueba',
        visiblePara: ['pesv']
      }
    ]
  }
];

export const ITEMS_CONFIGURACION_ENCABEZADO: SubItemNavegacion[] = [
  {
    id: 'parametros',
    etiqueta: 'Parámetros',
    ruta: RUTA_BASE_PARAMETROS,
    seccion: 'Configuración',
    descripcion: 'Parámetros de aceptación de hojas de vida',
    icono: 'configuracion'
  },
  {
    id: 'parametros-citaciones',
    etiqueta: 'Parámetros citaciones',
    ruta: RUTA_BASE_PARAMETROS_CITACIONES,
    seccion: 'Configuración',
    descripcion: 'Calendario de agendamiento de citaciones',
    icono: 'configuracion'
  },
  {
    id: 'firmar-contrato',
    etiqueta: 'Firmar contrato',
    ruta: RUTA_BASE_FIRMAR_CONTRATO,
    seccion: 'Configuración',
    descripcion: 'Fechas habilitadas y hora de asistencia para firmar contrato',
    icono: 'configuracion'
  }
];
