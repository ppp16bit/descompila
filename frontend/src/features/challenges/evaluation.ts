import { apiErrorMessage, isExecutionResult, type ExecutionResult } from '../../api';
import { validateExecutionPayload } from '../../execution';
import { executeProgram } from '../../lib/api/execute';
import { stages } from '../execution/results';
import { isChallenge, type TestCase } from './api';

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

export async function testSolution(source: string, tests: TestCase[], signal: AbortSignal, publish: (item: CaseOutcome) => void) {
  for (const item of tests) {
    signal.throwIfAborted();
    const payload = { source, inputs: [...item.inputs] };
    const issue = validateExecutionPayload(payload);
    if (issue) {
      publish({ ...item, status: 'limit_exceeded', output: '', diagnostics: ['Reduza as entradas deste caso.'] });
      continue;
    }
    const result = await executeProgram(payload, signal);
    signal.throwIfAborted();
    const status = result.cancelled ? 'cancelled' : !result.succeeded ? 'execution_error'
      : result.output === item.expectedOutput ? 'passed' : 'wrong_output';
    publish(outcome(item, result, status));
  }
}

export async function submitSolution(challengeId: string, source: string, signal: AbortSignal) {
  const response = await fetch(`/api/challenges/${encodeURIComponent(challengeId)}/attempts`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ source }), signal,
  });
  const body = await response.json().catch(() => null);
  if (response.status === 401) throw new Error('Entre na sua conta para enviar a solução deste desafio.');
  if (response.status === 404) throw new Error('Este desafio não está mais disponível.');
  if (response.status === 409) throw new Error('Este desafio foi arquivado.');
  if ((response.status !== 201 && response.status !== 408) || !body ||
    typeof body.id !== 'string' || !body.id || body.challengeId !== challengeId || body.source !== source ||
    !isChallenge(body.snapshot) || body.snapshot.id !== challengeId || !Array.isArray(body.results) ||
    body.results.length !== body.snapshot.testCases.length ||
    body.state !== (response.status === 201 ? 'completed' : 'interrupted')) {
    throw new Error('Não foi possível confirmar o envio da solução. Confira a conexão e tente novamente.');
  }
  const cases = body.snapshot.testCases;
  const outcomes = body.results.map((item: Record<string, unknown>, index: number) => {
    const result = { ...item, events: [] };
    const status = item?.status;
    if (item?.index !== index || typeof status !== 'string' || !Object.hasOwn(caseLabels, status) || !isExecutionResult(result)) {
      throw new Error('O servidor retornou um resultado de avaliação inválido.');
    }
    return outcome(cases[index], result, status as CaseStatus);
  });
  return { attemptId: body.id as string, outcomes, interrupted: response.status === 408 };
}
