import * as Y from 'yjs';
import { WebsocketProvider } from 'y-websocket';
import type { AttachmentKind } from './features/attachments/model';

export type Membership = {
  roomId: string; instanceId: string; participantId: string; resumeToken: string;
  name: string; color: string; accessCode: string;
};
export type Participant = {
  participantId: string; name: string; color: string; connected: boolean;
  connectionId?: string; isCreator?: boolean; inVoice?: boolean;
};
export type RoomAttachment = { id: string; kind: AttachmentKind; name: string; url?: string; canRemove: boolean };
export type RoomAttachmentCapacity = { remainingAttachments: number; remainingBytes: number; maxFileBytes: number };
export type RoomState = {
  roomId: string; instanceId: string; accessCode: string; source: string; participants: Participant[];
  title?: string; ownerUserId?: string | null; attachments?: RoomAttachment[]; attachmentCapacity?: RoomAttachmentCapacity;
  state?: 'open' | 'closed' | 'expired' | 'interrupted';
};

export function roomProtocols(membership: Membership, doc: Y.Doc): string[] {
  return ['caminho-room-v1', `resume.${membership.resumeToken}`, `client.${doc.clientID}`];
}
const rejectedReplicas = new WeakMap<WebsocketProvider, string>();
export function rejectedRoomText(provider: WebsocketProvider): string | undefined {
  return rejectedReplicas.get(provider);
}
// A rejected replica must never resend its updates. Recovery needs a NEW Doc.
export function reconnectRoom(provider: WebsocketProvider): boolean {
  if (rejectedReplicas.has(provider)) return false;
  provider.connect();
  return true;
}
export function connectRoom(base: string, membership: Membership, doc: Y.Doc) {
  const provider = new WebsocketProvider(`${base}/api/rooms-sync`, membership.roomId, doc, {
    connect: false, disableBc: true, protocols: roomProtocols(membership, doc),
  });
  provider.on('connection-close', event => {
    if (event?.code === 4409 || event?.code === 1009) {
      if (!rejectedReplicas.has(provider)) rejectedReplicas.set(provider, doc.getText('source').toString());
      provider.disconnect();
    } else if (event?.code === 4001) provider.disconnect();
  });
  return provider;
}
async function roomResponse(path: string, options: RequestInit): Promise<Response> {
  const response = await fetch(path, options);
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    if (response.status === 404 && body?.code === 'room_not_found') throw new RoomError('Sala inexistente ou expirada. Entre em uma nova sala.', 404, body?.code);
    if (response.status === 401 && path === '/api/rooms' && body?.code === 'invalid_session') {
      throw new RoomError('Entre na sua conta para criar uma sala.', 401, body.code);
    }
    if (response.status === 401) throw new RoomError('Participação expirada ou encerrada. Entre novamente com o código.', 401);
    throw new RoomError(body?.message ?? `Solicitação falhou: HTTP ${response.status}`, response.status, body?.code);
  }
  return response;
}

export async function roomRequest<T>(path: string, options: RequestInit = {}): Promise<T> {
  const response = await roomResponse(path, options);
  return response.status === 204 ? undefined as T : response.json();
}

export function roomMemberFetch(membership: Membership, suffix: string, options: RequestInit = {}) {
  const headers = new Headers(options.headers);
  headers.set('Authorization', `Bearer ${membership.resumeToken}`);
  return roomResponse('/api/rooms/' + encodeURIComponent(membership.roomId) + suffix, { ...options, headers });
}
export class RoomError extends Error { constructor(message: string, public status: number, public code?: string) { super(message); } }
