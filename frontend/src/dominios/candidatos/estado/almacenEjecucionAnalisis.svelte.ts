import toast from 'svelte-french-toast';
import { SvelteSet } from 'svelte/reactivity';
import { ErrorApi } from '../../../compartido/servicios/clienteHttp';
import {
  RESUMEN_VACIO,
  type CandidatoApi,
  type ElementoCatalogoVista,
  type EstadoAnalisis,
  type OpcionesIniciarAnalisis,
  type ResumenAnalisis
} from '../contratos/modelosCandidatos';
import type {
  ControladorStream,
  MonitorAnalisisEnVivo
} from '../contratos/MonitorAnalisisEnVivo';
import { ID_GRUPO_OPERADOR_CONDUCTOR } from '../dominio/calculoKpis';
import { clienteAnalisisSsePorDefecto } from '../infraestructura/clienteAnalisisSse';
import {
  almacenCandidatosVacante,
  type OpcionesParcheEnVivo
} from './almacenCandidatosVacante.svelte';
import { almacenVacantes } from './almacenVacantes.svelte';

const PAUSA_PESTANA_OCULTA_MS = 15_000;
const PLAZO_FIN_REPETICION_MS = 4_000;
const PLAZO_REVISION_MS = 3 * 60_000;

export interface ReceptorCandidatosEnVivo {
  aplicarParcheEnVivo(
    tipo: string,
    datos: Record<string, unknown>,
    opciones?: OpcionesParcheEnVivo
  ): void;
  estabilizarPendientesAlCerrar(): void;
  refrescarActual(opciones?: { analisisActivo?: boolean }): Promise<void>;
}

export interface ActualizadorCatalogoVacantes {
  vacantePorId(id: string): ElementoCatalogoVista | undefined;
  aplicarActualizacionCatalogo(): Promise<void>;
  notificarEventoVacantes(datos: {
    error?: string;
    parcial?: boolean;
  }): Promise<void>;
}

export interface NotificadorAnalisis {
  exito(mensaje: string): void;
  info(mensaje: string): void;
  error(mensaje: string): void;
}

const notificadorPorDefecto: NotificadorAnalisis = {
  exito: (m) => toast.success(m),
  info: (m) => toast(m),
  error: (m) => toast.error(m)
};

export interface DependenciasEjecucionAnalisis {
  monitor?: MonitorAnalisisEnVivo;
  candidatos?: ReceptorCandidatosEnVivo;
  vacantes?: ActualizadorCatalogoVacantes;
  notificador?: NotificadorAnalisis;
}

function extraerBloqueo(
  detalles: unknown
): { id: string; titulo: string } | null {
  if (!detalles || typeof detalles !== 'object') return null;
  const raiz = detalles as Record<string, unknown>;
  const nodo =
    raiz.job_activo && typeof raiz.job_activo === 'object'
      ? (raiz.job_activo as Record<string, unknown>)
      : raiz;
  const id =
    typeof nodo.oferta_id === 'string'
      ? nodo.oferta_id
      : typeof nodo.id === 'string'
        ? nodo.id
        : '';
  const titulo = typeof nodo.titulo === 'string' ? nodo.titulo : '';
  return id ? { id, titulo: titulo || id } : null;
}

/** Almacén de ejecución de análisis en vivo (POST idempotente v2 + SSE de solo lectura). */
export class AlmacenEjecucionAnalisis {
  estado = $state<EstadoAnalisis>('inactivo');
  mensaje = $state<string | null>(null);
  idJob = $state<string | null>(null);
  ofertaActivaId = $state<string | null>(null);
  resumen = $state<ResumenAnalisis>({ ...RESUMEN_VACIO });
  repitiendo = $state(false);
  bloqueadoPor = $state<{ id: string; titulo: string } | null>(null);
  conexion = $state<'conectando' | 'en_vivo' | 'reconectando' | 'pausada'>(
    'conectando'
  );
  revisando = $state(false);
  versionCambios = $state(0);
  /** Sube cuando el servidor avisa un cambio en una cuenta de Computrabajo (o al reconectar). */
  versionCuentas = $state(0);
  reanalisis = new SvelteSet<string>();

  readonly activo = $derived(
    this.estado === 'conectando' ||
      this.estado === 'en_espera' ||
      this.estado === 'en_curso' ||
      this.estado === 'reconectando'
  );

  private readonly monitor: MonitorAnalisisEnVivo;
  private readonly candidatos: ReceptorCandidatosEnVivo;
  private readonly vacantes: ActualizadorCatalogoVacantes;
  private readonly notificador: NotificadorAnalisis;

  private streamJob: ControladorStream | null = null;
  private streamCambios: ControladorStream | null = null;
  private ultimoEvento = 0;
  private forzado = false;
  private terminado = false;
  private pausada = false;
  private temporizadorRepeticion: ReturnType<typeof setTimeout> | undefined;
  private temporizadorOculta: ReturnType<typeof setTimeout> | undefined;
  private finRevision: ReturnType<typeof setTimeout> | undefined;
  private listenerVisibilidad: (() => void) | null = null;

  constructor(deps: DependenciasEjecucionAnalisis = {}) {
    this.monitor = deps.monitor ?? clienteAnalisisSsePorDefecto;
    this.candidatos = deps.candidatos ?? almacenCandidatosVacante;
    this.vacantes = deps.vacantes ?? almacenVacantes;
    this.notificador = deps.notificador ?? notificadorPorDefecto;
  }

  async iniciarEnAlcance(
    idVacanteOGrupo: string,
    opciones: OpcionesIniciarAnalisis = {}
  ): Promise<void> {
    if (this.activo) return;

    this.mensaje = null;
    this.bloqueadoPor = null;
    this.terminado = false;
    this.estado = 'conectando';
    this.forzado = Boolean(opciones.forzar);
    this.ultimoEvento = 0;
    this.resumen = { ...RESUMEN_VACIO };

    const elemento = this.vacantes.vacantePorId(idVacanteOGrupo);
    const esGrupo =
      Boolean(elemento?.esGrupo) ||
      idVacanteOGrupo.trim().toLowerCase() === ID_GRUPO_OPERADOR_CONDUCTOR ||
      idVacanteOGrupo.trim().toLowerCase().startsWith('grupo-');

    try {
      const inicio = esGrupo
        ? await this.monitor.iniciarAnalisisGrupo(
            elemento?.slug ?? idVacanteOGrupo,
            opciones
          )
        : await this.monitor.iniciarAnalisisVacante(idVacanteOGrupo, opciones);

      if (!inicio.creado && !opciones.forzar) {
        this.forzado = false;
      }
      if (inicio.job.resumen) {
        this.resumen = { ...RESUMEN_VACIO, ...inicio.job.resumen };
      }
      this.idJob = inicio.job.id;
      this.ofertaActivaId = idVacanteOGrupo;
      this.conectarStreamJob(inicio.job.id, idVacanteOGrupo);
    } catch (err) {
      this.estado = 'error';
      if (err instanceof ErrorApi && err.codigo === 409) {
        let bloqueo = extraerBloqueo(err.detalles);
        if (!bloqueo) {
          const jobs = await this.monitor.listarJobs().catch(() => []);
          const activo = jobs.find((j) => j.estado === 'en_curso');
          if (activo) {
            bloqueo = { id: activo.oferta_id, titulo: activo.titulo };
          }
        }
        this.bloqueadoPor = bloqueo;
      }
      this.mensaje =
        err instanceof Error ? err.message : 'No se pudo iniciar el análisis';
    }
  }

  /** Revalida a una persona con sus datos y hoja de vida guardados: disponible 24/7, nunca abre Computrabajo. */
  reanalizarUno(idVacanteReal: string, urlDetalle: string): Promise<void> {
    return this.iniciarEnAlcance(idVacanteReal, {
      limite: 0,
      forzar: true,
      solo_ficha: urlDetalle,
      solo_local: true
    });
  }

  async detener(): Promise<void> {
    if (!this.idJob || !this.activo) return;
    try {
      await this.monitor.detenerJob(this.idJob);
    } catch (err) {
      this.notificador.error(
        err instanceof Error ? err.message : 'No se pudo detener el análisis'
      );
    }
  }

  /** Se une a un job activo en el servidor sin crear uno nuevo y reiniciando forzado = false. */
  unirse(idJob: string, ofertaId?: string): void {
    this.forzado = false;
    if (this.activo && this.idJob === idJob) return;

    this.streamJob?.cerrar();
    this.streamJob = null;
    this.mensaje = null;
    this.bloqueadoPor = null;
    this.terminado = false;
    this.estado = 'conectando';

    if (this.idJob !== idJob) {
      this.ultimoEvento = 0;
      this.resumen = { ...RESUMEN_VACIO };
    }
    this.idJob = idJob;
    if (ofertaId) this.ofertaActivaId = ofertaId;

    this.conectarStreamJob(idJob, ofertaId ?? this.ofertaActivaId ?? '');
  }

  conectarCambios(): void {
    if (this.streamCambios) return;
    this.registrarVisibilidad();
    this.abrirStreamCambios();
  }

  async cargarReanalisis(): Promise<void> {
    try {
      const ids = new Set(await this.monitor.obtenerColaReanalisis());
      for (const id of [...this.reanalisis]) {
        if (!ids.has(id)) this.reanalisis.delete(id);
      }
      for (const id of ids) {
        this.reanalisis.add(id);
      }
    } catch {
      /* El próximo aviso global vuelve a intentar la lectura de la cola. */
    }
  }

  desconectar(): void {
    this.terminado = true;
    this.pausada = false;
    this.repitiendo = false;
    clearTimeout(this.temporizadorRepeticion);
    clearTimeout(this.temporizadorOculta);
    clearTimeout(this.finRevision);
    this.streamJob?.cerrar();
    this.streamJob = null;
    this.streamCambios?.cerrar();
    this.streamCambios = null;

    if (this.listenerVisibilidad && typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', this.listenerVisibilidad);
      this.listenerVisibilidad = null;
    }

    if (this.activo) this.estado = 'inactivo';
  }

  reiniciar(): void {
    this.desconectar();
    this.estado = 'inactivo';
    this.mensaje = null;
    this.idJob = null;
    this.ofertaActivaId = null;
    this.resumen = { ...RESUMEN_VACIO };
    this.repitiendo = false;
    this.bloqueadoPor = null;
    this.conexion = 'conectando';
    this.revisando = false;
    this.versionCambios = 0;
    this.reanalisis.clear();
    this.ultimoEvento = 0;
    this.forzado = false;
    this.terminado = false;
    this.pausada = false;
  }

  private conectarStreamJob(idJob: string, alcanceJobId: string): void {
    this.streamJob?.cerrar();
    clearTimeout(this.temporizadorRepeticion);
    this.repitiendo = true;
    this.temporizadorRepeticion = setTimeout(() => {
      this.repitiendo = false;
    }, PLAZO_FIN_REPETICION_MS);

    this.streamJob = this.monitor.conectarEventosJob(idJob, this.ultimoEvento, {
      alAbrir: () => {
        if (this.estado === 'conectando' || this.estado === 'reconectando') {
          this.estado = 'en_curso';
        }
      },
      alTerminarRepeticion: () => {
        clearTimeout(this.temporizadorRepeticion);
        this.repitiendo = false;
      },
      alEventoJob: (tipo, datos, ultimoId) => {
        if (ultimoId > 0) this.ultimoEvento = ultimoId;
        this.manejarEventoJob(tipo, datos, alcanceJobId);
      },
      alReconectar: () => {
        if (!this.terminado) this.estado = 'reconectando';
      },
      alCerrarInesperado: () => {
        if (!this.terminado) void this.resolverCierreInesperado(idJob);
      }
    });
  }

  private manejarEventoJob(
    tipo: string,
    datos: Record<string, unknown>,
    alcanceJobId: string
  ): void {
    switch (tipo) {
      case 'job.iniciado':
        if (typeof datos.job_id === 'string' && datos.job_id) {
          this.idJob = datos.job_id;
        }
        this.estado = 'en_curso';
        break;
      case 'job.en_espera':
        this.estado = 'en_espera';
        this.mensaje = String(datos.motivo ?? 'En espera');
        break;
      case 'candidato.descubierto':
      case 'candidato.etapa':
      case 'candidato.completo':
      case 'candidato.guardado':
        this.candidatos.aplicarParcheEnVivo(tipo, datos, {
          repitiendo: this.repitiendo,
          forzado: this.forzado,
          alcanceJobId
        });
        break;
      case 'candidato.error_guardado':
        this.candidatos.aplicarParcheEnVivo(tipo, datos, {
          repitiendo: this.repitiendo,
          forzado: this.forzado,
          alcanceJobId
        });
        this.notificador.error(
          String(
            datos.mensaje ??
              datos.error ??
              'No se pudo guardar el resultado del candidato'
          )
        );
        break;
      case 'resumen':
        this.resumen = {
          ...RESUMEN_VACIO,
          ...(datos as Partial<ResumenAnalisis>)
        };
        break;
      case 'listado.completo':
        this.resumen = { ...this.resumen, listado_completo: true };
        break;
      case 'job.completado': {
        if (datos.resumen) {
          this.resumen = {
            ...RESUMEN_VACIO,
            ...(datos.resumen as Partial<ResumenAnalisis>)
          };
        }
        this.finalizarJob('completado');
        const r = this.resumen;
        this.notificador.exito(
          `Análisis completado: ${r.aptos} aptos, ${r.no_aptos} no aptos${r.pendientes ? `, ${r.pendientes} pendientes` : ''}.`
        );
        break;
      }
      case 'job.cancelado':
        this.finalizarJob('cancelado');
        this.notificador.info(
          'Análisis detenido. Lo ya analizado quedó guardado.'
        );
        break;
      case 'job.error':
        this.mensaje = String(
          datos.mensaje ?? 'El análisis terminó con errores'
        );
        this.finalizarJob('error');
        this.notificador.error(this.mensaje);
        break;
      default:
        break;
    }
  }

  private async resolverCierreInesperado(idJob: string): Promise<void> {
    this.streamJob?.cerrar();
    this.streamJob = null;
    if (this.terminado) return;

    try {
      const job = await this.monitor.obtenerJob(idJob);
      if (job.estado === 'completado') {
        this.finalizarJob('completado');
        return;
      }
      if (job.estado === 'cancelado') {
        this.finalizarJob('cancelado');
        return;
      }
      if (job.estado === 'error') {
        this.finalizarJob('error');
        return;
      }
    } catch {
      /* sin conexión: se informa abajo */
    }

    this.mensaje ??=
      'No se pudo iniciar o mantener el análisis. Revisa que la vacante siga activa, las credenciales de Computrabajo y que no haya otro análisis en curso.';
    this.finalizarJob('error');
    this.notificador.error(this.mensaje);
  }

  private finalizarJob(estadoFinal: EstadoAnalisis): void {
    this.terminado = true;
    this.pausada = false;
    this.repitiendo = false;
    clearTimeout(this.temporizadorRepeticion);
    this.estado = estadoFinal;
    this.streamJob?.cerrar();
    this.streamJob = null;
    this.candidatos.estabilizarPendientesAlCerrar();
    void this.candidatos.refrescarActual({ analisisActivo: false });
    void this.vacantes.aplicarActualizacionCatalogo();
  }

  private abrirStreamCambios(): void {
    this.streamCambios?.cerrar();
    this.streamCambios = this.monitor.conectarCambiosGlobales({
      alAbrir: (reconectado) => {
        this.conexion = 'en_vivo';
        this.revisando = false;
        this.versionCuentas++;
        if (reconectado) {
          this.versionCambios++;
          void this.candidatos.refrescarActual({ analisisActivo: this.activo });
          void this.vacantes.aplicarActualizacionCatalogo();
        }
        void this.cargarReanalisis();
        void this.sincronizarJobActivo();
      },
      alCambioGlobal: () => {
        this.versionCambios++;
        void this.candidatos.refrescarActual({ analisisActivo: this.activo });
        void this.vacantes.aplicarActualizacionCatalogo();
        void this.cargarReanalisis();
      },
      alJobCambiado: (datos) => {
        if (datos.estado === 'en_curso' && datos.id) {
          if (!this.activo) {
            this.unirse(datos.id, datos.oferta_id);
          }
          return;
        }
        if (!this.activo) {
          void this.candidatos.refrescarActual({ analisisActivo: false });
        }
        void this.vacantes.aplicarActualizacionCatalogo();
      },
      alVacantesActualizadas: (datos) => {
        void this.vacantes.notificarEventoVacantes(datos);
      },
      alReanudarCandidato: (tipo, datos) => {
        this.versionCambios++;
        this.candidatos.aplicarParcheEnVivo(tipo, datos, {
          repitiendo: false,
          forzado: false,
          alcanceJobId: this.ofertaActivaId
        });
        if (tipo === 'candidato.completo') {
          void this.vacantes.aplicarActualizacionCatalogo();
        }
      },
      alReanudacionFallida: (datos) => {
        this.notificador.error(
          `No se pudo continuar el análisis de un candidato (intento ${datos.intento ?? '?'}): ${datos.mensaje ?? 'error'}`
        );
      },
      alRevision: (datos) => {
        this.revisando = datos.estado === 'inicio';
        clearTimeout(this.finRevision);
        if (this.revisando) {
          this.finRevision = setTimeout(() => {
            this.revisando = false;
          }, PLAZO_REVISION_MS);
        }
      },
      alCuentaPortal: () => {
        this.versionCuentas++;
      },
      alResyncRequerido: () => {
        this.versionCambios++;
        this.versionCuentas++;
        void this.vacantes.aplicarActualizacionCatalogo();
        void this.candidatos.refrescarActual({ analisisActivo: this.activo });
        void this.cargarReanalisis();
        void this.sincronizarJobActivo();
      },
      alReconectar: () => {
        this.conexion = 'reconectando';
      }
    });
  }

  private async sincronizarJobActivo(): Promise<void> {
    try {
      const jobs = await this.monitor.listarJobs();
      const activo = jobs.find((j) => j.estado === 'en_curso');
      if (activo && !this.activo) {
        this.unirse(activo.id, activo.oferta_id);
      }
    } catch {
      /* El stream de cambios reconecta y reintenta al abrir. */
    }
  }

  private registrarVisibilidad(): void {
    if (this.listenerVisibilidad || typeof document === 'undefined') return;
    this.listenerVisibilidad = () => {
      clearTimeout(this.temporizadorOculta);
      if (document.hidden) {
        this.temporizadorOculta = setTimeout(() => {
          this.streamCambios?.cerrar();
          this.streamCambios = null;
          this.conexion = 'pausada';
          if (this.streamJob && !this.terminado) {
            this.streamJob.cerrar();
            this.streamJob = null;
            this.pausada = true;
            this.estado = 'reconectando';
          }
        }, PAUSA_PESTANA_OCULTA_MS);
        return;
      }

      if (this.pausada) {
        this.pausada = false;
        if (this.idJob) {
          this.conectarStreamJob(this.idJob, this.ofertaActivaId ?? '');
        } else {
          this.finalizarJob('inactivo');
        }
      }
      if (!this.streamCambios) {
        this.abrirStreamCambios();
      }
    };
    document.addEventListener('visibilitychange', this.listenerVisibilidad);
  }
}

export const almacenEjecucionAnalisis = new AlmacenEjecucionAnalisis();

export type { CandidatoApi };
