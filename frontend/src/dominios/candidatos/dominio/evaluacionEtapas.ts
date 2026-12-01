import {
  ETAPAS_NUCLEO,
  ORDEN_ETAPAS,
  type CandidatoApi,
  type CandidatoEnVivo,
  type EstadoAnalisis,
  type EstadoEtapa,
  type EtapaCandidato,
  type IdEtapa,
  type OmisionApi,
  type OrdenCandidatos,
  type Veredicto
} from '../contratos/modelosCandidatos';
import {
  normalizarCedula,
  resolverIdentidadEstable,
  retratoIniciales,
  slugCandidato
} from './identidadCandidato';

export function veredictoDe(c: Pick<CandidatoEnVivo, 'fase' | 'resultado'>): Veredicto {
  if (c.fase === 'en_cola') return 'en_cola';
  if (c.fase === 'analizando') return 'analizando';
  if (c.resultado?.omision) return 'omitido';
  const ev = c.resultado?.evaluacion_idoneidad;
  if (ev?.verificacion_pendiente) return 'pendiente';
  if (ev?.clasificacion === 'semillero' || c.resultado?.clasificacion === 'semillero') return 'semillero';
  return c.resultado?.es_apto ? 'apto' : 'no_apto';
}

export const ETIQUETA_VEREDICTO: Record<Veredicto, string> = {
  en_cola: 'En cola',
  analizando: 'Analizando…',
  apto: 'Reclutado P1',
  semillero: 'Semillero',
  no_apto: 'Descartado',
  pendiente: 'Verificación pendiente',
  omitido: 'Omitido'
};

const MOTIVO_OMISION: Record<OmisionApi['motivo'], string> = {
  postulacion_previa: 'Omitido por postulación previa',
  validacion_previa: 'Omitido por validación previa',
  validacion_en_curso: 'Validación en curso en otra entrada'
};

export function textoOmision(o: OmisionApi): string {
  const oferta = o.oferta_titulo ? ` en «${o.oferta_titulo}»` : '';
  const fecha = new Date(o.fecha).toLocaleDateString('es-CO', { timeZone: 'America/Bogota' });
  return `${MOTIVO_OMISION[o.motivo]}${oferta} (${fecha}). No se consultó ninguna fuente.`;
}

export function prioridadVeredicto(c: Pick<CandidatoEnVivo, 'fase' | 'resultado'>): number {
  const v = veredictoDe(c);
  switch (v) {
    case 'apto':
      return 0;
    case 'analizando':
      return 1;
    case 'pendiente':
      return 2;
    case 'semillero':
      return 3;
    case 'no_apto':
      return 4;
    case 'en_cola':
      return 5;
    case 'omitido':
      return 6;
  }
}

export function etiquetaEstadoAnalisis(estado: EstadoAnalisis): string {
  switch (estado) {
    case 'conectando':
      return 'Conectando con el servidor…';
    case 'en_espera':
      return 'En espera del navegador de Computrabajo…';
    case 'en_curso':
      return 'Analizando en vivo';
    case 'reconectando':
      return 'Reconectando…';
    case 'completado':
      return 'Análisis completado';
    case 'cancelado':
      return 'Análisis detenido';
    case 'error':
      return 'El análisis no pudo continuar';
    default:
      return 'Sin análisis en esta sesión';
  }
}

function esNoConsultado(detalle: string | undefined): boolean {
  return (detalle ?? '').startsWith('No consultado');
}

/**
 * Reconstruye el estado de cada etapa a partir del resultado final conservando etapas ya medidas en vivo.
 */
export function etapasDesdeResultado(
  r: CandidatoApi,
  previas: Partial<Record<IdEtapa, EtapaCandidato>> = {}
): Partial<Record<IdEtapa, EtapaCandidato>> {
  if (r.omision) {
    const detalle = textoOmision(r.omision);
    return Object.fromEntries(
      ORDEN_ETAPAS.map((id) => [id, { estado: 'omitida', detalle, reintentos: 0 }])
    );
  }
  const etapas: Partial<Record<IdEtapa, EtapaCandidato>> = { ...previas };
  const poner = (id: IdEtapa, estado: EstadoEtapa, detalle?: string) => {
    const previa = etapas[id];
    if (previa && previa.estado !== 'ejecutando' && previa.estado !== 'reintentando') return;
    etapas[id] = {
      estado,
      detalle,
      ms: previa?.ms,
      reintentos: previa?.reintentos ?? 0,
      captura: previa?.captura
    };
  };

  const ev = r.evaluacion_idoneidad;
  const cedulaValida = normalizarCedula(r.cedula).length >= 6;
  const falloPerfil = (r.error_proceso ?? '').toLowerCase().includes('perfil');

  if (falloPerfil) {
    poner('perfil', 'error', r.error_proceso);
  } else {
    poner(
      'perfil',
      'ok',
      cedulaValida
        ? `Cédula ${r.cedula}${r.ruta_cv_original ? ' · hoja de vida descargada' : ''}`
        : 'Perfil leído, pero sin cédula'
    );
  }

  const motivos = ev?.motivos_descarte ?? [];
  const motivoDe = (prefijo: string) => motivos.find((m) => m.startsWith(prefijo));

  if (ev) {
    poner(
      'genero',
      ev.cumple_genero ? 'ok' : 'rechazado',
      ev.cumple_genero ? ev.genero : (motivoDe('Género') ?? `Género (${ev.genero}) no cumple el requisito`)
    );

    const nucleo: [IdEtapa, boolean, string][] = [
      ['adres', ev.cumple_eps, ev.detalle_eps],
      ['runt', ev.cumple_runt, ev.detalle_runt],
      ['simit', ev.cumple_simit, ev.detalle_simit]
    ];
    for (const [id, cumple, detalle] of nucleo) {
      if (esNoConsultado(detalle)) poner(id, 'omitida', detalle);
      else if (cumple) poner(id, 'ok', detalle);
      else if (
        ev.verificacion_pendiente &&
        (detalle.includes('no verificado') || detalle.includes('Sin información'))
      ) {
        poner(id, 'error', detalle);
      } else {
        poner(id, ev.semillero?.includes(id as 'adres') ? 'semillero' : 'rechazado', detalle);
      }
    }
  }

  const informativas: [IdEtapa, { alerta: boolean; detalles?: string; estado?: string } | null | undefined][] = [
    ['reintegro', r.reintegro],
    ['procuraduria', r.procuraduria],
    ['sarlaft', r.sarlaft_onu],
    ['ofac', r.ofac]
  ];
  for (const [id, res] of informativas) {
    if (!res) {
      poner(id, 'omitida', 'No consultado');
      continue;
    }
    const detalle = res.detalles ?? res.estado;
    if (res.estado?.startsWith('NO_APLICA') || res.estado?.startsWith('NO_CONSULTADO')) {
      poner(id, 'omitida', detalle);
    } else if (res.estado === 'ERROR_CONSULTA') {
      poner(id, 'error', detalle);
    } else if (id === 'reintegro' && res.alerta) {
      const motivo = motivoDe('Reintegro');
      poner(id, motivo ? 'rechazado' : 'alerta', motivo ?? `${detalle}: se aceptan reintegros`);
    } else if (res.alerta && ev?.clasificacion === 'descartado' && motivoDe('Incidente')) {
      poner(id, 'rechazado', detalle);
    } else {
      poner(id, res.alerta ? 'alerta' : 'ok', detalle);
    }
  }

  if (r.evaluacion_ia) {
    poner('ia', 'ok', `Score ${r.evaluacion_ia.score_total}/100 · ${r.evaluacion_ia.dictamen}`);
  } else if (r.es_apto || ev?.clasificacion === 'semillero') {
    poner('ia', 'omitida', 'Sin calificar: la IA aún no evaluó a este candidato (se reintenta al reanalizar)');
  } else {
    poner('ia', 'omitida', 'No aplica: la IA solo califica a reclutados P1 y semilleros');
  }

  for (const [id, ruta] of Object.entries(r.capturas ?? {}) as [IdEtapa, string][]) {
    const etapa = etapas[id];
    if (etapa && ruta && !etapa.captura) etapas[id] = { ...etapa, captura: ruta };
  }

  return etapas;
}

export function nuevoCandidatoVivo(datos: {
  indice: number;
  nombre: string;
  ofertaId?: string;
  ofertaTitulo?: string;
  origen?: 'computrabajo' | 'correo' | 'carpeta';
  postulacionId?: string | null;
  urlDetalle?: string;
  identidadEstable?: string;
  slugUnico?: string;
}): CandidatoEnVivo {
  const slugLegacy = slugCandidato(datos.indice, datos.nombre);
  const origen =
    datos.origen ?? (datos.urlDetalle?.startsWith('correo:') ? 'correo' : 'computrabajo');

  return {
    identidadEstable: resolverIdentidadEstable({
      identidad_estable: datos.identidadEstable,
      postulacion_id: datos.postulacionId ?? undefined,
      url_detalle: datos.urlDetalle,
      oferta_id: datos.ofertaId,
      indice: datos.indice,
      nombre: datos.nombre
    }),
    postulacionId: datos.postulacionId ?? null,
    slugUnico: datos.slugUnico ?? datos.postulacionId ?? slugLegacy,
    slugLegacy,
    ofertaId: datos.ofertaId ?? '',
    ofertaTitulo: datos.ofertaTitulo ?? '',
    origen,
    indice: datos.indice,
    nombre: datos.nombre,
    cedula: '',
    urlDetalle: datos.urlDetalle ?? '',
    fotoUrl: retratoIniciales(datos.nombre),
    fase: 'en_cola',
    etapas: {},
    registro: [],
    resultado: null,
    desdeCache: false,
    terminadoEn: null
  };
}

export function candidatoDesdeApi(
  r: CandidatoApi,
  opciones: {
    desdeCache?: boolean;
    ofertaId?: string;
    ofertaTitulo?: string;
    origen?: 'computrabajo' | 'correo' | 'carpeta';
  } = {}
): CandidatoEnVivo {
  const slugLegacy = slugCandidato(r.indice, r.nombre);
  const ofertaId = r.oferta_id ?? opciones.ofertaId ?? '';
  const ofertaTitulo = r.oferta_titulo ?? opciones.ofertaTitulo ?? '';
  const origen = r.origen ?? opciones.origen ?? (r.url_detalle.startsWith('correo:') ? 'correo' : 'computrabajo');
  const cedula = r.cedula && r.cedula !== 'No especificada' ? r.cedula : '';

  return {
    identidadEstable: resolverIdentidadEstable({
      identidad_estable: r.identidad_estable,
      postulacion_id: r.postulacion_id,
      url_detalle: r.url_detalle,
      cedula,
      oferta_id: ofertaId,
      indice: r.indice,
      nombre: r.nombre
    }),
    postulacionId: r.postulacion_id ?? null,
    slugUnico: r.slug_unico ?? r.postulacion_id ?? r.slug ?? slugLegacy,
    slugLegacy,
    ofertaId,
    ofertaTitulo,
    origen,
    indice: r.indice,
    nombre: r.nombre,
    cedula,
    urlDetalle: r.url_detalle,
    fotoUrl: r.foto_url && !/^https?:\/\/ii\.ct-stc\.com\/\d+\/logo/i.test(r.foto_url)
      ? r.foto_url : retratoIniciales(r.nombre),
    fase: 'completo',
    etapas: etapasDesdeResultado(r),
    registro: [],
    resultado: r,
    desdeCache: Boolean(opciones.desdeCache ?? r.cache),
    terminadoEn: null
  };
}

export function resumenEstadoCandidato(candidato: CandidatoEnVivo): {
  texto: string;
  tipo: 'apto' | 'descarte' | 'proceso';
} {
  const veredicto = veredictoDe(candidato);
  const omision = candidato.resultado?.omision;
  if (veredicto === 'omitido' && omision) {
    return { texto: textoOmision(omision), tipo: 'proceso' };
  }
  const motivos = candidato.resultado?.evaluacion_idoneidad?.motivos_descarte;
  if (motivos && motivos.length > 0) {
    return { texto: motivos.join(' · '), tipo: 'descarte' };
  }
  if (veredicto === 'apto') {
    return {
      texto: `Reclutado P1: cumple las ${ETAPAS_NUCLEO.length} reglas de los parámetros de aceptación.`,
      tipo: 'apto'
    };
  }
  if (veredicto === 'analizando') {
    return { texto: 'Validando fuentes oficiales en tiempo real…', tipo: 'proceso' };
  }
  if (veredicto === 'pendiente') {
    return { texto: 'Requiere revisión manual o completar datos de identificación.', tipo: 'proceso' };
  }
  return { texto: 'Pendiente de iniciar validación.', tipo: 'proceso' };
}

const PESO_ORDEN_VEREDICTO: Record<Veredicto, number> = {
  analizando: 0,
  en_cola: 0.5,
  apto: 1,
  semillero: 1.5,
  pendiente: 2,
  no_apto: 3,
  omitido: 4
};

export function fechaUltimoAnalisis(c: CandidatoEnVivo): number | null {
  const guardada = Date.parse(c.resultado?.analizado_en ?? '');
  if (!Number.isFinite(guardada)) return c.terminadoEn;
  return Math.max(guardada, c.terminadoEn ?? guardada);
}

export function filtrarYOrdenarCandidatos(
  candidatos: CandidatoEnVivo[],
  opciones: {
    busqueda?: string;
    orden?: OrdenCandidatos;
    predicado?: (c: CandidatoEnVivo) => boolean;
  } = {}
): CandidatoEnVivo[] {
  const termino = (opciones.busqueda ?? '').trim().toLowerCase();
  const orden = opciones.orden ?? 'defecto';

  const filtrados = candidatos.filter((c) => {
    if (opciones.predicado && !opciones.predicado(c)) return false;
    if (!termino) return true;
    return c.nombre.toLowerCase().includes(termino) || c.cedula.toLowerCase().includes(termino);
  });

  return [...filtrados].sort((a, b) => {
    if (orden === 'ultimo_analisis') {
      const diferencia = (fechaUltimoAnalisis(b) ?? 0) - (fechaUltimoAnalisis(a) ?? 0);
      return diferencia || a.identidadEstable.localeCompare(b.identidadEstable);
    }
    if (orden === 'mayor_score' || orden === 'menor_score') {
      const sa = a.resultado?.evaluacion_ia?.score_total ?? null;
      const sb = b.resultado?.evaluacion_ia?.score_total ?? null;
      if (sa !== sb) {
        if (sa === null) return 1;
        if (sb === null) return -1;
        return orden === 'mayor_score' ? sb - sa : sa - sb;
      }
    }

    if (orden === 'nombre') {
      return a.nombre.localeCompare(b.nombre, 'es');
    }

    if ((orden === 'defecto' || orden === 'reciente') && (a.terminadoEn !== null || b.terminadoEn !== null)) {
      if (a.terminadoEn === null) return 1;
      if (b.terminadoEn === null) return -1;
      if (a.terminadoEn !== b.terminadoEn) return b.terminadoEn - a.terminadoEn;
    }

    const pesoA = PESO_ORDEN_VEREDICTO[veredictoDe(a)] ?? 99;
    const pesoB = PESO_ORDEN_VEREDICTO[veredictoDe(b)] ?? 99;
    if (pesoA !== pesoB) return pesoA - pesoB;
    return a.indice - b.indice;
  });
}
