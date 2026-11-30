import { fireEvent, render, screen, waitFor } from "@testing-library/svelte";
import { beforeEach, describe, expect, it, vi } from "vitest";
import toast from "svelte-french-toast";

const mocks = vi.hoisted(() => ({ pedirJson: vi.fn() }));
vi.mock("../../../candidatos/servicios/clienteRrhh", () => ({
  pedirJson: mocks.pedirJson,
  urlCapturaPsicosensometrica: () => "",
}));

import Vista from "../VistaValidacionPersonal.svelte";

type Lote = { pendientes: number; ultimo_envio: string | null; destino_configurado: boolean };

function simular(lote: Lote, post?: () => Promise<unknown>) {
  mocks.pedirJson.mockImplementation((ruta: string, init?: { method?: string }) => {
    if (ruta.includes("sies24-lote")) return init?.method === "POST" ? post!() : Promise.resolve(lote);
    return Promise.resolve([]);
  });
}

const montar = (puedeSeleccionar = true) =>
  render(Vista, { props: { fechaInicial: "2026-11-24", puedeSeleccionar, alAbrirPersona: vi.fn() } });

const botonLote = () => screen.getByRole("button", { name: /Enviar a SIES24 pendientes/ }) as HTMLButtonElement;

describe("Vista validación personal: lote SIES24", () => {
  beforeEach(() => {
    mocks.pedirJson.mockReset();
    vi.spyOn(toast, "success").mockImplementation(() => "");
    vi.spyOn(toast, "error").mockImplementation(() => "");
  });

  it("muestra el contador de pendientes", async () => {
    simular({ pendientes: 3, ultimo_envio: null, destino_configurado: true });
    montar();
    await waitFor(() => expect(screen.getByTestId("pendientes-sies24").textContent).toBe("3"));
    expect(screen.getByText("Envío automático lunes a viernes 5:00 p. m.")).toBeTruthy();
  });

  it("no aparece para cuentas distintas de rrhh", () => {
    simular({ pendientes: 3, ultimo_envio: null, destino_configurado: true });
    montar(false);
    expect(screen.queryByText("Enviar a SIES24 pendientes")).toBeNull();
  });

  it("queda deshabilitado con 0 pendientes y sin destino", async () => {
    simular({ pendientes: 0, ultimo_envio: null, destino_configurado: true });
    const { unmount } = montar();
    await waitFor(() => expect(screen.getByTestId("pendientes-sies24").textContent).toBe("0"));
    expect(botonLote().disabled).toBe(true);
    unmount();

    simular({ pendientes: 2, ultimo_envio: null, destino_configurado: false });
    montar();
    await waitFor(() => expect(screen.getByTestId("pendientes-sies24").textContent).toBe("2"));
    expect(botonLote().disabled).toBe(true);
    expect(botonLote().title).toContain("destino");
  });

  it("confirma, envía y refresca el contador", async () => {
    let pendientes = 2;
    mocks.pedirJson.mockImplementation((ruta: string, init?: { method?: string }) => {
      if (!ruta.includes("sies24-lote")) return Promise.resolve([]);
      if (init?.method === "POST") {
        pendientes = 0;
        return Promise.resolve({ enviadas: 2, destino: "x@y.co" });
      }
      return Promise.resolve({ pendientes, ultimo_envio: null, destino_configurado: true });
    });
    montar();
    await waitFor(() => expect(screen.getByTestId("pendientes-sies24").textContent).toBe("2"));
    await fireEvent.click(botonLote());
    expect(screen.getByText("Se enviarán 2 personas que aún no se han enviado")).toBeTruthy();
    await fireEvent.click(screen.getByRole("button", { name: "Sí, enviar" }));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith("2 personas enviadas"));
    await waitFor(() => expect(screen.getByTestId("pendientes-sies24").textContent).toBe("0"));
    expect(mocks.pedirJson).toHaveBeenCalledWith("/api/validacion-personal/sies24-lote", { method: "POST" });
  });

  it("muestra el error del backend", async () => {
    simular({ pendientes: 1, ultimo_envio: null, destino_configurado: true }, () => Promise.reject(new Error("SMTP caído")));
    montar();
    await waitFor(() => expect(screen.getByTestId("pendientes-sies24").textContent).toBe("1"));
    await fireEvent.click(botonLote());
    await fireEvent.click(screen.getByRole("button", { name: "Sí, enviar" }));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("SMTP caído"));
  });
});
