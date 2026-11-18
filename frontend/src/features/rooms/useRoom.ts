import { useEffect, useState, useSyncExternalStore } from 'react';
import { RoomSession } from './session';
export function useRoom(){
  const [session]=useState(()=>new RoomSession());
  const state=useSyncExternalStore(session.subscribe,session.getSnapshot);
  useEffect(()=>{ session.mount(); return session.destroy; },[session]);
  return {session,state};
}
