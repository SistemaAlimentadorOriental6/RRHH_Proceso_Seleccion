import { describe, expect, it, vi } from 'vitest';
import { ClienteAnalisisSse } from '../clienteAnalisisSse';

class EventSourceSimulado {
  static instanciados: EventSourceSimulado[] = [];
  readyState = 1;
  onopen: ((ev: Event) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  private listeners = new Map<string, ((ev: Event) => void)[]>();
  cerrado = false;

  constructor(readonly url: string) {
    EventSourceSimulado.instanciados.push(this);
  }

  addEventListener(tipo: string, cb: (ev: Event) => void): void {
    const lista = this.listeners.get(tipo) ?? [];
    lista.push(cb);
    this.listeners.set(tipo, lista);
  }

  emitir(tipo: string, data: unknown, lastEventId = ''): void {
    const evento = new MessageEvent(tipo, {
      data: JSON.stringify(data),
      lastEventId
    });
    for (const cb of this.listeners.get(tipo) ?? []) cb(evento);
  }

  close(): void {
    this.cerrado = true;
    this.readyState = 2;
  }
}

describe('ClienteAnalisisSse', () => {
  it('inicia analisis via POST y abre EventSource contra GET /api/v2/jobs/{id}/eventos (CQS)', async () => {
    EventSourceSimulado.instanciados = [];
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          creado: true,
          job: { id: 'job-99', oferta_id: 'VAC-1', titulo: 'Operador', estado: 'en_curso' }
        }),
        { status: 201, headers: { 'Content-Type': 'application/json' } }
      )
    );
    vi.stubGlobal('fetch', fetchMock);
    vi.stubGlobal('EventSource', { CONNECTING: 0, OPEN: 1, CLOSED: 2 });

    const cliente = new ClienteAnalisisSse((url) => new EventSourceSimulado(url) as unknown as EventSource);

    const inicio = await cliente.iniciarAnalisisVacante('VAC-1', { forzar: true });
    expect(inicio.job.id).toBe('job-99');
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v2/vacantes/VAC-1/analisis',
      expect.objectContaining({ method: 'POST' })
    );

    const eventos: string[] = [];
    const stream = cliente.conectarEventosJob('job-99', 5, {
      alEventoJob: (tipo, _datos, id) => eventos.push(`${tipo}:${id}`)
    });

    const es = EventSourceSimulado.instanciados[0];
    expect(es.url).toBe('/api/v2/jobs/job-99/eventos?desde=5');
    es.emitir('candidato.completo', { postulacion_id: 'p1', indice: 1 }, '12');
    expect(eventos).toEqual(['candidato.completo:12']);

    stream.cerrar();
    expect(es.cerrado).toBe(true);
  });

  it('escucha /api/v2/cambios incluyendo resync_requerido tras desborde de buffer', () => {
    EventSourceSimulado.instanciados = [];
    vi.stubGlobal('EventSource', { CONNECTING: 0, OPEN: 1, CLOSED: 2 });

    const cliente = new ClienteAnalisisSse((url) => new EventSourceSimulado(url) as unknown as EventSource);
    const alResyncRequerido = vi.fn();
    const alJobCambiado = vi.fn();

    const stream = cliente.conectarCambiosGlobales({ alResyncRequerido, alJobCambiado });
    const es = EventSourceSimulado.instanciados[0];
    expect(es.url).toBe('/api/v2/cambios');

    es.emitir('job', { id: 'j1', oferta_id: 'VAC-1', estado: 'en_curso' });
    es.emitir('resync_requerido', { motivo: 'buffer_lleno' });

    expect(alJobCambiado).toHaveBeenCalledWith({ id: 'j1', oferta_id: 'VAC-1', estado: 'en_curso' });
    expect(alResyncRequerido).toHaveBeenCalledTimes(1);

    stream.cerrar();
  });

  it('envia solo_local en el cuerpo del POST de analisis (false por defecto)', async () => {
    const fetchMock = vi.fn().mockImplementation(
      async () =>
        new Response(
          JSON.stringify({
            creado: true,
            job: { id: 'job-1', oferta_id: 'VAC-1', titulo: 'Operador', estado: 'en_curso' }
          }),
          { status: 201, headers: { 'Content-Type': 'application/json' } }
        )
    );
    vi.stubGlobal('fetch', fetchMock);
    const cliente = new ClienteAnalisisSse();
    const cuerpo = (llamada: number) =>
      JSON.parse((fetchMock.mock.calls[llamada][1] as RequestInit).body as string);

    await cliente.iniciarAnalisisVacante('VAC-1', {
      forzar: true,
      solo_ficha: 'https://ct/ficha/1',
      solo_local: true
    });
    expect(cuerpo(0)).toMatchObject({
      forzar: true,
      solo_ficha: 'https://ct/ficha/1',
      solo_local: true
    });

    await cliente.iniciarAnalisisVacante('VAC-1', { forzar: true });
    expect(cuerpo(1).solo_local).toBe(false);

    await cliente.iniciarAnalisisGrupo('grupo-operador-conductor', { solo_local: true });
    expect(fetchMock.mock.calls[2][0]).toBe('/api/v2/grupos/grupo-operador-conductor/analisis');
    expect(cuerpo(2).solo_local).toBe(true);
  });
});
