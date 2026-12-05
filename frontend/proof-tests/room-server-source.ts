import { Doc } from 'yjs';
import { connectRoom } from '../src/features/rooms/replica';
import type { Membership } from '../src/room-client';

// A fresh replica asks Go for a full sync. It contributes no text updates.
export async function readRoomSource(base: string, membership: Membership): Promise<string> {
  const doc = new Doc();
  const provider = connectRoom(base.replace(/^http/, 'ws'), membership, doc);
  let timeout: ReturnType<typeof setTimeout> | undefined;
  try {
    await new Promise<void>((resolve, reject) => {
      timeout = setTimeout(() => reject(new Error('Server snapshot did not synchronize')), 4000);
      provider.on('sync', (synced: boolean) => { if (synced) resolve(); });
      provider.connect();
    });
    return doc.getText('source').toString();
  } finally {
    clearTimeout(timeout);
    provider.destroy();
    doc.destroy();
  }
}
