import { isExecutionEvent, type ExecutionEvent } from './events';

export type DiagnosticHint = { code: string; message: string; example?: string };
export type Diagnostic = { message: string; line: number; column: number; hint?: DiagnosticHint };
export type ApiError = { code: string; message: string; hint?: DiagnosticHint };
export type ExecutionResult = {
  output: string;
  lexicalDiagnostics: Diagnostic[];
  syntacticDiagnostics: Diagnostic[];
  semanticDiagnostics: Diagnostic[];
  runtimeDiagnostics: Diagnostic[];
  events: ExecutionEvent[];
  traceTruncated?: boolean;
  started: boolean;
  succeeded: boolean;
  cancelled: boolean;
  inputsConsumed: number;
  inputsRemaining: number;
  error?: ApiError;
};

export const statusMessages: Record<number, string> = {
  400: 'A solicitação foi rejeitada. Confira o código e as entradas enviados.',
  408: 'A execução foi cancelada ou demorou mais que o prazo permitido.',
  413: 'A solicitação excedeu um limite de tamanho da API.',
  415: 'O servidor não aceitou o formato da solicitação.',
  422: 'A execução foi interrompida antes de terminar.',
  500: 'O servidor não conseguiu concluir a execução.',
};

function object(value: unknown): Record<string, unknown> | null {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
    ? value as Record<string, unknown> : null;
}

function isDiagnostic(value: unknown): value is Diagnostic {
  const item = object(value);
  return Boolean(item && typeof item.message === 'string' &&
    typeof item.line === 'number' && typeof item.column === 'number' &&
    (item.hint === undefined || isHint(item.hint)));
}

function isHint(value: unknown): value is DiagnosticHint {
  const item = object(value);
  return Boolean(item && typeof item.code === 'string' && typeof item.message === 'string' &&
    (item.example === undefined || typeof item.example === 'string'));
}

function isApiError(value: unknown): value is ApiError {
  const item = object(value);
  return Boolean(item && typeof item.code === 'string' && typeof item.message === 'string' &&
    (item.hint === undefined || isHint(item.hint)));
}

export function isExecutionResult(value: unknown): value is ExecutionResult {
  const item = object(value);
  if (!item) return false;
  const diagnosticKeys = [
    'lexicalDiagnostics',
    'syntacticDiagnostics',
    'semanticDiagnostics',
    'runtimeDiagnostics',
  ];
  return typeof item.output === 'string' &&
    typeof item.started === 'boolean' && typeof item.succeeded === 'boolean' &&
    typeof item.cancelled === 'boolean' &&
    Number.isInteger(item.inputsConsumed) && (item.inputsConsumed as number) >= 0 &&
    Number.isInteger(item.inputsRemaining) && (item.inputsRemaining as number) >= 0 &&
    diagnosticKeys.every((key) => Array.isArray(item[key]) && item[key].every(isDiagnostic)) &&
    Array.isArray(item.events) && item.events.every(isExecutionEvent) &&
    (item.traceTruncated === undefined || typeof item.traceTruncated === 'boolean') &&
    (item.error === undefined || isApiError(item.error));
}

const codeMessages: Record<string, string> = {
  input_exhausted: 'Faltou um valor para o comando leia. Informe o próximo valor no campo de entrada e execute novamente.',
  output_limit_exceeded: 'A execução foi interrompida pelo limite de 65.536 bytes de saída.',
  event_limit_exceeded: 'A execução foi interrompida pelo limite de eventos.',
  too_many_inputs: 'Foram enviadas mais de 256 entradas. Remova algumas e execute novamente.',
  input_too_large: 'Uma entrada excedeu o limite de 4.096 bytes.',
  inputs_too_large: 'As entradas excederam o limite total de 65.536 bytes.',
  request_too_large: 'O corpo HTTP excedeu 131.072 bytes. O JSON completo também conta para esse limite.',
  source_too_large: 'O código excedeu o limite de 65.536 bytes.',
};

export function apiErrorMessage(error: ApiError): string {
  return codeMessages[error.code] ?? error.message;
}

export function responseErrorMessage(status: number, body: unknown): string {
  const item = object(body);
  if (item && typeof item.code === 'string' && codeMessages[item.code]) {
    return codeMessages[item.code];
  }
  if (item && typeof item.message === 'string' && item.message.trim()) {
    return item.message;
  }
  return statusMessages[status] ?? `A solicitação falhou (HTTP ${status}).`;
}
