import { useCallback, useEffect, useState, useSyncExternalStore } from 'react';

const reducedMotionQuery = '(prefers-reduced-motion: reduce)';
const stepDuration = 800;

function subscribeToReducedMotion(change: () => void) {
  const preference = window.matchMedia(reducedMotionQuery);
  preference.addEventListener('change', change);
  return () => preference.removeEventListener('change', change);
}

function prefersReducedMotion() {
  return window.matchMedia(reducedMotionQuery).matches;
}

export function useStepPlayback(count: number, visible: boolean) {
  const [step, setStep] = useState(0);
  const [playing, setPlaying] = useState(false);
  const reduced = useSyncExternalStore(subscribeToReducedMotion, prefersReducedMotion, () => false);
  const last = count - 1;

  useEffect(() => {
    if (!playing) return;
    if (!visible || reduced || document.hidden) {
      setPlaying(false);
      return;
    }
    function pauseIfHidden() {
      if (document.hidden) setPlaying(false);
    }
    document.addEventListener('visibilitychange', pauseIfHidden);
    const timer = window.setTimeout(() => {
      setStep(step + 1);
      if (step + 1 === last) setPlaying(false);
    }, stepDuration);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener('visibilitychange', pauseIfHidden);
    };
  }, [visible, reduced, playing, step, last]);

  const pause = useCallback(() => setPlaying(false), []);
  const seek = useCallback((next: number) => {
    pause();
    setStep(next);
  }, [pause]);

  function togglePlay() {
    if (step < last) setPlaying(!playing);
  }

  const playLabel = playing ? 'Pausar' : step > 0 && step < last ? 'Retomar' : 'Reproduzir';
  return { step, last, reduced, playLabel, seek, pause, togglePlay };
}
