import { fireEvent, render, screen } from "@testing-library/svelte";
import { describe, expect, it, vi } from "vitest";
import type { ElementoCatalogoVista } from "../../contratos/modelosCandidatos";
import { RESUMEN_KPIS_VACIO } from "../../dominio/calculoKpis";
import TarjetaResumenVacante from "../TarjetaResumenVacante.svelte";

// Evita cargar el avatar animado (canvas) en jsdom.
vi.mock("../AvatarAnalisis.svelte", async () => {
  const Esqueleto = (await import("../../../../compartido/componentes/Esqueleto.svelte")).default;
  return { default: Esqueleto };
});

function crearVacante(
  cambios: Partial<ElementoCatalogoVista> = {},
): ElementoCatalogoVista {
  return {
    id: "VAC-1",
    slug: "operador-1",
    titulo: "Operador 1",
    esGrupo: false,
    origen: "computrabajo",
    idsMiembros: ["VAC-1"],
    totalInscritos: 10,
    totalCorreo: 0,
    conteosCompletos: true,
    excluida: false,
    procesada: true,
    errorConteo: null,
    resumen: { ...RESUMEN_KPIS_VACIO, postulados: 10 },
    ...cambios,
  };
}

function montar(vacante: ElementoCatalogoVista, permiteManual: boolean) {
  const alIniciarAnalisis = vi.fn();
  render(TarjetaResumenVacante, {
    props: {
      vacante,
      esVistaDetalleVacante: true,
      permiteManual,
      alSeleccionarVacante: vi.fn(),
      alIniciarAnalisis,
      alDetenerAnalisis: vi.fn(),
    },
  });
  return alIniciarAnalisis;
}

const NOTA_PROGRAMADO =
  /Los análisis de Computrabajo se ejecutan automáticamente de\s+lunes a viernes a las 08:00, 12:00 y 17:00/;

describe("TarjetaResumenVacante", () => {
  it("oculta «Reanalizar todos» en vacantes de Computrabajo sin disparo manual y explica el horario", () => {
    montar(crearVacante(), false);

    expect(screen.queryByRole("button", { name: /Reanalizar todos/i })).toBeNull();
    expect(screen.getByRole("note").textContent).toMatch(NOTA_PROGRAMADO);
  });

  it("trata los grupos (sin origen) como Computrabajo", () => {
    montar(
      crearVacante({
        id: "grupo-operador-conductor",
        esGrupo: true,
        origen: undefined,
        idsMiembros: ["VAC-1", "CORREOHOJASDEVIDA"],
      }),
      false,
    );

    expect(screen.queryByRole("button", { name: /Reanalizar todos/i })).toBeNull();
    expect(screen.getByRole("note")).toBeTruthy();
  });

  it("mantiene el análisis manual 24/7 en la vacante de correo", () => {
    montar(crearVacante({ id: "CORREOHOJASDEVIDA", origen: "correo" }), false);

    expect(screen.queryByRole("note")).toBeNull();
    expect(screen.getByRole("button", { name: /Reanalizar todos/i })).toBeTruthy();
  });

  it("vuelve a ofrecer «Analizar ahora» y «Reanalizar todos» en Computrabajo si el backend permite el disparo manual", async () => {
    const alIniciar = montar(
      crearVacante({
        id: "grupo-operador-conductor",
        esGrupo: true,
        origen: undefined,
        idsMiembros: ["VAC-1", "CORREOHOJASDEVIDA"],
      }),
      true,
    );

    expect(screen.queryByRole("note")).toBeNull();
    const botonAhora = screen.getByRole("button", { name: /Analizar ahora/i });
    expect(botonAhora).toBeTruthy();
    expect(screen.getByRole("button", { name: /Reanalizar todos/i })).toBeTruthy();

    await fireEvent.click(botonAhora);
    expect(alIniciar).toHaveBeenCalledWith(false);
  });

  it("muestra «Analizar ahora» aunque aún no haya postulados analizados cuando permiteManual es true", () => {
    montar(
      crearVacante({
        id: "grupo-operador-conductor",
        esGrupo: true,
        origen: undefined,
        resumen: { ...RESUMEN_KPIS_VACIO, postulados: 0 },
      }),
      true,
    );

    expect(screen.getByRole("button", { name: /Analizar ahora/i })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Reanalizar todos/i })).toBeNull();
  });
});
