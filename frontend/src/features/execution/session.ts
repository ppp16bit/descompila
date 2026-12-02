import type { ExecutionResult } from '../../api';
import { MAX_SOURCE_BYTES, RequestSequence, utf8Bytes, validateExecutionPayload, type ExecutionPayload } from '../../execution';
import { executeProgram } from '../../lib/api/execute';

export type ExecutionState = {
  phase: 'idle' | 'running' | 'finished' | 'local_cancelled' | 'error';
  result: ExecutionResult | null;
  snapshot: ExecutionPayload | null;
  message: string;
};
const empty = (): ExecutionState => ({ phase: 'idle', result: null, snapshot: null, message: '' });

export class ExecutionSession {
  private state = empty();
  private sequence = new RequestSequence();
  private controller: AbortController | null = null;
  private listeners = new Set<() => void>();
  constructor(private execute = executeProgram) {}
  getSnapshot = () => this.state;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  private publish(state: ExecutionState) { this.state = state; this.listeners.forEach(fn => fn()); }
  invalidate = () => {
    this.sequence.invalidate(); this.controller?.abort(); this.controller = null;
    this.publish(empty());
  };
  cancel = () => {
    if (this.state.phase !== 'running') return;
    this.sequence.invalidate(); this.controller?.abort(); this.controller = null;
    this.publish({ ...this.state, phase: 'local_cancelled', message: 'Requisição cancelada neste navegador. Não foi recebida confirmação do servidor. Uma nova execução começa do início.' });
  };
  async run(payload: ExecutionPayload) {
    if (this.state.phase === 'running') return;
    const snapshot = { source: payload.source, inputs: [...payload.inputs] };
    const validation = validateExecutionPayload(snapshot);
    const message = utf8Bytes(snapshot.source) > MAX_SOURCE_BYTES ? 'O código excede 65.536 bytes. Reduza o programa.' : validation?.message;
    if (message) { this.publish({ ...empty(), phase: 'error', message }); return; }
    const id = this.sequence.start();
    const controller = new AbortController(); this.controller = controller;
    this.publish({ phase: 'running', snapshot, result: null, message: '' });
    try {
      // The transport cannot mutate the snapshot retained for presentation.
      const result = await this.execute({ source: snapshot.source, inputs: [...snapshot.inputs] }, controller.signal);
      if (this.sequence.isCurrent(id)) this.publish({ phase: 'finished', snapshot, result, message: '' });
    } catch (error) {
      if (this.sequence.isCurrent(id)) this.publish({ phase: 'error', snapshot, result: null,
        message: error instanceof TypeError ? 'Não foi possível conectar à API. Confira se o backend está em execução e tente novamente.' : error instanceof Error ? error.message : 'Não foi possível executar. Tente novamente.' });
    } finally { if (this.sequence.isCurrent(id)) this.controller = null; }
  }
}
