import type { TransitionConfig } from "svelte/transition";
import { quartOut } from "svelte/easing";

const DESPLAZAMIENTO = 28;

const sinMovimiento = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/** direccion: 1 = se entra más hondo (llega desde la derecha), -1 = se vuelve (desde la izquierda), 0 = cambio de sección (sube). */
export function entrarPagina(_: Element, direccion: () => number): TransitionConfig {
  const d = direccion();
  return {
    duration: sinMovimiento() ? 0 : 380,
    delay: 70,
    easing: quartOut,
    css: (t, u) =>
      `opacity:${Math.min(1, t * 1.6)};transform:translate3d(${d * DESPLAZAMIENTO * u}px,${d === 0 ? 14 * u : 0}px,0)`,
  };
}

export function salirPagina(_: Element, direccion: () => number): TransitionConfig {
  const d = direccion();
  return {
    duration: sinMovimiento() ? 0 : 160,
    css: (t, u) => `opacity:${t};transform:translate3d(${-d * 10 * u}px,0,0)`,
  };
}
