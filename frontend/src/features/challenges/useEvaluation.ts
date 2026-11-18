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
};
const idle: Evaluation = { phase: 'idle', outcomes: [], attemptId: null, message: '', submitting: false, total: 0 };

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
      : 'Testes cancelados. Os resultados recebidos foram preservados.' }));
  }

  async function evaluate(challengeId: string, source: string, cases: TestCase[], submitting: boolean) {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    const { signal } = controller;
    const snapshot = cases.map(item => ({ inputs: [...item.inputs], expectedOutput: item.expectedOutput }));
    setState({ ...idle, phase: 'running', total: snapshot.length, submitting });
    try {
      if (submitting) {
        const { attemptId, outcomes, interrupted } = await submitSolution(challengeId, source, signal);
        signal.throwIfAborted();
        setState({
          ...idle, phase: interrupted ? 'error' : 'finished', submitting, total: outcomes.length, outcomes, attemptId,
          message: interrupted ? 'A tentativa foi registrada com os resultados parciais disponíveis.' : 'Solução enviada e avaliada.',
        });
      } else {
        await testSolution(source, snapshot, signal, item => {
          setState(current => ({ ...current, outcomes: [...current.outcomes, item] }));
        });
        signal.throwIfAborted();
        setState(current => ({ ...current, phase: 'finished' }));
      }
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
