import { expect, test } from 'bun:test';
import { ExecutionSession } from '../src/features/execution/session';
import { positionOffset } from '../src/features/editor/language';
import { hasDiagnostics } from '../src/features/execution/results';
import type { ExecutionResult } from '../src/api';

const result = (output: string): ExecutionResult => ({ output, lexicalDiagnostics: [], syntacticDiagnostics: [], semanticDiagnostics: [], runtimeDiagnostics: [], events: [], started: true, succeeded: true, cancelled: false, inputsConsumed: 1, inputsRemaining: 0 });
function deferred<T>() { let resolve!: (v: T) => void; const promise = new Promise<T>(r => { resolve = r; }); return { promise, resolve }; }

test('snapshot independente, submissão única e consulta cancelada localmente', async () => {
  const task = deferred<ExecutionResult>(); let calls = 0; let signal!: AbortSignal;
  const session = new ExecutionSession(async (payload, abort) => { calls++; signal = abort; payload.inputs.push('transport mutation'); return task.promise; });
  const payload = { source: 'leia valor', inputs: ['', '  á\n😀  '] };
  const pending = session.run(payload);
  payload.inputs[0] = 'edited';
  await session.run(payload);
  expect(calls).toBe(1);
  expect(session.getSnapshot().snapshot?.inputs).toEqual(['', '  á\n😀  ']);
  session.cancel(); expect(signal.aborted).toBe(true);
  task.resolve(result('late')); await pending;
  expect(session.getSnapshot().phase).toBe('local_cancelled');
  expect(session.getSnapshot().result).toBeNull();
});

test('editar invalida requisição e resposta antiga não sobrescreve nova', async () => {
  const old = deferred<ExecutionResult>(); let calls = 0; let signal!: AbortSignal;
  const session = new ExecutionSession(async (_, abort) => { calls++; if (calls === 1) { signal = abort; return old.promise; } return result('new'); });
  const pending = session.run({ source: 'escreva 1', inputs: [] });
  session.invalidate(); expect(signal.aborted).toBe(true);
  await session.run({ source: 'escreva 2', inputs: [] });
  old.resolve(result('old')); await pending;
  expect(session.getSnapshot().result?.output).toBe('new');
  expect(session.getSnapshot().snapshot?.source).toBe('escreva 2');
});

test('cotas locais impedem transporte; erros preservam snapshot', async () => {
  let calls = 0;
  const session = new ExecutionSession(async () => { calls++; throw new TypeError('fetch failed'); });
  await session.run({ source: 'a'.repeat(65537), inputs: [] }); expect(calls).toBe(0);
  await session.run({ source: '', inputs: ['😀'.repeat(1025)] }); expect(calls).toBe(0);
  await session.run({ source: 'escreva 1', inputs: [] });
  expect(session.getSnapshot().phase).toBe('error');
  expect(session.getSnapshot().message).toContain('conectar');
  expect(session.getSnapshot().snapshot?.source).toBe('escreva 1');
});

test('resultado parcial e cancelamento confirmado não viram cancelamento local', async () => {
  const partial = { ...result('antes\n'), succeeded: false, cancelled: true, runtimeDiagnostics: [{ message: 'Cancelado', line: 1, column: 2 }], error: { code: 'cancelled', message: 'Cancelado' } };
  const session = new ExecutionSession(async () => partial);
  await session.run({ source: 'escreva 1', inputs: [] });
  expect(session.getSnapshot().phase).toBe('finished'); expect(session.getSnapshot().result).toEqual(partial);
  expect(hasDiagnostics(partial)).toBe(true);
  expect(positionOffset('escreva "😀"\nescreva valor', 2, 9)).toBe(21);
  expect(positionOffset('😀valor', 1, 2)).toBe(2);
});
