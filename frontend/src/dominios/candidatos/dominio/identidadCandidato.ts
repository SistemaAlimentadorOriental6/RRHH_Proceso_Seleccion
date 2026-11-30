import type { CandidatoEnVivo } from '../contratos/modelosCandidatos';

export function slugificar(texto: string): string {
  return texto
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

export function slugCandidato(indice: number, nombre: string): string {
  return `${indice}-${slugificar(nombre) || 'candidato'}`;
}

export function normalizarCedula(cedula: string | undefined | null): string {
  const limpia = (cedula ?? '').replace(/\D/g, '');
  return limpia.length >= 6 ? limpia : '';
}

export function claveFichaNormalizada(urlDetalle: string | undefined | null): string {
  const limpia = (urlDetalle ?? '').trim();
  if (!limpia) return '';
  if (limpia.toLowerCase().startsWith('correo:')) return limpia.toLowerCase();

  try {
    const url = new URL(limpia);
    const oi = url.searchParams.get('oi')?.trim();
    const ims = url.searchParams.get('ims')?.trim();
    if (oi && ims) {
      return `${url.pathname.toLowerCase()}?oi=${oi.toLowerCase()}&ims=${ims.toLowerCase()}`;
    }
    return `${url.origin.toLowerCase()}${url.pathname.toLowerCase()}${url.search}`;
  } catch {
    return limpia.toLowerCase();
  }
}

export interface EntradaIdentidad {
  identidad_estable?: string;
  postulacion_id?: string;
  url_detalle?: string;
  cedula?: string;
  oferta_id?: string;
  indice?: number;
  nombre?: string;
}

export function resolverIdentidadEstable(entrada: EntradaIdentidad): string {
  if (entrada.identidad_estable?.trim()) return entrada.identidad_estable.trim();
  if (entrada.postulacion_id?.trim()) return `post:${entrada.postulacion_id.trim()}`;

  const ficha = claveFichaNormalizada(entrada.url_detalle);
  if (ficha) return `ficha:${ficha}`;

  const cc = normalizarCedula(entrada.cedula);
  if (cc) return `cc:${cc}`;

  const oferta = (entrada.oferta_id ?? 'sin-oferta').trim().toLowerCase();
  const nombre = slugificar(entrada.nombre ?? '') || 'candidato';
  return `tmp:${oferta}:${entrada.indice ?? 0}:${nombre}`;
}

export function claveRutaCandidato(
  candidato: Pick<CandidatoEnVivo, 'slugUnico' | 'postulacionId' | 'slugLegacy' | 'indice' | 'nombre'>
): string {
  if (candidato.slugUnico) return candidato.slugUnico;
  if (candidato.postulacionId) return candidato.postulacionId;
  if (candidato.slugLegacy) return candidato.slugLegacy;
  return slugCandidato(candidato.indice, candidato.nombre);
}

export function coincideIdentificadorRuta(candidato: CandidatoEnVivo, segmentoUrl: string): boolean {
  const objetivo = decodeURIComponent(segmentoUrl).trim();
  if (!objetivo) return false;

  if (candidato.postulacionId && candidato.postulacionId === objetivo) return true;
  if (candidato.slugUnico && candidato.slugUnico === objetivo) return true;
  if (candidato.identidadEstable === objetivo) return true;
  if (candidato.slugLegacy === objetivo) return true;
  if (slugCandidato(candidato.indice, candidato.nombre) === objetivo) return true;

  const ccObjetivo = normalizarCedula(objetivo);
  if (ccObjetivo && ccObjetivo === objetivo && normalizarCedula(candidato.cedula) === ccObjetivo) {
    return true;
  }

  return false;
}

export function claveDeduplicacionPersona(
  candidato: Pick<CandidatoEnVivo, 'cedula' | 'postulacionId' | 'urlDetalle' | 'identidadEstable'>
): string {
  const cc = normalizarCedula(candidato.cedula);
  if (cc) return `cc:${cc}`;
  if (candidato.postulacionId) return `post:${candidato.postulacionId}`;
  const ficha = claveFichaNormalizada(candidato.urlDetalle);
  if (ficha) return `ficha:${ficha}`;
  return candidato.identidadEstable;
}

export function deduplicarCandidatosPorPersona(
  candidatos: CandidatoEnVivo[],
  prioridadDe: (c: CandidatoEnVivo) => number
): CandidatoEnVivo[] {
  const mejores = new Map<string, CandidatoEnVivo>();

  for (const candidato of candidatos) {
    const clave = claveDeduplicacionPersona(candidato);
    const actual = mejores.get(clave);
    if (!actual) {
      mejores.set(clave, candidato);
      continue;
    }

    const prioNueva = prioridadDe(candidato);
    const prioActual = prioridadDe(actual);
    if (prioNueva < prioActual) {
      mejores.set(clave, candidato);
      continue;
    }
    if (prioNueva === prioActual) {
      const tiempoNuevo = candidato.terminadoEn ?? 0;
      const tiempoActual = actual.terminadoEn ?? 0;
      if (tiempoNuevo > tiempoActual || (!actual.postulacionId && Boolean(candidato.postulacionId))) {
        mejores.set(clave, candidato);
      }
    }
  }

  return [...mejores.values()];
}

export function retratoIniciales(nombre: string): string {
  const iniciales = nombre
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]?.toUpperCase() ?? '')
    .join('');
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 320"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#e8f8ea"/><stop offset="1" stop-color="#c8f0ce"/></linearGradient></defs><rect width="320" height="320" rx="48" fill="url(#g)"/><text x="160" y="190" text-anchor="middle" font-family="Poppins, sans-serif" font-weight="700" font-size="110" fill="#2c3e50">${iniciales}</text></svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}
