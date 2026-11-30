import { fireEvent, render, screen } from "@testing-library/svelte";
import { describe, expect, it, vi } from "vitest";
import { candidatoDesdeApi } from "../../dominio/evaluacionEtapas";
import VistaResultadosCandidato from "../VistaResultadosCandidato.svelte";

describe("VistaResultadosCandidato", () => {
  it("muestra skeleton mientras carga el detalle del candidato", () => {
    render(VistaResultadosCandidato, {
      props: {
        candidato: undefined,
        cargando: true,
        alVolver: vi.fn(),
        alVerFlujo: vi.fn(),
      },
    });

    expect(
      screen.getByLabelText("Leyendo los datos del candidato"),
    ).toBeTruthy();
    expect(
      screen.queryByText("No se encontró a este candidato en la vacante."),
    ).toBeNull();
  });

  it("muestra fallback explícito 404 con opción de reintentar cuando no existe el candidato", async () => {
    const alReintentar = vi.fn();

    render(VistaResultadosCandidato, {
      props: {
        candidato: undefined,
        cargando: false,
        alReintentar,
        alVolver: vi.fn(),
        alVerFlujo: vi.fn(),
      },
    });

    expect(
      screen.getByText("No se encontró a este candidato en la vacante."),
    ).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: /Reintentar/i }));
    expect(alReintentar).toHaveBeenCalledTimes(1);
  });

  it("renderiza el expediente completo con score IA, ADRES, RUNT y SIMIT", () => {
    const candidato = candidatoDesdeApi({
      postulacion_id: "post-500",
      oferta_id: "VAC-1",
      indice: 4,
      nombre: "Diana Marcela Rojas",
      cedula: "52888999",
      url_detalle: "https://ct/diana",
      es_apto: true,
      clasificacion: "reclutado_p1",
      edad: 31,
      genero: "Mujer",
      adres: {
        eps: "Sanitas",
        regimen: "Contributivo",
        municipio: "Medellín",
        departamento: "Antioquia",
      },
      runt: {
        inscrito: true,
        categorias_activas: ["C2"],
        paz_y_salvo: true,
      },
      simit: {
        estado: "PAZ_Y_SALVO",
        paz_y_salvo: true,
        total_deuda: "$0",
      },
      evaluacion_idoneidad: {
        es_apto: true,
        genero: "Mujer",
        cumple_genero: true,
        cumple_eps: true,
        detalle_eps: "Sanitas Activo",
        cumple_runt: true,
        detalle_runt: "C2 vigente",
        cumple_simit: true,
        detalle_simit: "Sin comparendos",
        motivos_descarte: null,
        regla_version: 2,
      },
      evaluacion_ia: {
        score_total: 92,
        score_experiencia: 28,
        score_conduccion_normativo: 28,
        score_estabilidad: 18,
        score_afinidad: 18,
        dictamen: "Excelente perfil operativo",
        por_que_es_el_hombre: "Cinco años conduciendo padrón sin incidentes.",
        anos_experiencia: 5,
        nivel_educativo: "Técnico",
      },
    });

    render(VistaResultadosCandidato, {
      props: {
        candidato,
        cargando: false,
        alVolver: vi.fn(),
        alVerFlujo: vi.fn(),
      },
    });

    expect(screen.getByText("DIANA MARCELA ROJAS")).toBeTruthy();
    expect(screen.getByText("92")).toBeTruthy();
    expect(screen.getByText("Excelente perfil operativo")).toBeTruthy();
    expect(screen.getByText("Sanitas")).toBeTruthy();
    expect(screen.getByText("Medellín, Antioquia")).toBeTruthy();
  });
});
