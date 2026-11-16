import { isExecutionResult, responseErrorMessage, type ExecutionResult } from '../../api';
import type { ExecutionPayload } from '../../execution';

export async function executeProgram(payload: ExecutionPayload, signal: AbortSignal): Promise<ExecutionResult> {
  const response = await fetch('/api/execute', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload), signal,
  });
  const body: unknown = await response.json().catch(() => null);
  // Complete results remain useful even with 422, 408 or 500.
  if (isExecutionResult(body)) return body;
  throw new Error(response.ok ? 'A API retornou uma resposta inválida. Tente novamente.' : responseErrorMessage(response.status, body));
}
