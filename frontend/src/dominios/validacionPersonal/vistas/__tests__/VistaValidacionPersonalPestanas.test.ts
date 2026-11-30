import { cleanup, fireEvent, render, screen } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ pedirJson: vi.fn() }));
vi.mock("../../../candidatos/servicios/clienteRrhh", () => ({
  pedirJson: mocks.pedirJson,
  urlCapturaPsicosensometrica: () => "",
}));

import Vista from "../VistaValidacionPersonal.svelte";

const persona = (id: string, nombre: string, lista: boolean) => ({
  postulacion_id: id,
  nombre,
  cedula: id,
  hora: "08:00",
  fecha: "2026-11-24",
  vacante_titulo: "Operador",
  etapas: {},
  psico: null,
  mi_parte_lista: lista,
});

const montar = () => render(Vista, { props: { fechaInicial: "2026-11-24", alAbrirPersona: vi.fn() } });

describe("Vista validación personal: pestañas", () => {
  beforeEach(() => {
    sessionStorage.clear();
    mocks.pedirJson.mockReset();
    mocks.pedirJson.mockResolvedValue([persona("1", "Ana Pendiente", false), persona("2", "Beto Validado", true)]);
  });
  afterEach(cleanup);

  it("abre en Pendientes, cambia a Validadas y lo recuerda", async () => {
    const { unmount } = montar();
    expect(await screen.findByText("Ana Pendiente")).toBeTruthy();
    expect(screen.queryByText("Beto Validado")).toBeNull();
    const validadas = screen.getByRole("button", { name: /Validadas\s*1/ });

    await fireEvent.click(validadas);

    expect(screen.getByText("Beto Validado")).toBeTruthy();
    expect(screen.queryByText("Ana Pendiente")).toBeNull();

    unmount();
    montar();
    expect(await screen.findByText("Beto Validado")).toBeTruthy();
  });

  it("avisa cuando no queda nada pendiente", async () => {
    mocks.pedirJson.mockResolvedValue([persona("2", "Beto Validado", true)]);
    montar();
    expect(await screen.findByText("Nada pendiente")).toBeTruthy();
  });
});
