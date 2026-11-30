import type { ElementoCatalogoVista, EstadoCarga } from '../contratos/modelosCandidatos';
import {
  calcularKpisNavegacion,
  type ContadoresNavegacion
} from '../dominio/calculoKpis';
import { almacenVacantes } from './almacenVacantes.svelte';

export interface FuenteCatalogoContadores {
  readonly vacantes: ElementoCatalogoVista[];
  readonly estadoCarga: EstadoCarga;
}

/** Deriva los contadores de navegación de la barra lateral desde el catálogo autoritativo. */
export class AlmacenContadoresNavegacion {
  private readonly almacen: FuenteCatalogoContadores = almacenVacantes;

  readonly conteos: ContadoresNavegacion = $derived(
    calcularKpisNavegacion(this.almacen.vacantes)
  );
  readonly cargando: boolean = $derived(this.almacen.estadoCarga === 'cargando');

  constructor(almacen: FuenteCatalogoContadores = almacenVacantes) {
    this.almacen = almacen;
  }
}

export const almacenContadoresNavegacion = new AlmacenContadoresNavegacion();
