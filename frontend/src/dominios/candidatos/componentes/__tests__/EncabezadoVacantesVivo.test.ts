import { fireEvent, render, screen } from "@testing-library/svelte";
import { describe, expect, it, vi } from "vitest";
import EncabezadoVacantesVivo from "../EncabezadoVacantesVivo.svelte";

describe("EncabezadoVacantesVivo", () => {
  it("muestra KPIs autoritativos desde ResumenKpis, estado de conexión y dispara botón Actualizar", async () => {
    const alActualizarCatalogo = vi.fn();

    render(EncabezadoVacantesVivo, {
      props: {
        titulo: "Operador / Conductor",
        conexion: "en_vivo",
        ultimaSincronizacionEn: Date.now() - 120_000,
        sincronizando: false,
        cargandoCatalogo: false,
        totalVacantes: 3,
        totalesGlobales: {
          vacantes: 3,
          personasTotal: 150,
          computrabajo: 120,
          correo: 30,
          conteoParcial: false,
        },
        kpisAlcance: {
          postulados: 95,
          personas_unicas: 88,
          aptos: 19,
          semilleros: 11,
          pendientes: 4,
          no_aptos: 61,
        },
        idVacanteFiltrada: "grupo-operador-conductor",
        alActualizarCatalogo,
      },
    });

    expect(screen.getByText("En vivo")).toBeTruthy();
    expect(screen.getByText("Operador / Conductor")).toBeTruthy();
    expect(screen.getByText("19")).toBeTruthy();
    expect(screen.getByText("11")).toBeTruthy();
    expect(screen.getByText("95")).toBeTruthy();

    const botonActualizar = screen.getByRole("button", { name: /Actualizar/i });
    await fireEvent.click(botonActualizar);
    expect(alActualizarCatalogo).toHaveBeenCalledTimes(1);
  });

  it("indica conteo parcial global cuando alguna vacante del catálogo aún no tiene inscritos contados", () => {
    render(EncabezadoVacantesVivo, {
      props: {
        titulo: "Vacantes activas y candidatos",
        conexion: "reconectando",
        ultimaSincronizacionEn: null,
        totalVacantes: 4,
        totalesGlobales: {
          vacantes: 4,
          personasTotal: 82,
          computrabajo: 62,
          correo: 20,
          conteoParcial: true,
        },
        idVacanteFiltrada: null,
        alActualizarCatalogo: vi.fn(),
      },
    });

    expect(screen.getByText("Reconectando…")).toBeTruthy();
    expect(screen.getByText("82+")).toBeTruthy();
    // Sin datos del servidor, la sincronización y la próxima ventana siguen visibles.
    expect(screen.getByText("Aún sin sincronizar")).toBeTruthy();
    expect(
      screen.getByText("Lunes a viernes a las 08:00, 12:00 y 17:00"),
    ).toBeTruthy();
  });

  const propsBase = {
    titulo: "Vacantes activas y candidatos",
    conexion: "en_vivo" as const,
    totalVacantes: 2,
    totalesGlobales: {
      vacantes: 2,
      personasTotal: 10,
      computrabajo: 8,
      correo: 2,
      conteoParcial: false,
    },
    idVacanteFiltrada: null,
    alActualizarCatalogo: vi.fn(),
  };

  it("muestra los cortes programados, la última sincronización y la próxima ventana", () => {
    // Jueves 26-nov-2026 11:35 en Bogotá (UTC-5).
    vi.useFakeTimers({ now: Date.parse("2026-11-26T16:35:00Z") });
    try {
      render(EncabezadoVacantesVivo, {
        props: {
          ...propsBase,
          ultimaSincronizacionEn: Date.parse("2026-11-26T13:02:00Z"),
          proximaVentanaEn: Date.parse("2026-11-26T17:00:00Z"),
        },
      });

      expect(screen.getByText("Cortes 08:00 · 12:00 · 17:00")).toBeTruthy();
      expect(screen.queryByText("Computrabajo en vivo")).toBeNull();
      expect(screen.getByText("Hoy 08:02 · hace 3 h")).toBeTruthy();
      expect(screen.getByText("Hoy 12:00 · en 25 min")).toBeTruthy();
      expect(screen.queryByText("Ventana en curso")).toBeNull();
      expect(
        screen.getByRole("button", { name: /Actualizar/i }).getAttribute("title"),
      ).toBe("Actualizar vista desde la base de datos");
    } finally {
      vi.useRealTimers();
    }
  });

  it("avisa cuando se está sincronizando una ventana y cuál está en curso", () => {
    render(EncabezadoVacantesVivo, {
      props: {
        ...propsBase,
        ultimaSincronizacionEn: null,
        sincronizando: true,
        enVentana: true,
        ventanaActual: "12:00",
      },
    });

    expect(screen.getByText("Sincronizando ventana…")).toBeTruthy();
    expect(screen.getByText("Ventana en curso")).toBeTruthy();
    expect(screen.getByText("12:00")).toBeTruthy();
    // «Actualizar» solo lee la BD: sigue disponible mientras el servidor sincroniza.
    expect(
      (screen.getByRole("button", { name: /Actualizar/i }) as HTMLButtonElement)
        .disabled,
    ).toBe(false);
  });
});
