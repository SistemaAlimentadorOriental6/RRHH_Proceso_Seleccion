import { afterEach, describe, expect, it, vi } from 'vitest';
import { construirNodosEnVivo, datosCandidatoDesdeVivo } from '../constructorNodosFlujo';
import { candidatoDesdeApi } from '../evaluacionEtapas';

import { ServicioFlujoEnVivo } from '../../estado/servicioFlujoEnVivo.svelte';

afterEach(() => vi.unstubAllGlobals());

describe('constructorNodosFlujo', () => {
  it.each([
    [404, 'la agenda de citaciones necesita al menos 3 fechas futuras habilitadas'],
    [404, 'la persona no tiene un celular válido guardado'],
    [200, 'la agenda de citaciones necesita al menos 3 fechas futuras habilitadas'],
    [200, 'la persona no tiene un celular válido guardado']
  ] as const)('muestra el bloqueo de citación con GET %s: %s', async (status, motivoBloqueo) => {
    const cuerpo = status === 404
      ? { error: 'La persona no tiene citación', motivoBloqueo }
      : { id: 'cita-1', estado: 'pendiente_envio', fechaTexto: 'Lunes', horaTexto: '08:00', motivoBloqueo };
    const fetchCitacion = vi.fn().mockResolvedValue(Response.json(cuerpo, { status }));
    vi.stubGlobal('fetch', fetchCitacion);
    const flujo = new ServicioFlujoEnVivo();
    await flujo.cargarParaCandidato('post-1');
    expect(await flujo.enviarCitacion('post-1')).toBeNull();
    expect(fetchCitacion).toHaveBeenCalledExactlyOnceWith(
      expect.stringContaining('/api/postulaciones/post-1/citacion'),
      expect.objectContaining({ credentials: 'include' })
    );

    const candidato = candidatoDesdeApi({
      indice: 1,
      nombre: 'Candidata de prueba',
      cedula: '12345678',
      url_detalle: 'https://ct/ficha?oi=1&ims=2',
      postulacion_id: 'post-1',
      es_apto: true,
      evaluacion_ia: {
        score_total: 90,
        score_experiencia: 25,
        score_conduccion_normativo: 25,
        score_estabilidad: 20,
        score_afinidad: 20,
        dictamen: 'Apto'
      }
    });
    const nodos = construirNodosEnVivo(candidato, {
      citacion: flujo.citacionDetectada
    });

    expect(nodos.find((n) => n.id === 'citacion-whatsapp')).toMatchObject({
      estado: 'detenido_error',
      etiquetaEstadoVivo: 'Citación bloqueada',
      subtitulo: motivoBloqueo,
      resumenSalida: motivoBloqueo
    });
  });

  it('construye flujo principal real sin nodos mockup cuando el candidato tiene cedula y sin pausa', () => {
    const candidato = candidatoDesdeApi({
      indice: 3,
      nombre: 'Daniel Ochoa',
      cedula: '1035126774',
      edad: 29,
      url_detalle: 'https://ct/ficha?oi=1&ims=2',
      postulacion_id: 'post-daniel',
      es_apto: true,
      ruta_cv_original: 'cv/daniel.pdf',
      adres: { eps: 'Sura', regimen: 'Contributivo', municipio: 'Medellín', departamento: 'Antioquia' },
      runt: { categorias_activas: ['C2 (2029-01-01)'] },
      evaluacion_ia: {
        score_total: 91,
        score_experiencia: 27,
        score_conduccion_normativo: 28,
        score_estabilidad: 18,
        score_afinidad: 18,
        dictamen: 'Apto destacado',
        anos_experiencia: 6,
        experiencia: [{ empresa: 'Metroplús', cargo: 'Conductor' }]
      },
      evaluacion_idoneidad: {
        es_apto: true,
        genero: 'Hombre',
        cumple_genero: true,
        cumple_eps: true,
        detalle_eps: 'Sura activa',
        cumple_runt: true,
        detalle_runt: '6.5 años de registro',
        cumple_simit: true,
        detalle_simit: 'Paz y salvo',
        motivos_descarte: null
      }
    });

    const nodos = construirNodosEnVivo(candidato, {
      citacion: {
        estado: 'lista',
        citacion: { id: 'c1', estado: 'confirmada', fechaTexto: '20 Nov', horaTexto: '08:00' }
      }
    });

    expect(nodos.some((n) => n.esRama)).toBe(false);
    expect(nodos.find((n) => n.id === 'cumplimiento-edad')?.camposDestacados[0].valorExito).toBe('29 años');
    expect(nodos.find((n) => n.id === 'citacion-whatsapp')?.etiquetaEstadoVivo).toBe('Confirmó asistencia');

    const datos = datosCandidatoDesdeVivo(candidato);
    expect(datos.edad).toBe(29);
    expect(datos.experienciaAnios).toBe(6);
    expect(datos.empresasPrevias).toEqual(['Metroplús']);
    expect(datos.telefono).toBe('Sin dato'); // nunca inventa un 300 555 xxxx
    expect(datos.correo).toBe('Sin dato');
  });

  it('incluye la rama de solicitud de datos reales cuando existe estado_proceso y contacto real', () => {
    const candidato = candidatoDesdeApi({
      indice: 1,
      nombre: 'Luis Sin Cédula',
      cedula: '',
      url_detalle: 'correo:abc123',
      postulacion_id: 'post-luis',
      es_apto: false,
      estado_proceso: 'esperando_datos'
    });

    const contacto = {
      estado: 'listo' as const,
      correo: 'luis.real@ejemplo.co',
      telefono: '3101234567',
      envio: { estado: 'enviado' as const, yaEnviado: false },
      envioWhatsapp: { estado: 'enviado' as const, yaEnviado: false },
      formulario: { completado: true, cedula: '71000111', edad: 34 }
    };

    const nodos = construirNodosEnVivo(candidato, { contacto });
    expect(nodos.some((n) => n.id === 'notificar-contacto')).toBe(true);
    expect(nodos.find((n) => n.id === 'obtener-contacto')?.camposDestacados[0].valorExito).toBe('3101234567');
    expect(nodos.find((n) => n.id === 'completar-formulario')?.estado).toBe('completado');

    const datos = datosCandidatoDesdeVivo(candidato, { contacto });
    expect(datos.telefono).toBe('3101234567');
    expect(datos.correo).toBe('luis.real@ejemplo.co');
    expect(datos.edad).toBe(34);
  });
});
