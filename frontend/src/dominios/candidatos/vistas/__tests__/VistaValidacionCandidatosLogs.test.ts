import { render, screen } from "@testing-library/svelte";
import { describe, expect, it, vi } from "vitest";
import type { RepositorioCandidatos } from "../../contratos/RepositorioCandidatos";
import { candidatoDesdeApi } from "../../dominio/evaluacionEtapas";
import { ServicioFlujoEnVivo } from "../../estado/servicioFlujoEnVivo.svelte";
import VistaValidacionCandidatosLogs from "../VistaValidacionCandidatosLogs.svelte";

function crearRepositorioMock(
  implementaciones: Partial<RepositorioCandidatos> = {},
): RepositorioCandidatos {
  return {
    listarPorGrupo: vi.fn(),
    listarPorVacante: vi.fn(),
    obtenerPorIdentificador: vi.fn(),
    obtenerEstadoSolicitud: vi.fn().mockResolvedValue({
      existe: true,
      completada: false,
      vencida: false,
      correo: "candidato1@correo.com",
      telefono: "3110001122",
      envio_correo: "enviada",
      envio_whatsapp: "enviada",
    }),
    obtenerCitacion: vi.fn().mockResolvedValue({
      postulacionId: "post-1",
      estado: "confirmada",
      fecha: "2026-11-20",
      hora: "08:00",
      fechaTexto: "viernes 20 de noviembre",
      horaTexto: "8:00 a. m.",
      lugar: "Sede Principal",
      motivo: "Pruebas iniciales",
    }),
    citarPostulacion: vi.fn(),
    obtenerConversacion: vi.fn().mockResolvedValue([]),
    obtenerContactoPrueba: vi.fn(),
    solicitarDatosPrueba: vi.fn(),
    consultarSolicitudPublica: vi.fn(),
    enviarSolicitudPublica: vi.fn(),
    ...implementaciones,
  };
}

describe("VistaValidacionCandidatosLogs", () => {
  it("renderiza nodos reales sin datos mockup y limpia inmediatamente el estado residual al cambiar de candidato", async () => {
    let resolverCitacionDos!: () => void;
    const esperaCitacionDos = new Promise<void>((resolve) => {
      resolverCitacionDos = resolve;
    });

    const repo = crearRepositorioMock({
      obtenerCitacion: vi.fn().mockImplementation(async (postulacionId: string) => {
        if (postulacionId === "post-1") {
          return {
            postulacionId: "post-1",
            estado: "confirmada",
            fecha: "2026-11-20",
            hora: "08:00",
            fechaTexto: "viernes 20 de noviembre",
            horaTexto: "8:00 a. m.",
            lugar: "Sede Principal",
            motivo: "Pruebas",
          };
        }
        await esperaCitacionDos;
        return {
          postulacionId: "post-2",
          estado: "invitada",
          fecha: "2026-11-22",
          hora: "10:00",
          fechaTexto: "domingo 22 de noviembre",
          horaTexto: "10:00 a. m.",
          lugar: "Sede Principal",
          motivo: "Pruebas",
        };
      }),
    });

    const servicioFlujo = new ServicioFlujoEnVivo(repo);

    const candidatoUno = candidatoDesdeApi({
      postulacion_id: "post-1",
      oferta_id: "VAC-1",
      oferta_titulo: "Conductor Padrón",
      indice: 1,
      nombre: "Andrés Felipe Mora",
      cedula: "80111222",
      url_detalle: "https://ct/andres",
      es_apto: true,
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
      evaluacion_ia: {
        score_total: 85,
        score_experiencia: 25,
        score_conduccion_normativo: 25,
        score_estabilidad: 18,
        score_afinidad: 17,
        dictamen: "Apto",
      },
    });

    const candidatoDos = candidatoDesdeApi({
      postulacion_id: "post-2",
      oferta_id: "VAC-1",
      oferta_titulo: "Conductor Padrón",
      indice: 2,
      nombre: "Camilo Ernesto Ruiz",
      cedula: "79333444",
      url_detalle: "https://ct/camilo",
      es_apto: true,
      evaluacion_idoneidad: {
        es_apto: true,
        genero: "Hombre",
        cumple_genero: true,
        cumple_eps: true,
        detalle_eps: "Sanitas",
        cumple_runt: true,
        detalle_runt: "C2",
        cumple_simit: true,
        detalle_simit: "Paz y salvo",
        motivos_descarte: null,
      },
    });

    const { rerender } = render(VistaValidacionCandidatosLogs, {
      props: {
        vacanteTitulo: "Conductor Padrón",
        vacanteSlug: "VAC-1",
        candidato: candidatoUno,
        candidatosVacante: [candidatoUno, candidatoDos],
        servicioFlujo,
      },
    });

    // Verifica datos reales del candidato 1 y su citación una vez cargada.
    await vi.waitFor(() => {
      expect(screen.getByText("viernes 20 de noviembre · 8:00 a. m.")).toBeTruthy();
    });
    expect(screen.getAllByText("Confirmó asistencia").length).toBeGreaterThan(0);
    expect(screen.getByText("Andrés Felipe Mora")).toBeTruthy();
    expect(screen.getAllByText("80111222").length).toBeGreaterThan(0);

    // Cambia al candidato 2 cuya citación aún está en vuelo: no debe quedar la tarjeta residual del candidato 1.
    await rerender({
      vacanteTitulo: "Conductor Padrón",
      vacanteSlug: "VAC-1",
      candidato: candidatoDos,
      candidatosVacante: [candidatoUno, candidatoDos],
      servicioFlujo,
    });

    expect(screen.getByText("Camilo Ernesto Ruiz")).toBeTruthy();
    expect(screen.queryByText("viernes 20 de noviembre · 8:00 a. m.")).toBeNull();

    resolverCitacionDos();
    await vi.waitFor(() => {
      expect(screen.getByText("domingo 22 de noviembre · 10:00 a. m.")).toBeTruthy();
    });
  });
});
