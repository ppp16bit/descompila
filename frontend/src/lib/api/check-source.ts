import type { Diagnostic } from '../../api';

const stages = ['lexicalDiagnostics', 'syntacticDiagnostics', 'semanticDiagnostics'] as const;
const retryableStatuses = new Set([429, 502, 503, 504]);
const retryDelayMs = 1000;

export type DiagnosticHint = { code: string; message: string; example?: string };
export type SourceDiagnostic = Diagnostic & { hint?: DiagnosticHint };

type CheckResult = { messages: SourceDiagnostic[] } | { retryAfterMs: number } | null;

export async function checkSource(body: string, signal: AbortSignal): Promise<CheckResult> {
  if (signal.aborted) return null;
  const attempt = new AbortController();
  const abort = () => attempt.abort();
  signal.addEventListener('abort', abort, { once: true });
  const timeout = setTimeout(abort, 5000);
  try {
    const response = await fetch('/api/check', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body, signal: attempt.signal, cache: 'no-store',
    });
    if (retryableStatuses.has(response.status)) {
      const header = response.headers.get('Retry-After') ?? '';
      const delay = /^\d+$/.test(header) ? Number(header) * 1000 : Date.parse(header) - Date.now();
      return delay > 30_000 ? null : { retryAfterMs: Math.max(retryDelayMs, delay || 0) };
    }
    if (!response.ok) return null;

    const result: Partial<Record<typeof stages[number], unknown>> | null = await response.json();
    if (!result || typeof result !== 'object') return null;
    const messages: SourceDiagnostic[] = [];
    for (const key of stages) {
      const issues = result[key];
      if (!Array.isArray(issues)) return null;
      for (const issue of issues) {
        if (typeof issue?.message === 'string' && Number.isInteger(issue.line) && issue.line > 0 &&
            Number.isInteger(issue.column) && issue.column > 0) {
          const diagnostic: SourceDiagnostic = { message: issue.message, line: issue.line, column: issue.column };
          const hint = issue.hint;
          if (typeof hint?.code === 'string' && typeof hint.message === 'string' && hint.message.trim()) {
            diagnostic.hint = { code: hint.code, message: hint.message };
            if (typeof hint.example === 'string') diagnostic.hint.example = hint.example;
          }
          messages.push(diagnostic);
        }
      }
    }
    return { messages };
  } catch (error) {
    if (signal.aborted || error instanceof SyntaxError) return null;
    return { retryAfterMs: retryDelayMs };
  } finally {
    clearTimeout(timeout);
    signal.removeEventListener('abort', abort);
  }
}
