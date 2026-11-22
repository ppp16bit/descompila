import { useEffect, useState } from 'react';
import { ChallengeError, challengePageSize, challengesAPI, type ChallengePage } from './api';

export function useChallengePage() {
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<ChallengePage | null>(null);
  const [error, setError] = useState('');
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    void challengesAPI.list(offset, controller.signal).then(value => {
      if (controller.signal.aborted) return;
      if (offset > 0 && offset >= value.total) {
        setOffset(Math.floor(Math.max(0, value.total - 1) / challengePageSize) * challengePageSize);
        return;
      }
      setPage(value);
    }).catch(failure => {
      if (controller.signal.aborted) return;
      setError(failure instanceof ChallengeError ? failure.message : 'Não foi possível carregar a lista. Tente novamente.');
    });
    return () => controller.abort();
  }, [offset, retry]);

  function change(nextOffset: number) {
    setPage(null);
    setOffset(nextOffset);
  }
  function reload() {
    setError('');
    setRetry(value => value + 1);
  }
  return { offset, page, error, change, reload };
}
