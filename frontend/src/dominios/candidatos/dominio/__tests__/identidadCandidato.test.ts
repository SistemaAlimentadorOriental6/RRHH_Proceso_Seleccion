import { describe, expect, it } from 'vitest';
import type { CandidatoEnVivo } from '../../contratos/modelosCandidatos';
import {
  claveDeduplicacionPersona,
  claveFichaNormalizada,
  claveRutaCandidato,
  coincideIdentificadorRuta,
  deduplicarCandidatosPorPersona,
  normalizarCedula,
  resolverIdentidadEstable,
  slugCandidato,
  slugificar
} from '../identidadCandidato';

function crearCandidatoBase(parcial: Partial<CandidatoEnVivo> = {}): CandidatoEnVivo {
  return {
    identidadEstable: 'post:uuid-1',
    postulacionId: 'uuid-1',
    slugUnico: 'uuid1-juan-perez',
    slugLegacy: '1-juan-perez',
    ofertaId: 'OFERTA-1',
    ofertaTitulo: 'Operador de buses',
    origen: 'computrabajo',
    indice: 1,
    nombre: 'Juan Pérez',
    cedula: '1037000111',
    urlDetalle: 'https://empresa.co.computrabajo.com/ficha?oi=AAA&ims=BBB',
    fotoUrl: 'data:image/svg+xml;utf8,x',
    fase: 'completo',
    etapas: {},
    registro: [],
    resultado: {
      indice: 1,
      nombre: 'Juan Pérez',
      cedula: '1037000111',
      url_detalle: 'https://empresa.co.computrabajo.com/ficha?oi=AAA&ims=BBB',
      es_apto: true,
      postulacion_id: 'uuid-1'
    },
    desdeCache: true,
    terminadoEn: null,
    ...parcial
  };
}

describe('identidadCandidato', () => {
  it('normaliza texto con tildes y caracteres especiales en slugificar', () => {
    expect(slugificar('Julián Andrés Castañeda!')).toBe('julian-andres-castaneda');
    expect(slugCandidato(4, 'Óscar Ñáñez')).toBe('4-oscar-nanez');
  });

  it('normaliza la ficha ignorando parametros efimeros como cf', () => {
    const a = claveFichaNormalizada('https://Empresa.co.computrabajo.com/Candidato?oi=ABC&ims=XYZ&cf=999');
    const b = claveFichaNormalizada('https://empresa.co.computrabajo.com/candidato?oi=abc&ims=xyz');
    expect(a).toBe('/candidato?oi=abc&ims=xyz');
    expect(a).toBe(b);
    expect(claveFichaNormalizada('CORREO:ab12cd')).toBe('correo:ab12cd');
  });

  it('prioriza identidad_estable, postulacion_id, ficha y cedula sobre indice-nombre', () => {
    expect(
      resolverIdentidadEstable({
        identidad_estable: 'post:123',
        postulacion_id: '999',
        url_detalle: 'correo:abc'
      })
    ).toBe('post:123');

    expect(
      resolverIdentidadEstable({
        postulacion_id: 'abc-uuid',
        url_detalle: 'correo:xyz',
        indice: 2,
        nombre: 'Pedro'
      })
    ).toBe('post:abc-uuid');

    expect(
      resolverIdentidadEstable({
        url_detalle: 'correo:Hash16',
        indice: 5,
        nombre: 'Pedro'
      })
    ).toBe('ficha:correo:hash16');

    expect(normalizarCedula('1.035.126.774')).toBe('1035126774');
    expect(normalizarCedula('123')).toBe('');
  });

  it('coincide rutas nuevas (postulacion_id / slug_unico) y enlaces legacy sin romper navegacion', () => {
    const candidato = crearCandidatoBase();
    expect(claveRutaCandidato(candidato)).toBe('uuid1-juan-perez');
    expect(coincideIdentificadorRuta(candidato, 'uuid-1')).toBe(true);
    expect(coincideIdentificadorRuta(candidato, 'uuid1-juan-perez')).toBe(true);
    expect(coincideIdentificadorRuta(candidato, '1-juan-perez')).toBe(true);
    expect(coincideIdentificadorRuta(candidato, '1037000111')).toBe(true);
    expect(coincideIdentificadorRuta(candidato, 'otro-slug')).toBe(false);
  });

  it('deduplica personas repetidas entre vacantes del grupo por cedula y mantiene el mejor dictamen', () => {
    const enCola = crearCandidatoBase({
      identidadEstable: 'post:uuid-correo',
      postulacionId: 'uuid-correo',
      ofertaId: 'CORREOHOJASDEVIDA',
      indice: 1,
      fase: 'en_cola',
      resultado: null,
      terminadoEn: 100
    });
    const apto = crearCandidatoBase({
      identidadEstable: 'post:uuid-ct',
      postulacionId: 'uuid-ct',
      ofertaId: 'OFERTA-2',
      indice: 8,
      fase: 'completo',
      terminadoEn: 200
    });
    const otraPersonaMismoIndice = crearCandidatoBase({
      identidadEstable: 'post:uuid-carlos',
      postulacionId: 'uuid-carlos',
      slugUnico: 'uuidc-carlos-gomez',
      slugLegacy: '1-carlos-gomez',
      nombre: 'Carlos Gómez',
      cedula: '98555444',
      urlDetalle: 'correo:otra-ficha',
      indice: 1
    });

    const resultado = deduplicarCandidatosPorPersona(
      [enCola, apto, otraPersonaMismoIndice],
      (c) => (c.fase === 'completo' && c.resultado?.es_apto ? 0 : 4)
    );

    expect(resultado).toHaveLength(2);
    expect(resultado.map((c) => c.postulacionId)).toEqual(['uuid-ct', 'uuid-carlos']);
    expect(claveDeduplicacionPersona(enCola)).toBe(claveDeduplicacionPersona(apto));
  });
});
