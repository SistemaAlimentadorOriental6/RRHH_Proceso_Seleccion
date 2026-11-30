import type {
  CatalogoVacantesRespuesta,
  ElementoCatalogoVista,
  EstadoCarga,
  EstadoSincronizacion,
  VacanteCatalogo
} from '../contratos/modelosCandidatos';
import type { RepositorioVacantes } from '../contratos/RepositorioVacantes';
import {
  ID_GRUPO_OPERADOR_CONDUCTOR,
  adaptarCatalogoParaVista,
  type TotalesGlobalesCatalogo
} from '../dominio/calculoKpis';
import {
  DIAS_HABILES_POR_DEFECTO,
  HORARIOS_POR_DEFECTO
} from '../dominio/formatoVentanasComputrabajo';
import { clienteVacantesHttpPorDefecto } from '../infraestructura/clienteVacantesHttp';

const TOTALES_VACIOS: TotalesGlobalesCatalogo = {
  vacantes: 0,
  personasTotal: 0,
  computrabajo: 0,
  correo: 0,
  conteoParcial: false
};

function parsearMarcaTiempo(fechaIso: string | null | undefined): number | null {
  if (!fechaIso) return null;
  const ms = Date.parse(fechaIso);
  return Number.isNaN(ms) ? null : ms;
}

/** Almacén reactivo del catálogo de vacantes y grupos con máquina de estados explícita. */
export class AlmacenVacantes {
  estadoCarga = $state<EstadoCarga>('inicial');
  error = $state<string | null>(null);
  aviso = $state<string | null>(null);
  vacantes = $state<ElementoCatalogoVista[]>([]);
  sincronizando = $state(false);
  totalesGlobales = $state<TotalesGlobalesCatalogo>({ ...TOTALES_VACIOS });

  readonly cargando = $derived(this.estadoCarga === 'cargando');

  private vacantesCrudas = $state<VacanteCatalogo[]>([]);
  private estadoSincronizacion = $state<EstadoSincronizacion | null>(null);

  /** Última sincronización con Computrabajo; si el backend no la informa, la más reciente entre las vacantes. */
  readonly ultimaSincronizacionEn = $derived.by((): number | null => {
    const global = parsearMarcaTiempo(this.estadoSincronizacion?.ultima_en);
    if (global !== null) return global;
    const porVacante = this.vacantesCrudas
      .map((v) => parsearMarcaTiempo(v.ultima_sincronizacion_en))
      .filter((ms): ms is number => ms !== null);
    return porVacante.length > 0 ? Math.max(...porVacante) : null;
  });
  readonly proximaVentanaEn = $derived(
    parsearMarcaTiempo(this.estadoSincronizacion?.proxima_ventana_en)
  );
  readonly enVentana = $derived(Boolean(this.estadoSincronizacion?.en_ventana));
  readonly ventanaActual = $derived(this.estadoSincronizacion?.ventana_actual ?? null);
  readonly horarios = $derived<readonly string[]>(
    this.estadoSincronizacion?.horarios?.length
      ? this.estadoSincronizacion.horarios
      : HORARIOS_POR_DEFECTO
  );
  readonly diasHabiles = $derived<readonly string[]>(
    this.estadoSincronizacion?.dias_habiles?.length
      ? this.estadoSincronizacion.dias_habiles
      : DIAS_HABILES_POR_DEFECTO
  );
  readonly modoProgramado = $derived(this.estadoSincronizacion?.modo === 'programado');
  /** Disparo manual de Computrabajo: cerrado hasta conocer el estado y siempre que el modo sea programado sin permiso explícito. */
  readonly permiteManual = $derived(
    this.estadoSincronizacion
      ? (this.estadoSincronizacion.permite_manual ?? !this.modoProgramado)
      : false
  );
  private promesaEnVuelo: Promise<void> | null = null;
  private controladorCarga: AbortController | null = null;
  private etag: string | null = null;

  constructor(
    private readonly repositorio: RepositorioVacantes = clienteVacantesHttpPorDefecto
  ) {}

  asegurarCargado(): Promise<void> {
    if (this.promesaEnVuelo) return this.promesaEnVuelo;
    if (this.estadoCarga === 'listo') return Promise.resolve();
    return this.cargarCatalogo({ mostrarCargando: true, usarEtag: false });
  }

  /**
   * Relee el catálogo desde la base de datos (GET /api/v2/vacantes). Solo dispara la sincronización
   * con Computrabajo si se pide y el backend permite el disparo manual; en modo programado nunca lo hace.
   */
  async recargar(forzarSincronizacion = false): Promise<void> {
    if (forzarSincronizacion && this.permiteManual) {
      this.sincronizando = true;
      this.aviso = null;
      try {
        const estadoSync = await this.repositorio.sincronizarComputrabajo(true);
        this.sincronizando = Boolean(estadoSync.en_curso);
        this.estadoSincronizacion = estadoSync;
        if (estadoSync.error) {
          this.aviso = `No se pudo sincronizar Computrabajo: ${estadoSync.error}`;
        }
      } catch (err) {
        this.sincronizando = false;
        const mensaje =
          err instanceof Error ? err.message : 'No se pudo sincronizar Computrabajo';
        if (this.vacantes.length > 0) {
          this.aviso = `No se pudo sincronizar Computrabajo: ${mensaje}`;
        } else {
          this.estadoCarga = 'error';
          this.error = mensaje;
        }
        return;
      }
    }

    await this.cargarCatalogo({
      mostrarCargando: this.vacantes.length === 0,
      usarEtag: false
    });
  }

  vacantePorId(id: string): ElementoCatalogoVista | undefined {
    const buscado = id.trim().toLowerCase();
    if (!buscado) return undefined;
    return this.vacantes.find(
      (v) =>
        v.id.toLowerCase() === buscado ||
        v.slug.toLowerCase() === buscado ||
        v.idsMiembros.some((m) => m.toLowerCase() === buscado)
    );
  }

  /** Resuelve miembros de forma dinámica desde el catálogo vigente (sin closures congelados). */
  miembrosDe(idOGrupo: string): VacanteCatalogo[] {
    const elemento = this.vacantePorId(idOGrupo);
    if (!elemento) return [];
    const ids = new Set(elemento.idsMiembros.map((id) => id.toLowerCase()));
    return this.vacantesCrudas.filter((v) => ids.has(v.id.toLowerCase()));
  }

  idsMiembrosDe(idOGrupo: string): string[] {
    return this.vacantePorId(idOGrupo)?.idsMiembros ?? [];
  }

  esGrupo(idOGrupo: string): boolean {
    const elemento = this.vacantePorId(idOGrupo);
    return (
      Boolean(elemento?.esGrupo) ||
      idOGrupo.trim().toLowerCase() === ID_GRUPO_OPERADOR_CONDUCTOR
    );
  }

  async aplicarActualizacionCatalogo(
    respuesta?: CatalogoVacantesRespuesta
  ): Promise<void> {
    if (respuesta) {
      this.aplicarRespuesta(respuesta);
      return;
    }
    if (this.promesaEnVuelo) return this.promesaEnVuelo;
    await this.cargarCatalogo({
      mostrarCargando: false,
      usarEtag: this.vacantes.length > 0
    });
  }

  async notificarEventoVacantes(datos: {
    error?: string;
    parcial?: boolean;
  }): Promise<void> {
    if (datos.error) {
      this.sincronizando = false;
      if (this.vacantes.length > 0) {
        this.aviso = `No se pudo actualizar la lista de vacantes: ${datos.error}`;
      } else {
        this.estadoCarga = 'error';
        this.error = datos.error;
      }
      return;
    }
    if (datos.parcial === false) {
      this.sincronizando = false;
    }
    await this.aplicarActualizacionCatalogo();
  }

  reiniciar(): void {
    this.controladorCarga?.abort();
    this.controladorCarga = null;
    this.promesaEnVuelo = null;
    this.estadoCarga = 'inicial';
    this.error = null;
    this.aviso = null;
    this.vacantes = [];
    this.vacantesCrudas = [];
    this.sincronizando = false;
    this.estadoSincronizacion = null;
    this.totalesGlobales = { ...TOTALES_VACIOS };
    this.etag = null;
  }

  private cargarCatalogo(opciones: {
    mostrarCargando: boolean;
    usarEtag: boolean;
  }): Promise<void> {
    this.controladorCarga?.abort();
    const controlador = new AbortController();
    this.controladorCarga = controlador;

    if (opciones.mostrarCargando) {
      this.estadoCarga = 'cargando';
      this.error = null;
    }

    const promesa = (async () => {
      try {
        const respuesta = await this.repositorio.obtenerCatalogo({
          etag: opciones.usarEtag ? this.etag : null,
          senal: controlador.signal
        });
        if (this.controladorCarga !== controlador) return;
        this.aplicarRespuesta(respuesta);
      } catch (err) {
        if (err instanceof DOMException && err.name === 'AbortError') return;
        if (this.controladorCarga !== controlador) return;

        const mensaje =
          err instanceof Error ? err.message : 'No se pudieron cargar las vacantes';
        if (this.vacantes.length > 0) {
          this.estadoCarga = 'listo';
          this.aviso = `No se pudo actualizar la lista de vacantes: ${mensaje}`;
        } else {
          this.estadoCarga = 'error';
          this.error = mensaje;
        }
      } finally {
        // Libera promesaEnVuelo solo si corresponde a la petición activa para no bloquear reintentos.
        if (this.controladorCarga === controlador) {
          this.promesaEnVuelo = null;
          this.controladorCarga = null;
        }
      }
    })();

    this.promesaEnVuelo = promesa;
    return promesa;
  }

  private aplicarRespuesta(respuesta: CatalogoVacantesRespuesta): void {
    if (respuesta.etag !== undefined) {
      this.etag = respuesta.etag;
    }

    if (respuesta.sinCambios) {
      this.estadoCarga = 'listo';
      this.error = null;
      return;
    }

    this.vacantesCrudas = [...respuesta.vacantes];
    const adaptacion = adaptarCatalogoParaVista(respuesta);
    this.vacantes = adaptacion.elementos;
    this.totalesGlobales = adaptacion.totalesGlobales;
    this.sincronizando = Boolean(respuesta.sincronizacion?.en_curso);
    this.estadoSincronizacion = respuesta.sincronizacion ?? null;
    this.aviso = respuesta.sincronizacion?.error ?? null;
    this.error = null;
    this.estadoCarga = 'listo';
  }
}

export const almacenVacantes = new AlmacenVacantes();
