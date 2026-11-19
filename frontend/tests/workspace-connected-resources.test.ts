import { expect, test } from 'bun:test';
import { mergeMessages, readMessages, type RoomMessage } from '../src/features/chat/roomMessages';
import { defaultLayout } from '../src/features/workspace-layout/model';
import { layoutPreference, savePreference, type LayoutPreference } from '../src/features/workspace-layout/preferences';

function message(sequence: number, roomId = 'sala'): RoomMessage {
  return { id: String(sequence), sequence, roomId, participantId: 'participante', participantName: 'Ana',
    clientMessageId: 'intencao-' + sequence, text: 'Mensagem ' + sequence, createdAt: '2026-11-18T12:00:00Z' };
}

test('chat ordena pelo cursor e não duplica confirmação e consulta', () => {
  const current = [message(3)];
  const merged = mergeMessages(current, [message(1), message(2), message(3)]);
  expect(merged.map(item => item.sequence)).toEqual([1, 2, 3]);
  expect(current.map(item => item.sequence)).toEqual([3]);
  expect(mergeMessages(merged, [])).toBe(merged);
});

test('consulta descarta mensagens de outra sala e não envia Bearer no histórico do responsável', async () => {
  const original = globalThis.fetch;
  globalThis.fetch = (async (path, options) => {
    expect(path).toBe('/api/rooms/sala/messages?after=1&limit=100&wait=0');
    expect(options?.headers).toBeUndefined();
    return Response.json({ items: [message(2, 'outra')], hasMore: false, nextAfter: 2 });
  }) as typeof fetch;
  try {
    await expect(readMessages('sala', undefined, 1, 0, new AbortController().signal)).rejects.toThrow();
  } finally { globalThis.fetch = original; }
});

test('layout ignora árvore incompleta de resposta e restaura o padrão por DELETE', async () => {
  const original = globalThis.fetch;
  const valid: LayoutPreference = { version: 1, preset: 'focus', tree: defaultLayout(), hiddenPanels: ['chat'], railWidth: 56 };
  let layout: unknown = valid;
  globalThis.fetch = (async (path, options) => {
    expect(path).toBe('/api/me/layouts/free');
    if (options?.method === 'DELETE') {
      expect(options.body).toBeUndefined();
      return new Response(null, { status: 204 });
    }
    return Response.json({ context: 'free', layout });
  }) as typeof fetch;
  const signal = new AbortController().signal;
  try {
    await expect(layoutPreference('free', signal)).resolves.toEqual(valid);
    layout = { ...valid, tree: { kind: 'panel', id: 'editor' } };
    await expect(layoutPreference('free', signal)).rejects.toThrow('restaurar');
    await expect(savePreference('free', null, signal)).resolves.toBeUndefined();
  } finally { globalThis.fetch = original; }
});
