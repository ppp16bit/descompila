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
export type CaseOutcome = TestCase & { status: CaseStatus; output: string; diagnostics: string[] };

function outcome(item: TestCase, result: ExecutionResult, status: CaseStatus): CaseOutcome {
  const diagnostics = stages.flatMap(([key]) => result[key].map(diagnostic =>
    `Linha ${diagnostic.line}, coluna ${diagnostic.column}: ${diagnostic.message}`));
  if (result.error) diagnostics.push(apiErrorMessage(result.error));
  return { ...item, status, output: result.output, diagnostics };
}

export function testSolution(challengeId: string, source: string, customCases: TestCase[], signal: AbortSignal) {
  return requestEvaluation(challengeId, source, signal, customCases);
}

export function submitSolution(challengeId: string, source: string, signal: AbortSignal) {
  return requestEvaluation(challengeId, source, signal);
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
  const { passedCount, totalCount } = body;
  if (totalCount !== cases.length || body.results.length !== totalCount ||
    !Number.isInteger(passedCount) || passedCount < 0 || passedCount > totalCount) {
    throw new Error('O servidor retornou um total de casos inválido.');
  }

  const outcomes = body.results.map((item: Record<string, unknown>, index: number) => {
    const result = { ...item, events: [] };
    const status = item?.status;
    if (item?.index !== index || typeof status !== 'string' || !Object.hasOwn(caseLabels, status) || !isExecutionResult(result)) {
      throw new Error('O servidor retornou um resultado de avaliação inválido.');
    }
    return outcome(cases[index], result, status as CaseStatus);
  });
  const message = interrupted && typeof body.error?.message === 'string' ? body.error.message : '';
  return { attemptId: submitting ? body.id as string : null, outcomes, passedCount, totalCount, interrupted, message };
}
