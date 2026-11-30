import {
  ETIQUETA_ETAPA,
  ORDEN_ETAPAS,
  type CandidatoEnVivo,
  type EstadoEtapa,
  type IdEtapa
} from '../contratos/modelosCandidatos';
import type {
  CitacionNodo,
  ContactoDetectado,
  DatosCandidatoEscenario,
  DefinicionNodoValidacion,
  EnvioCorreo,
  EstadoNodoValidacion
} from '../contratos/modelosFlujo';
import { textoOmision } from './evaluacionEtapas';
import { normalizarCedula } from './identidadCandidato';

interface PlantillaNodo {
  subtitulo: string;
  categoria: string;
  claveIcono: string;
  entidad: string;
  portalUrl: string;
  sello: [exito: string, error: string];
}

const PLANTILLAS: Record<IdEtapa, PlantillaNodo> = {
  perfil: {
    subtitulo: 'Perfil de Computrabajo y hoja de vida original',
    categoria: 'Ingesta Documental',
    claveIcono: 'archivo',
    entidad: 'Portal Empresarial Computrabajo Colombia',
    portalUrl: 'https://empresa.co.computrabajo.com',
    sello: ['PERFIL Y HOJA DE VIDA DESCARGADOS', 'NO SE PUDO LEER EL PERFIL']
  },
  genero: {
    subtitulo: 'Género aceptado en los parámetros (si no cumple, se descarta)',
    categoria: 'Reglas de Perfil',
    claveIcono: 'usuario',
    entidad: 'Perfil del candidato en Computrabajo',
    portalUrl: 'https://empresa.co.computrabajo.com',
    sello: ['CUMPLE EL REQUISITO DE GÉNERO', 'NO CUMPLE EL REQUISITO DE GÉNERO']
  },
  reintegro: {
    subtitulo: 'Si no se aceptan reintegros, quien ya fue empleado se descarta',
    categoria: 'Reintegro',
    claveIcono: 'usuario',
    entidad: 'Administremos — SIGMA SAS',
    portalUrl: 'http://administremos.sigmansas.co',
    sello: ['SIN REINTEGRO O REINTEGRO ACEPTADO', 'REINTEGRO: YA FUE EMPLEADO, NO SE ADMITE']
  },
  runt: {
    subtitulo: 'Inscripción, tiempo y licencia según los parámetros (si no cumple: semillero)',
    categoria: 'Conducción',
    claveIcono: 'runt',
    entidad: 'Registro Único Nacional de Tránsito (RUNT)',
    portalUrl: 'https://portalpublico.runt.gov.co',
    sello: ['RUNT CONFORME', 'RUNT NO CONFORME O SIN VERIFICAR']
  },
  simit: {
    subtitulo: 'Acuerdo hasta $1.000.000 cumple; hasta $2.000.000 semillero; más, descarta',
    categoria: 'Tránsito',
    claveIcono: 'simit',
    entidad: 'Federación Colombiana de Municipios — SIMIT',
    portalUrl: 'https://www.fcm.org.co/simit/#/estado-cuenta',
    sello: ['SIMIT CONFORME', 'SIMIT NO CONFORME O SIN VERIFICAR']
  },
  adres: {
    subtitulo: 'EPS aceptada en los parámetros (si no cumple: semillero)',
    categoria: 'Seguridad Social',
    claveIcono: 'documentoCheck',
    entidad: 'ADRES — Base de Datos Única de Afiliados (BDUA)',
    portalUrl: 'https://aplicaciones.adres.gov.co/BDUA_Internet/Pages/ConsultarAfiliadoWeb_2.aspx',
    sello: ['EPS ACEPTADA', 'EPS NO CONFORME O SIN VERIFICAR']
  },
  procuraduria: {
    subtitulo: 'Antecedentes disciplinarios (un incidente descarta)',
    categoria: 'Antecedentes',
    claveIcono: 'balanza',
    entidad: 'Procuraduría General de la Nación',
    portalUrl: 'https://apps.procuraduria.gov.co/webcert/inicio.aspx?tpo=1',
    sello: ['SIN ANTECEDENTES', 'ALERTA DE ANTECEDENTES']
  },
  sarlaft: {
    subtitulo: 'Lista consolidada de sanciones ONU (una coincidencia descarta)',
    categoria: 'Listas Restrictivas',
    claveIcono: 'global',
    entidad: 'ONU — Consejo de Seguridad',
    portalUrl: 'https://scsanctions.un.org/consolidated-sp/',
    sello: ['SIN COINCIDENCIAS EN LISTA ONU', 'COINCIDENCIA EN LISTA ONU']
  },
  ia: {
    subtitulo: 'Calificación crítica de la hoja de vida contra los datos oficiales (Gemini)',
    categoria: 'Inteligencia Artificial',
    claveIcono: 'experiencia',
    entidad: 'Gemini — Google Vertex AI',
    portalUrl: 'https://cloud.google.com/vertex-ai',
    sello: ['CALIFICACIÓN DE IA GENERADA', 'LA IA NO PUDO CALIFICAR']
  },
  ofac: {
    subtitulo: 'Lista de sanciones OFAC EE. UU. (una coincidencia descarta)',
    categoria: 'Listas Restrictivas',
    claveIcono: 'escudo',
    entidad: 'OFAC — Departamento del Tesoro de EE. UU.',
    portalUrl: 'https://sanctionssearch.ofac.treas.gov/Default.aspx',
    sello: ['SIN COINCIDENCIAS EN OFAC', 'COINCIDENCIA EN OFAC']
  }
};

const COLUMNAS = 5;
const SEPARACION_X = 392;
const SEPARACION_Y = 380;
const Y_RAMA = 190;
const SEPARACION_ENVIOS = 120;
const Y_FLUJO = Y_RAMA + SEPARACION_Y;

const ETIQUETA_ESTADO: Record<EstadoEtapa, string> = {
  ejecutando: 'Consultando',
  reintentando: 'Reintentando',
  ok: 'Aprobado',
  alerta: 'Alerta',
  rechazado: 'No cumple',
  semillero: 'Semillero',
  error: 'Sin verificar',
  omitida: 'No consultado'
};

const ESTADO_NODO: Record<EstadoEtapa, EstadoNodoValidacion> = {
  ejecutando: 'ejecutando',
  reintentando: 'reintentando',
  ok: 'completado',
  alerta: 'completado',
  rechazado: 'detenido_error',
  semillero: 'semillero',
  error: 'detenido_error',
  omitida: 'omitido'
};

function urlCapturaPorDefecto(ruta: string): string {
  return `/api/captura?ruta=${encodeURIComponent(ruta)}`;
}

function resultadoDeEtapa(c: CandidatoEnVivo, id: IdEtapa): Record<string, unknown> {
  const r = c.resultado;
  const etapa = c.etapas[id];
  const base: Record<string, unknown> = etapa
    ? { estado: etapa.estado, detalle: etapa.detalle ?? null, ms: etapa.ms ?? null, reintentos: etapa.reintentos }
    : { estado: 'pendiente' };
  if (!r) return base;
  switch (id) {
    case 'perfil':
      return {
        ...base,
        cedula: r.cedula,
        genero: r.genero ?? null,
        hojaDeVidaOriginal: Boolean(r.ruta_cv_original),
        urlFicha: r.url_detalle
      };
    case 'genero':
      return { ...base, genero: r.evaluacion_idoneidad?.genero ?? r.genero ?? null };
    case 'reintegro':
      return { ...base, respuesta: r.reintegro ?? null };
    case 'runt':
      return { ...base, respuesta: r.runt ?? null };
    case 'simit':
      return { ...base, respuesta: r.simit ?? null };
    case 'adres':
      return { ...base, respuesta: r.adres ?? null };
    case 'procuraduria':
      return { ...base, respuesta: r.procuraduria ?? null };
    case 'sarlaft':
      return { ...base, respuesta: r.sarlaft_onu ?? null };
    case 'ofac':
      return { ...base, respuesta: r.ofac ?? null };
    case 'ia':
      return { ...base, respuesta: r.evaluacion_ia ?? null };
  }
}

function textoCorto(texto: string | undefined, max: number): string {
  if (!texto) return '—';
  return texto.length > max ? `${texto.slice(0, max - 1)}…` : texto;
}

function camposRunt(c: CandidatoEnVivo, detalle: string | undefined) {
  const runt = c.resultado?.runt;
  if (!runt) return null;
  const inscrito = runt.inscrito === true;
  let anios = /([\d.,]+)\s*años/.exec(detalle ?? '')?.[1];
  const fecha = Date.parse(String(runt.fecha_inscripcion ?? ''));
  if (!anios && !Number.isNaN(fecha)) anios = ((Date.now() - fecha) / (365.25 * 864e5)).toFixed(1);
  const categorias = runt.categorias_activas?.map((k) => k.replace(/\s*\(.*\)/, '')).join(' · ') || '—';
  const campo = (etiqueta: string, valor: string) => ({ etiqueta, valorExito: valor, valorError: valor });
  return [
    campo('Inscrito en RUNT', inscrito ? 'Sí' : 'No'),
    campo('Años de registro', anios ? `${anios} años` : '—'),
    campo('Categoría', categorias)
  ];
}

function camposSimit(c: CandidatoEnVivo) {
  const simit = c.resultado?.simit;
  if (!simit) return null;
  const campo = (etiqueta: string, valor: string) => ({ etiqueta, valorExito: valor, valorError: valor });
  return [
    campo('Paz y salvo', simit.paz_y_salvo === true ? 'Sí' : 'No'),
    campo('Comparendos', String(simit.cantidad_comparendos ?? 0)),
    campo('Multas', String(simit.cantidad_multas ?? 0)),
    campo('Deuda total', String(simit.total_deuda || '$0'))
  ];
}

function construirNodoEtapa(
  c: CandidatoEnVivo,
  id: IdEtapa,
  posicion: number,
  resolverUrlCaptura: (ruta: string) => string
): DefinicionNodoValidacion {
  const plantilla = PLANTILLAS[id];
  const etapa = c.etapas[id];
  const estado: EstadoNodoValidacion = etapa ? ESTADO_NODO[etapa.estado] : 'pendiente';
  const intentos = etapa ? etapa.reintentos + 1 : 0;
  const detalle = etapa?.detalle;

  let resumen = 'En espera de ejecución';
  if (c.fase === 'completo' && !etapa) resumen = 'No se ejecutó';
  else if (etapa) {
    resumen =
      etapa.estado === 'ejecutando'
        ? `Consultando ${ETIQUETA_ETAPA[id]}…`
        : etapa.estado === 'reintentando'
          ? `Reintentando: ${detalle ?? 'la consulta falló'}`
          : (detalle ?? (etapa.estado === 'omitida' ? 'No consultado (descarte temprano)' : 'Sin detalle'));
  }

  const payload = resultadoDeEtapa(c, id);
  const rutaCaptura = etapa?.captura ?? c.resultado?.capturas?.[id];
  const col = posicion % COLUMNAS;
  const fila = Math.floor(posicion / COLUMNAS);

  return {
    id,
    orden: posicion + 1,
    codigo: `PASO_${String(posicion + 1).padStart(2, '0')}`,
    titulo: ETIQUETA_ETAPA[id],
    subtitulo: plantilla.subtitulo,
    categoria: plantilla.categoria,
    claveIcono: plantilla.claveIcono,
    colorAcento: '#4cc253',
    posicionX: 80 + col * SEPARACION_X,
    posicionY: Y_FLUJO + fila * SEPARACION_Y,
    maxIntentos: 2,
    duracionBaseMs: 0,
    modoSimulacion: 'exito_directo',
    estado,
    intentoActual: Math.min(intentos, 2),
    duracionRealMs: etapa?.ms ?? 0,
    resumenSalida: resumen,
    etiquetaEstadoVivo: etapa ? ETIQUETA_ESTADO[etapa.estado] : 'En cola',
    capturaUrl: rutaCaptura ? resolverUrlCaptura(rutaCaptura) : undefined,
    mensajeErrorTransitorio: detalle ?? 'La consulta falló y se reintenta',
    mensajeFalloDefinitivo: detalle ?? 'No se pudo completar esta validación',
    camposDestacados: (id === 'runt' && camposRunt(c, detalle)) ||
      (id === 'simit' && camposSimit(c)) || [
        { etiqueta: 'Resultado', valorExito: detalle || '—', valorError: detalle || '—' },
        {
          etiqueta: 'Estado',
          valorExito: etapa?.estado === 'alerta' ? 'Con alerta' : 'Aprobado',
          valorError:
            etapa?.estado === 'error' ? 'Sin verificar' : etapa?.estado === 'semillero' ? 'Semillero' : 'No cumple'
        }
      ],
    evidenciaVisual: {
      entidadOficial: plantilla.entidad,
      portalUrl: plantilla.portalUrl,
      codigoRadicado: `EN-VIVO-${c.indice}-${id.toUpperCase()}`,
      tituloCertificado: 'RESULTADO DE LA CONSULTA REALIZADA POR EL SISTEMA',
      selloExito: plantilla.sello[0],
      selloError: plantilla.sello[1],
      observacionLegal:
        detalle ??
        'Consulta automatizada a la fuente oficial. Este registro muestra la respuesta recibida, no un certificado emitido por la entidad.'
    },
    payloadSalidaExito: payload,
    payloadSalidaError: payload
  };
}

interface ConfigNodoAuxiliar {
  id: string;
  orden: number;
  titulo: string;
  subtitulo: string;
  categoria: string;
  claveIcono: string;
  posicionX: number;
  posicionY: number;
  estado: EstadoNodoValidacion;
  etiqueta: string;
  resumen: string;
  campos: [string, string][];
  payload: Record<string, unknown>;
  entidadOficial: string;
  portalUrl: string;
  codigoRadicado: string;
  tituloCertificado: string;
  selloExito: string;
  selloError: string;
  observacionLegal: string;
  condicional?: boolean;
  rama?: boolean;
}

function construirNodoAuxiliar(d: ConfigNodoAuxiliar): DefinicionNodoValidacion {
  return {
    id: d.id,
    orden: d.orden,
    codigo: `PASO_${String(d.orden).padStart(2, '0')}`,
    titulo: d.titulo,
    subtitulo: d.subtitulo,
    categoria: d.categoria,
    claveIcono: d.claveIcono,
    colorAcento: '#4cc253',
    posicionX: d.posicionX,
    posicionY: d.posicionY,
    maxIntentos: 1,
    duracionBaseMs: 0,
    modoSimulacion: 'exito_directo',
    estado: d.estado,
    intentoActual: d.estado === 'completado' ? 1 : 0,
    duracionRealMs: 0,
    resumenSalida: d.resumen,
    etiquetaEstadoVivo: d.etiqueta,
    mensajeErrorTransitorio: '',
    mensajeFalloDefinitivo: '',
    camposDestacados: d.campos.map(([etiqueta, valor]) => ({
      etiqueta,
      valorExito: valor,
      valorError: valor
    })),
    evidenciaVisual: {
      entidadOficial: d.entidadOficial,
      portalUrl: d.portalUrl,
      codigoRadicado: d.codigoRadicado,
      tituloCertificado: d.tituloCertificado,
      selloExito: d.selloExito,
      selloError: d.selloError,
      observacionLegal: d.observacionLegal
    },
    payloadSalidaExito: d.payload,
    payloadSalidaError: d.payload,
    esCondicional: d.condicional,
    esRama: d.rama
  };
}

function estadoCanalContacto(
  destino: string | undefined,
  envioCanal: EnvioCorreo | undefined,
  medio: 'correo' | 'WhatsApp',
  buscando: boolean,
  falloContacto?: string
): [EstadoNodoValidacion, string, string] {
  if (buscando) {
    return ['pendiente', 'En cola', `En espera de detectar el ${medio === 'correo' ? 'correo' : 'teléfono'}`];
  }
  if (!destino) {
    return [
      'omitido',
      medio === 'correo' ? 'Sin correo' : 'Sin teléfono',
      falloContacto ?? `No hay ${medio === 'correo' ? 'un correo' : 'un teléfono'} registrado`
    ];
  }
  if (!envioCanal || envioCanal.estado === 'enviando') {
    return ['ejecutando', 'Enviando', `Enviando ${medio} a ${destino}`];
  }
  if (envioCanal.estado === 'enviado') {
    return [
      'completado',
      envioCanal.yaEnviado ? 'Ya enviado' : 'Enviado',
      envioCanal.yaEnviado
        ? `El ${medio} a ${destino} ya se había enviado`
        : `${medio === 'correo' ? 'Correo' : 'WhatsApp'} enviado a ${destino}`
    ];
  }
  return ['detenido_error', 'Error', envioCanal.mensaje];
}

const ETIQUETA_CITACION: Record<string, string> = {
  invitada: 'Invitada',
  confirmada: 'Confirmó asistencia',
  rechazada: 'No asistirá',
  esperando_opcion: 'Reagendando',
  sin_disponibilidad: 'Sin fechas para reagendar',
  cerrada: 'Conversación cerrada'
};

function construirNodoCitacion(
  c: CandidatoEnVivo,
  iaListo: boolean,
  citacion: CitacionNodo | undefined,
  posicionX: number,
  posicionY: number
): DefinicionNodoValidacion {
  let estado: EstadoNodoValidacion = 'pendiente';
  let etiqueta = 'En cola';
  let resumen = 'Espera la validación con IA';
  let subtitulo = 'Invita a la persona por WhatsApp con las plantillas aprobadas';

  if (!c.postulacionId) {
    estado = 'omitido';
    etiqueta = 'No aplica';
    resumen = 'La persona no tiene postulación registrada';
  } else if (iaListo) {
    if (!citacion || citacion.estado === 'cargando') {
      etiqueta = 'Consultando';
      resumen = 'Leyendo el estado de la invitación';
    } else if (citacion.estado === 'sin_citacion') {
      etiqueta = 'Lista para enviar';
      resumen = 'Falta enviar la invitación por WhatsApp';
    } else if (citacion.estado === 'bloqueada' ||
      (citacion.estado === 'lista' && citacion.citacion.estado === 'pendiente_envio' && citacion.citacion.motivoBloqueo)) {
      estado = 'detenido_error';
      etiqueta = 'Citación bloqueada';
      resumen = (citacion.estado === 'bloqueada' ? citacion.motivoBloqueo : citacion.citacion.motivoBloqueo) ?? '';
      subtitulo = resumen;
    } else if (citacion.estado === 'error') {
      estado = 'detenido_error';
      etiqueta = 'Sin leer';
      resumen = citacion.mensaje;
    } else if (citacion.citacion.estado === 'pendiente_envio') {
      etiqueta = 'Pendiente de envío';
      resumen = 'La invitación sigue pendiente de envío por WhatsApp';
    } else if (citacion.citacion.estado === 'error_envio') {
      estado = 'detenido_error';
      etiqueta = 'Error al enviar';
      resumen = 'WhatsApp no se pudo enviar';
    } else {
      estado = 'completado';
      etiqueta = ETIQUETA_CITACION[citacion.citacion.estado] ?? 'Invitada';
      resumen = `Invitación para ${citacion.citacion.fechaTexto}, ${citacion.citacion.horaTexto}`;
    }
  }

  const payload = { canal: 'whatsapp', estado: citacion?.estado === 'lista' ? citacion.citacion.estado : null };
  return construirNodoAuxiliar({
    id: 'citacion-whatsapp',
    orden: 13,
    titulo: 'Enviar invitación',
    subtitulo,
    categoria: 'WhatsApp',
    claveIcono: 'whatsapp',
    posicionX,
    posicionY,
    estado,
    etiqueta,
    resumen,
    campos: [
      ['Canal', 'WhatsApp'],
      ['Estado', etiqueta]
    ],
    payload,
    entidadOficial: 'Backend RRHH · citaciones',
    portalUrl: 'internal://citaciones',
    codigoRadicado: `CITA-${c.indice}`,
    tituloCertificado: 'INVITACIÓN POR WHATSAPP',
    selloExito: 'ENVIADA',
    selloError: 'NO ENVIADA',
    observacionLegal: 'El texto de cada mensaje es la plantilla aprobada en Meta con los datos de la citación.'
  });
}

export function construirNodosEnVivo(
  c: CandidatoEnVivo,
  opciones: {
    contacto?: ContactoDetectado;
    citacion?: CitacionNodo;
    resolverUrlCaptura?: (ruta: string) => string;
  } = {}
): DefinicionNodoValidacion[] {
  const { contacto, citacion, resolverUrlCaptura = urlCapturaPorDefecto } = opciones;
  const colX = (col: number) => 80 + col * SEPARACION_X;

  const nodosEtapa = ORDEN_ETAPAS.map((id, i) =>
    construirNodoEtapa(c, id, i === 0 ? 0 : i + 2, resolverUrlCaptura)
  );

  const estadoPerfil = c.etapas.perfil?.estado;
  const perfilListo =
    c.fase === 'completo' ||
    (estadoPerfil !== undefined && estadoPerfil !== 'ejecutando' && estadoPerfil !== 'reintentando');
  const tieneCedula = normalizarCedula(c.cedula).length >= 6;
  const tieneSolicitudReal = Boolean(c.resultado?.estado_proceso) || contacto !== undefined;
  const ramaActiva = !c.resultado?.omision && perfilListo && (!tieneCedula || tieneSolicitudReal);

  const condCedula = construirNodoAuxiliar({
    id: 'cond-cedula',
    orden: 2,
    titulo: '¿Tiene cédula?',
    subtitulo: 'Revisa la cédula en la hoja de vida y el perfil',
    categoria: 'Condicional',
    claveIcono: 'condicional',
    posicionX: colX(1),
    posicionY: Y_FLUJO,
    estado: perfilListo ? 'completado' : 'pendiente',
    etiqueta: !perfilListo ? 'En cola' : tieneCedula ? 'Sí tiene' : 'Sin cédula',
    resumen: !perfilListo
      ? 'En espera del perfil'
      : tieneCedula
        ? 'Tiene cédula: sigue a «Cumplimiento de edad»'
        : 'No tiene cédula: se solicita por canal de contacto',
    campos: [
      ['Cédula', tieneCedula ? c.cedula : 'No registra'],
      ['Ruta', !perfilListo ? 'Pendiente' : ramaActiva ? 'Edad / solicitud de datos' : 'Sí → edad']
    ],
    payload: {
      tieneCedula,
      cedula: tieneCedula ? c.cedula : null,
      ruta: ramaActiva ? 'edad-con-contacto' : 'edad',
      ramaContacto: ramaActiva
    },
    entidadOficial: 'Perfil y hoja de vida',
    portalUrl: 'internal://perfil',
    codigoRadicado: `EN-VIVO-${c.indice}-CEDULA`,
    tituloCertificado: 'VERIFICACIÓN DE CÉDULA EN PERFIL',
    selloExito: 'VERIFICADA',
    selloError: 'SIN CÉDULA',
    observacionLegal: 'Regla de enrutamiento basada en la cédula detectada por el backend.',
    condicional: true
  });

  const formulario = contacto?.estado === 'listo' ? contacto.formulario : undefined;
  const edadReal = c.resultado?.edad ?? (formulario?.completado ? formulario.edad : undefined);
  const edadNodo = edadReal && edadReal > 0 ? edadReal : undefined;
  const ev = c.resultado?.evaluacion_idoneidad;
  const motivoEdad = ev?.motivos_descarte?.find((m) => m.startsWith('Edad'));
  const edadSemillero = Boolean(ev?.semillero?.includes('edad'));
  const estadoEdad: EstadoNodoValidacion =
    !perfilListo || !edadNodo
      ? 'pendiente'
      : edadSemillero
        ? 'semillero'
        : motivoEdad
          ? 'detenido_error'
          : 'completado';

  const cumplimientoEdad = construirNodoAuxiliar({
    id: 'cumplimiento-edad',
    orden: 3,
    titulo: 'Cumplimiento de edad',
    subtitulo: 'Mayor al tope descarta; menor a la mínima es semillero; si no se conoce, se pide por mensaje',
    categoria: 'Regla de Negocio',
    claveIcono: 'calendario',
    posicionX: colX(2),
    posicionY: Y_FLUJO,
    estado: estadoEdad,
    etiqueta: !perfilListo || !edadNodo ? 'En cola' : edadSemillero ? 'Semillero' : motivoEdad ? 'No cumple' : 'Cumple',
    resumen: !perfilListo
      ? 'En espera del perfil'
      : !edadNodo
        ? 'Sin edad registrada en el expediente'
        : (motivoEdad ?? `Edad ${edadNodo} años: dentro del rango`),
    campos: [
      ['Edad', edadNodo ? `${edadNodo} años` : '—'],
      ['Rango', ev?.regla_version ? `Parámetros v${ev.regla_version}` : 'Parámetros de aceptación']
    ],
    payload: {
      edad: edadNodo ?? null,
      cumple: Boolean(edadNodo && !motivoEdad),
      semillero: edadSemillero,
      motivo: motivoEdad ?? null,
      reglaVersion: ev?.regla_version ?? null
    },
    entidadOficial: 'Parámetros de aceptación SAO6',
    portalUrl: 'internal://reglas-edad',
    codigoRadicado: `EN-VIVO-${c.indice}-EDAD`,
    tituloCertificado: 'VALIDACIÓN DE EDAD',
    selloExito: 'CUMPLE',
    selloError: 'NO CUMPLE',
    observacionLegal: 'Evaluado con los parámetros vigentes configurados en el sistema.'
  });

  const iaListo = nodosEtapa.find((n) => n.id === 'ia')?.estado === 'completado';
  const nodoCitacion = construirNodoCitacion(c, iaListo, citacion, colX(2), Y_FLUJO + 2 * SEPARACION_Y);

  const nodosPrincipales = [
    nodosEtapa[0],
    condCedula,
    cumplimientoEdad,
    ...nodosEtapa.slice(1),
    nodoCitacion
  ];

  // La rama de contacto solo se construye cuando existe flujo real en backend (sin nodos mockup).
  if (!tieneSolicitudReal && !ramaActiva) {
    return nodosPrincipales;
  }

  const buscando = contacto?.estado === 'cargando' || (!contacto && Boolean(c.resultado?.estado_proceso));
  const falloContacto = contacto?.estado === 'error' ? contacto.mensaje : undefined;
  const listaContacto = contacto?.estado === 'listo' ? contacto : undefined;
  const correoReal = listaContacto?.correo;
  const telefonoReal = listaContacto?.telefono;
  const hayContacto = Boolean(correoReal || telefonoReal);

  const [estadoEnvio, etiquetaEnvio, resumenEnvio] = estadoCanalContacto(
    correoReal,
    listaContacto?.envio,
    'correo',
    buscando,
    falloContacto
  );
  const [estadoWa, etiquetaWa, resumenWa] = estadoCanalContacto(
    telefonoReal,
    listaContacto?.envioWhatsapp,
    'WhatsApp',
    buscando,
    falloContacto
  );

  const condContacto = construirNodoAuxiliar({
    id: 'cond-contacto',
    orden: 10,
    titulo: '¿Tiene teléfono o correo?',
    subtitulo: 'Busca en el perfil de Computrabajo y en la hoja de vida',
    categoria: 'Condicional · contacto',
    claveIcono: 'condicional',
    posicionX: colX(3),
    posicionY: Y_RAMA,
    estado: !perfilListo
      ? 'pendiente'
      : buscando
        ? 'ejecutando'
        : hayContacto
          ? 'completado'
          : falloContacto
            ? 'detenido_error'
            : 'omitido',
    etiqueta: !perfilListo
      ? 'En cola'
      : buscando
        ? 'Buscando'
        : falloContacto
          ? 'Error'
          : hayContacto
            ? 'Sí tiene'
            : 'No encontrado',
    resumen: !perfilListo
      ? 'En espera del perfil'
      : buscando
        ? 'Consultando datos de contacto en el backend'
        : (falloContacto ??
          (hayContacto ? 'Datos de contacto detectados' : 'No se encontró correo ni teléfono en el expediente')),
    campos: [
      ['Correo', correoReal ? 'Registrado' : '—'],
      ['Celular', telefonoReal ? 'Registrado' : '—']
    ],
    payload: {
      tieneCorreo: Boolean(correoReal),
      tieneTelefono: Boolean(telefonoReal),
      estadoProceso: c.resultado?.estado_proceso ?? null
    },
    entidadOficial: 'Hoja de vida y perfil del candidato',
    portalUrl: 'internal://hoja-de-vida',
    codigoRadicado: `EN-VIVO-${c.indice}-COND-CONTACTO`,
    tituloCertificado: 'DETECCIÓN DE CONTACTO',
    selloExito: 'DETECTADO',
    selloError: 'NO ENCONTRADO',
    observacionLegal: 'Datos reales recuperados desde la solicitud de datos del backend.',
    condicional: true,
    rama: true
  });

  const obtenerContacto = construirNodoAuxiliar({
    id: 'obtener-contacto',
    orden: 11,
    titulo: 'Obtener teléfono y correo',
    subtitulo: 'Extrae ambos datos del perfil y la hoja de vida',
    categoria: 'Contacto',
    claveIcono: 'contacto',
    posicionX: colX(4),
    posicionY: Y_RAMA,
    estado: buscando ? 'pendiente' : hayContacto ? 'completado' : 'omitido',
    etiqueta: buscando ? 'En cola' : hayContacto ? 'Obtenido' : 'Sin datos',
    resumen: hayContacto ? `Teléfono ${telefonoReal ?? '—'} · ${correoReal ?? '—'}` : 'Sin datos de contacto',
    campos: [
      ['Teléfono', telefonoReal ?? '—'],
      ['Correo', textoCorto(correoReal, 26)]
    ],
    payload: { telefono: telefonoReal ?? null, correo: correoReal ?? null },
    entidadOficial: 'Hoja de vida y perfil del candidato',
    portalUrl: 'internal://hoja-de-vida',
    codigoRadicado: `EN-VIVO-${c.indice}-CONTACTO`,
    tituloCertificado: 'CONTACTO DEL CANDIDATO',
    selloExito: 'OBTENIDO',
    selloError: 'SIN DATOS',
    observacionLegal: 'Contacto extraído por el servidor para enviar la solicitud de datos.',
    rama: true
  });

  const notificarCorreo = construirNodoAuxiliar({
    id: 'notificar-contacto',
    orden: 12,
    titulo: 'Enviar correo',
    subtitulo: 'Pide al candidato que complete sus datos por correo',
    categoria: 'Correo',
    claveIcono: 'notificacion',
    posicionX: colX(5),
    posicionY: Y_RAMA + SEPARACION_ENVIOS,
    estado: estadoEnvio,
    etiqueta: etiquetaEnvio,
    resumen: resumenEnvio,
    campos: [
      ['Destino', textoCorto(correoReal, 26)],
      ['Contenido', 'Solicitud de datos faltantes']
    ],
    payload: { destino: correoReal ?? null },
    entidadOficial: 'Servicio de notificaciones SAO6',
    portalUrl: 'internal://notificaciones',
    codigoRadicado: `EN-VIVO-${c.indice}-CORREO`,
    tituloCertificado: 'ENVÍO DE CORREO',
    selloExito: 'ENVIADO',
    selloError: 'ERROR',
    observacionLegal: 'Estado del envío persistido por el backend.',
    rama: true
  });

  const notificarWhatsapp = construirNodoAuxiliar({
    id: 'notificar-whatsapp',
    orden: 13,
    titulo: 'Enviar WhatsApp',
    subtitulo: 'Pide al candidato que complete sus datos por WhatsApp',
    categoria: 'WhatsApp',
    claveIcono: 'whatsapp',
    posicionX: colX(5),
    posicionY: Y_RAMA - SEPARACION_ENVIOS,
    estado: estadoWa,
    etiqueta: etiquetaWa,
    resumen: resumenWa,
    campos: [
      ['Destino', telefonoReal ?? '—'],
      ['Contenido', 'Solicitud de datos faltantes']
    ],
    payload: { destino: telefonoReal ?? null },
    entidadOficial: 'Servicio de notificaciones WhatsApp',
    portalUrl: 'internal://notificaciones-whatsapp',
    codigoRadicado: `EN-VIVO-${c.indice}-WA`,
    tituloCertificado: 'ENVÍO DE WHATSAPP',
    selloExito: 'ENVIADO',
    selloError: 'ERROR',
    observacionLegal: 'Estado del envío por WhatsApp persistido por el backend.',
    rama: true
  });

  const envioListo = estadoEnvio === 'completado' || estadoWa === 'completado';
  const formularioCompleto = Boolean(formulario?.completado);
  const estadoForm: EstadoNodoValidacion = formularioCompleto
    ? 'completado'
    : envioListo || [estadoEnvio, estadoWa].some((e) => e === 'pendiente' || e === 'ejecutando')
      ? 'pendiente'
      : 'omitido';

  const completarFormulario = construirNodoAuxiliar({
    id: 'completar-formulario',
    orden: 14,
    titulo: 'Completar formulario',
    subtitulo: 'El candidato aporta su cédula y fecha de nacimiento',
    categoria: 'Formulario',
    claveIcono: 'documentoCheck',
    posicionX: colX(6),
    posicionY: Y_RAMA,
    estado: estadoForm,
    etiqueta: formularioCompleto
      ? 'Completado'
      : estadoForm === 'pendiente'
        ? envioListo
          ? 'Esperando al candidato'
          : 'En cola'
        : 'No aplica',
    resumen: formularioCompleto
      ? `${c.nombre} completó el formulario con sus datos`
      : estadoForm === 'pendiente'
        ? envioListo
          ? 'Solicitud enviada: esperando respuesta del candidato'
          : 'En espera del envío de solicitud'
        : 'No se pudo enviar solicitud de datos',
    campos: [
      ['Cédula', formularioCompleto ? formulario?.cedula || c.cedula || '—' : '—'],
      ['Edad', formularioCompleto && edadNodo ? `${edadNodo} años` : '—']
    ],
    payload: {
      completado: formularioCompleto,
      cedula: formularioCompleto ? formulario?.cedula || c.cedula || null : null,
      edad: edadNodo ?? null
    },
    entidadOficial: 'Formulario público de validación de datos',
    portalUrl: 'internal://validar-datos',
    codigoRadicado: `EN-VIVO-${c.indice}-FORM`,
    tituloCertificado: 'FORMULARIO DE DATOS DEL CANDIDATO',
    selloExito: 'COMPLETADO',
    selloError: 'PENDIENTE',
    observacionLegal: 'Datos recibidos directamente del candidato mediante enlace único.',
    rama: true
  });

  return [
    ...nodosPrincipales,
    condContacto,
    obtenerContacto,
    notificarCorreo,
    notificarWhatsapp,
    completarFormulario
  ];
}

export function datosCandidatoDesdeVivo(
  c: CandidatoEnVivo,
  opciones: {
    contacto?: ContactoDetectado;
    resolverUrlCaptura?: (ruta: string) => string;
  } = {}
): DatosCandidatoEscenario {
  const { contacto, resolverUrlCaptura = urlCapturaPorDefecto } = opciones;
  const r = c.resultado;
  const adres = r?.adres ?? null;
  const categorias = r?.runt?.categorias_activas;
  const municipio = adres?.municipio
    ? `${adres.municipio}${adres.departamento ? `, ${adres.departamento}` : ''}`
    : 'Sin dato';

  const contactoListo = contacto?.estado === 'listo' ? contacto : undefined;
  const edad = r?.edad ?? contactoListo?.formulario?.edad ?? 0;
  const experienciaAnios = r?.evaluacion_ia?.anos_experiencia ?? 0;
  const empresasPrevias = [
    ...new Set((r?.evaluacion_ia?.experiencia ?? []).map((e) => e.empresa.trim()).filter(Boolean))
  ];

  return {
    nombre: c.nombre,
    cedula: c.cedula || 'Sin cédula',
    edad,
    genero: r?.evaluacion_idoneidad?.genero ?? r?.genero ?? 'Sin dato',
    licencia: categorias && categorias.length > 0 ? categorias.join(', ') : 'Sin verificar',
    experienciaAnios,
    fotoUrl: c.fotoUrl,
    municipio,
    telefono: contactoListo?.telefono || 'Sin dato',
    correo: contactoListo?.correo || 'Sin dato',
    eps: adres?.eps ? String(adres.eps) : 'Sin verificar',
    regimenEps: adres?.regimen ? String(adres.regimen) : 'Sin verificar',
    archivoHojaVida: r?.ruta_cv_original ? (r.ruta_cv_original.split(/[\\/]/).pop() ?? '') : 'No disponible',
    urlHojaVida: r?.ruta_cv_original ? resolverUrlCaptura(r.ruta_cv_original) : undefined,
    archivoPerfil: r?.ruta_perfil_pdf ? (r.ruta_perfil_pdf.split(/[\\/]/).pop() ?? '') : 'No disponible',
    resumenPerfil: r?.omision
      ? textoOmision(r.omision)
      : r?.evaluacion_idoneidad
      ? r.es_apto
        ? 'Reclutado P1: cumple todas las reglas de los parámetros de aceptación.'
        : (r.evaluacion_idoneidad.motivos_descarte ?? []).join(' · ') || 'No cumple los requisitos de la vacante.'
      : 'Análisis en curso: el dictamen aparece cuando terminan las validaciones.',
    empresasPrevias
  };
}
