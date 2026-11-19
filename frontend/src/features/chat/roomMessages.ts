import { roomRequest } from '../../room-client';

export type RoomMessage = {
  id: string; roomId: string; sequence: number; participantId: string; participantName: string;
  clientMessageId: string; text: string; createdAt: string;
};
type MessagePage = { items: RoomMessage[]; nextAfter: number; hasMore: boolean };

function isMessage(value: unknown, roomId: string): value is RoomMessage {
  if (!value || typeof value !== 'object') return false;
  const item = value as RoomMessage;
  return item.roomId === roomId && Number.isSafeInteger(item.sequence) && item.sequence > 0 &&
    typeof item.id === 'string' && typeof item.participantId === 'string' && typeof item.participantName === 'string' &&
    typeof item.clientMessageId === 'string' && typeof item.text === 'string' &&
    typeof item.createdAt === 'string' && Number.isFinite(Date.parse(item.createdAt));
}

export async function readMessages(roomId: string, token: string | undefined, after: number, wait: number, signal: AbortSignal) {
  const page = await roomRequest<MessagePage>(
    `/api/rooms/${encodeURIComponent(roomId)}/messages?after=${after}&limit=100&wait=${wait}`,
    { headers: token ? { Authorization: `Bearer ${token}` } : undefined, signal },
  );
  if (!Array.isArray(page?.items) || typeof page.hasMore !== 'boolean' ||
    (page.hasMore && page.items.length === 0) ||
    !page.items.every((item, index) => isMessage(item, roomId) && item.sequence > (page.items[index - 1]?.sequence ?? after)) ||
    page.nextAfter !== (page.items.at(-1)?.sequence ?? after)) {
    throw new Error('Não foi possível ler as mensagens da sala.');
  }
  return page;
}

export async function sendMessage(
  roomId: string, token: string, draft: { clientMessageId: string; text: string }, signal: AbortSignal,
) {
  const reply = await roomRequest<{ message: unknown }>(`/api/rooms/${encodeURIComponent(roomId)}/messages`, {
    method: 'POST', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
    body: JSON.stringify(draft), signal,
  });
  if (!isMessage(reply?.message, roomId) || reply.message.clientMessageId !== draft.clientMessageId || reply.message.text !== draft.text) {
    throw new Error('Não foi possível confirmar o envio.');
  }
  return reply.message;
}

export function mergeMessages(current: RoomMessage[], incoming: RoomMessage[]) {
  if (!incoming.length) return current;
  const bySequence = new Map(current.map(item => [item.sequence, item]));
  for (const item of incoming) bySequence.set(item.sequence, item);
  return [...bySequence.values()].sort((a, b) => a.sequence - b.sequence);
}
