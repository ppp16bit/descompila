import { expect, test } from 'bun:test';
import { executeProgram } from '../src/lib/api/execute';

test('cliente preserva respostas completas 422, 408 e 500 e envia strings intactas', async () => {
  const original = globalThis.fetch;
  const payload = { source: 'leia valor', inputs: ['', ' \n😀 '] };
  try {
    for (const status of [200, 422, 408, 500]) {
      const body = { output: 'parcial\n', lexicalDiagnostics: [], syntacticDiagnostics: [], semanticDiagnostics: [], runtimeDiagnostics: [], events: [], started: true, succeeded: false, cancelled: status === 408, inputsConsumed: 1, inputsRemaining: 1, error: { code: 'input_exhausted', message: 'Faltam entradas' } };
      globalThis.fetch = (async (url: unknown, options: RequestInit) => { expect(url).toBe('/api/execute'); expect(JSON.parse(options.body as string)).toEqual(payload); return new Response(JSON.stringify(body), { status }); }) as typeof fetch;
      expect(await executeProgram(payload, new AbortController().signal)).toEqual(body);
    }
    globalThis.fetch = (async () => new Response(JSON.stringify({ code: 'request_too_large', message: 'large' }), { status: 413 })) as typeof fetch;
    await expect(executeProgram(payload, new AbortController().signal)).rejects.toThrow('131.072');
    globalThis.fetch = (async () => new Response('bad', { status: 200 })) as typeof fetch;
    await expect(executeProgram(payload, new AbortController().signal)).rejects.toThrow('inválida');
  } finally { globalThis.fetch = original; }
});
