import { describe, expect, it, vi } from 'vitest';
import type { UsuarioAutenticado } from '../../../dominios/autenticacion/modelos/credenciales';
import {
  EVENTO_SESION_EXPIRADA,
  type IServicioAutenticacion
} from '../../../dominios/autenticacion/servicios/servicioAutenticacion';
import {
  RUTA_BASE_PRUEBA_CONOCIMIENTO,
  RUTA_BASE_VALIDACION_CANDIDATOS
} from '../../configuracion/navegacion.config';
import { EnrutadorPanel } from '../enrutadorPanel.svelte';
import { GuardiaSesion } from '../guardiaSesion.svelte';

function crearUsuarioRrhh(): UsuarioAutenticado {
  return {
    id: 'usr-1',
    correoElectronico: 'rrhh@sao6.com.co',
    nombreCompleto: 'Ana María Ochoa',
    cargo: 'Especialista Selección',
    rol: 'rrhh'
  };
}

function crearUsuarioCandidato(): UsuarioAutenticado {
  return {
    id: 'cand-1',
    correoElectronico: 'candidato@sao6.com.co',
    nombreCompleto: 'Pedro Pérez',
    cargo: 'Aspirante Conductor',
    rol: 'candidato',
    cedula: '1037000111'
  };
}

describe('GuardiaSesion', () => {
  it('nunca habilita ni dispara la carga del panel antes de verificar la sesion', async () => {
    let resolverSesion!: (u: UsuarioAutenticado | null) => void;
    const promesaSesion = new Promise<UsuarioAutenticado | null>((resolve) => {
      resolverSesion = resolve;
    });

    const servicioAuth: IServicioAutenticacion = {
      iniciarSesion: vi.fn(),
      obtenerSesion: vi.fn().mockReturnValue(promesaSesion),
      cerrarSesion: vi.fn().mockResolvedValue(undefined)
    };
    const enrutador = new EnrutadorPanel({
      obtenerRutaActual: () => RUTA_BASE_VALIDACION_CANDIDATOS,
      reemplazarHistorial: vi.fn(),
      empujarHistorial: vi.fn()
    });
    const alIniciarPanel = vi.fn();
    const alLimpiarPanel = vi.fn();

    const guardia = new GuardiaSesion({
      servicioAutenticacion: servicioAuth,
      enrutador,
      alIniciarPanel,
      alLimpiarPanel,
      notificarError: vi.fn()
    });

    const verificacion = guardia.verificarSesion();
    expect(guardia.sesionVerificada).toBe(false);
    expect(guardia.puedeCargarDatosPanel).toBe(false);
    expect(alIniciarPanel).not.toHaveBeenCalled();

    resolverSesion(crearUsuarioRrhh());
    await verificacion;

    expect(guardia.sesionVerificada).toBe(true);
    expect(guardia.esCandidato).toBe(false);
    expect(guardia.puedeCargarDatosPanel).toBe(true);
    expect(alIniciarPanel).toHaveBeenCalledTimes(1);
  });

  it('bloquea carga de datos RRHH y redirige a prueba cuando el rol es candidato', async () => {
    const servicioAuth: IServicioAutenticacion = {
      iniciarSesion: vi.fn(),
      obtenerSesion: vi.fn().mockResolvedValue(crearUsuarioCandidato()),
      cerrarSesion: vi.fn().mockResolvedValue(undefined)
    };
    const enrutador = new EnrutadorPanel({
      obtenerRutaActual: () => RUTA_BASE_VALIDACION_CANDIDATOS,
      reemplazarHistorial: vi.fn(),
      empujarHistorial: vi.fn()
    });
    const alIniciarPanel = vi.fn();

    const guardia = new GuardiaSesion({
      servicioAutenticacion: servicioAuth,
      enrutador,
      alIniciarPanel,
      alLimpiarPanel: vi.fn(),
      notificarError: vi.fn()
    });

    await guardia.verificarSesion();

    expect(guardia.sesionVerificada).toBe(true);
    expect(guardia.esCandidato).toBe(true);
    expect(guardia.puedeCargarDatosPanel).toBe(false);
    expect(enrutador.rutaNavegador).toBe(RUTA_BASE_PRUEBA_CONOCIMIENTO);
    expect(alIniciarPanel).not.toHaveBeenCalled();
  });

  it('maneja expiracion 401 (EVENTO_SESION_EXPIRADA) y cierre de sesion limpiando almacenes', async () => {
    const servicioAuth: IServicioAutenticacion = {
      iniciarSesion: vi.fn(),
      obtenerSesion: vi.fn().mockResolvedValue(crearUsuarioRrhh()),
      cerrarSesion: vi.fn().mockResolvedValue(undefined)
    };
    const enrutador = new EnrutadorPanel({
      obtenerRutaActual: () => RUTA_BASE_VALIDACION_CANDIDATOS,
      reemplazarHistorial: vi.fn(),
      empujarHistorial: vi.fn()
    });
    const alIniciarPanel = vi.fn();
    const alLimpiarPanel = vi.fn();
    const notificarError = vi.fn();

    const guardia = new GuardiaSesion({
      servicioAutenticacion: servicioAuth,
      enrutador,
      alIniciarPanel,
      alLimpiarPanel,
      notificarError
    });

    const desmontar = guardia.inicializar();
    await guardia.verificarSesion();

    expect(guardia.puedeCargarDatosPanel).toBe(true);

    window.dispatchEvent(new Event(EVENTO_SESION_EXPIRADA));
    expect(guardia.usuarioActivo).toBeNull();
    expect(guardia.puedeCargarDatosPanel).toBe(false);
    expect(alLimpiarPanel).toHaveBeenCalledTimes(1);
    expect(enrutador.rutaNavegador).toBe('/login');
    expect(notificarError).toHaveBeenCalledWith(
      'Tu sesión venció. Inicia sesión de nuevo.'
    );

    // Un segundo 401 consecutivo sin sesión activa se ignora sin repetir avisos.
    window.dispatchEvent(new Event(EVENTO_SESION_EXPIRADA));
    expect(notificarError).toHaveBeenCalledTimes(1);

    guardia.manejarIngresoExitoso(crearUsuarioRrhh());
    expect(guardia.puedeCargarDatosPanel).toBe(true);
    expect(enrutador.rutaNavegador).toBe(RUTA_BASE_VALIDACION_CANDIDATOS);

    await guardia.manejarCierreSesion();
    expect(guardia.usuarioActivo).toBeNull();
    expect(guardia.puedeCargarDatosPanel).toBe(false);
    expect(servicioAuth.cerrarSesion).toHaveBeenCalledTimes(1);

    desmontar();
  });
});
