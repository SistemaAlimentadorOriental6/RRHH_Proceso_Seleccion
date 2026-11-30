/**
 * Ejecuta tareas asíncronas con concurrencia máxima acotada para proteger las 6 conexiones HTTP/1.1 del navegador.
 */
export async function ejecutarConConcurrencia<T, R>(
  items: readonly T[],
  limite: number,
  tarea: (item: T, indice: number) => Promise<R>
): Promise<R[]> {
  if (items.length === 0) return [];
  const tope = Math.max(1, Math.min(limite, items.length));
  const resultados = new Array<R>(items.length);
  let siguiente = 0;

  async function trabajador(): Promise<void> {
    while (siguiente < items.length) {
      const idx = siguiente++;
      resultados[idx] = await tarea(items[idx], idx);
    }
  }

  await Promise.all(Array.from({ length: tope }, () => trabajador()));
  return resultados;
}
