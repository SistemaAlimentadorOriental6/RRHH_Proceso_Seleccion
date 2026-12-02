import { fireEvent, render, screen } from "@testing-library/svelte";
import { describe, expect, it, vi } from "vitest";
import type { CandidatoApi, CandidatoEnVivo } from "../../contratos/modelosCandidatos";
import { candidatoDesdeApi, nuevoCandidatoVivo } from "../../dominio/evaluacionEtapas";
import TarjetaCandidatoBase from "../TarjetaCandidatoBase.svelte";

function construirCandidatoCompleto(parcial: Partial<CandidatoApi> = {}): CandidatoEnVivo {
  const base: CandidatoApi = {
    postulacion_id: "post-101",
    oferta_id: "VAC-1",
    oferta_titulo: "Conductor Padrón",
    origen: "computrabajo",
    indice: 1,
    slug_unico: "post-101",
    nombre: "Carlos Andrés Pérez",
    cedula: "1020304050",
    url_detalle: "https://empresa.co.computrabajo.com/candidato?oi=1&ims=2",
    es_apto: true,
    clasificacion: "reclutado_p1",
    evaluacion_idoneidad: {
      es_apto: true,
      genero: "Hombre",
      cumple_genero: true,
      cumple_eps: true,
      detalle_eps: "SURA Activo",
      cumple_runt: true,
      detalle_runt: "C2 vigente",
      cumple_simit: true,
      detalle_simit: "Paz y salvo",
      motivos_descarte: null,
      regla_version: 3,
      clasificacion: "reclutado_p1",
    },
    evaluacion_ia: {
      score_total: 88,
      score_experiencia: 26,
      score_conduccion_normativo: 28,
      score_estabilidad: 18,
      score_afinidad: 16,
      dictamen: "Candidato altamente recomendado",
      por_que_es_el_hombre: "Amplia experiencia en transporte urbano.",
    },
    ...parcial,
  };
  return candidatoDesdeApi(base, { desdeCache: true });
}

describe("TarjetaCandidatoBase", () => {
  it("renderiza veredicto Reclutado P1, score IA, chips de origen Computrabajo y dispara acciones", async () => {
    const alAbrirFlujo = vi.fn();
    const alAbrirResultados = vi.fn();
    const candidato = construirCandidatoCompleto();

    render(TarjetaCandidatoBase, {
      props: {
        candidato,
        idsVacantes: ["VAC-1"],
        alAbrirFlujo,
        alAbrirResultados,
      },
    });

    expect(screen.getByText("Reclutado P1")).toBeTruthy();
    expect(screen.getByText("CARLOS ANDRÉS PÉREZ")).toBeTruthy();
    expect(screen.getByText("C.C. 1020304050")).toBeTruthy();
    expect(screen.getByText("Computrabajo")).toBeTruthy();
    expect(screen.getByTitle(/Reglas v3/)).toBeTruthy();
    expect(screen.getByText("88")).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: /Ver flujo/i }));
    expect(alAbrirFlujo).toHaveBeenCalledTimes(1);

    await fireEvent.click(screen.getByRole("button", { name: /Ver resultados/i }));
    expect(alAbrirResultados).toHaveBeenCalledTimes(1);
  });

  it("renderiza veredicto Semillero y chip de origen Correo cuando proviene de buzón", () => {
    const candidato = construirCandidatoCompleto({
      origen: "correo",
      url_detalle: "correo:mensaje-99",
      es_apto: false,
      clasificacion: "semillero",
      evaluacion_idoneidad: {
        es_apto: false,
        genero: "Hombre",
        cumple_genero: true,
        cumple_eps: false,
        detalle_eps: "EPS en traslado",
        cumple_runt: true,
        detalle_runt: "C2 vigente",
        cumple_simit: true,
        detalle_simit: "Sin multas",
        motivos_descarte: ["EPS en traslado (pasa a semillero)"],
        clasificacion: "semillero",
        semillero: ["adres"],
      },
    });

    render(TarjetaCandidatoBase, {
      props: {
        candidato,
        idsVacantes: ["CORREOHOJASDEVIDA"],
        vacanteTitulo: "Operador / Conductor",
        alAbrirFlujo: vi.fn(),
        alAbrirResultados: vi.fn(),
      },
    });

    expect(screen.getByText("Semillero")).toBeTruthy();
    expect(screen.getByText("Correo")).toBeTruthy();
    expect(screen.getByText("Operador / Conductor")).toBeTruthy();
    expect(screen.getByText(/EPS en traslado/i)).toBeTruthy();
  });

  it("renderiza modo compacto para candidatos en cola sin resultado", () => {
    const enCola = nuevoCandidatoVivo({
      indice: 7,
      nombre: "Laura Gómez",
      ofertaId: "VAC-1",
    });

    render(TarjetaCandidatoBase, {
      props: {
        candidato: enCola,
        idsVacantes: ["VAC-1"],
        compacta: true,
        alAbrirFlujo: vi.fn(),
        alAbrirResultados: vi.fn(),
      },
    });

    expect(screen.getByText("En cola")).toBeTruthy();
    expect(screen.getByText("#7")).toBeTruthy();
    expect(screen.getByText("LAURA GÓMEZ")).toBeTruthy();
  });
});
