import { useEffect, useRef, useState } from 'react';
import type { TestCase } from './api';
import { submitSolution, testSolution, type CaseOutcome } from './evaluation';

export type Evaluation = {
  phase: 'idle' | 'running' | 'finished' | 'cancelled' | 'error';
  outcomes: CaseOutcome[];
  attemptId: string | null;
  message: string;
  submitting: boolean;
  total: number;
  passed: number;
};
const idle: Evaluation = { phase: 'idle', outcomes: [], attemptId: null, message: '', submitting: false, total: 0, passed: 0 };

export function useEvaluation() {
  const [state, setState] = useState(idle);
  const pending = useRef<AbortController | null>(null);

  function stop() {
    pending.current?.abort();
    pending.current = null;
  }
  useEffect(() => stop, []);

  function clear() { stop(); setState(idle); }
  function cancel() {
    if (!pending.current) return;
    stop();
    setState(current => ({ ...current, phase: 'cancelled', message: current.submitting
      ? 'Consulta cancelada. O servidor pode ter registrado a tentativa.'
      : 'Testes cancelados.' }));
  }

  async function evaluate(challengeId: string, source: string, customCases: TestCase[], submitting: boolean) {
    return runEvaluation(submitting, signal => submitting
      ? submitSolution(challengeId, source, signal)
      : testSolution(challengeId, source, customCases, signal));
  }
  async function runEvaluation(submitting: boolean, request: (signal: AbortSignal) => ReturnType<typeof testSolution>) {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    const { signal } = controller;
    setState({ ...idle, phase: 'running', submitting });
    try {
      const result = await request(signal);
      signal.throwIfAborted();
      const message = result.interrupted
        ? (submitting ? 'A tentativa foi registrada com os resultados parciais disponíveis.' : result.message || 'A avaliação foi interrompida.')
        : (submitting ? 'Solução enviada e avaliada.' : '');
      setState({
        phase: result.interrupted ? 'error' : 'finished', submitting, total: result.totalCount, passed: result.passedCount,
        outcomes: result.outcomes, attemptId: result.attemptId, message,
      });
    } catch (failure) {
      if (!signal.aborted) setState(current => ({ ...current, phase: 'error', message:
        failure instanceof Error && !(failure instanceof TypeError)
          ? failure.message : 'Não foi possível concluir a avaliação. Confira sua conexão e tente novamente.' }));
    } finally {
      if (pending.current === controller) pending.current = null;
    }
  }
  return { state, evaluate, clear, cancel };
}
