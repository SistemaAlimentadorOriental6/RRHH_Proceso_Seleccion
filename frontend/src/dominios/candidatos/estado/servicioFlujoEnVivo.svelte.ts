import { ErrorApi } from '../../../compartido/servicios/clienteHttp';
import type { CitacionApi, EstadoSolicitudApi } from '../contratos/modelosCandidatos';
import type {
  CitacionNodo,
  ContactoDetectado,
  EnvioCorreo
} from '../contratos/modelosFlujo';
import type { RepositorioCandidatos } from '../contratos/RepositorioCandidatos';
import { clienteCandidatosHttpPorDefecto } from '../infraestructura/clienteCandidatosHttp';

function mapearCanal(
  estado: EstadoSolicitudApi['envio_correo'],
  medio: string
): EnvioCorreo | undefined {
  if (estado === 'enviada') return { estado: 'enviado', yaEnviado: false };
  if (estado === 'fallida') {
    return { estado: 'error', mensaje: `No fue posible enviar el ${medio}` };
  }
  if (estado === 'pendiente') return { estado: 'enviando' };
  return undefined;
}

/** Servicio reactivo del flujo en vivo (solicitud de datos y citación) protegido contra respuestas obsoletas. */
export class ServicioFlujoEnVivo {
  postulacionActivaId = $state<string | null>(null);
  contactoDetectado = $state<ContactoDetectado | undefined>(undefined);
  citacionDetectada = $state<CitacionNodo | undefined>(undefined);
  enviandoCitacion = $state(false);
  errorCitacion = $state<string | null>(null);

  readonly citacionLista: CitacionApi | null = $derived(
    this.citacionDetectada?.estado === 'lista'
      ? this.citacionDetectada.citacion
      : null
  );

  private tokenActual = 0;
  private controladorActual: AbortController | null = null;

  constructor(
    private readonly repositorio: RepositorioCandidatos = clienteCandidatosHttpPorDefecto
  ) {}

  async cargarParaCandidato(
    postulacionId: string | null,
    opciones: { consultarSolicitud?: boolean } = {}
  ): Promise<void> {
    const consultarSolicitud = Boolean(opciones.consultarSolicitud);
    const cambioPostulacion = postulacionId !== this.postulacionActivaId;

    this.controladorActual?.abort();
    this.controladorActual = null;
    const token = ++this.tokenActual;

    if (cambioPostulacion || !postulacionId) {
      // Limpia inmediatamente el estado del candidato anterior antes de consultar el nuevo.
      this.contactoDetectado = undefined;
      this.citacionDetectada = undefined;
      this.errorCitacion = null;
      this.enviandoCitacion = false;
      this.postulacionActivaId = postulacionId;
    }

    if (!postulacionId) return;

    const controlador = new AbortController();
    this.controladorActual = controlador;

    if (consultarSolicitud) {
      if (!this.contactoDetectado) {
        this.contactoDetectado = { estado: 'cargando' };
      }
    } else {
      this.contactoDetectado = undefined;
    }

    if (!this.citacionDetectada) {
      this.citacionDetectada = { estado: 'cargando' };
    }

    const tareas: Promise<void>[] = [
      this.cargarCitacion(postulacionId, token, controlador.signal)
    ];

    if (consultarSolicitud) {
      tareas.push(this.cargarContacto(postulacionId, token, controlador.signal));
    }

    await Promise.all(tareas);

    if (this.controladorActual === controlador) {
      this.controladorActual = null;
    }
  }

  async enviarCitacion(postulacionId?: string | null): Promise<CitacionApi | null> {
    const id = postulacionId ?? this.postulacionActivaId;
    if (!id || id !== this.postulacionActivaId || this.enviandoCitacion ||
        this.citacionDetectada?.estado !== 'sin_citacion') return null;

    const token = this.tokenActual;
    this.enviandoCitacion = true;
    this.errorCitacion = null;

    try {
      const citacion = await this.repositorio.citarPostulacion(id);
      if (token === this.tokenActual && this.postulacionActivaId === id) {
        this.citacionDetectada = { estado: 'lista', citacion };
        return citacion;
      }
      return null;
    } catch (err) {
      if (token === this.tokenActual && this.postulacionActivaId === id) {
        this.errorCitacion =
          err instanceof Error
            ? err.message
            : 'No se pudo enviar la invitación';
        await this.cargarCitacion(id, token);
      }
      return null;
    } finally {
      if (this.postulacionActivaId === id) this.enviandoCitacion = false;
    }
  }

  reiniciar(): void {
    this.controladorActual?.abort();
    this.controladorActual = null;
    this.tokenActual++;
    this.postulacionActivaId = null;
    this.contactoDetectado = undefined;
    this.citacionDetectada = undefined;
    this.enviandoCitacion = false;
    this.errorCitacion = null;
  }

  private async cargarContacto(
    postulacionId: string,
    token: number,
    senal: AbortSignal
  ): Promise<void> {
    try {
      const estado = await this.repositorio.obtenerEstadoSolicitud(
        postulacionId,
        senal
      );
      if (token !== this.tokenActual || this.postulacionActivaId !== postulacionId) {
        return;
      }
      this.contactoDetectado = estado.existe
        ? {
            estado: 'listo',
            correo: estado.correo,
            telefono: estado.telefono,
            envio: mapearCanal(estado.envio_correo, 'correo'),
            envioWhatsapp: mapearCanal(estado.envio_whatsapp, 'WhatsApp'),
            formulario: {
              completado: estado.completada,
              cedula: estado.cedula,
              edad: estado.edad
            }
          }
        : {
            estado: 'error',
            mensaje:
              'Este candidato aún no pasó por la rama de contacto: vuelve a analizar la vacante con «forzar».'
          };
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return;
      if (token !== this.tokenActual || this.postulacionActivaId !== postulacionId) {
        return;
      }
      this.contactoDetectado = {
        estado: 'error',
        mensaje:
          err instanceof Error ? err.message : 'No se pudo leer la solicitud'
      };
    }
  }

  private async cargarCitacion(
    postulacionId: string,
    token: number,
    senal?: AbortSignal
  ): Promise<void> {
    try {
      const citacion = await this.repositorio.obtenerCitacion(
        postulacionId,
        senal
      );
      if (token !== this.tokenActual || this.postulacionActivaId !== postulacionId) {
        return;
      }
      if ('fechaTexto' in citacion) {
        this.citacionDetectada = { estado: 'lista', citacion };
      } else {
        this.citacionDetectada = citacion.motivoBloqueo
          ? { estado: 'bloqueada', motivoBloqueo: citacion.motivoBloqueo }
          : { estado: 'sin_citacion' };
      }
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return;
      if (token !== this.tokenActual || this.postulacionActivaId !== postulacionId) {
        return;
      }
      this.citacionDetectada =
        err instanceof ErrorApi && err.codigo === 404
          ? typeof err.detalles === 'string' && err.detalles
            ? { estado: 'bloqueada', motivoBloqueo: err.detalles }
            : { estado: 'sin_citacion' }
          : {
              estado: 'error',
              mensaje:
                err instanceof Error
                  ? err.message
                  : 'No se pudo leer la citación'
            };
    }
  }
}

export const servicioFlujoEnVivo = new ServicioFlujoEnVivo();
