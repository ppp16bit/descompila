import { describe, expect, test } from 'bun:test';
import * as Y from 'yjs';
import { connectRoom, reconnectRoom, rejectedRoomText, roomProtocols } from '../src/features/rooms/replica';
import type { Membership } from '../src/room-client';

const member: Membership = { roomId:'room',instanceId:'instance',participantId:'participant',resumeToken:'credential',name:'Ana',color:'#0672c8',accessCode:'CODE' };
describe('participação da sala',()=>{
 test('credencial vai no subprotocol e não na URL; provider usa só servidor',()=>{
  const doc=new Y.Doc();
  const provider=connectRoom('ws://127.0.0.1:8080',member,doc);
  try {
   expect(provider.url).toBe('ws://127.0.0.1:8080/api/rooms-sync/room');
   expect(provider.url.includes(member.resumeToken)).toBe(false);
   expect(provider.protocols).toEqual(roomProtocols(member,doc));
   expect(provider.disableBc).toBe(true);
   expect(provider.shouldConnect).toBe(false);
   expect(doc.getText('source').toString()).toBe('');
  } finally {provider.destroy();doc.destroy()}
 });
 for (const code of [4409, 1009]) test(`recusa ${code} preserva texto e bloqueia reenvio da réplica`, () => {
  const doc = new Y.Doc();
  const provider = connectRoom('ws://127.0.0.1:8080', member, doc);
  try {
   const local = '  á a\u0301 😀\ntexto recusado  ';
   doc.getText('source').insert(0, local);
   provider.shouldConnect = true;
   provider.emit('connection-close', [{code} as CloseEvent, provider]);
   expect(provider.shouldConnect).toBe(false);
   expect(rejectedRoomText(provider)).toBe(local);
   expect(reconnectRoom(provider)).toBe(false);
   expect(provider.shouldConnect).toBe(false);
   expect(doc.getText('source').toString()).toBe(local);
   // A new provider has no rejected update history. The original copy stays.
   const fresh = new Y.Doc();
   const replacement = connectRoom('ws://127.0.0.1:8080', member, fresh);
   try {
    expect(fresh.clientID).not.toBe(doc.clientID);
    expect(fresh.getText('source').toString()).toBe('');
    expect(rejectedRoomText(replacement)).toBeUndefined();
    expect(rejectedRoomText(provider)).toBe(local);
   } finally { replacement.destroy(); fresh.destroy(); }
  } finally { provider.destroy(); doc.destroy(); }
 });
});
