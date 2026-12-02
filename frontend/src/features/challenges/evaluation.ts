import { apiErrorMessage, isExecutionResult, type ExecutionResult } from '../../api';
import { stages } from '../execution/results';
import { isChallenge, isTestCase, type TestCase } from './api';

export const caseLabels = {
  passed: 'passou',
  wrong_output: 'falhou',
  execution_error: 'erro de execução',
  limit_exceeded: 'limite atingido',
  cancelled: 'cancelado',
  not_run: 'não executado',
};
type CaseStatus = keyof typeof caseLabels;
export type OutputDifference = {
  line: number; kind: 'different' | 'missing' | 'extra' | 'line_break'; expected: string; received: string;
};
export type LogicHint = { code: 'same_decision_outcome'; line: number; message: string };
export const differenceLabels: Record<OutputDifference['kind'], string> = {
  different: 'O conteúdo desta linha ficou diferente.',
  missing: 'Faltou uma linha na saída.',
  extra: 'A saída tem uma linha a mais.',
  line_break: 'Confira a quebra de linha após este resultado.',
};
export type CaseOutcome = TestCase & { status: CaseStatus; output: string; diagnostics: string[]; firstDifference?: OutputDifference; logicHints?: LogicHint[] };

function isLogicHint(value: unknown): value is LogicHint {
  if (!value || typeof value !== 'object') return false;
  const hint = value as Record<string, unknown>;
  return hint.code === 'same_decision_outcome' && Number.isInteger(hint.line) && (hint.line as number) > 0 &&
    typeof hint.message === 'string' && hint.message.length > 0;
}

function isOutputDifference(value: unknown): value is OutputDifference {
  if (!value || typeof value !== 'object') return false;
  const item = value as Record<string, unknown>;
  return Number.isInteger(item.line) && (item.line as number) > 0 &&
    typeof item.kind === 'string' && ['different', 'missing', 'extra', 'line_break'].includes(item.kind) &&
    typeof item.expected === 'string' && typeof item.received === 'string';
}

function outcome(item: TestCase, result: ExecutionResult, status: CaseStatus, firstDifference?: OutputDifference, logicHints?: LogicHint[]): CaseOutcome {
  const diagnostics = stages.flatMap(([key]) => result[key].map(diagnostic =>
    `Linha ${diagnostic.line}, coluna ${diagnostic.column}: ${diagnostic.message}`));
  if (result.error) diagnostics.push(apiErrorMessage(result.error));
  return { ...item, status, output: result.output, diagnostics,
    ...(firstDifference ? { firstDifference } : {}), ...(logicHints?.length ? { logicHints } : {}) };
}

export function testSolution(challengeId: string, source: string, customCases: TestCase[], signal: AbortSignal) {
  return requestEvaluation(challengeId, source, signal, customCases);
}

export function submitSolution(challengeId: string, source: string, signal: AbortSignal) {
  return requestEvaluation(challengeId, source, signal);
}

export async function testFreeCode(source: string, cases: TestCase[], signal: AbortSignal) {
  const response = await fetch('/api/free/evaluate', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ source, cases }), signal,
  });
  const body = await response.json().catch(() => null);
  signal.throwIfAborted();
  const interrupted = response.status === 408 ||
    (response.status === 503 && body?.error?.code === 'execution_unavailable');
  if (!interrupted && response.status !== 200) {
    if (typeof body?.message === 'string') throw new Error(body.message);
    throw new Error('Não foi possível testar o código.');
  }
  if (!body || body.source !== source || !Array.isArray(body.cases) || !body.cases.every(isTestCase) ||
    JSON.stringify(body.cases) !== JSON.stringify(cases) || !Array.isArray(body.results) ||
    body.state !== (interrupted ? 'interrupted' : 'completed')) {
    throw new Error('O servidor retornou uma avaliação inválida.');
  }
  return parseEvaluation(body, cases, interrupted, false);
}

async function requestEvaluation(challengeId: string, source: string, signal: AbortSignal, customCases?: TestCase[]) {
  const submitting = customCases === undefined;
  const route = submitting ? 'attempts' : 'evaluate';
  const payload = customCases?.length ? { source, customCases } : { source };
  const response = await fetch(`/api/challenges/${encodeURIComponent(challengeId)}/${route}`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload), signal,
  });
  const body = await response.json().catch(() => null);
  signal.throwIfAborted();
  if (response.status === 401) throw new Error('Entre na sua conta para enviar a solução deste desafio.');
  if (response.status === 404) throw new Error('Este desafio não está mais disponível.');
  if (response.status === 409) throw new Error('Este desafio foi arquivado.');
  const interrupted = response.status === 408 ||
    (response.status === 503 && body?.error?.code === 'execution_unavailable');
  if (!interrupted && response.status !== (submitting ? 201 : 200)) {
    if (typeof body?.message === 'string') throw new Error(body.message);
    throw new Error(submitting ? 'Não foi possível confirmar o envio da solução.' : 'Não foi possível testar a solução.');
  }

  if (!body || (submitting && (typeof body.id !== 'string' || !body.id)) ||
    body.challengeId !== challengeId || body.source !== source || !isChallenge(body.snapshot) ||
    body.snapshot.id !== challengeId || !Array.isArray(body.results) ||
    (!submitting && (!Array.isArray(body.customCases) || !body.customCases.every(isTestCase))) ||
    body.state !== (interrupted ? 'interrupted' : 'completed')) {
    throw new Error('O servidor retornou uma avaliação inválida.');
  }
  const cases = submitting ? body.snapshot.testCases : [...body.snapshot.testCases, ...body.customCases];
  return parseEvaluation(body, cases, interrupted, submitting);
}

type RawEvaluation = {
  passedCount: unknown; totalCount: unknown; results: unknown[];
  error?: { message?: unknown }; id?: unknown;
};

function parseEvaluation(body: RawEvaluation, cases: TestCase[], interrupted: boolean, submitting: boolean) {
  const { passedCount, totalCount } = body;
  if (typeof passedCount !== 'number' || !Number.isInteger(passedCount) ||
    typeof totalCount !== 'number' || !Number.isSafeInteger(totalCount) ||
    (submitting ? totalCount < cases.length : totalCount !== cases.length) || body.results.length !== cases.length ||
    passedCount < 0 || passedCount > totalCount) {
    throw new Error('O servidor retornou um total de casos inválido.');
  }

  const outcomes = body.results.map((value, index: number) => {
    if (!value || typeof value !== 'object' || Array.isArray(value))
      throw new Error('O servidor retornou um resultado de avaliação inválido.');
    const item = value as Record<string, unknown>;
    const result = { ...item, events: [] };
    const status = item?.status;
    if (item?.index !== index || typeof status !== 'string' || !Object.hasOwn(caseLabels, status) || !isExecutionResult(result) ||
      (item.firstDifference !== undefined && !isOutputDifference(item.firstDifference)) ||
      (item.logicHints !== undefined && (!Array.isArray(item.logicHints) || item.logicHints.length > 2 || !item.logicHints.every(isLogicHint)))) {
      throw new Error('O servidor retornou um resultado de avaliação inválido.');
    }
    return outcome(cases[index], result, status as CaseStatus, item.firstDifference as OutputDifference | undefined,
      item.logicHints as LogicHint[] | undefined);
  });
  const message = interrupted && typeof body.error?.message === 'string' ? body.error.message : '';
  return { attemptId: submitting ? body.id as string : null, outcomes, passedCount, totalCount, interrupted, message };
}
