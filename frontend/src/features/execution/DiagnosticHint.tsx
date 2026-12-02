import type { DiagnosticHint as Hint } from '../../api';

export function DiagnosticHint({ hint }: { hint: Hint }) {
  return <details className="execution-hint">
    <summary aria-label="Ver como resolver">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Zm13 0a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z"/></svg>
      <span>Como resolver</span>
    </summary>
    <div className="execution-hint-content"><p>{hint.message}</p>{hint.example && <pre><code>{hint.example}</code></pre>}</div>
  </details>;
}
