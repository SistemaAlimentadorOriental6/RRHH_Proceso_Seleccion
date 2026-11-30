import type {
  CatalogoVacantesRespuesta,
  ElementoCatalogoVista,
  ResumenAnalisis,
  ResumenKpis,
  VacanteCatalogo
} from '../contratos/modelosCandidatos';

export const ID_GRUPO_OPERADOR_CONDUCTOR = 'grupo-operador-conductor';

export const RESUMEN_KPIS_VACIO: ResumenKpis = {
  postulados: 0,
  personas_unicas: 0,
  aptos: 0,
  reclutados_p1: 0,
  semilleros: 0,
  pendientes: 0,
  en_pausa: 0,
  no_aptos: 0
};

export interface TotalesGlobalesCatalogo {
  vacantes: number;
  personasTotal: number;
  computrabajo: number;
  correo: number;
  conteoParcial: boolean;
}

export interface ContadoresNavegacion {
  'validacion-logs': number;
  semillero: number;
  pendientes: number;
  descartados: number;
}

export function normalizarResumenKpis(resumen?: Partial<ResumenKpis> | null): ResumenKpis {
  const aptos = resumen?.aptos ?? resumen?.reclutados_p1 ?? 0;
  const semilleros = resumen?.semilleros ?? 0;
  const pendientes = resumen?.pendientes ?? 0;
  const noAptos = resumen?.no_aptos ?? 0;
  const postulados = resumen?.postulados ?? aptos + semilleros + pendientes + noAptos;

  return {
    postulados,
    personas_unicas: resumen?.personas_unicas ?? postulados,
    aptos,
    reclutados_p1: resumen?.reclutados_p1 ?? aptos,
    semilleros,
    pendientes,
    en_pausa: resumen?.en_pausa ?? 0,
    no_aptos: noAptos
  };
}

export function sumarResumenesKpis(lista: (ResumenKpis | null | undefined)[]): ResumenKpis {
  let postulados = 0;
  let aptos = 0;
  let semilleros = 0;
  let pendientes = 0;
  let enPausa = 0;
  let noAptos = 0;

  for (const item of lista) {
    if (!item) continue;
    const norm = normalizarResumenKpis(item);
    postulados += norm.postulados;
    aptos += norm.aptos;
    semilleros += norm.semilleros;
    pendientes += norm.pendientes;
    enPausa += norm.en_pausa ?? 0;
    noAptos += norm.no_aptos;
  }

  return {
    postulados,
    personas_unicas: postulados,
    aptos,
    reclutados_p1: aptos,
    semilleros,
    pendientes,
    en_pausa: enPausa,
    no_aptos: noAptos
  };
}

function esMiembroOperadorConductor(v: VacanteCatalogo): boolean {
  return v.origen === 'correo' || /\b(operador|conductor)/i.test(v.titulo);
}

function elementoDesdeVacante(v: VacanteCatalogo): ElementoCatalogoVista {
  const resumen = normalizarResumenKpis(v.resumen);
  return {
    id: v.id,
    slug: v.slug,
    titulo: v.titulo,
    esGrupo: false,
    origen: v.origen,
    idsMiembros: [v.id],
    totalInscritos: v.total_inscritos_portal,
    totalCorreo: v.origen === 'correo' ? (v.total_inscritos_portal ?? 0) : 0,
    conteosCompletos: v.total_inscritos_portal !== null,
    excluida: v.excluida,
    procesada: v.procesada || resumen.postulados > 0,
    errorConteo: v.error_conteo,
    resumen
  };
}

export function adaptarCatalogoParaVista(respuesta: CatalogoVacantesRespuesta): {
  elementos: ElementoCatalogoVista[];
  totalesGlobales: TotalesGlobalesCatalogo;
} {
  const porId = new Map(respuesta.vacantes.map((v) => [v.id, v]));
  const idsAgrupados = new Set<string>();
  const elementos: ElementoCatalogoVista[] = [];

  const gruposFuente = [...respuesta.grupos];
  // Fallback defensivo si el backend aún no incluyó grupos prearmados pero hay >= 2 vacantes del grupo.
  if (gruposFuente.length === 0) {
    const miembrosFallback = respuesta.vacantes.filter(esMiembroOperadorConductor);
    if (miembrosFallback.length >= 2) {
      const inscritosConocidos = miembrosFallback
        .map((m) => m.total_inscritos_portal)
        .filter((n): n is number => n !== null);
      gruposFuente.push({
        slug: ID_GRUPO_OPERADOR_CONDUCTOR,
        titulo: 'Operador / Conductor',
        ids_miembros: miembrosFallback.map((m) => m.id),
        total_vacantes: miembrosFallback.length,
        total_inscritos_portal: inscritosConocidos.length > 0
          ? inscritosConocidos.reduce((a, b) => a + b, 0)
          : null,
        conteos_completos: miembrosFallback.every((m) => m.total_inscritos_portal !== null),
        resumen: sumarResumenesKpis(miembrosFallback.map((m) => m.resumen))
      });
    }
  }

  const primerIndiceGrupo = new Map<string, string>();
  for (const g of gruposFuente) {
    for (const idM of g.ids_miembros) {
      idsAgrupados.add(idM);
      if (!primerIndiceGrupo.has(g.slug)) primerIndiceGrupo.set(g.slug, idM);
    }
  }

  const gruposInsertados = new Set<string>();

  for (const vacante of respuesta.vacantes) {
    if (!idsAgrupados.has(vacante.id)) {
      elementos.push(elementoDesdeVacante(vacante));
      continue;
    }

    const grupo = gruposFuente.find((g) => g.ids_miembros.includes(vacante.id));
    if (!grupo || gruposInsertados.has(grupo.slug)) continue;
    gruposInsertados.add(grupo.slug);

    const miembros = grupo.ids_miembros
      .map((id) => porId.get(id))
      .filter((m): m is VacanteCatalogo => Boolean(m));

    const totalCorreo = miembros
      .filter((m) => m.origen === 'correo')
      .reduce((acc, m) => acc + (m.total_inscritos_portal ?? 0), 0);

    // No anulamos el grupo completo si solo un miembro tiene total_inscritos_portal === null.
    const inscritosConocidos = miembros
      .map((m) => m.total_inscritos_portal)
      .filter((n): n is number => n !== null);
    const totalInscritos =
      grupo.total_inscritos_portal !== null
        ? grupo.total_inscritos_portal
        : inscritosConocidos.length > 0
          ? inscritosConocidos.reduce((a, b) => a + b, 0)
          : null;

    const resumen = normalizarResumenKpis(grupo.resumen);
    elementos.push({
      id: grupo.slug,
      slug: grupo.slug,
      titulo: grupo.titulo,
      esGrupo: true,
      idsMiembros: [...grupo.ids_miembros],
      totalInscritos,
      totalCorreo,
      conteosCompletos:
        grupo.conteos_completos && miembros.every((m) => m.total_inscritos_portal !== null),
      excluida: miembros.length > 0 && miembros.every((m) => m.excluida),
      procesada: miembros.some((m) => m.procesada) || resumen.postulados > 0,
      errorConteo: miembros.find((m) => m.error_conteo)?.error_conteo ?? null,
      resumen
    });
  }

  // Por si un grupo vino del backend sin miembros presentes en `respuesta.vacantes`.
  for (const grupo of gruposFuente) {
    if (gruposInsertados.has(grupo.slug)) continue;
    const resumen = normalizarResumenKpis(grupo.resumen);
    elementos.push({
      id: grupo.slug,
      slug: grupo.slug,
      titulo: grupo.titulo,
      esGrupo: true,
      idsMiembros: [...grupo.ids_miembros],
      totalInscritos: grupo.total_inscritos_portal,
      totalCorreo: 0,
      conteosCompletos: grupo.conteos_completos,
      excluida: false,
      procesada: resumen.postulados > 0,
      errorConteo: null,
      resumen
    });
  }

  let personasTotal = 0;
  let correo = 0;
  let conteoParcial = false;
  for (const el of elementos) {
    if (el.totalInscritos === null || !el.conteosCompletos) conteoParcial = true;
    personasTotal += el.totalInscritos ?? 0;
    correo += el.totalCorreo;
  }

  return {
    elementos,
    totalesGlobales: {
      vacantes: elementos.length,
      personasTotal,
      computrabajo: Math.max(personasTotal - correo, 0),
      correo,
      conteoParcial
    }
  };
}

export function calcularKpisNavegacion(elementos: ElementoCatalogoVista[]): ContadoresNavegacion {
  const totales: ContadoresNavegacion = {
    'validacion-logs': 0,
    semillero: 0,
    pendientes: 0,
    descartados: 0
  };

  for (const el of elementos) {
    const r = normalizarResumenKpis(el.resumen);
    totales['validacion-logs'] += r.aptos;
    totales.semillero += r.semilleros;
    totales.pendientes += r.pendientes;
    totales.descartados += r.no_aptos;
  }

  return totales;
}

export function resumenTarjetasVacante(
  vacante: Pick<ElementoCatalogoVista, 'resumen'>,
  resumenSse?: ResumenAnalisis | null,
  analisisActivo = false
): {
  postulados: number;
  aceptados: number;
  semilleros: number;
  rechazados: number;
  pendientes: number;
} {
  const base = normalizarResumenKpis(vacante.resumen);
  if (!analisisActivo || !resumenSse || resumenSse.procesados === 0) {
    return {
      postulados: base.postulados,
      aceptados: base.aptos,
      semilleros: base.semilleros,
      rechazados: base.no_aptos,
      pendientes: base.pendientes
    };
  }

  const semillerosSse = resumenSse.semilleros ?? 0;
  const rechazadosSse = Math.max(resumenSse.no_aptos - resumenSse.pendientes - semillerosSse, 0);
  return {
    postulados: Math.max(base.postulados, resumenSse.procesados),
    aceptados: Math.max(base.aptos, resumenSse.aptos),
    semilleros: Math.max(base.semilleros, semillerosSse),
    rechazados: Math.max(base.no_aptos, rechazadosSse),
    pendientes: Math.max(base.pendientes, resumenSse.pendientes)
  };
}
