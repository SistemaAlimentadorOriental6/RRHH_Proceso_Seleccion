import { cleanup, fireEvent, render, screen } from "@testing-library/svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import toast from "svelte-french-toast";

const mocks = vi.hoisted(() => ({ pedirJson: vi.fn() }));
vi.mock("../../../candidatos/servicios/clienteRrhh", () => ({ pedirJson: mocks.pedirJson }));

import Tab from "../SolicitudDocumentosTab.svelte";

const envio = (estado: string, extra: object = {}) => ({
  solicitar_documentos: { estado, intentos: 0, enviado_en: null, error: "", modo_prueba: false, ...extra },
});

let actual: ReturnType<typeof envio>;
const llamadas = (fin: string) => mocks.pedirJson.mock.calls.filter(([r]) => String(r).endsWith(fin)).length;
const montar = () => render(Tab, { props: { postulacionId: "p1", nombre: "Ana" } });
const vaciar = () => vi.advanceTimersByTimeAsync(0);

describe("SolicitudDocumentosTab", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    mocks.pedirJson.mockReset();
    actual = envio("sin_cola");
    mocks.pedirJson.mockImplementation((ruta: string) => {
      if (ruta.endsWith("/notificaciones-cola")) return Promise.resolve(actual);
      if (ruta.endsWith("/reintentar")) return Promise.resolve(envio("pendiente"));
      return Promise.resolve({});
    });
    vi.spyOn(toast, "success").mockImplementation(() => "");
    vi.spyOn(toast, "error").mockImplementation(() => "");
  });
  afterEach(() => {
    cleanup();
    vi.useRealTimers();
  });

  it("solo muestra la solicitud de documentos y permite enviarla", async () => {
    montar();
    await vaciar();
    expect(screen.queryByText(/exámenes médicos|firma de contrato|Predilabor/i)).toBeNull();

    await fireEvent.click(screen.getByRole("button", { name: "Solicitar documentos" }));
    await vaciar();

    expect(llamadas("/p1/solicitar-documentos")).toBe(1);
  });

  it("un fallido se reintenta una sola vez y queda en cola", async () => {
    actual = envio("fallido", { intentos: 3, error: "red" });
    montar();
    await vaciar();
    expect(screen.getByText("Falló tras 3 intentos: red")).toBeTruthy();

    const boton = screen.getByRole("button", { name: "Reintentar" });
    await fireEvent.click(boton);
    await fireEvent.click(boton);
    await vaciar();

    expect(llamadas("/notificaciones-cola/solicitar_documentos/reintentar")).toBe(1);
    expect(screen.getByText("En cola")).toBeTruthy();
  });

  it("sondea mientras está pendiente y se detiene al enviarse", async () => {
    actual = envio("pendiente");
    montar();
    await vaciar();
    actual = envio("enviado");
    await vi.advanceTimersByTimeAsync(15_000);
    await vi.advanceTimersByTimeAsync(60_000);

    expect(llamadas("/notificaciones-cola")).toBe(2);
    expect(screen.getByRole("button", { name: "Reenviar" })).toBeTruthy();
  });
});
