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
  roomId: string; instanceId: string; accessCode: string; participants: Participant[];
  title?: string; ownerUserId?: string | null; attachments?: RoomAttachment[]; attachmentCapacity?: RoomAttachmentCapacity;
  state?: 'open' | 'closed' | 'expired' | 'interrupted';
};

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
