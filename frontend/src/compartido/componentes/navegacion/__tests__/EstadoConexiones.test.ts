import { cleanup, fireEvent, render, screen } from "@testing-library/svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import EstadoConexiones from "../EstadoConexiones.svelte";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("EstadoConexiones", () => {
  it("muestra cada plataforma con su estado y detalle al abrir Status", async () => {
    const datos = [
      { id: "correo", nombre: "Correo", estado: "activo", detalle: "ok" },
      { id: "computrabajo", nombre: "Computrabajo", estado: "desactivado", detalle: "solo correo" },
    ];
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify(datos), { status: 200 })));
    // jsdom no trae matchMedia; con "sin movimiento" el morph no anima.
    vi.stubGlobal("matchMedia", () => ({ matches: true }));

    render(EstadoConexiones);
    const boton = await screen.findByRole("button", { name: "Status" });
    expect(screen.queryByText("Apagado")).toBeNull();

    await fireEvent.click(boton);

    expect(screen.getByText("Apagado")).toBeTruthy();
    expect(screen.getByText("Activo")).toBeTruthy();
    expect(screen.getByText("solo correo")).toBeTruthy();
  });

  it("no muestra nada si el servidor no responde", async () => {
    const pedir = vi.fn(async () => {
      throw new TypeError("sin red");
    });
    vi.stubGlobal("fetch", pedir);

    render(EstadoConexiones);

    await vi.waitFor(() => expect(pedir).toHaveBeenCalled());
    expect(screen.queryByRole("button")).toBeNull();
  });
});
