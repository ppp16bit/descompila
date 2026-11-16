import { useEffect, useState, useSyncExternalStore } from 'react';
import { ExecutionSession } from './session';

export function useExecution() {
  const [session] = useState(() => new ExecutionSession());
  const state = useSyncExternalStore(session.subscribe, session.getSnapshot);
  useEffect(() => () => session.invalidate(), [session]);
  return { state, session };
}
