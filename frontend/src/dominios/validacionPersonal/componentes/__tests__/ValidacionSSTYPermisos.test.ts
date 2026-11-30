import { fireEvent, render, screen, waitFor } from "@testing-library/svelte";
import { beforeEach, describe, expect, it, vi } from "vitest";
import toast from "svelte-french-toast";

const simulados = vi.hoisted(() => ({
  pedirJson: vi.fn(),
  sesion: { usuarioActivo: { rol: "sst" } as { rol: string } | null },
}));

vi.mock("../../../candidatos/servicios/clienteRrhh", () => ({
  pedirJson: simulados.pedirJson,
}));
vi.mock("../../../../compartido/estado/guardiaSesion.svelte", () => ({
  guardiaSesion: simulados.sesion,
}));

import { ErrorApi } from "../../../../compartido/servicios/clienteHttp";
import EstudioSeguridadTab from "../EstudioSeguridadTab.svelte";
import ValidacionSST from "../ValidacionSST.svelte";

const sstVacio = { postulacion_id: "p-sst-1", aceptado: "", observaciones: "", actualizado_en: "" };
const sstAceptado = { postulacion_id: "p-sst-1", aceptado: "si", observaciones: "Apto laboral", actualizado_en: "2026-11-25T15:00:00Z" };
const sstNoAceptado = { postulacion_id: "p-sst-1", aceptado: "no", observaciones: "Restricción médica", actualizado_en: "2026-11-25T15:30:00Z" };

const adjuntar = (archivo: File) =>
  fireEvent.change(screen.getByLabelText(/PDF de soporte \(obligatorio/), { target: { files: [archivo] } });

describe("ValidacionSST y EstudioSeguridadTab: permisos por rol y escritura única", () => {
  beforeEach(() => {
    Element.prototype.animate = () =>
      ({ cancel() {}, finish() {}, onfinish: null, finished: Promise.resolve() }) as unknown as Animation;
    window.matchMedia = () => ({ matches: true }) as MediaQueryList;
    simulados.pedirJson.mockReset();
    simulados.sesion.usuarioActivo = { rol: "sst" };
    vi.spyOn(toast, "error").mockImplementation(() => "");
    vi.spyOn(toast, "success").mockImplementation(() => "");
  });

  it("rol sst sin resultado previo: valida elección, reinicia confirmación al cambiar opción, envía PUT único y bloquea edición", async () => {
    simulados.pedirJson.mockResolvedValueOnce(sstVacio);
    render(ValidacionSST, { props: { postulacionId: "p-sst-1", nombre: "Carlos Gómez" } });

    await fireEvent.click(await screen.findByRole("button", { name: "Registrar validación" }));

    // Sin elegir Sí o No no avanza a confirmación ni llama PUT.
    await fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
    expect(screen.getByText("Indica si SST acepta a la persona.")).toBeTruthy();
    expect(simulados.pedirJson).toHaveBeenCalledTimes(1);

    // Con la respuesta elegida, el PDF sigue siendo obligatorio.
    await fireEvent.click(screen.getByRole("button", { name: /Sí/ }));
    // Sin PDF no se puede guardar; uno de otro tipo o de más de 30 MB se rechaza.
    await fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
    expect(screen.getByText("Adjunta el PDF de soporte: es obligatorio.")).toBeTruthy();
    await adjuntar(new File(["x"], "foto.png", { type: "image/png" }));
    expect(screen.getByText("El archivo debe ser un PDF.")).toBeTruthy();
    const enorme = new File(["%PDF-"], "enorme.pdf", { type: "application/pdf" });
    Object.defineProperty(enorme, "size", { value: 30 * 1024 * 1024 + 1 });
    await adjuntar(enorme);
    expect(screen.getByText("El PDF supera los 30 MB.")).toBeTruthy();
    expect(simulados.pedirJson).toHaveBeenCalledTimes(1);

    const soporte = new File(["%PDF-1.4"], "soporte.pdf", { type: "application/pdf" });
    await adjuntar(soporte);
    expect(screen.getByText("soporte.pdf")).toBeTruthy();
    // Elige Sí y pulsa Guardar -> entra en estado de confirmación explícita.
    await fireEvent.click(screen.getByRole("button", { name: /Sí/ }));
    await fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
    expect(screen.getByText(/Una vez guardado no podrá modificarse/)).toBeTruthy();

    // Si cambia de opinión a No antes de confirmar, obliga a volver a confirmar antes de enviar.
    await fireEvent.click(screen.getByRole("button", { name: /No/ }));
    expect(screen.queryByText(/Una vez guardado no podrá modificarse/)).toBeNull();
    await fireEvent.input(screen.getByPlaceholderText("Escribe las observaciones de SST"), {
      target: { value: "  Restricción médica  " },
    });
    await fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
    expect(screen.getByText(/Una vez guardado no podrá modificarse/)).toBeTruthy();

    simulados.pedirJson.mockResolvedValueOnce({ ...sstNoAceptado, pdf_cargado: true });
    const botonConfirmar = screen.getByRole("button", { name: "Confirmar y guardar" });
    await fireEvent.click(botonConfirmar);
    await fireEvent.click(botonConfirmar);

    await waitFor(() => expect(screen.getByText("SST no aceptado")).toBeTruthy());
    expect(screen.getByText(/Este resultado no se puede modificar/)).toBeTruthy();
    expect(screen.getByText("Restricción médica")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Registrar validación" })).toBeNull();

    expect(simulados.pedirJson).toHaveBeenCalledTimes(2);
    const [rutaEnvio, opciones] = simulados.pedirJson.mock.calls[1];
    expect(rutaEnvio).toBe("/api/postulaciones/p-sst-1/validacion-sst");
    expect(opciones.method).toBe("PUT");
    const cuerpo = opciones.body as FormData;
    expect(cuerpo.get("aceptado")).toBe("no");
    expect(cuerpo.get("observaciones")).toBe("Restricción médica");
    expect((cuerpo.get("archivo") as File).name).toBe("soporte.pdf");
    const urlPdf = "/api/postulaciones/p-sst-1/validacion-sst/pdf";
    expect(screen.getByTitle("PDF de soporte de la validación SST").getAttribute("src")).toBe(urlPdf);
    expect(screen.getByRole("link", { name: "Abrir en otra pestaña" }).getAttribute("href")).toBe(urlPdf);
  });

  it("rol sst con resultado ya registrado: vista estrictamente de solo lectura", async () => {
    simulados.pedirJson.mockResolvedValueOnce(sstAceptado);
    render(ValidacionSST, { props: { postulacionId: "p-sst-1", nombre: "Carlos Gómez" } });

    expect(await screen.findByText("SST aceptado")).toBeTruthy();
    expect(screen.getByText(/Este resultado no se puede modificar/)).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
    // Registrada sin PDF (anterior a exigirlo): se avisa y no hay visor.
    expect(screen.getByText(/no tiene soporte cargado/)).toBeTruthy();
    expect(screen.queryByTitle("PDF de soporte de la validación SST")).toBeNull();
  });

  it("rol sst ante respuesta 409 en PUT: recarga el estado registrado y elimina el botón de edición", async () => {
    simulados.pedirJson.mockResolvedValueOnce(sstVacio);
    render(ValidacionSST, { props: { postulacionId: "p-sst-1", nombre: "Carlos Gómez" } });

    await fireEvent.click(await screen.findByRole("button", { name: "Registrar validación" }));
    await fireEvent.click(screen.getByRole("button", { name: /Sí/ }));
    await adjuntar(new File(["%PDF-1.4"], "soporte.pdf", { type: "application/pdf" }));
    await fireEvent.click(screen.getByRole("button", { name: "Guardar" }));

    simulados.pedirJson.mockRejectedValueOnce(
      new ErrorApi("Este resultado ya fue registrado y no se puede modificar", 409)
    );
    simulados.pedirJson.mockResolvedValueOnce(sstAceptado);

    await fireEvent.click(screen.getByRole("button", { name: "Confirmar y guardar" }));

    await waitFor(() => expect(screen.getByText("SST aceptado")).toBeTruthy());
    expect(screen.getByText(/Este resultado no se puede modificar/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Registrar validación" })).toBeNull();
    expect(toast.error).toHaveBeenCalledWith("Este resultado ya fue registrado y no se puede modificar");
  });

  it("ningún rol distinto de sst ve el botón de registrar validación SST", async () => {
    for (const rol of ["rrhh", "sies24", "pesv", "fisioterapeuta", "candidato", null]) {
      simulados.sesion.usuarioActivo = rol ? { rol } : null;
      simulados.pedirJson.mockResolvedValueOnce(sstVacio);
      const { unmount } = render(ValidacionSST, { props: { postulacionId: "p-sst-1", nombre: "Carlos" } });

      expect(await screen.findByText("Pendiente: lo registra la cuenta de SST")).toBeTruthy();
      expect(screen.queryByRole("button", { name: "Registrar validación" })).toBeNull();
      unmount();
    }
  });

  it("ningún rol distinto de sies24 ve el botón de registrar estudio de seguridad", async () => {
    for (const rol of ["rrhh", "sst", "pesv", "fisioterapeuta", "candidato", null]) {
      simulados.sesion.usuarioActivo = rol ? { rol } : null;
      simulados.pedirJson.mockResolvedValueOnce({
        postulacion_id: "p-est-1",
        admisible: "",
        conclusiones: "",
        actualizado_en: "",
      });
      const { unmount } = render(EstudioSeguridadTab, { props: { postulacionId: "p-est-1", nombre: "Carlos" } });

      expect(await screen.findByText("Pendiente: lo registra la cuenta de SIES24")).toBeTruthy();
      expect(screen.queryByRole("button", { name: "Registrar estudio" })).toBeNull();
      unmount();
    }
  });
});
