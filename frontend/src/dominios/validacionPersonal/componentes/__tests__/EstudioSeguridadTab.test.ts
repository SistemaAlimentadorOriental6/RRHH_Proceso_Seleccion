import { fireEvent, render, screen, waitFor } from "@testing-library/svelte";
import { beforeEach, describe, expect, it, vi } from "vitest";
import toast from "svelte-french-toast";

const mocks = vi.hoisted(() => ({ pedirJson: vi.fn(), sesion: { usuarioActivo: { rol: "sies24" } as { rol: string } | null } }));
vi.mock("../../../candidatos/servicios/clienteRrhh", () => ({ pedirJson: mocks.pedirJson }));
vi.mock("../../../../compartido/estado/guardiaSesion.svelte", () => ({ guardiaSesion: mocks.sesion }));

import { ErrorApi } from "../../../../compartido/servicios/clienteHttp";
import Tab from "../EstudioSeguridadTab.svelte";
import Sst from "../ValidacionSST.svelte";

const vacio = { postulacion_id: "p1", admisible: "", conclusiones: "", actualizado_en: "" };
const hecho = { postulacion_id: "p1", admisible: "si", conclusiones: "ok", actualizado_en: "2026-11-24T15:00:00Z" };
const montar = () => render(Tab, { props: { postulacionId: "p1", nombre: "Ana" } });

async function llegarAConfirmar() {
  await fireEvent.click(await screen.findByRole("button", { name: "Registrar estudio" }));
  await fireEvent.click(screen.getByRole("button", { name: /Sí/ }));
  await fireEvent.click(screen.getByRole("button", { name: "Guardar" }));
}

describe("EstudioSeguridadTab: registro único", () => {
  beforeEach(() => {
    // jsdom no implementa Element.animate (lo usan las transiciones del modal).
    Element.prototype.animate = () => ({ cancel() {}, finish() {}, onfinish: null, finished: Promise.resolve() }) as unknown as Animation;
    window.matchMedia = () => ({ matches: true }) as MediaQueryList;
    mocks.pedirJson.mockReset();
    mocks.sesion.usuarioActivo = { rol: "sies24" };
    vi.spyOn(toast, "error").mockImplementation(() => "");
    vi.spyOn(toast, "success").mockImplementation(() => "");
  });

  it("con resultado es solo lectura incluso para el rol de la pestaña", async () => {
    mocks.pedirJson.mockResolvedValue(hecho);
    montar();
    expect(await screen.findByText(/Este resultado no se puede modificar/)).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("rol correcto sin resultado: pide confirmación y envía una sola vez; luego solo lectura", async () => {
    mocks.pedirJson.mockResolvedValueOnce(vacio);
    montar();
    await llegarAConfirmar();
    expect(screen.getByText(/Una vez guardado no podrá modificarse/)).toBeTruthy();
    expect(mocks.pedirJson).toHaveBeenCalledTimes(1); // aún no hay PUT
    mocks.pedirJson.mockResolvedValueOnce(hecho);
    const boton = screen.getByRole("button", { name: "Confirmar y guardar" });
    await fireEvent.click(boton);
    await fireEvent.click(boton);
    await waitFor(() => expect(screen.getByText(/Este resultado no se puede modificar/)).toBeTruthy());
    expect(mocks.pedirJson).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("button", { name: "Registrar estudio" })).toBeNull();
  });

  it("otro rol sin resultado: pendiente y sin formulario", async () => {
    mocks.sesion.usuarioActivo = { rol: "rrhh" };
    mocks.pedirJson.mockResolvedValue(vacio);
    montar();
    expect(await screen.findByText("Pendiente: lo registra la cuenta de SIES24")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("409 recarga el dato y queda en solo lectura", async () => {
    mocks.pedirJson.mockResolvedValueOnce(vacio);
    montar();
    await llegarAConfirmar();
    mocks.pedirJson.mockRejectedValueOnce(new ErrorApi("Este resultado ya fue registrado y no se puede modificar", 409));
    mocks.pedirJson.mockResolvedValueOnce(hecho);
    await fireEvent.click(screen.getByRole("button", { name: "Confirmar y guardar" }));
    await waitFor(() => expect(screen.getByText(/Este resultado no se puede modificar/)).toBeTruthy());
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("SST: pendiente para otro rol", async () => {
    mocks.sesion.usuarioActivo = { rol: "sies24" };
    mocks.pedirJson.mockResolvedValue({ postulacion_id: "p1", aceptado: "", observaciones: "", actualizado_en: "" });
    render(Sst, { props: { postulacionId: "p1", nombre: "Ana" } });
    expect(await screen.findByText("Pendiente: lo registra la cuenta de SST")).toBeTruthy();
  });
});
