import { useEffect, useRef, useState } from 'react';
import { resourceMessage } from '../../lib/api/accountResources';
import { layoutPreference, savePreference, type LayoutContext, type LayoutPreference } from './preferences';

export function useLayoutPreference(
  userId: string | undefined, context: LayoutContext, value: LayoutPreference, apply: (saved: LayoutPreference | null) => void,
) {
  const scope = userId ? userId + ':' + context : null;
  const latest = useRef({ scope, value, apply });
  latest.current = { scope, value, apply };
  const write = useRef<{ request: AbortController; operation: Promise<void> } | null>(null);
  const [loadingScope, setLoadingScope] = useState<string | null>(null);
  const [writing, setWriting] = useState(false);
  const [feedback, setFeedback] = useState({ scope, message: '', error: false });

  useEffect(() => () => write.current?.request.abort(), []);
  useEffect(() => {
    if (!scope) return;
    const controller = new AbortController();
    const { signal } = controller;
    const baseline = JSON.stringify(latest.current.value);
    setLoadingScope(scope);
    async function restore() {
      try {
        await write.current?.operation;
        signal.throwIfAborted();
        const saved = await layoutPreference(context, signal);
        signal.throwIfAborted();
        if (latest.current.scope === scope && JSON.stringify(latest.current.value) === baseline) latest.current.apply(saved);
      } catch (error) {
        if (!signal.aborted && latest.current.scope === scope) setFeedback({ scope, message: resourceMessage(error), error: true });
      } finally {
        if (!signal.aborted) setLoadingScope(null);
      }
    }
    void restore();
    return () => controller.abort();
  }, [scope, context]);

  function save(reset = false) {
    if (!scope || write.current || loadingScope === scope) return;
    const request = new AbortController();
    const saved = reset ? null : value;
    setWriting(true);
    setFeedback({ scope, message: '', error: false });
    const operation = savePreference(context, saved, request.signal).then(() => {
      if (!request.signal.aborted && latest.current.scope === scope) {
        if (reset) latest.current.apply(null);
        setFeedback({ scope, message: reset ? 'Layout padrão restaurado.' : 'Layout salvo.', error: false });
      }
    }).catch(error => {
      if (!request.signal.aborted && latest.current.scope === scope) setFeedback({ scope, message: resourceMessage(error), error: true });
    }).finally(() => {
      if (write.current?.request === request) {
        write.current = null;
        if (!request.signal.aborted) setWriting(false);
      }
    });
    write.current = { request, operation };
  }
  return scope ? { save, busy: loadingScope === scope || writing, feedback: feedback.scope === scope ? feedback : null } : undefined;
}
