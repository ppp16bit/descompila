import { expect, test } from 'bun:test';
import { challengesAPI, ChallengeError, isChallenge, type Challenge } from '../src/features/challenges/api';
import { groupedChallenges } from '../src/features/challenges/difficulty';
import { ChallengeSelection } from '../src/features/challenges/selection';
import { ExecutionSession } from '../src/features/execution/session';
import type { ExecutionResult } from '../src/api';
const challenge = (id: string): Challenge => ({ id, title: id, difficulty: 'easy', status: 'active', description: '<script>não executar</script>\nTexto', initialSource: 'se verdadeiro:\n    escreva "á"', testCases: [{ inputs: ['', '  á\n😀  '], expectedOutput: 'á\n' }], createdAt: '2026-01-01T00:00:00Z', updatedAt: '2026-01-01T00:00:00Z' });
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>(r => { resolve = r; }); return { promise, resolve }; }
test('seleção consulta o enunciado sem alterar código vazio ou editado', async () => {
  let source = ''; const applied: string[] = [];
  const selection = new ChallengeSelection(c => applied.push(c.id), async id => { if (id === 'missing') throw new ChallengeError('Inexistente'); return challenge(id); });
  await selection.select('A'); expect(source).toBe('');
  source = 'escreva "rascunho"'; await selection.select('B');
  expect(source).toBe('escreva "rascunho"'); expect(selection.getSnapshot().selected?.initialSource).toBe(challenge('B').initialSource);
  await selection.select('missing'); expect(selection.getSnapshot().selected?.id).toBe('B'); expect(applied).toEqual(['A', 'B']);
});
test('resposta antiga e consulta cancelada não substituem seleção mais recente', async () => {
  const old = deferred<Challenge>(); const applied: string[] = []; let signal!: AbortSignal;
  const selection = new ChallengeSelection(c => applied.push(c.id), async (id, abort) => { if (id === 'old') { signal = abort; return old.promise; } return challenge(id); });
  const pending = selection.select('old'); await selection.select('new'); expect(signal.aborted).toBe(true);
  old.resolve(challenge('old')); await pending; expect(applied).toEqual(['new']);
  const waiting = deferred<Challenge>(); const cancelled = new ChallengeSelection(c => applied.push(c.id), async () => waiting.promise);
  const p = cancelled.select('closed'); cancelled.cancel(); waiting.resolve(challenge('closed')); await p;
  expect(applied).toEqual(['new']);
});
test('abrir enunciado invalida execução antiga sem precisar substituir código', async () => {
  const pending = deferred<Challenge>(); const executionResult = deferred<ExecutionResult>();
  const execution = new ExecutionSession(async () => executionResult.promise);
  const running = execution.run({ source: 'antigo', inputs: [] });
  const selection = new ChallengeSelection(execution.invalidate, async () => pending.promise);
  const opening = selection.select('novo'); pending.resolve(challenge('novo')); await opening;
  expect(selection.getSnapshot().selected?.id).toBe('novo');
  executionResult.resolve({ output: 'antigo', lexicalDiagnostics: [], syntacticDiagnostics: [], semanticDiagnostics: [], runtimeDiagnostics: [], events: [], started: true, succeeded: true, cancelled: false, inputsConsumed: 0, inputsRemaining: 0 });
  await running; expect(execution.getSnapshot().result).toBeNull();
});
test('cliente lista só ativos com paginação, preserva exemplos e não vaza erros internos', async () => {
  const original = globalThis.fetch;
  try {
    globalThis.fetch = (async (url: unknown, init: RequestInit) => {
      expect(url).toBe('/api/challenges?status=active&limit=20&offset=20'); expect(init.signal).toBeInstanceOf(AbortSignal);
      return Response.json({ items: [{ ...challenge('A'), testCaseCount: 1 }], limit: 20, offset: 20, total: 21 });
    }) as typeof fetch;
    expect((await challengesAPI.list(20, new AbortController().signal)).items[0].title).toBe('A');
    globalThis.fetch = (async (url: unknown) => { expect(url).toBe('/api/challenges/a%2Fb'); return new Response(JSON.stringify(challenge('a/b'))); }) as typeof fetch;
    const value = await challengesAPI.get('a/b', new AbortController().signal);
    expect(value.testCases[0].inputs).toEqual(['', '  á\n😀  ']); expect(value.testCases[0].expectedOutput).toBe('á\n');
    expect(isChallenge({ ...value, testCases: [{ inputs: [null], expectedOutput: '' }] })).toBe(false);
    expect(isChallenge({ ...value, difficulty: 'unknown' })).toBe(false);
    globalThis.fetch = (async () => new Response('SQL /private/db', { status: 500 })) as typeof fetch;
    await expect(challengesAPI.list(0, new AbortController().signal)).rejects.toThrow('Tente novamente');
    globalThis.fetch = (async () => new Response('', { status: 404 })) as typeof fetch;
    await expect(challengesAPI.get('missing', new AbortController().signal)).rejects.toThrow('não existe');
    globalThis.fetch = (async () => new Response('bad')) as typeof fetch;
    await expect(challengesAPI.get('bad', new AbortController().signal)).rejects.toThrow('inválida');
  } finally { globalThis.fetch = original; }
});

test('lista agrupa dificuldades sem perder posição ou ordem de cada desafio', () => {
  const items = [
    { ...challenge('primeiro'), difficulty: 'easy' as const, testCaseCount: 1 },
    { ...challenge('segundo'), difficulty: 'medium' as const, testCaseCount: 1 },
    { ...challenge('terceiro'), difficulty: 'medium' as const, testCaseCount: 1 },
    { ...challenge('quarto'), difficulty: 'hard' as const, testCaseCount: 1 },
  ];
  const groups = groupedChallenges({ items, limit: 20, offset: 20, total: 24 });
  expect(groups.map(group => [group.label, group.items.map(item => [item.id, item.position])])).toEqual([
    ['Fácil', [['primeiro', 21]]],
    ['Médio', [['segundo', 22], ['terceiro', 23]]],
    ['Difícil', [['quarto', 24]]],
  ]);
});

test('falhas HTTP 400 e 404 preservam o enunciado anterior e permitem outra seleção', async () => {
  const original = globalThis.fetch, applied: string[] = [];
  try {
    globalThis.fetch = (async () => new Response(JSON.stringify(challenge('anterior')))) as typeof fetch;
    const selection = new ChallengeSelection(value => applied.push(value.id));
    await selection.select('anterior');
    const previous = selection.getSnapshot().selected;
    for (const status of [400, 404]) {
      globalThis.fetch = (async () => new Response(JSON.stringify({ error: { code: 'internal_detail', message: 'SQL /private/caminho.db' } }), { status })) as typeof fetch;
      const request = selection.select(`falha-${status}`);
      expect(selection.getSnapshot().loading).toBe(true);
      expect(selection.getSnapshot().selected).toBe(previous);
      await request;
      expect(selection.getSnapshot().loading).toBe(false);
      expect(selection.getSnapshot().selected).toBe(previous);
      expect(selection.getSnapshot().error).toContain(status === 404 ? 'não existe' : 'Tente novamente');
      expect(selection.getSnapshot().error).not.toMatch(/SQL|private|caminho\.db/);
      expect(applied).toEqual(['anterior']);
    }
    globalThis.fetch = (async () => new Response(JSON.stringify(challenge('novo')))) as typeof fetch;
    await selection.select('novo');
    expect(selection.getSnapshot().selected?.id).toBe('novo');
    expect(selection.getSnapshot().error).toBe('');
    expect(applied).toEqual(['anterior', 'novo']);
  } finally { globalThis.fetch = original; }
});

test('consulta preserva ordem dos casos e distingue nenhuma entrada de texto vazio', async () => {
  const original = globalThis.fetch;
  const cases = [
    { inputs: [], expectedOutput: 'Olá, mundo\n' },
    { inputs: [''], expectedOutput: '' },
    { inputs: ['  ', 'á\n😀', 'segunda\nlinha'], expectedOutput: '  saída á 😀\n\n' },
  ];
  try {
    globalThis.fetch = (async () => new Response(JSON.stringify({ ...challenge('entradas'), testCases: cases }))) as typeof fetch;
    const value = await challengesAPI.get('entradas', new AbortController().signal);
    expect(value.testCases).toEqual(cases);
    expect(value.testCases[0].inputs).toHaveLength(0);
    expect(value.testCases[1].inputs).toEqual(['']);
    expect(value.initialSource).toBe(challenge('entradas').initialSource);
  } finally { globalThis.fetch = original; }
});

test('fechar catálogo cancela consulta pendente sem perder o desafio já carregado', async () => {
  const original = globalThis.fetch, applied: string[] = [];
  try {
    globalThis.fetch = (async () => new Response(JSON.stringify(challenge('salvo')))) as typeof fetch;
    const selection = new ChallengeSelection(value => applied.push(value.id));
    await selection.select('salvo');
    const previous = selection.getSnapshot().selected, response = deferred<Response>();
    let signal!: AbortSignal;
    globalThis.fetch = (async (_url: unknown, init: RequestInit) => { signal = init.signal as AbortSignal; return response.promise; }) as typeof fetch;
    const request = selection.select('pendente');
    expect(selection.getSnapshot().loading).toBe(true);
    selection.cancel();
    expect(signal.aborted).toBe(true);
    expect(selection.getSnapshot()).toEqual({ selected: previous, loading: false, error: '' });
    response.resolve(new Response(JSON.stringify(challenge('pendente'))));
    await request;
    expect(selection.getSnapshot().selected).toBe(previous);
    expect(applied).toEqual(['salvo']);
  } finally { globalThis.fetch = original; }
});

test('catálogo mantém a ordem recebida e solicita uma única página', async () => {
  const original = globalThis.fetch;
  const calls: unknown[] = [];
  const items = ['Extra', 'Soma até N', 'Olá, mundo', ...Array.from({ length: 17 }, (_, i) => String(i))]
    .map(title => ({ ...challenge(title), testCaseCount: 1 }));
  try {
    globalThis.fetch = (async url => {
      calls.push(url);
      return Response.json({ items, limit: 20, offset: 0, total: 21 });
    }) as typeof fetch;
    const page = await challengesAPI.list(0, new AbortController().signal);
    expect(page.items).toEqual(items);
    expect(page.total).toBe(21);
    expect(calls).toEqual(['/api/challenges?status=active&limit=20&offset=0']);
  } finally { globalThis.fetch = original; }
});
