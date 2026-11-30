import type { TransitionConfig } from "svelte/transition";

// Morph "el elemento se convierte en el panel": una ventana nace del rectángulo de un
// elemento de origen (botón, celda...) y se pliega de vuelta en él al cerrar.
// Todo se pinta desde un único tick (sin animaciones CSS con reloj propio) para que
// ventana, contenido, fantasmas compartidos y cascada vayan siempre sincronizados.

export interface ParCompartido {
  origen: HTMLElement;
  destino: HTMLElement;
}

export interface OpcionesMorph {
  /** Elemento del que nace y al que regresa el panel. */
  origen: () => HTMLElement | null;
  /** Selector (dentro del nodo con la transición) de la ventana que cambia de tamaño. */
  ventana: string;
  /** Selector del contenido interno, de tamaño fijo, que se revela dentro de la ventana. */
  contenido: string;
  /** Elementos que viajan del origen al destino (icono, título...), si los hay. */
  compartidos?: (nodo: HTMLElement) => ParCompartido[];
  duracionApertura?: number;
  duracionCierre?: number;
  /** El origen sigue visible (un desplegable cuya lista sale de detrás del disparador). */
  mantenerOrigen?: boolean;
}

function bezierCubica(u: number, p0: number, p1: number, p2: number, p3: number): number {
  const inv = 1 - u;
  return inv * inv * inv * p0 + 3 * inv * inv * u * p1 + 3 * inv * u * u * p2 + u * u * u * p3;
}

// Invierte x(u) por bisección; válido mientras x1 y x2 estén en [0, 1].
function resolverU(x: number, x1: number, x2: number): number {
  let bajo = 0;
  let alto = 1;
  let u = 0.5;
  for (let i = 0; i < 14; i++) {
    u = (bajo + alto) * 0.5;
    if (bezierCubica(u, 0, x1, x2, 1) < x) bajo = u;
    else alto = u;
  }
  return u;
}

function curva(t: number, x1: number, y1: number, x2: number, y2: number): number {
  if (t <= 0) return 0;
  if (t >= 1) return 1;
  return bezierCubica(resolverU(t, x1, x2), 0, y1, y2, 1);
}

// Arranque inmediato y asentamiento largo, sin saltos.
const curvaMorph = (t: number) => curva(t, 0.32, 0.72, 0, 1);
const curvaDesvanecer = (t: number) => curva(t, 0.56, 0.27, 0, 1);

const sinMovimiento = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

const limitar = (x: number, min = 0, max = 1) => Math.min(max, Math.max(min, x));

const suave = (x: number, a: number, b: number): number => {
  const k = limitar((x - a) / (b - a));
  return k * k * (3 - 2 * k);
};

// Mezcla dos colores rgb()/rgba() computados; si no se pueden leer, salta al destino.
// Un extremo transparente toma el color del otro (si no, aparecería un tono oscuro).
function mezclarColor(desde: string, hasta: string, e: number): string {
  if (!desde.startsWith("rgb") || !hasta.startsWith("rgb")) return hasta;
  const num = (c: string) => (c.match(/[\d.]+/g) ?? []).map(Number);
  let [r1, g1, b1, a1 = 1] = num(desde);
  let [r2, g2, b2, a2 = 1] = num(hasta);
  if (a1 === 0) [r1, g1, b1] = [r2, g2, b2];
  if (a2 === 0) [r2, g2, b2] = [r1, g1, b1];
  const m = (x: number, y: number) => x + (y - x) * e;
  return `rgba(${m(r1, r2)}, ${m(g1, g2)}, ${m(b1, b2)}, ${m(a1, a2)})`;
}

function copiarEstilosTexto(destino: HTMLElement, fuente: HTMLElement): void {
  const comp = window.getComputedStyle(fuente);
  Object.assign(destino.style, {
    display: comp.display === "inline" ? "inline-block" : comp.display,
    font: comp.font,
    color: comp.color,
    letterSpacing: comp.letterSpacing,
    lineHeight: comp.lineHeight,
    borderRadius: comp.borderRadius,
    backgroundColor: comp.backgroundColor,
    alignItems: comp.alignItems,
    justifyContent: comp.justifyContent,
  });
}

export function morphDesdeOrigen(opciones: OpcionesMorph) {
  const { duracionApertura = 480, duracionCierre = 360, mantenerOrigen = false } = opciones;
  let limpiezaFantasmas: (() => void) | null = null;

  // Capa fixed en document.body con clones de los ítems compartidos. Siempre se clona el
  // destino y se escala hacia el tamaño del origen, así ambos coinciden 1:1 en los extremos.
  function crearFantasmas(pares: ParCompartido[]) {
    limpiezaFantasmas?.();
    const capa = document.createElement("div");
    Object.assign(capa.style, { position: "fixed", inset: "0", pointerEvents: "none", zIndex: "2000" });
    document.body.appendChild(capa);

    const entradas = pares.map(({ origen, destino }) => {
      const rOrig = origen.getBoundingClientRect();
      const rDest = destino.getBoundingClientRect();
      const visOrig = origen.style.visibility;
      const visDest = destino.style.visibility;

      const clon = destino.cloneNode(true) as HTMLElement;
      copiarEstilosTexto(clon, destino);
      Object.assign(clon.style, {
        position: "fixed",
        margin: "0",
        top: `${rDest.top}px`,
        left: `${rDest.left}px`,
        width: `${rDest.width}px`,
        height: `${rDest.height}px`,
        boxSizing: "border-box",
        transformOrigin: "0 0",
        pointerEvents: "none",
        willChange: "transform",
      });
      origen.style.visibility = "hidden";
      destino.style.visibility = "hidden";
      capa.appendChild(clon);

      // Escala uniforme: evita deformar el texto.
      const s = rDest.width > 0 ? rOrig.width / rDest.width : 1;
      return {
        clon,
        origen,
        destino,
        visOrig,
        visDest,
        dx: rOrig.left - rDest.left,
        // Alineado por el centro vertical: las alturas de línea de origen y destino difieren.
        dy: rOrig.top + rOrig.height / 2 - rDest.top - (rDest.height * s) / 2,
        s,
      };
    });

    let limpiado = false;
    const limpiar = () => {
      if (limpiado) return;
      limpiado = true;
      for (const it of entradas) {
        it.origen.style.visibility = it.visOrig;
        it.destino.style.visibility = it.visDest;
        it.clon.remove();
      }
      capa.remove();
    };
    limpiezaFantasmas = limpiar;
    return { entradas, limpiar };
  }

  // `pintar(a, opacidad, t)`: a = 0 es "dentro del origen", a = 1 es "panel abierto".
  // `t` (reloj lineal) solo escalona la cascada; en el cierre vale 1.
  function preparar(nodo: HTMLElement, origen: HTMLElement) {
    const ventana = nodo.querySelector(opciones.ventana) as HTMLElement | null;
    const contenido = nodo.querySelector(opciones.contenido) as HTMLElement | null;
    if (!ventana || !contenido) return null;

    const rOrig = origen.getBoundingClientRect();
    const rDest = ventana.getBoundingClientRect();
    // getComputedStyle es un objeto vivo: se leen los valores ahora, antes de pintar nada;
    // si no, el color "destino" sería el que el propio morph acaba de escribir.
    const estOrig = window.getComputedStyle(origen);
    const estDest = window.getComputedStyle(ventana);
    const colorOrig = estOrig.backgroundColor;
    const colorDest = estDest.backgroundColor;
    const radioOrigCss = parseFloat(estOrig.borderRadius) || 0;
    const radioDest = parseFloat(estDest.borderRadius) || 0;

    // Anclada con left/top explícitos: así el cálculo de posición no depende de cómo la
    // coloca el CSS (right, flex centrado...) y no se mueve sola al animar el tamaño.
    Object.assign(ventana.style, {
      position: "fixed",
      margin: "0",
      right: "auto",
      bottom: "auto",
      left: `${rDest.left}px`,
      top: `${rDest.top}px`,
    });

    // El radio real de una píldora es alto/2; interpolar desde 999 solo se notaría al final.
    const radioOrig = Math.min(radioOrigCss, Math.min(rOrig.width, rOrig.height) / 2);
    const escalaMin = Math.max(0.5, (rOrig.width / rDest.width + rOrig.height / rDest.height) / 2);

    // El contenido se ancla hacia donde está el origen: crece desde él, no desde una esquina.
    const fx = limitar((rOrig.left + rOrig.width / 2 - rDest.left) / rDest.width);
    const fy = limitar((rOrig.top + rOrig.height / 2 - rDest.top) / rDest.height);
    contenido.style.transformOrigin = `${fx * 100}% ${fy * 100}%`;

    const fantasmas = crearFantasmas(opciones.compartidos?.(nodo) ?? []);

    // `transition: none` evita que las transiciones CSS suavicen (y retrasen) lo que pinta el tick.
    const cascada = Array.from(nodo.querySelectorAll("[data-cascada]")) as HTMLElement[];
    for (const c of cascada) c.style.transition = "none";

    const pintar = (a: number, opacidad: number, t = 1) => {
      cascada.forEach((c, i) => {
        const k = suave(t, Math.min(0.12 + i * 0.07, 0.5), Math.min(0.7 + i * 0.07, 1));
        c.style.opacity = `${k}`;
        c.style.transform = `translate3d(0, ${(k - 1) * 16}px, 0)`;
      });

      const w = rOrig.width + (rDest.width - rOrig.width) * a;
      const h = rOrig.height + (rDest.height - rOrig.height) * a;
      ventana.style.width = `${w}px`;
      ventana.style.height = `${h}px`;
      ventana.style.transform = `translate3d(${(rOrig.left - rDest.left) * (1 - a)}px, ${(rOrig.top - rDest.top) * (1 - a)}px, 0)`;
      ventana.style.borderRadius = `${radioOrig + (radioDest - radioOrig) * a}px`;
      ventana.style.backgroundColor = mezclarColor(colorOrig, colorDest, a);
      // Directo en `box-shadow`: una variable CSS heredada recalcularía el estilo de todos los hijos.
      ventana.style.boxShadow = `0 16px 36px -10px rgba(15, 23, 42, ${(0.22 * a).toFixed(3)})`;

      contenido.style.width = `${rDest.width}px`;
      contenido.style.transform = `translate3d(${(w - rDest.width) * fx}px, ${(h - rDest.height) * fy}px, 0) scale(${escalaMin + (1 - escalaMin) * a})`;
      contenido.style.opacity = `${opacidad}`;

      for (const f of fantasmas.entradas) {
        f.clon.style.transform = `translate3d(${f.dx * (1 - a)}px, ${f.dy * (1 - a)}px, 0) scale(${f.s + (1 - f.s) * a})`;
      }
    };

    const restaurar = () => {
      for (const prop of ["width", "height", "transform", "borderRadius", "backgroundColor", "opacity", "boxShadow",
        "position", "margin", "right", "bottom", "left", "top", "transformOrigin"] as const) {
        ventana.style[prop] = "";
        contenido.style[prop] = "";
      }
      for (const c of cascada) {
        c.style.opacity = "";
        c.style.transform = "";
        c.style.transition = "";
      }
      fantasmas.limpiar();
    };

    return { pintar, restaurar };
  }

  // El origen queda oculto mientras el panel (que nace de él) está abierto o plegándose.
  // Sin `transition: none` un `transition: all` del origen animaría `visibility`: seguiría
  // visible bajo la ventana al abrir y, al volver, el foco se rechazaría por estar aún hidden.
  let transicionPrevia = "";
  function ocultarOrigen(origen: HTMLElement): void {
    if (mantenerOrigen) return;
    if (origen.style.visibility !== "hidden") transicionPrevia = origen.style.transition;
    origen.style.transition = "none";
    origen.style.visibility = "hidden";
  }

  function mostrarOrigen(origen: HTMLElement, nodo: HTMLElement): void {
    if (mantenerOrigen) return;
    origen.style.visibility = "";
    const foco = document.activeElement;
    if (!foco || foco === document.body || nodo.contains(foco)) origen.focus({ preventScroll: true });
    // La transición vuelve un frame después, para que no anime el cambio de visibilidad.
    requestAnimationFrame(() => {
      if (origen.style.visibility !== "hidden") origen.style.transition = transicionPrevia;
    });
  }

  function apertura(nodo: HTMLElement): TransitionConfig {
    const origen = opciones.origen();
    if (sinMovimiento() || !origen) return { duration: 0 };
    const m = preparar(nodo, origen);
    if (!m) return { duration: 0 };
    ocultarOrigen(origen);

    // Se pinta el frame 0 antes de devolver: el panel nunca se ve a tamaño completo un instante.
    const frame = (t: number) => {
      const e = curvaMorph(t);
      m.pintar(e, suave(e, 0.15, 0.7), t);
    };
    frame(0);

    return {
      duration: duracionApertura,
      tick: (t: number) => {
        frame(t);
        if (t >= 1) m.restaurar();
      },
    };
  }

  function cierre(nodo: HTMLElement): TransitionConfig {
    const origen = opciones.origen();
    if (!origen) {
      limpiezaFantasmas?.();
      return { duration: 0 };
    }
    if (sinMovimiento()) {
      mostrarOrigen(origen, nodo);
      return { duration: 0 };
    }
    const m = preparar(nodo, origen);
    if (!m) {
      mostrarOrigen(origen, nodo);
      return { duration: 0 };
    }

    return {
      duration: duracionCierre,
      tick: (t: number) => {
        // En `out:` t va de 1 a 0.
        const p = 1 - t;
        m.pintar(1 - curvaMorph(p), Math.max(0, 1 - curvaDesvanecer(p)));
        if (t <= 0) {
          m.restaurar();
          mostrarOrigen(origen, nodo);
        }
      },
    };
  }

  return { apertura, cierre };
}
