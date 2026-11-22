import { expect, test } from 'bun:test';
import { testSolution, submitSolution } from '../src/features/challenges/evaluation';
import { initialSource } from '../src/features/experience-preview/model';
import { createExecutionPayload } from '../src/execution';

const result = (output: string) => ({
  output, lexicalDiagnostics: [], syntacticDiagnostics: [], semanticDiagnostics: [], runtimeDiagnostics: [],
  events: [], started: true, succeeded: true, cancelled: false, inputsConsumed: 1, inputsRemaining: 0,
});

test('editor vazio envia só o documento, sem incorporar a mensagem visual de boas-vindas', () => {
  expect(createExecutionPayload(initialSource, [])).toEqual({ source: '', inputs: [] });
  expect(createExecutionPayload('exiba "Olá"', [{ id: 1, value: '' }])).toEqual({ source: 'exiba "Olá"', inputs: [''] });
});

const officialCase = { inputs: ['5'], expectedOutput: '10\n' };
const snapshot = { id: 'desafio', title: 'Exibir', description: 'Exiba.', initialSource: '', status: 'active',
  createdAt: '', updatedAt: '', testCases: [officialCase] };

test('testar solicita uma avaliação e usa os casos e as classificações do Go', async () => {
  const original = globalThis.fetch;
  const requests: unknown[] = [];
  const custom = { inputs: ['', ' á 😀 '], expectedOutput: '10\n' };
  globalThis.fetch = (async (path, options) => {
    expect(path).toBe('/api/challenges/desafio/evaluate');
    requests.push(JSON.parse(options!.body as string));
    return Response.json({
      source: 'código', challengeId: 'desafio', state: 'completed', snapshot, customCases: [custom], passedCount: 1, totalCount: 2,
      results: [{ index: 0, status: 'passed', ...result('10\n') }, { index: 1, status: 'limit_exceeded', ...result('10\n') }],
    });
  }) as typeof fetch;
  try {
    const received = await testSolution('desafio', 'código', [custom], new AbortController().signal);
    expect(requests).toEqual([{ source: 'código', customCases: [custom] }]);
    expect(received.attemptId).toBeNull();
    expect([received.passedCount, received.totalCount]).toEqual([1, 2]);
    expect(received.outcomes.map(item => [item.status, item.inputs, item.output])).toEqual([
      ['passed', officialCase.inputs, '10\n'], ['limit_exceeded', custom.inputs, '10\n'],
    ]);
  } finally { globalThis.fetch = original; }
});

test('cancelar um teste descarta uma resposta atrasada', async () => {
  const original = globalThis.fetch;
  let release!: (value: Response) => void;
  globalThis.fetch = (() => new Promise<Response>(resolve => { release = resolve; })) as typeof fetch;
  const controller = new AbortController();
  try {
    const work = testSolution('desafio', 'código', [], controller.signal);
    controller.abort();
    release(Response.json(result('')));
    await expect(work).rejects.toMatchObject({ name: 'AbortError' });
  } finally { globalThis.fetch = original; }
});

test('envio confirma o snapshot oficial e conserva casos parciais no HTTP 408', async () => {
  const original = globalThis.fetch;
  const body = {
    id: 'tentativa', source: 'código', challengeId: 'desafio', state: 'interrupted',
    snapshot, passedCount: 1, totalCount: 1,
    results: [{ index: 0, status: 'passed', ...result('10\n') }],
  };
  globalThis.fetch = (async (path, options) => {
    expect(path).toBe('/api/challenges/desafio/attempts');
    expect(JSON.parse(options!.body as string)).toEqual({ source: 'código' });
    return Response.json(body, { status: 408 });
  }) as typeof fetch;
  try {
    const received = await submitSolution('desafio', 'código', new AbortController().signal);
    expect(received.interrupted).toBe(true);
    expect(received.attemptId).toBe('tentativa');
    expect(received.outcomes[0]).toEqual({ inputs: ['5'], expectedOutput: '10\n', output: '10\n', status: 'passed', diagnostics: [] });
  } finally { globalThis.fetch = original; }
});
