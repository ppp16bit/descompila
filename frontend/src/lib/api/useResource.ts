import { useEffect, useState } from 'react';
import { resourceMessage } from './accountResources';

export function useResource<T>(key: string | null, load: (signal: AbortSignal) => Promise<T>) {
  const [revision, setRevision] = useState(0);
  const [state, setState] = useState<{ key: string; value: T | null; error: string } | null>(null);
  useEffect(() => {
    if (!key) return;
    const request = new AbortController();
    const { signal } = request;
    setState(null);
    void load(signal).then(value => {
      if (!signal.aborted) setState({ key, value, error: '' });
    }).catch(error => {
      if (!signal.aborted) setState({ key, value: null, error: resourceMessage(error) });
    });
    return () => request.abort();
  }, [key, revision]);
  const current = state?.key === key ? state : null;
  return { value: current?.value ?? null, error: current?.error ?? '', loading: !!key && !current, retry: () => setRevision(value => value + 1) };
}
