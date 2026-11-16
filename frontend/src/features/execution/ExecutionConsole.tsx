import { useState } from 'react';
import type { ExecutionState } from './session';
import type { ProgramInput } from '../../execution';

export function ExecutionConsole({ state, inputs, provideInput }: {
  state: ExecutionState; inputs: ProgramInput[]; provideInput: (value: string) => void;
}) {
  const [draft, setDraft] = useState('');
  const waiting = state.result?.error?.code === 'input_exhausted';
  const status = state.phase === 'running' ? 'Programa executando' : waiting ? 'Entrada necessária para leia' : state.result?.succeeded ? 'Programa finalizado' : state.result ? 'Execução interrompida' : 'Programa parado';
  return <section className="execution-console" aria-label="Console da execução">
    <h2>Console da execução</h2><p className={waiting ? 'console-waiting' : 'ws-help'} role="status">{status}</p>
    <div className="console-transcript"><pre className="ws-output">{state.result?.output || (state.phase === 'running' ? 'Executando…' : 'A saída do programa aparecerá aqui.')}</pre></div>
    <details><summary>Entradas fornecidas ({inputs.length})</summary><ol>{inputs.map(item => <li key={item.id}><pre>{item.value === '' ? '(entrada vazia)' : item.value}</pre></li>)}</ol></details>
    {waiting && <p className="console-waiting">Forneça a próxima entrada para <code>leia</code>. A API iniciará novamente o programa com todas as entradas fornecidas.</p>}
    <form onSubmit={event => { event.preventDefault(); provideInput(draft); setDraft(''); }}>
      <label htmlFor="console-input">Entrada para leia</label>
      <textarea id="console-input" rows={2} value={draft} onChange={event => setDraft(event.target.value)} placeholder="Digite um valor…"/>
      <button disabled={state.phase === 'running'}>{waiting ? 'Enviar entrada e executar novamente' : 'Adicionar entrada'}</button>
    </form>
  </section>;
}
