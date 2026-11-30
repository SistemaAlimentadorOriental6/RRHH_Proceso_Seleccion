import toast from 'svelte-french-toast';
import {
  RUTA_BASE_PRUEBA_CONOCIMIENTO,
  RUTA_BASE_PRUEBA_TECNICA_CONDUCCION,
  RUTA_BASE_VALIDACION_CANDIDATOS,
  RUTA_BASE_VALIDACION_PERSONAL,
  type RolArea
} from '../configuracion/navegacion.config';
import type { UsuarioAutenticado } from '../../dominios/autenticacion/modelos/credenciales';
import {
  EVENTO_SESION_EXPIRADA,
  servicioAutenticacionPorDefecto,
  type IServicioAutenticacion
} from '../../dominios/autenticacion/servicios/servicioAutenticacion';
import { almacenCandidatosVacante } from '../../dominios/candidatos/estado/almacenCandidatosVacante.svelte';
import { almacenEjecucionAnalisis } from '../../dominios/candidatos/estado/almacenEjecucionAnalisis.svelte';
import { almacenVacantes } from '../../dominios/candidatos/estado/almacenVacantes.svelte';
import { servicioFlujoEnVivo } from '../../dominios/candidatos/estado/servicioFlujoEnVivo.svelte';
import { reiniciarDespachados } from '../../dominios/candidatos/servicios/descarteAnimado.svelte';
import {
  enrutadorPanel,
  esRutaDeCandidato,
  esRutaDeArea,
  type EnrutadorPanel
} from './enrutadorPanel.svelte';

const ROLES_DE_AREA: string[] = ['pesv', 'fisioterapeuta', 'sies24', 'sst'];

/** Primera pantalla de cada rol al entrar. */
function rutaInicial(rol: string): string {
  if (rol === 'candidato') return RUTA_BASE_PRUEBA_CONOCIMIENTO;
  if (rol === 'pesv') return RUTA_BASE_PRUEBA_TECNICA_CONDUCCION;
  if (rol === 'fisioterapeuta' || rol === 'sies24' || rol === 'sst') return RUTA_BASE_VALIDACION_PERSONAL;
  return RUTA_BASE_VALIDACION_CANDIDATOS;
}

export interface DependenciasGuardiaSesion {
  servicioAutenticacion?: IServicioAutenticacion;
  enrutador?: Pick<
    EnrutadorPanel,
    'rutaNavegador' | 'esRutaPublicaValidacion' | 'navegarHacia'
  >;
  alIniciarPanel?: () => void;
  alLimpiarPanel?: () => void;
  notificarError?: (mensaje: string) => void;
}

function limpiarPanelPorDefecto(): void {
  almacenEjecucionAnalisis.reiniciar();
  almacenCandidatosVacante.reiniciar();
  almacenVacantes.reiniciar();
  servicioFlujoEnVivo.reiniciar();
  reiniciarDespachados();
}

function iniciarPanelPorDefecto(): void {
  void almacenVacantes.asegurarCargado();
  almacenEjecucionAnalisis.conectarCambios();
}

/** Guardia de sesión: bloquea cargas hasta verificar cookie, maneja 401 y limpia almacenes en logout. */
export class GuardiaSesion {
  usuarioActivo = $state<UsuarioAutenticado | null>(null);
  sesionVerificada = $state(false);

  readonly esCandidato = $derived(this.usuarioActivo?.rol === 'candidato');

  readonly rolArea = $derived<RolArea | null>(
    this.usuarioActivo?.rol && ROLES_DE_AREA.includes(this.usuarioActivo.rol)
      ? (this.usuarioActivo.rol as RolArea)
      : null
  );

  // Candidato y cuentas de área no usan el catálogo de vacantes ni el SSE de cambios: la API se los cierra.
  readonly puedeCargarDatosPanel = $derived(
    this.sesionVerificada && !this.esCandidato && this.rolArea === null && this.usuarioActivo !== null
  );

  private readonly servicioAuth: IServicioAutenticacion;
  private readonly enrutador: Pick<
    EnrutadorPanel,
    'rutaNavegador' | 'esRutaPublicaValidacion' | 'navegarHacia'
  >;
  private readonly alIniciarPanel: () => void;
  private readonly alLimpiarPanel: () => void;
  private readonly notificarError: (mensaje: string) => void;
  private verificacionEnVuelo: Promise<UsuarioAutenticado | null> | null = null;

  constructor(deps: DependenciasGuardiaSesion = {}) {
    this.servicioAuth =
      deps.servicioAutenticacion ?? servicioAutenticacionPorDefecto;
    this.enrutador = deps.enrutador ?? enrutadorPanel;
    this.alIniciarPanel = deps.alIniciarPanel ?? iniciarPanelPorDefecto;
    this.alLimpiarPanel = deps.alLimpiarPanel ?? limpiarPanelPorDefecto;
    this.notificarError = deps.notificarError ?? ((m) => toast.error(m));
  }

  inicializar(): () => void {
    const escucharExpiracion = () => this.manejarSesionExpirada();
    if (typeof window !== 'undefined') {
      window.addEventListener(EVENTO_SESION_EXPIRADA, escucharExpiracion);
    }

    if (this.enrutador.esRutaPublicaValidacion) {
      this.sesionVerificada = true;
    } else {
      void this.verificarSesion();
    }

    return () => {
      if (typeof window !== 'undefined') {
        window.removeEventListener(EVENTO_SESION_EXPIRADA, escucharExpiracion);
      }
    };
  }

  verificarSesion(): Promise<UsuarioAutenticado | null> {
    if (this.verificacionEnVuelo) return this.verificacionEnVuelo;
    if (this.enrutador.esRutaPublicaValidacion) {
      this.sesionVerificada = true;
      return Promise.resolve(null);
    }

    const promesa = (async () => {
      try {
        let usuario: UsuarioAutenticado | null = null;
        try {
          usuario = await this.servicioAuth.obtenerSesion();
        } catch {
          usuario = null;
        }

        this.usuarioActivo = usuario;
        const ruta = this.enrutador.rutaNavegador;

        if (!usuario && ruta.startsWith('/dashboard')) {
          this.enrutador.navegarHacia('/login', true);
        } else if (usuario && !ruta.startsWith('/dashboard')) {
          this.enrutador.navegarHacia(rutaInicial(usuario.rol), true);
        } else if (usuario) {
          this.redirigirSiRutaNoPermitida(ruta);
        }

        this.sesionVerificada = true;
        if (this.puedeCargarDatosPanel) {
          this.alIniciarPanel();
        }

        return usuario;
      } finally {
        this.verificacionEnVuelo = null;
      }
    })();

    this.verificacionEnVuelo = promesa;
    return promesa;
  }

  manejarIngresoExitoso(usuario: UsuarioAutenticado): void {
    this.alLimpiarPanel();
    this.usuarioActivo = usuario;
    this.sesionVerificada = true;
    this.enrutador.navegarHacia(rutaInicial(usuario.rol));
    if (this.puedeCargarDatosPanel) {
      this.alIniciarPanel();
    }
  }

  async manejarCierreSesion(): Promise<void> {
    this.usuarioActivo = null;
    this.alLimpiarPanel();
    this.enrutador.navegarHacia('/login');
    await this.servicioAuth.cerrarSesion();
  }

  manejarSesionExpirada(): void {
    if (this.usuarioActivo === null) return;
    this.usuarioActivo = null;
    this.alLimpiarPanel();
    this.enrutador.navegarHacia('/login', true);
    this.notificarError('Tu sesión venció. Inicia sesión de nuevo.');
  }

  redirigirSiRutaNoPermitida(ruta = this.enrutador.rutaNavegador): boolean {
    if (!ruta.startsWith('/dashboard')) return false;
    const rol = this.usuarioActivo?.rol ?? '';
    if (
      (rol === 'candidato' && !esRutaDeCandidato(ruta)) ||
      (this.rolArea !== null && !esRutaDeArea(this.rolArea, ruta))
    ) {
      this.enrutador.navegarHacia(rutaInicial(rol), true);
      return true;
    }
    return false;
  }

  reiniciar(): void {
    this.usuarioActivo = null;
    this.sesionVerificada = false;
    this.alLimpiarPanel();
  }
}

export const guardiaSesion = new GuardiaSesion();
