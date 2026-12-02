import { expect, test } from 'bun:test';
import { testSolution, submitSolution, testFreeCode } from '../src/features/challenges/evaluation';
import { initialSource } from '../src/features/experience-preview/model';
import { createExecutionPayload } from '../src/execution';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { CaseResultCard } from '../src/features/challenges/ChallengeWorkbench';
import { ResultPreview, TestsPreview } from '../src/features/experience-preview/ResultPreview';

const result = (output: string) => ({
  output, lexicalDiagnostics: [], syntacticDiagnostics: [], semanticDiagnostics: [], runtimeDiagnostics: [],
  events: [], started: true, succeeded: true, cancelled: false, inputsConsumed: 1, inputsRemaining: 0,
});

test('editor vazio envia só o documento, sem incorporar a mensagem visual de boas-vindas', () => {
  expect(createExecutionPayload(initialSource, [])).toEqual({ source: '', inputs: [] });
  expect(createExecutionPayload('escreva "Olá"', [{ id: 1, value: '' }])).toEqual({ source: 'escreva "Olá"', inputs: [''] });
});

const officialCase = { inputs: ['5'], expectedOutput: '10\n' };
const snapshot = { id: 'desafio', title: 'Exibir', difficulty: 'easy', description: 'Escreva.', initialSource: '', status: 'active',
  createdAt: '', updatedAt: '', testCases: [officialCase] };

test('cada caso pode ser executado separadamente com o mesmo código', () => {
  const html = renderToStaticMarkup(createElement(TestsPreview, {
    tests: [{ inputs: ['5'], expectedOutput: '15\n' }, { inputs: ['8'], expectedOutput: '24\n' }],
    onRun: () => {},
  }));
  expect(html).toContain('Executar usa as entradas de cada caso automaticamente');
  expect(html).toContain('Testar caso 1');
  expect(html).toContain('Testar caso 2');
});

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

test('espaço livre envia casos próprios sem desafio e mostra a comparação do servidor', async () => {
  const original = globalThis.fetch;
  const cases = [{ inputs: ['2'], expectedOutput: '4\n' }, { inputs: ['3'], expectedOutput: '7\n' }];
  globalThis.fetch = (async (path, options) => {
    expect(path).toBe('/api/free/evaluate');
    expect(JSON.parse(options!.body as string)).toEqual({ source: 'código', cases });
    return Response.json({ source: 'código', cases, state: 'completed', passedCount: 1, totalCount: 2,
      results: [{ index: 0, status: 'passed', ...result('4\n') },
        { index: 1, status: 'wrong_output', ...result('6\n'),
          firstDifference: { line: 1, kind: 'different', expected: '7', received: '6' } }] });
  }) as typeof fetch;
  try {
    const received = await testFreeCode('código', cases, new AbortController().signal);
    expect(received.attemptId).toBeNull();
    expect([received.passedCount, received.totalCount]).toEqual([1, 2]);
    expect(received.outcomes[1].firstDifference).toEqual({ line: 1, kind: 'different', expected: '7', received: '6' });
    const html = renderToStaticMarkup(createElement(ResultPreview, {
      evaluation: { phase: 'finished', outcomes: received.outcomes, attemptId: null, message: '', submitting: false, total: 2, passed: 1 },
      onTrace: () => {},
    }));
    expect(html).toContain('1 de 2 casos aprovados');
    expect(html).toContain('Primeira diferença · linha 1');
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

test('resultado incorreto mostra a primeira diferença calculada pelo servidor e oferece o passo a passo', async () => {
  const original = globalThis.fetch;
  globalThis.fetch = (async () => Response.json({
    source: 'código', challengeId: 'desafio', state: 'completed', snapshot, customCases: [], passedCount: 0, totalCount: 1,
    results: [{ index: 0, status: 'wrong_output', ...result('11\n'),
      firstDifference: { line: 1, kind: 'different', expected: '10', received: '11' },
      logicHints: [{ code: 'same_decision_outcome', line: 3, message: 'Confira a condição da linha 3.' }] }],
  })) as typeof fetch;
  try {
    const received = await testSolution('desafio', 'código', [], new AbortController().signal);
    const item = received.outcomes[0];
    expect(item.firstDifference).toEqual({ line: 1, kind: 'different', expected: '10', received: '11' });
    expect(item.logicHints).toEqual([{ code: 'same_decision_outcome', line: 3, message: 'Confira a condição da linha 3.' }]);
    const html = renderToStaticMarkup(createElement(CaseResultCard, { item, index: 0, onTrace: () => {} }));
    expect(html).toContain('Entradas usadas');
    expect(html).toContain('Primeira diferença · linha 1');
    expect(html).toContain('Pista para investigar · linha 3');
    expect(html).toContain('Reexecutar este caso no passo a passo');
    const visible = renderToStaticMarkup(createElement(ResultPreview, {
      evaluation: { phase: 'finished', outcomes: [item], attemptId: null, message: '', submitting: false, total: 1, passed: 0 },
      onTrace: () => {},
    }));
    expect(visible).toContain('Primeira diferença · linha 1 da saída');
    expect(visible).toContain('Pista para investigar · linha 3');
    expect(visible).toContain('Reexecutar no passo a passo');
    expect(visible).toContain('Entradas deste caso');
  } finally { globalThis.fetch = original; }
});
