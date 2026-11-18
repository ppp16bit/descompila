import { expect, test } from 'bun:test';
import { testSolution, submitSolution, type CaseOutcome } from '../src/features/challenges/evaluation';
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

test('testar usa execução real para cada entrada e compara a saída exata', async () => {
  const original = globalThis.fetch;
  const requests: unknown[] = [];
  globalThis.fetch = (async (path, options) => {
    expect(path).toBe('/api/execute');
    requests.push(JSON.parse(options!.body as string));
    return Response.json(result(requests.length === 1 ? '10\n' : '10'));
  }) as typeof fetch;
  try {
    const outcomes: CaseOutcome[] = [];
    await testSolution('código', [{ inputs: [], expectedOutput: '10\n' }, { inputs: ['', ' á 😀 '], expectedOutput: '10\n' }],
      new AbortController().signal, item => outcomes.push(item));
    expect(requests).toEqual([{ source: 'código', inputs: [] }, { source: 'código', inputs: ['', ' á 😀 '] }]);
    expect(outcomes.map(item => [item.status, item.output])).toEqual([['passed', '10\n'], ['wrong_output', '10']]);
  } finally { globalThis.fetch = original; }
});

test('abortar casos impede que uma resposta atrasada publique resultado ou execute outro caso', async () => {
  const original = globalThis.fetch;
  let release!: (value: Response) => void;
  globalThis.fetch = (() => new Promise<Response>(resolve => { release = resolve; })) as typeof fetch;
  const controller = new AbortController();
  let published = 0;
  try {
    const work = testSolution('código', [{ inputs: [], expectedOutput: '' }], controller.signal, () => { published++; });
    controller.abort();
    release(Response.json(result('')));
    await expect(work).rejects.toMatchObject({ name: 'AbortError' });
    expect(published).toBe(0);
  } finally { globalThis.fetch = original; }
});

test('envio confirma o snapshot oficial e conserva casos parciais no HTTP 408', async () => {
  const original = globalThis.fetch;
  const body = {
    id: 'tentativa', source: 'código', challengeId: 'desafio', state: 'interrupted',
    snapshot: { id: 'desafio', title: 'Exibir', description: 'Exiba.', initialSource: '', status: 'active',
      createdAt: '', updatedAt: '', testCases: [{ inputs: ['5'], expectedOutput: '10\n' }] },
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
