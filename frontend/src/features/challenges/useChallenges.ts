import { useEffect, useRef, useState, useSyncExternalStore } from 'react';
import type { Challenge } from './api';
import { ChallengeSelection } from './selection';
export function useChallenges(apply: (challenge: Challenge) => void) {
  const callbacks = useRef({ apply }); callbacks.current = { apply };
  const [selection] = useState(() => new ChallengeSelection(c => callbacks.current.apply(c)));
  const state = useSyncExternalStore(selection.subscribe, selection.getSnapshot);
  useEffect(() => () => selection.cancel(), [selection]);
  return { selection, state };
}
