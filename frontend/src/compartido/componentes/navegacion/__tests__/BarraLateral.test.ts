import { render, screen } from "@testing-library/svelte";
import { describe, expect, it, vi } from "vitest";
import { almacenVacantes } from "../../../../dominios/candidatos/estado/almacenVacantes.svelte";
import BarraLateral from "../BarraLateral.svelte";

describe("BarraLateral", () => {
  it("muestra los contadores de almacenContadoresNavegacion y no ejecuta llamadas de precarga propias", () => {
    const espiaAsegurar = vi.spyOn(almacenVacantes, "asegurarCargado");

    render(BarraLateral, {
      props: {
        rutaActiva: "/dashboard/candidatos/validacion-logs",
        nombreUsuario: "Ana María Gómez",
        rolUsuario: "Analista Selección",
        alSeleccionarRuta: vi.fn(),
        alCerrarSesion: vi.fn(),
        contadores: {
          conteos: {
            "validacion-logs": 14,
            semillero: 7,
            pendientes: 3,
            descartados: 29,
          },
          cargando: false,
        },
      },
    });

    expect(espiaAsegurar).not.toHaveBeenCalled();

    const itemReclutamiento = document.querySelector('[data-nav="validacion-logs"]');
    const itemSemillero = document.querySelector('[data-nav="semillero"]');
    const itemPendientes = document.querySelector('[data-nav="pendientes"]');
    const itemDescartados = document.querySelector('[data-nav="descartados"]');

    expect(itemReclutamiento?.textContent).toContain("14");
    expect(itemSemillero?.textContent).toContain("7");
    expect(itemPendientes?.textContent).toContain("3");
    expect(itemDescartados?.textContent).toContain("29");
    expect(screen.getByText("Ana María Gómez")).toBeTruthy();
  });
});
