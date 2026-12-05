import { Doc } from 'yjs';
import { WebsocketProvider } from 'y-websocket';
import { yCollab } from 'y-codemirror.next';
import { remotePresence } from '../editor/remote-presence';
import type { Membership } from '../../room-client';

export function roomProtocols(membership: Membership, doc: Doc): string[] {
  return ['caminho-room-v1', `resume.${membership.resumeToken}`, `client.${doc.clientID}`];
}

const rejectedReplicas = new WeakMap<WebsocketProvider, string>();

export function rejectedRoomText(provider: WebsocketProvider): string | undefined {
  return rejectedReplicas.get(provider);
}

// A rejected replica must never resend its updates. Recovery needs a new document.
export function reconnectRoom(provider: WebsocketProvider): boolean {
  if (rejectedReplicas.has(provider)) return false;
  provider.connect();
  return true;
}

export function connectRoom(base: string, membership: Membership, doc: Doc) {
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

export function createRoomReplica(base: string, membership: Membership, connect = connectRoom) {
  const doc = new Doc();
  try {
    const provider = connect(base, membership, doc);
    const text = doc.getText('source');
    return {
      doc, provider,
      editor: {
        source: () => text.toString(),
        extensions: () => [yCollab(text, provider.awareness), remotePresence],
      },
    };
  } catch (error) {
    doc.destroy();
    throw error;
  }
}
