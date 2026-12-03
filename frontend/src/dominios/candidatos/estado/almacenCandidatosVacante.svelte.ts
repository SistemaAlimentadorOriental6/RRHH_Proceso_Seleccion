import { SvelteMap } from 'svelte/reactivity';
import { ErrorApi, pedirJson } from '../../../compartido/servicios/clienteHttp';
import type {
  CandidatoApi,
  CandidatoEnVivo,
  ElementoCatalogoVista,
  EstadoCarga,
  EstadoEtapa,
  FaseCandidato,
  FiltroCandidatos,
  FiltroVisto,
  FiltroComunicado,
  IdEtapa,
  NivelLinea,
  OrdenCandidatos,
  PaginaCandidatosRespuesta,
  ResumenKpis
} from '../contratos/modelosCandidatos';
import type { RepositorioCandidatos } from '../contratos/RepositorioCandidatos';
import { ID_GRUPO_OPERADOR_CONDUCTOR } from '../dominio/calculoKpis';
import {
  candidatoDesdeApi,
  etapasDesdeResultado,
  filtrarYOrdenarCandidatos,
  nuevoCandidatoVivo,
  veredictoDe,
  textoOmision
} from '../dominio/evaluacionEtapas';
import {
  claveFichaNormalizada,
  coincideIdentificadorRuta,
  resolverIdentidadEstable,
  slugCandidato
} from '../dominio/identidadCandidato';
import { clienteCandidatosHttpPorDefecto } from '../infraestructura/clienteCandidatosHttp';
import { ejecutarConConcurrencia } from '../infraestructura/colaConcurrencia';
import { almacenVacantes } from './almacenVacantes.svelte';

const MAX_LINEAS_REGISTRO = 300;
const LIMITE_POR_DEFECTO = 50;

export interface ConsultorCatalogoVacantes {
  readonly vacantes: ElementoCatalogoVista[];
  vacantePorId(id: string): ElementoCatalogoVista | undefined;
}

export interface OpcionesCargaCandidatos {
  filtro?: FiltroCandidatos;
  busqueda?: string;
  orden?: OrdenCandidatos;
  visto?: FiltroVisto;
  comunicado?: FiltroComunicado;
  limite?: number;
  deduplicarPersona?: boolean;
  incluirCv?: boolean;
  analisisActivo?: boolean;
}

export interface OpcionesParcheEnVivo {
  repitiendo?: boolean;
  forzado?: boolean;
  alcanceJobId?: string | null;
}

const MAPA_ESTADO_ETAPA: Record<string, EstadoEtapa> = {
  iniciada: 'ejecutando',
  ejecutando: 'ejecutando',
  reintentando: 'reintentando',
  ok: 'ok',
  rechazado: 'rechazado',
  semillero: 'semillero',
  alerta: 'alerta',
  error: 'error',
  omitida: 'omitida'
};

function horaActual(): string {
  const d = new Date();
  const dos = (n: number) => String(n).padStart(2, '0');
  return `${dos(d.getHours())}:${dos(d.getMinutes())}:${dos(d.getSeconds())}`;
}

function esGrupoAlcance(
  alcanceId: string,
  elemento?: ElementoCatalogoVista
): boolean {
  if (elemento) return elemento.esGrupo;
  const limpio = alcanceId.trim().toLowerCase();
  return limpio === ID_GRUPO_OPERADOR_CONDUCTOR || limpio.startsWith('grupo-');
}

function filtroDeTransversal(
  tipo: 'descartados' | 'semillero' | 'pendientes'
): FiltroCandidatos {
  if (tipo === 'semillero') return 'semilleros';
  if (tipo === 'pendientes') return 'pendientes';
  return 'no_aptos';
}

/** Almacén de candidatos por alcance (vacante, grupo, transversal o detalle directo) indexado por identidadEstable. */
export class AlmacenCandidatosVacante {
  alcanceId = $state<string | null>(null);
  estadoCarga = $state<EstadoCarga>('inicial');
  errorCarga = $state<string | null>(null);
  estadoCargaDetalle = $state<EstadoCarga>('inicial');
  errorDetalle = $state<string | null>(null);
  candidatoDetalle = $state<CandidatoEnVivo | null>(null);
  kpisAlcance = $state<ResumenKpis | null>(null);
  totalServidor = $state(0);
  hayMas = $state(false);
  cargandoMas = $state(false);
  filtro = $state<FiltroCandidatos>('todos');
  busqueda = $state('');
  orden = $state<OrdenCandidatos>('defecto');
  visto = $state<FiltroVisto>('todos');
  comunicado = $state<FiltroComunicado>('todos');

  private porIdentidad = new SvelteMap<string, CandidatoEnVivo>();

  readonly candidatos = $derived.by((): CandidatoEnVivo[] => {
    const lista = [...this.porIdentidad.values()];
    if (this.orden === 'indice') {
      return lista.sort((a, b) => a.indice - b.indice);
    }
    return filtrarYOrdenarCandidatos(lista, { orden: this.orden });
  });

  private limiteActual = LIMITE_POR_DEFECTO;
  private offsetActual = 0;
  private deduplicarActual = false;
  private incluirCvActual = false;
  private etagLista: string | null = null;

  private solicitudPorAlcance = new Map<string, number>();
  private secuenciaGlobal = 0;
  private controladorLista: AbortController | null = null;
  private solicitudDetalle = 0;
  private controladorDetalle: AbortController | null = null;
  private contadorLineas = 0;

  constructor(
    private readonly repositorio: RepositorioCandidatos = clienteCandidatosHttpPorDefecto,
    private readonly catalogoVacantes: ConsultorCatalogoVacantes = almacenVacantes
  ) {}

  async cargarLista(
    alcanceId: string,
    opciones: OpcionesCargaCandidatos = {}
  ): Promise<void> {
    const filtro = opciones.filtro ?? 'todos';
    const busqueda = opciones.busqueda ?? '';
    const orden = opciones.orden ?? 'defecto';
    const visto = opciones.visto ?? 'todos';
    const comunicado = opciones.comunicado ?? 'todos';
    const limite = opciones.limite ?? LIMITE_POR_DEFECTO;
    const incluirCv = opciones.incluirCv ?? false;

    const elemento = this.catalogoVacantes.vacantePorId(alcanceId);
    const esGrupo = esGrupoAlcance(alcanceId, elemento);
    const deduplicar = opciones.deduplicarPersona ?? esGrupo;

    const mismoAlcanceYFiltro =
      this.alcanceId === alcanceId &&
      this.filtro === filtro &&
      this.busqueda === busqueda &&
      this.visto === visto &&
      this.comunicado === comunicado &&
      this.orden === orden;

    this.controladorLista?.abort();
    const controlador = new AbortController();
    this.controladorLista = controlador;
    const ticket = this.emitirTicket(alcanceId);

    this.alcanceId = alcanceId;
    this.filtro = filtro;
    this.busqueda = busqueda;
    this.orden = orden;
    this.visto = visto;
    this.comunicado = comunicado;
    this.limiteActual = limite;
    this.deduplicarActual = deduplicar;
    this.incluirCvActual = incluirCv;
    this.errorCarga = null;
    this.cargandoMas = false;

    if (!mismoAlcanceYFiltro) {
      this.limpiarFueraDeAlcance(alcanceId, filtro, busqueda);
      this.kpisAlcance = null;
      this.totalServidor = 0;
      this.hayMas = false;
      this.offsetActual = 0;
      this.etagLista = null;
    }

    this.estadoCarga = 'cargando';

    try {
      const resp = await this.consultarPaginaAlcance(
        alcanceId,
        elemento,
        {
          filtro,
          deduplicar_persona: deduplicar,
          busqueda: busqueda.trim() || undefined,
          orden,
          visto,
          comunicado,
          limite,
          offset: 0,
          incluir_cv: incluirCv
        },
        null,
        controlador.signal
      );

      if (this.esTicketObsoleto(alcanceId, ticket)) return;

      if (!resp.sinCambios) {
        if (mismoAlcanceYFiltro && !opciones.analisisActivo) {
          this.depurarCompletosObsoletos(resp.items);
        }
        this.fusionarListaGuardados(resp.items, {
          ofertaIdFallback: esGrupo ? undefined : alcanceId,
          ofertaTituloFallback: elemento?.titulo
        });
        this.kpisAlcance = resp.kpis;
        this.totalServidor = resp.paginacion.total;
        this.hayMas = resp.paginacion.hay_mas;
        this.offsetActual = resp.items.length;
        this.etagLista = resp.etag;
      }

      this.errorCarga = null;
      this.estadoCarga = 'listo';
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return;
      if (this.esTicketObsoleto(alcanceId, ticket)) return;

      this.errorCarga =
        err instanceof Error ? err.message : 'No se pudieron cargar los candidatos';
      this.estadoCarga = 'error';
    } finally {
      if (this.controladorLista === controlador) {
        this.controladorLista = null;
      }
    }
  }

  async cargarMas(): Promise<void> {
    const alcance = this.alcanceId;
    if (
      !alcance ||
      alcance.startsWith('transversal:') ||
      !this.hayMas ||
      this.cargandoMas ||
      this.estadoCarga === 'cargando'
    ) {
      return;
    }

    const ticket = this.solicitudPorAlcance.get(alcance) ?? 0;
    const elemento = this.catalogoVacantes.vacantePorId(alcance);
    const controlador = new AbortController();
    this.cargandoMas = true;

    try {
      const resp = await this.consultarPaginaAlcance(
        alcance,
        elemento,
        {
          filtro: this.filtro,
          deduplicar_persona: this.deduplicarActual,
          busqueda: this.busqueda.trim() || undefined,
          orden: this.orden,
          visto: this.visto,
          comunicado: this.comunicado,
          limite: this.limiteActual,
          offset: this.offsetActual,
          incluir_cv: this.incluirCvActual
        },
        null,
        controlador.signal
      );

      if (this.esTicketObsoleto(alcance, ticket)) return;

      this.fusionarListaGuardados(resp.items, {
        ofertaIdFallback: esGrupoAlcance(alcance, elemento) ? undefined : alcance,
        ofertaTituloFallback: elemento?.titulo
      });
      this.offsetActual += resp.items.length;
      this.totalServidor = resp.paginacion.total;
      this.hayMas = resp.paginacion.hay_mas;
      this.kpisAlcance = resp.kpis;
      this.errorCarga = null;
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return;
      if (this.esTicketObsoleto(alcance, ticket)) return;

      this.errorCarga =
        err instanceof Error
          ? err.message
          : 'No se pudieron cargar más candidatos';
    } finally {
      this.cargandoMas = false;
    }
  }

  async cargarDetalle(
    alcanceId: string | null,
    segmentoCandidato: string,
    opciones: { incluirCv?: boolean; forzar?: boolean } = {}
  ): Promise<CandidatoEnVivo | null> {
    this.controladorDetalle?.abort();
    const controlador = new AbortController();
    this.controladorDetalle = controlador;
    const ticket = ++this.solicitudDetalle;

    const existente = this.obtenerPorIdentificador(segmentoCandidato);
    if (existente && !opciones.forzar && !opciones.incluirCv) {
      this.candidatoDetalle = existente;
      this.errorDetalle = null;
      this.estadoCargaDetalle = 'listo';
      return existente;
    }

    this.candidatoDetalle = existente ?? null;
    this.errorDetalle = null;
    this.estadoCargaDetalle = 'cargando';

    try {
      const api = await this.repositorio.obtenerPorIdentificador(
        segmentoCandidato,
        opciones.incluirCv ?? true,
        controlador.signal
      );
      if (ticket !== this.solicitudDetalle) return null;

      const adaptado = candidatoDesdeApi(api, { desdeCache: Boolean(api.cache) });
      const clavePrev = this.buscarClaveExistente(adaptado);
      const fusionado = this.guardarCandidatoFusionado(adaptado, clavePrev);
      this.candidatoDetalle = fusionado;
      this.errorDetalle = null;
      this.estadoCargaDetalle = 'listo';
      return fusionado;
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return null;
      if (ticket !== this.solicitudDetalle) return null;

      if (err instanceof ErrorApi && err.codigo === 404) {
        if (alcanceId) {
          const encontradoEnAlcance = await this.buscarDetalleEnAlcance(
            alcanceId,
            segmentoCandidato,
            controlador.signal
          );
          if (ticket !== this.solicitudDetalle) return null;
          if (encontradoEnAlcance) {
            this.candidatoDetalle = encontradoEnAlcance;
            this.errorDetalle = null;
            this.estadoCargaDetalle = 'listo';
            return encontradoEnAlcance;
          }
        }
        this.candidatoDetalle = existente ?? null;
        this.errorDetalle = null;
        this.estadoCargaDetalle = 'listo';
        return this.candidatoDetalle;
      }

      this.errorDetalle =
        err instanceof Error ? err.message : 'No se pudo cargar el detalle del candidato';
      this.estadoCargaDetalle = 'error';
      return null;
    } finally {
      if (this.controladorDetalle === controlador) {
        this.controladorDetalle = null;
      }
    }
  }

  async cargarTransversalPorEstado(
    tipo: 'descartados' | 'semillero' | 'pendientes',
    busqueda = ''
  ): Promise<void> {
    const alcanceTransversal = `transversal:${tipo}`;
    const filtro = filtroDeTransversal(tipo);

    this.controladorLista?.abort();
    const controlador = new AbortController();
    this.controladorLista = controlador;
    const ticket = this.emitirTicket(alcanceTransversal);

    this.alcanceId = alcanceTransversal;
    this.filtro = filtro;
    this.busqueda = busqueda;
    this.orden = 'defecto';
    this.errorCarga = null;
    this.cargandoMas = false;
    this.hayMas = false;
    this.kpisAlcance = null;
    this.limpiarFueraDeAlcance(alcanceTransversal, filtro, busqueda);
    this.estadoCarga = 'cargando';

    try {
      if (typeof this.repositorio.listarTransversal === 'function') {
        try {
          const resp = await this.repositorio.listarTransversal(
            {
              filtro,
              busqueda: busqueda.trim() || undefined,
              deduplicar_persona: true,
              limite: 200,
              offset: 0
            },
            null,
            controlador.signal
          );
          if (this.esTicketObsoleto(alcanceTransversal, ticket)) return;

          this.fusionarListaGuardados(resp.items);
          this.kpisAlcance = resp.kpis;
          this.totalServidor = resp.paginacion.total;
          this.hayMas = resp.paginacion.hay_mas;
          this.offsetActual = resp.items.length;
          this.errorCarga = null;
          this.estadoCarga = 'listo';
          return;
        } catch (err) {
          if (err instanceof DOMException && err.name === 'AbortError') return;
          if (!(err instanceof ErrorApi && (err.codigo === 404 || err.codigo === 405))) {
            throw err;
          }
        }
      }

      const elementosBase = this.catalogoVacantes.vacantes;
      const procesadas = elementosBase.filter(
        (v) => v.esGrupo || v.procesada || (v.resumen?.postulados ?? 0) > 0
      );
      const objetivos = procesadas.length > 0 ? procesadas : elementosBase;

      if (objetivos.length === 0) {
        if (this.esTicketObsoleto(alcanceTransversal, ticket)) return;
        this.totalServidor = this.porIdentidad.size;
        this.estadoCarga = 'listo';
        return;
      }

      const errores: string[] = [];
      const lotes = await ejecutarConConcurrencia(objetivos, 2, async (el) => {
        try {
          const resp = el.esGrupo
            ? await this.repositorio.listarPorGrupo(
                el.slug || el.id,
                {
                  filtro,
                  deduplicar_persona: true,
                  busqueda: busqueda.trim() || undefined,
                  limite: 200,
                  offset: 0
                },
                null,
                controlador.signal
              )
            : await this.repositorio.listarPorVacante(
                el.id,
                {
                  filtro,
                  busqueda: busqueda.trim() || undefined,
                  limite: 200,
                  offset: 0
                },
                null,
                controlador.signal
              );
          return { el, items: resp.items };
        } catch (err) {
          if (err instanceof DOMException && err.name === 'AbortError') throw err;
          errores.push(
            `${el.titulo}: ${err instanceof Error ? err.message : 'error de consulta'}`
          );
          return { el, items: [] as CandidatoApi[] };
        }
      });

      if (this.esTicketObsoleto(alcanceTransversal, ticket)) return;

      for (const lote of lotes) {
        this.fusionarListaGuardados(lote.items, {
          ofertaIdFallback: lote.el.esGrupo ? undefined : lote.el.id,
          ofertaTituloFallback: lote.el.titulo
        });
      }

      this.totalServidor = this.porIdentidad.size;
      if (errores.length > 0) {
        this.errorCarga = errores.join(' · ');
        this.estadoCarga = this.porIdentidad.size > 0 ? 'listo' : 'error';
      } else {
        this.errorCarga = null;
        this.estadoCarga = 'listo';
      }
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return;
      if (this.esTicketObsoleto(alcanceTransversal, ticket)) return;

      this.errorCarga =
        err instanceof Error
          ? err.message
          : 'No se pudieron consultar los candidatos';
      this.estadoCarga = this.porIdentidad.size > 0 ? 'listo' : 'error';
    } finally {
      if (this.controladorLista === controlador) {
        this.controladorLista = null;
      }
    }
  }

  /** Marca o desmarca a una persona como vista (por usuario). Se refleja de inmediato y se revierte si el servidor falla. */
  async marcarVisto(personaId: string, visto: boolean): Promise<void> {
    const aplicar = (valor: boolean) => {
      for (const [id, c] of [...this.porIdentidad]) {
        if (c.resultado?.persona_id === personaId) {
          this.porIdentidad.set(id, { ...c, resultado: { ...c.resultado, visto: valor } });
        }
      }
    };
    aplicar(visto);
    try {
      await pedirJson(`/api/personas/${encodeURIComponent(personaId)}/visto`, { method: visto ? 'PUT' : 'DELETE' });
    } catch (e) {
      aplicar(!visto);
      throw e;
    }
  }

  obtenerPorIdentificador(segmento: string): CandidatoEnVivo | undefined {
    const limpio = segmento.trim();
    if (!limpio) return undefined;

    if (this.candidatoDetalle && coincideIdentificadorRuta(this.candidatoDetalle, limpio)) {
      return this.candidatoDetalle;
    }

    for (const c of this.porIdentidad.values()) {
      if (coincideIdentificadorRuta(c, limpio)) return c;
    }
    return undefined;
  }

  aplicarParcheEnVivo(
    tipo: string,
    datos: Record<string, unknown>,
    opciones: OpcionesParcheEnVivo = {}
  ): void {
    const ofertaEvento =
      typeof datos.oferta_id === 'string' ? datos.oferta_id : undefined;

    if (
      this.alcanceId &&
      ofertaEvento &&
      !this.perteneceAlAlcanceActual(ofertaEvento, opciones.alcanceJobId)
    ) {
      return;
    }

    switch (tipo) {
      case 'candidato.descubierto':
        this.aplicarDescubierto(datos, Boolean(opciones.forzado));
        break;
      case 'candidato.etapa':
        this.aplicarEtapa(datos);
        break;
      case 'candidato.completo':
        this.aplicarCompleto(
          datos as unknown as CandidatoApi,
          Boolean(opciones.repitiendo)
        );
        break;
      case 'candidato.guardado':
        this.aplicarGuardado(datos);
        break;
      case 'candidato.error_guardado':
        this.aplicarErrorGuardado(datos);
        break;
      default:
        break;
    }
  }

  /** Devuelve candidatos que quedaron 'analizando' si el stream se cortó abruptamente. */
  estabilizarPendientesAlCerrar(): void {
    for (const [clave, c] of this.porIdentidad.entries()) {
      if (c.fase === 'analizando') {
        this.porIdentidad.set(clave, { ...c, fase: 'en_cola' });
      }
    }
    if (this.candidatoDetalle?.fase === 'analizando') {
      this.candidatoDetalle = { ...this.candidatoDetalle, fase: 'en_cola' };
    }
  }

  async refrescarActual(opciones: { analisisActivo?: boolean } = {}): Promise<void> {
    const alcance = this.alcanceId;
    if (!alcance) return;

    if (alcance.startsWith('transversal:')) {
      const tipo = alcance.slice('transversal:'.length) as
        | 'descartados'
        | 'semillero'
        | 'pendientes';
      await this.cargarTransversalPorEstado(tipo, this.busqueda);
      return;
    }

    const ticket = this.solicitudPorAlcance.get(alcance) ?? 0;
    const elemento = this.catalogoVacantes.vacantePorId(alcance);
    const limiteRefresco = Math.min(
      Math.max(this.limiteActual, this.porIdentidad.size, LIMITE_POR_DEFECTO),
      200
    );

    try {
      const resp = await this.consultarPaginaAlcance(
        alcance,
        elemento,
        {
          filtro: this.filtro,
          deduplicar_persona: this.deduplicarActual,
          busqueda: this.busqueda.trim() || undefined,
          orden: this.orden,
          limite: limiteRefresco,
          offset: 0,
          incluir_cv: this.incluirCvActual
        },
        this.etagLista
      );

      if (this.esTicketObsoleto(alcance, ticket)) return;
      if (resp.sinCambios) return;

      if (!opciones.analisisActivo) {
        this.depurarCompletosObsoletos(resp.items);
      }
      this.fusionarListaGuardados(resp.items, {
        ofertaIdFallback: esGrupoAlcance(alcance, elemento) ? undefined : alcance,
        ofertaTituloFallback: elemento?.titulo
      });
      this.kpisAlcance = resp.kpis;
      this.totalServidor = resp.paginacion.total;
      this.hayMas = resp.paginacion.hay_mas;
      this.etagLista = resp.etag;
      this.errorCarga = null;
      this.estadoCarga = 'listo';
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return;
      if (this.esTicketObsoleto(alcance, ticket)) return;

      this.errorCarga =
        err instanceof Error
          ? err.message
          : 'No se pudieron refrescar los candidatos';
    }
  }

  reiniciar(): void {
    this.controladorLista?.abort();
    this.controladorLista = null;
    this.controladorDetalle?.abort();
    this.controladorDetalle = null;
    this.solicitudPorAlcance.clear();
    this.secuenciaGlobal++;
    this.solicitudDetalle++;
    this.porIdentidad.clear();
    this.alcanceId = null;
    this.estadoCarga = 'inicial';
    this.errorCarga = null;
    this.estadoCargaDetalle = 'inicial';
    this.errorDetalle = null;
    this.candidatoDetalle = null;
    this.kpisAlcance = null;
    this.totalServidor = 0;
    this.hayMas = false;
    this.cargandoMas = false;
    this.filtro = 'todos';
    this.busqueda = '';
    this.orden = 'defecto';
    this.offsetActual = 0;
    this.etagLista = null;
  }

  private emitirTicket(alcanceId: string): number {
    const ticket = ++this.secuenciaGlobal;
    this.solicitudPorAlcance.set(alcanceId, ticket);
    return ticket;
  }

  private esTicketObsoleto(alcanceId: string, ticket: number): boolean {
    return (
      this.alcanceId !== alcanceId ||
      this.solicitudPorAlcance.get(alcanceId) !== ticket
    );
  }

  private consultarPaginaAlcance(
    alcanceId: string,
    elemento: ElementoCatalogoVista | undefined,
    params: Parameters<RepositorioCandidatos['listarPorVacante']>[1],
    etag?: string | null,
    senal?: AbortSignal
  ): Promise<PaginaCandidatosRespuesta> {
    if (esGrupoAlcance(alcanceId, elemento)) {
      return this.repositorio.listarPorGrupo(
        elemento?.slug || alcanceId,
        params,
        etag,
        senal
      );
    }
    return this.repositorio.listarPorVacante(alcanceId, params, etag, senal);
  }

  private perteneceAlAlcanceActual(
    ofertaEvento: string,
    alcanceJobId?: string | null
  ): boolean {
    if (!this.alcanceId) return true;
    if (this.alcanceId.startsWith('transversal:')) return true;
    const actualLower = this.alcanceId.toLowerCase();
    const eventoLower = ofertaEvento.toLowerCase();
    if (actualLower === eventoLower) return true;
    if (alcanceJobId && alcanceJobId.toLowerCase() === actualLower) return true;
    const el = this.catalogoVacantes.vacantePorId(this.alcanceId);
    return Boolean(el?.idsMiembros.some((m) => m.toLowerCase() === eventoLower));
  }

  private limpiarFueraDeAlcance(
    nuevoAlcance: string,
    filtro: FiltroCandidatos,
    busqueda: string
  ): void {
    const termino = busqueda.trim().toLowerCase();
    const permiteEnVivo = filtro === 'todos' || filtro === 'reclutamiento';

    for (const [clave, c] of [...this.porIdentidad.entries()]) {
      const enCursoEnAlcance =
        permiteEnVivo &&
        c.fase === 'analizando' &&
        !nuevoAlcance.startsWith('transversal:') &&
        (c.ofertaId.toLowerCase() === nuevoAlcance.toLowerCase() ||
          Boolean(
            this.catalogoVacantes
              .vacantePorId(nuevoAlcance)
              ?.idsMiembros.some((m) => m.toLowerCase() === c.ofertaId.toLowerCase())
          ));

      const coincideBusqueda =
        !termino ||
        c.nombre.toLowerCase().includes(termino) ||
        c.cedula.toLowerCase().includes(termino);

      if (!enCursoEnAlcance || !coincideBusqueda) {
        this.porIdentidad.delete(clave);
      }
    }
  }

  private depurarCompletosObsoletos(itemsNuevos: CandidatoApi[]): void {
    if (this.hayMas) return;
    const identidadesNuevas = new Set(
      itemsNuevos.map((r) =>
        resolverIdentidadEstable({
          identidad_estable: r.identidad_estable,
          postulacion_id: r.postulacion_id,
          url_detalle: r.url_detalle,
          cedula: r.cedula,
          oferta_id: r.oferta_id,
          indice: r.indice,
          nombre: r.nombre
        })
      )
    );
    const postulacionesNuevas = new Set(
      itemsNuevos
        .map((r) => r.postulacion_id)
        .filter((id): id is string => Boolean(id))
    );

    for (const [clave, actual] of [...this.porIdentidad.entries()]) {
      if (actual.fase !== 'completo') continue;
      if (identidadesNuevas.has(clave)) continue;
      if (actual.postulacionId && postulacionesNuevas.has(actual.postulacionId)) {
        continue;
      }
      this.porIdentidad.delete(clave);
    }
  }

  private buscarClaveExistente(referencia: {
    identidadEstable?: string;
    postulacionId?: string | null;
    urlDetalle?: string;
    ofertaId?: string;
  }): string | undefined {
    if (
      referencia.identidadEstable &&
      this.porIdentidad.has(referencia.identidadEstable)
    ) {
      return referencia.identidadEstable;
    }

    const fichaBuscada = claveFichaNormalizada(referencia.urlDetalle);
    for (const [clave, c] of this.porIdentidad.entries()) {
      if (referencia.postulacionId && c.postulacionId === referencia.postulacionId) {
        return clave;
      }
      if (
        referencia.identidadEstable &&
        c.identidadEstable === referencia.identidadEstable
      ) {
        return clave;
      }
      if (
        fichaBuscada &&
        claveFichaNormalizada(c.urlDetalle) === fichaBuscada &&
        (!referencia.ofertaId ||
          !c.ofertaId ||
          c.ofertaId.toLowerCase() === referencia.ofertaId.toLowerCase())
      ) {
        return clave;
      }
    }
    return undefined;
  }

  private fusionarListaGuardados(
    items: CandidatoApi[],
    contexto: { ofertaIdFallback?: string; ofertaTituloFallback?: string } = {}
  ): void {
    for (const r of items) {
      const adaptado = candidatoDesdeApi(r, {
        desdeCache: Boolean(r.cache ?? true),
        ofertaId: r.oferta_id ?? contexto.ofertaIdFallback,
        ofertaTitulo: r.oferta_titulo ?? contexto.ofertaTituloFallback,
        origen: r.origen
      });
      const clavePrev = this.buscarClaveExistente(adaptado);
      this.guardarCandidatoFusionado(adaptado, clavePrev);
    }
  }

  private guardarCandidatoFusionado(
    nuevo: CandidatoEnVivo,
    claveExistente?: string
  ): CandidatoEnVivo {
    const existente = claveExistente
      ? this.porIdentidad.get(claveExistente)
      : undefined;

    if (!existente) {
      this.porIdentidad.set(nuevo.identidadEstable, nuevo);
      return nuevo;
    }

    // Nunca sobrescribir un candidato en fase 'analizando' con un guardado previo.
    if (existente.fase === 'analizando') {
      const enriquecido: CandidatoEnVivo = {
        ...existente,
        identidadEstable: nuevo.postulacionId
          ? nuevo.identidadEstable
          : existente.identidadEstable,
        postulacionId: existente.postulacionId ?? nuevo.postulacionId,
        slugUnico: existente.postulacionId
          ? existente.slugUnico
          : nuevo.slugUnico,
        ofertaId: existente.ofertaId || nuevo.ofertaId,
        ofertaTitulo: existente.ofertaTitulo || nuevo.ofertaTitulo,
        urlDetalle: existente.urlDetalle || nuevo.urlDetalle,
        cedula: existente.cedula || nuevo.cedula
      };
      if (claveExistente && claveExistente !== enriquecido.identidadEstable) {
        this.porIdentidad.delete(claveExistente);
      }
      this.porIdentidad.set(enriquecido.identidadEstable, enriquecido);
      return enriquecido;
    }

    const fusionado: CandidatoEnVivo = {
      ...nuevo,
      etapas: nuevo.resultado
        ? etapasDesdeResultado(nuevo.resultado, existente.etapas)
        : existente.etapas,
      registro: existente.registro.length > 0 ? existente.registro : nuevo.registro,
      terminadoEn: existente.terminadoEn ?? nuevo.terminadoEn
    };
    if (fusionado.resultado && !fusionado.resultado.analizado_en && existente.resultado?.analizado_en) {
      fusionado.resultado = { ...fusionado.resultado, analizado_en: existente.resultado.analizado_en };
    }

    if (claveExistente && claveExistente !== fusionado.identidadEstable) {
      this.porIdentidad.delete(claveExistente);
    }
    this.porIdentidad.set(fusionado.identidadEstable, fusionado);
    return fusionado;
  }

  private async buscarDetalleEnAlcance(
    alcanceId: string,
    segmentoCandidato: string,
    senal: AbortSignal
  ): Promise<CandidatoEnVivo | null> {
    const elemento = this.catalogoVacantes.vacantePorId(alcanceId);
    const resp = await this.consultarPaginaAlcance(
      alcanceId,
      elemento,
      { filtro: 'todos', limite: 200, offset: 0, incluir_cv: true },
      null,
      senal
    );
    this.fusionarListaGuardados(resp.items, {
      ofertaIdFallback: esGrupoAlcance(alcanceId, elemento) ? undefined : alcanceId,
      ofertaTituloFallback: elemento?.titulo
    });
    return this.obtenerPorIdentificador(segmentoCandidato) ?? null;
  }

  private agregarLinea(
    c: CandidatoEnVivo,
    etapa: IdEtapa | 'general',
    nivel: NivelLinea,
    texto: string
  ): CandidatoEnVivo {
    const registro = [
      ...c.registro,
      {
        id: ++this.contadorLineas,
        hora: horaActual(),
        etapa,
        nivel,
        texto
      }
    ];
    if (registro.length > MAX_LINEAS_REGISTRO) {
      registro.splice(0, registro.length - MAX_LINEAS_REGISTRO);
    }
    return { ...c, registro };
  }

  private resolverClaveDesdeEvento(datos: Record<string, unknown>): {
    identidad: string;
    claveExistente?: string;
    postulacionId: string | null;
    urlDetalle: string;
    ofertaId: string;
    indice: number;
    nombre: string;
  } {
    const postulacionId =
      typeof datos.postulacion_id === 'string' && datos.postulacion_id.trim()
        ? datos.postulacion_id.trim()
        : null;
    const urlDetalle =
      typeof datos.url_detalle === 'string' ? datos.url_detalle : '';
    const ofertaId =
      typeof datos.oferta_id === 'string' ? datos.oferta_id : '';
    const indice = Number(datos.indice) || 0;
    const nombre =
      typeof datos.nombre === 'string' && datos.nombre.trim()
        ? datos.nombre
        : 'Candidato';
    const cedula = typeof datos.cedula === 'string' ? datos.cedula : undefined;

    const identidad = resolverIdentidadEstable({
      identidad_estable:
        typeof datos.identidad_estable === 'string'
          ? datos.identidad_estable
          : undefined,
      postulacion_id: postulacionId ?? undefined,
      url_detalle: urlDetalle,
      cedula,
      oferta_id: ofertaId || this.alcanceId || undefined,
      indice,
      nombre
    });

    const claveExistente = this.buscarClaveExistente({
      identidadEstable: identidad,
      postulacionId,
      urlDetalle,
      ofertaId
    });

    return {
      identidad,
      claveExistente,
      postulacionId,
      urlDetalle,
      ofertaId,
      indice,
      nombre
    };
  }

  private aplicarDescubierto(
    datos: Record<string, unknown>,
    forzado: boolean
  ): void {
    const ref = this.resolverClaveDesdeEvento(datos);
    const deCache = datos.cache === true;
    const existente = ref.claveExistente
      ? this.porIdentidad.get(ref.claveExistente)
      : undefined;

    if (existente) {
      if (forzado && !deCache) {
        const reiniciado = this.agregarLinea(
          {
            ...existente,
            indice: ref.indice || existente.indice,
            slugLegacy: slugCandidato(
              ref.indice || existente.indice,
              existente.nombre
            ),
            urlDetalle: ref.urlDetalle || existente.urlDetalle,
            fase: 'en_cola',
            etapas: {},
            registro: [],
            desdeCache: false,
            terminadoEn: null
          },
          'general',
          'info',
          'Descubierto en el listado de Computrabajo'
        );
        this.porIdentidad.set(existente.identidadEstable, reiniciado);
        return;
      }

      // Al unirse (forzado === false) o cuando ya tiene resultado, se conserva el dictamen guardado.
      const actualizado: CandidatoEnVivo = {
        ...existente,
        indice: ref.indice || existente.indice,
        postulacionId: existente.postulacionId ?? ref.postulacionId,
        urlDetalle: existente.urlDetalle || ref.urlDetalle,
        ofertaId: existente.ofertaId || ref.ofertaId
      };
      this.porIdentidad.set(existente.identidadEstable, actualizado);
      return;
    }

    const nuevo = nuevoCandidatoVivo({
      indice: ref.indice,
      nombre: ref.nombre,
      ofertaId: ref.ofertaId || this.alcanceId || '',
      ofertaTitulo:
        typeof datos.oferta_titulo === 'string' ? datos.oferta_titulo : '',
      origen:
        datos.origen === 'correo' || datos.origen === 'carpeta'
          ? datos.origen
          : undefined,
      postulacionId: ref.postulacionId,
      urlDetalle: ref.urlDetalle,
      identidadEstable: ref.identidad,
      slugUnico:
        typeof datos.slug_unico === 'string' ? datos.slug_unico : undefined
    });
    nuevo.desdeCache = deCache;
    const conLinea = this.agregarLinea(
      nuevo,
      'general',
      'info',
      'Descubierto en el listado de Computrabajo'
    );
    this.porIdentidad.set(conLinea.identidadEstable, conLinea);
  }

  private aplicarEtapa(datos: Record<string, unknown>): void {
    const ref = this.resolverClaveDesdeEvento(datos);
    const idEtapa = String(datos.etapa ?? '') as IdEtapa | 'guardado';
    const estadoApi = String(datos.estado ?? '');
    const detalle = datos.detalle ? String(datos.detalle) : undefined;
    const ms = typeof datos.ms === 'number' ? datos.ms : undefined;

    let actual = ref.claveExistente
      ? this.porIdentidad.get(ref.claveExistente)
      : undefined;
    if (!actual) {
      actual = nuevoCandidatoVivo({
        indice: ref.indice,
        nombre: ref.nombre,
        ofertaId: ref.ofertaId || this.alcanceId || '',
        postulacionId: ref.postulacionId,
        urlDetalle: ref.urlDetalle,
        identidadEstable: ref.identidad
      });
    }

    const fase: FaseCandidato =
      idEtapa === 'guardado' && actual.fase === 'completo'
        ? 'completo'
        : 'analizando';

    const estadoMapeado = MAPA_ESTADO_ETAPA[estadoApi];
    if (!estadoMapeado || idEtapa === 'guardado') {
      const actualizado: CandidatoEnVivo = { ...actual, fase };
      this.porIdentidad.set(actualizado.identidadEstable, actualizado);
      this.sincronizarDetalleSiCoincide(actualizado);
      return;
    }

    const previa = actual.etapas[idEtapa];
    const reintentos =
      (previa?.reintentos ?? 0) + (estadoApi === 'reintentando' ? 1 : 0);
    const captura =
      typeof datos.captura === 'string' && datos.captura
        ? datos.captura
        : previa?.captura;

    const etapas = {
      ...actual.etapas,
      [idEtapa]: {
        estado: estadoMapeado,
        detalle: detalle ?? previa?.detalle,
        ms: ms ?? previa?.ms,
        reintentos,
        captura
      }
    };

    let actualizado: CandidatoEnVivo = {
      ...actual,
      postulacionId: actual.postulacionId ?? ref.postulacionId,
      urlDetalle: actual.urlDetalle || ref.urlDetalle,
      fase,
      etapas
    };

    const tiempo = ms ? ` (${ms} ms)` : '';
    const nivelDe: Record<EstadoEtapa, NivelLinea> = {
      ejecutando: 'info',
      reintentando: 'warn',
      ok: 'ok',
      alerta: 'warn',
      semillero: 'warn',
      rechazado: 'error',
      error: 'error',
      omitida: 'info'
    };

    actualizado = this.agregarLinea(
      actualizado,
      idEtapa,
      nivelDe[estadoMapeado],
      `${idEtapa.toUpperCase()}: ${detalle ?? estadoMapeado}${tiempo}`
    );

    this.porIdentidad.set(actualizado.identidadEstable, actualizado);
    this.sincronizarDetalleSiCoincide(actualizado);
  }

  private aplicarCompleto(r: CandidatoApi, repitiendo: boolean): void {
    const adaptado = candidatoDesdeApi(r, {
      desdeCache: Boolean(r.cache),
      ofertaId: r.oferta_id ?? this.alcanceId ?? '',
      ofertaTitulo: r.oferta_titulo ?? '',
      origen: r.origen
    });

    const clavePrev = this.buscarClaveExistente(adaptado);
    const previo = clavePrev ? this.porIdentidad.get(clavePrev) : undefined;
    const terminadoEn =
      !r.cache && previo?.fase !== 'completo' && !repitiendo
        ? Date.now()
        : (previo?.terminadoEn ?? null);
    if (adaptado.resultado && !adaptado.resultado.analizado_en && previo?.resultado?.analizado_en) {
      adaptado.resultado = { ...adaptado.resultado, analizado_en: previo.resultado.analizado_en };
    }

    let completo: CandidatoEnVivo = {
      ...adaptado,
      etapas: etapasDesdeResultado(r, previo?.etapas ?? {}),
      registro: previo?.registro ?? [],
      terminadoEn
    };

    const veredicto = veredictoDe(completo);
    const motivos = r.evaluacion_idoneidad?.motivos_descarte?.join('; ') ?? '';
    const nivel: NivelLinea =
      veredicto === 'apto'
        ? 'ok'
        : veredicto === 'semillero' || veredicto === 'pendiente' || veredicto === 'omitido'
          ? 'warn'
          : 'error';
    const texto = r.omision
      ? textoOmision(r.omision)
      : veredicto === 'apto'
        ? 'RECLUTADO P1'
        : veredicto === 'semillero'
          ? `SEMILLERO: ${motivos}`
          : veredicto === 'pendiente'
            ? `VERIFICACIÓN PENDIENTE: ${motivos}`
            : `DESCARTADO: ${motivos || 'no cumple los requisitos'}`;

    completo = this.agregarLinea(completo, 'general', nivel, texto);

    if (clavePrev && clavePrev !== completo.identidadEstable) {
      this.porIdentidad.delete(clavePrev);
    }
    this.porIdentidad.set(completo.identidadEstable, completo);
    this.sincronizarDetalleSiCoincide(completo);
  }

  private aplicarGuardado(datos: Record<string, unknown>): void {
    const ref = this.resolverClaveDesdeEvento(datos);
    if (!ref.claveExistente || !ref.postulacionId) return;
    const actual = this.porIdentidad.get(ref.claveExistente);
    if (!actual) return;

    const nuevaIdentidad = `post:${ref.postulacionId}`;
    const actualizado: CandidatoEnVivo = {
      ...actual,
      identidadEstable: nuevaIdentidad,
      postulacionId: ref.postulacionId,
      slugUnico:
        typeof datos.slug_unico === 'string' && datos.slug_unico
          ? datos.slug_unico
          : actual.postulacionId
            ? actual.slugUnico
            : ref.postulacionId,
      resultado: actual.resultado
        ? { ...actual.resultado, postulacion_id: ref.postulacionId }
        : null
    };

    if (ref.claveExistente !== nuevaIdentidad) {
      this.porIdentidad.delete(ref.claveExistente);
    }
    this.porIdentidad.set(nuevaIdentidad, actualizado);
    this.sincronizarDetalleSiCoincide(actualizado);
  }

  private aplicarErrorGuardado(datos: Record<string, unknown>): void {
    const mensaje =
      typeof datos.mensaje === 'string'
        ? datos.mensaje
        : typeof datos.error === 'string'
          ? datos.error
          : 'No se pudo guardar el resultado del candidato';
    this.errorCarga = mensaje;

    const ref = this.resolverClaveDesdeEvento(datos);
    if (!ref.claveExistente) return;
    const actual = this.porIdentidad.get(ref.claveExistente);
    if (!actual) return;

    const actualizado = this.agregarLinea(actual, 'general', 'error', mensaje);
    this.porIdentidad.set(actualizado.identidadEstable, actualizado);
    this.sincronizarDetalleSiCoincide(actualizado);
  }

  private sincronizarDetalleSiCoincide(candidato: CandidatoEnVivo): void {
    if (!this.candidatoDetalle) return;
    if (
      this.candidatoDetalle.identidadEstable === candidato.identidadEstable ||
      (this.candidatoDetalle.postulacionId &&
        this.candidatoDetalle.postulacionId === candidato.postulacionId) ||
      (this.candidatoDetalle.urlDetalle &&
        claveFichaNormalizada(this.candidatoDetalle.urlDetalle) ===
          claveFichaNormalizada(candidato.urlDetalle))
    ) {
      this.candidatoDetalle = candidato;
    }
  }
}

export const almacenCandidatosVacante = new AlmacenCandidatosVacante();
