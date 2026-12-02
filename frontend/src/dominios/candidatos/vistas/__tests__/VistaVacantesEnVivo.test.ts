import { fireEvent, render, screen } from "@testing-library/svelte";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ID_GRUPO_OPERADOR_CONDUCTOR } from "../../dominio/calculoKpis";
import { almacenCandidatosVacante } from "../../estado/almacenCandidatosVacante.svelte";
import { almacenEjecucionAnalisis } from "../../estado/almacenEjecucionAnalisis.svelte";
import { almacenVacantes } from "../../estado/almacenVacantes.svelte";
import VistaVacantesEnVivo from "../VistaVacantesEnVivo.svelte";

// Evita montar el canvas WebGL/SVG animado de kirby en jsdom durante pruebas de la vista.
vi.mock("../../componentes/AvatarAnalisis.svelte", async () => {
  const Esqueleto = (await import("../../../../compartido/componentes/Esqueleto.svelte")).default;
  return { default: Esqueleto };
});

describe("VistaVacantesEnVivo", () => {
  beforeEach(() => {
    almacenEjecucionAnalisis.reiniciar();
    almacenCandidatosVacante.reiniciar();
    almacenVacantes.reiniciar();
  });

  it("muestra skeletons mientras el catálogo está cargando sin flash de estado vacío", () => {
    almacenVacantes.estadoCarga = "cargando";

    render(VistaVacantesEnVivo, {
      props: {
        idVacanteFiltrada: null,
        alSeleccionarVacante: vi.fn(),
        alVerTodasLasVacantes: vi.fn(),
        alAbrirFlujoCandidato: vi.fn(),
        alAbrirResultadosCandidato: vi.fn(),
      },
    });

    expect(
      screen.getByLabelText("Leyendo las vacantes guardadas"),
    ).toBeTruthy();
    expect(screen.queryByText("No hay vacantes activas.")).toBeNull();
  });

  it("«Actualizar» y «Reintentar» solo releen el catálogo desde la BD: nunca fuerzan la sincronización con Computrabajo", async () => {
    almacenVacantes.estadoCarga = "error";
    almacenVacantes.error = "MySQL no disponible";
    const espiaRecargar = vi.spyOn(almacenVacantes, "recargar").mockResolvedValue();

    render(VistaVacantesEnVivo, {
      props: {
        idVacanteFiltrada: null,
        alSeleccionarVacante: vi.fn(),
        alVerTodasLasVacantes: vi.fn(),
        alAbrirFlujoCandidato: vi.fn(),
        alAbrirResultadosCandidato: vi.fn(),
      },
    });

    await fireEvent.click(screen.getByRole("button", { name: /Actualizar/i }));
    await fireEvent.click(screen.getByRole("button", { name: /Reintentar/i }));

    expect(espiaRecargar.mock.calls).toEqual([[false], [false]]);
    espiaRecargar.mockRestore();
  });

  it("renderiza el grupo grupo-operador-conductor con KPI de semilleros y muestra banner de errorCarga incluso con candidatos parciales", async () => {
    await almacenVacantes.aplicarActualizacionCatalogo({
      vacantes: [
        {
          id: "VAC-OP-1",
          id_clave: "VAC-OP-1",
          slug: "operador-padron",
          titulo: "Operador Padrón",
          origen: "computrabajo",
          url_candidatos: "https://ct/op1",
          activa_portal: true,
          excluida: false,
          procesada: true,
          total_inscritos_portal: 30,
          estado_conteo: "ok",
          error_conteo: null,
          ultima_sincronizacion_en: "2026-11-17T10:00:00Z",
          resumen: {
            postulados: 30,
            aptos: 8,
            semilleros: 5,
            pendientes: 2,
            no_aptos: 15,
          },
        },
        {
          id: "CORREOHOJASDEVIDA",
          id_clave: "CORREOHOJASDEVIDA",
          slug: "correo-hojas-de-vida",
          titulo: "Hojas de vida por correo",
          origen: "correo",
          url_candidatos: "correo:buzon",
          activa_portal: true,
          excluida: false,
          procesada: true,
          total_inscritos_portal: null,
          estado_conteo: "pendiente",
          error_conteo: null,
          ultima_sincronizacion_en: null,
          resumen: {
            postulados: 12,
            aptos: 3,
            semilleros: 4,
            pendientes: 1,
            no_aptos: 4,
          },
        },
      ],
      grupos: [
        {
          slug: ID_GRUPO_OPERADOR_CONDUCTOR,
          titulo: "Operador / Conductor",
          ids_miembros: ["VAC-OP-1", "CORREOHOJASDEVIDA"],
          total_vacantes: 2,
          total_inscritos_portal: 30,
          conteos_completos: false,
          resumen: {
            postulados: 42,
            personas_unicas: 40,
            aptos: 11,
            semilleros: 9,
            pendientes: 3,
            no_aptos: 19,
          },
        },
      ],
      sincronizacion: { en_curso: false, ultima_en: null, error: null },
    });

    // Simula un candidato ya recibido por SSE y un fallo al consultar la página guardada.
    almacenCandidatosVacante.alcanceId = ID_GRUPO_OPERADOR_CONDUCTOR;
    almacenCandidatosVacante.aplicarParcheEnVivo("candidato.completo", {
      postulacion_id: "post-parcial-1",
      oferta_id: "VAC-OP-1",
      oferta_titulo: "Operador Padrón",
      indice: 1,
      nombre: "Jorge Iván Ríos",
      cedula: "98765432",
      url_detalle: "https://ct/cand/1",
      es_apto: true,
      clasificacion: "reclutado_p1",
      evaluacion_idoneidad: {
        es_apto: true,
        genero: "Hombre",
        cumple_genero: true,
        cumple_eps: true,
        detalle_eps: "SURA",
        cumple_runt: true,
        detalle_runt: "C2",
        cumple_simit: true,
        detalle_simit: "Paz y salvo",
        motivos_descarte: null,
      },
    });
    almacenCandidatosVacante.estadoCarga = "error";
    almacenCandidatosVacante.errorCarga =
      "Tiempo de espera agotado al consultar la página del grupo";

    const espiaRecarga = vi
      .spyOn(almacenCandidatosVacante, "cargarLista")
      .mockResolvedValue();

    render(VistaVacantesEnVivo, {
      props: {
        idVacanteFiltrada: ID_GRUPO_OPERADOR_CONDUCTOR,
        alSeleccionarVacante: vi.fn(),
        alVerTodasLasVacantes: vi.fn(),
        alAbrirFlujoCandidato: vi.fn(),
        alAbrirResultadosCandidato: vi.fn(),
      },
    });

    // Muestra KPI de semilleros (9) y conteo parcial del grupo.
    expect(screen.getAllByText("9").length).toBeGreaterThan(0);
    expect(screen.getByText("Conteo parcial")).toBeTruthy();

    // El banner de errorCarga es visible aunque haya un candidato parcial en pantalla.
    expect(
      screen.getByText(
        "Tiempo de espera agotado al consultar la página del grupo",
      ),
    ).toBeTruthy();
    expect(screen.getByText("JORGE IVÁN RÍOS")).toBeTruthy();

    const botonReintentar = screen.getByRole("button", { name: /Reintentar/i });
    await fireEvent.click(botonReintentar);
    expect(espiaRecarga).toHaveBeenCalledWith(
      ID_GRUPO_OPERADOR_CONDUCTOR,
      expect.objectContaining({ orden: "ultimo_analisis" }),
    );
  });
});
