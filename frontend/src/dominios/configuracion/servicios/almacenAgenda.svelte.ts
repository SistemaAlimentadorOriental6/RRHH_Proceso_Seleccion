import { SvelteSet } from 'svelte/reactivity';
import {
  CONFIGURACION_DIA_VACIA,
  claveMes,
  desplazarMes,
  mesesEnVentana,
  rangoVentanaMeses,
  type ConfiguracionDia
} from '../modelos/agendaCitaciones';
import { fuenteAgendaContratosHttp, fuenteAgendaHttp, type DiaAgenda, type FuenteAgenda } from './almacenAgenda';

const VENTANA_MESES_POR_DEFECTO = 3;
const MAX_VENTANA_MESES = 12;

export interface OpcionesAsegurarMes {
  ventanaMeses?: number;
  forzar?: boolean;
}

/** Contrato reactivo de acceso y caché de la agenda de citaciones (Principio de Inversión de Dependencias). */
export interface RepositorioAgenda {
  readonly dias: Record<string, ConfiguracionDia>;
  mesEstaCargado(mes: Date): boolean;
  estaCargandoMes(mes: Date): boolean;
  obtenerErrorMes(mes: Date): string | null;
  asegurarMes(mes: Date, opciones?: OpcionesAsegurarMes): Promise<void>;
  precargarMesSiguiente(mes: Date): void;
  guardarDia(fecha: string, configuracion: ConfiguracionDia): Promise<DiaAgenda>;
}

interface CargaEnVuelo {
  promesa: Promise<void>;
  registrarError: boolean;
}

/**
 * Almacén reactivo de la agenda con caché por mes, deduplicación de peticiones en vuelo
 * y carga anticipada por ventana multi-mes.
 */
export class AlmacenAgenda implements RepositorioAgenda {
  private diasEstado = $state<Record<string, ConfiguracionDia>>({});
  private mesesCargados = new SvelteSet<string>();
  private mesesCargando = new SvelteSet<string>();
  private erroresPorMes = $state<Record<string, string | null>>({});

  private cargasEnVuelo = new Map<string, CargaEnVuelo>();
  private secuencia = 0;
  private ultimaGeneracionMes = new Map<string, number>();

  constructor(private readonly fuente: FuenteAgenda = fuenteAgendaHttp) {}

  get dias(): Record<string, ConfiguracionDia> {
    return this.diasEstado;
  }

  mesEstaCargado(mes: Date): boolean {
    return this.mesesCargados.has(claveMes(mes));
  }

  estaCargandoMes(mes: Date): boolean {
    return this.mesesCargando.has(claveMes(mes));
  }

  obtenerErrorMes(mes: Date): string | null {
    return this.erroresPorMes[claveMes(mes)] ?? null;
  }

  asegurarMes(mes: Date, opciones?: OpcionesAsegurarMes): Promise<void> {
    return this.cargarVentana(mes, opciones?.ventanaMeses ?? VENTANA_MESES_POR_DEFECTO, {
      forzar: opciones?.forzar ?? false,
      registrarError: true
    });
  }

  precargarMesSiguiente(mes: Date): void {
    if (this.obtenerErrorMes(mes) !== null) return;
    const siguiente = desplazarMes(mes, 1);
    if (
      this.mesEstaCargado(siguiente) ||
      this.estaCargandoMes(siguiente) ||
      this.obtenerErrorMes(siguiente) !== null
    ) {
      return;
    }
    void this.cargarVentana(siguiente, VENTANA_MESES_POR_DEFECTO, {
      forzar: false,
      registrarError: false
    });
  }

  async guardarDia(fecha: string, configuracion: ConfiguracionDia): Promise<DiaAgenda> {
    const guardado = await this.fuente.guardarDia(fecha, configuracion);
    this.ultimaGeneracionMes.set(guardado.fecha.slice(0, 7), ++this.secuencia);
    this.diasEstado[guardado.fecha] = {
      habilitado: guardado.habilitado,
      hora: guardado.hora || CONFIGURACION_DIA_VACIA.hora,
      cupo: guardado.cupo || CONFIGURACION_DIA_VACIA.cupo
    };
    return guardado;
  }

  private cargarVentana(
    mes: Date,
    ventanaMeses: number,
    opciones: { forzar: boolean; registrarError: boolean }
  ): Promise<void> {
    const mesBase = desplazarMes(mes, 0);
    const clavePrincipal = claveMes(mesBase);
    const { forzar } = opciones;

    if (!forzar) {
      if (this.mesesCargados.has(clavePrincipal)) return Promise.resolve();
      const existente = this.cargasEnVuelo.get(clavePrincipal);
      if (existente) {
        if (opciones.registrarError) {
          existente.registrarError = true;
          this.erroresPorMes[clavePrincipal] = null;
        }
        return existente.promesa;
      }
    }

    const cantidad = Math.max(1, Math.min(MAX_VENTANA_MESES, Math.trunc(ventanaMeses)));
    const claves = mesesEnVentana(mesBase, cantidad).map(claveMes);
    const { desde, hasta } = rangoVentanaMeses(mesBase, cantidad);
    const idSolicitud = ++this.secuencia;

    const entrada: CargaEnVuelo = {
      promesa: Promise.resolve(),
      registrarError: opciones.registrarError
    };

    for (const k of claves) {
      this.mesesCargando.add(k);
      if (entrada.registrarError) this.erroresPorMes[k] = null;
      this.cargasEnVuelo.set(k, entrada);
    }

    entrada.promesa = (async () => {
      try {
        const respuesta = await this.fuente.cargar(desde, hasta);

        // Descartamos resultados si otro guardado o recarga forzada más reciente ya actualizó el mes.
        const clavesVigentes = new Set(
          claves.filter((k) => idSolicitud >= (this.ultimaGeneracionMes.get(k) ?? 0))
        );
        if (clavesVigentes.size === 0) return;

        // Limpiamos días previos de los meses actualizados para reflejar días desconfigurados si existieran.
        for (const fechaExistente of Object.keys(this.diasEstado)) {
          if (clavesVigentes.has(fechaExistente.slice(0, 7))) {
            delete this.diasEstado[fechaExistente];
          }
        }
        for (const dia of respuesta) {
          if (!clavesVigentes.has(dia.fecha.slice(0, 7))) continue;
          this.diasEstado[dia.fecha] = {
            habilitado: dia.habilitado,
            hora: dia.hora || CONFIGURACION_DIA_VACIA.hora,
            cupo: dia.cupo || CONFIGURACION_DIA_VACIA.cupo
          };
        }

        for (const k of clavesVigentes) {
          this.ultimaGeneracionMes.set(k, idSolicitud);
          this.mesesCargados.add(k);
          this.erroresPorMes[k] = null;
        }
      } catch (error) {
        if (!entrada.registrarError) return;
        const mensaje =
          error instanceof Error ? error.message : 'No se pudo leer la agenda de la base de datos.';
        for (const k of claves) {
          if (this.cargasEnVuelo.get(k) !== entrada) continue;
          if (k === clavePrincipal || !this.mesesCargados.has(k)) {
            this.erroresPorMes[k] = mensaje;
            if (forzar && k === clavePrincipal) this.mesesCargados.delete(k);
          }
        }
      } finally {
        for (const k of claves) {
          if (this.cargasEnVuelo.get(k) === entrada) {
            this.cargasEnVuelo.delete(k);
            this.mesesCargando.delete(k);
          }
        }
      }
    })();

    return entrada.promesa;
  }
}

export const almacenAgenda: RepositorioAgenda = new AlmacenAgenda();
export const almacenAgendaContratos: RepositorioAgenda = new AlmacenAgenda(fuenteAgendaContratosHttp);
