import { expect, test } from 'bun:test';
import { inputsDraft, mergeInputs, roomExecutionDetails } from '../src/room-execution-client';
import { moveProgramInput } from '../src/execution';

test('entradas compartilhadas preservam vazio, ordem e conflitos sem sobrescrever rascunho', () => {
  let id = 0; const next = () => ++id;
  const empty = inputsDraft({ revision: 0, inputs: [] }, next);
  expect(empty.items).toEqual([]);
  const one = inputsDraft({ revision: 1, inputs: ['', '  á a\u0301 😀\n '] }, next);
  expect(one.items.map(i => i.value)).toEqual(['', '  á a\u0301 😀\n ']);
  const moved = moveProgramInput(one.items, one.items[1].id, -1);
  const dirty = { ...one, items: moved, dirty: true };
  const conflict = mergeInputs(dirty, { revision: 2, inputs: ['outro participante'] }, next);
  expect(conflict.conflict).toBe(true);
  expect(conflict.items).toEqual(moved);
  expect(conflict.revision).toBe(1);
  const reloaded = inputsDraft({ revision: 2, inputs: ['outro participante'] }, next);
  expect(reloaded.dirty).toBe(false);
  expect(reloaded.conflict).toBe(false);
  expect(mergeInputs(reloaded, { revision: 1, inputs: ['resposta antiga'] }, next)).toBe(reloaded);
  expect(mergeInputs(one, { revision: 2, inputs: [] }, next).items).toEqual([]);
});

function details(id: string) {
  return roomExecutionDetails({
    status: { id, state: 'finished', participantId: 'p', participantName: 'Ana', createdAt: '2026-10-31T00:00:00Z', finishedAt: '2026-10-31T00:00:01Z' },
    snapshot: { source: 'leia valor', sourceHash: 'hash', inputs: [''], inputsRevision: 1 },
    result: { output: 'antes\n', lexicalDiagnostics: [], syntacticDiagnostics: [], semanticDiagnostics: [], runtimeDiagnostics: [],
      events: [{ category: 'future_category', position: {line:1,column:1} }], started: true, succeeded: false, cancelled: false,
      inputsConsumed: 1, inputsRemaining: 0, error: { code:'input_exhausted', message:'Faltaram entradas.' } },
  });
}
test('resultado parcial, snapshot e eventos futuros mantêm o contrato público', () => {
  const value = details('id');
  expect(value.result?.output).toBe('antes\n');
  expect(value.result?.error?.code).toBe('input_exhausted');
  expect(value.snapshot.inputs).toEqual(['']);
  expect(() => roomExecutionDetails({ status: {id:'id'}, result: {message:'erro simples'} })).toThrow();
});
