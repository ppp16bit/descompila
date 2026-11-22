import { useState } from 'react';
import { Icon } from '../../components/ui/Icon';
import type { ExecutionState } from './session';
import type { ProgramInput } from '../../execution';
import './execution-console.css';

export type ProvideInput = (value: string) => void | boolean | Promise<void | boolean>;

const statusLabels = {
  idle: 'Aguardando execução',
  running: 'Programa executando',
  waiting: 'Entrada necessária para leia',
  finished: 'Programa finalizado',
  interrupted: 'Execução interrompida',
};

export function ExecutionConsole({ state, inputs, provideInput, shared }: {
  state: ExecutionState; inputs: ProgramInput[]; provideInput: ProvideInput; shared: boolean;
}) {
  const [draft, setDraft] = useState('');
  const [sending, setSending] = useState(false);
  const running = state.phase === 'running';
  const waiting = !running && state.result?.error?.code === 'input_exhausted';
  const phase = running ? 'running' : waiting ? 'waiting' : state.result?.succeeded ? 'finished'
    : state.result || state.phase === 'local_cancelled' ? 'interrupted' : 'idle';
  const output = state.result?.output;
  const emptyOutput = running ? 'Executando…' : waiting ? 'Sem saída até aqui.'
    : state.result ? 'O programa não produziu saída.' : 'A saída do programa aparecerá aqui.';
  const inputHistory = <details className="console-input-history">
    <summary>Entradas fornecidas ({inputs.length})</summary>
    <ol>{inputs.map(item => <li key={item.id}><pre>{item.value === '' ? '(entrada vazia)' : item.value}</pre></li>)}</ol>
  </details>;

  return <section className={shared ? 'execution-console room-execution-console' : 'execution-console'} aria-label="Console da execução">
    <header className="console-heading">
      <h2>Console da execução</h2>
      <p className="ws-help console-status" data-phase={phase} role="status">{statusLabels[phase]}</p>
    </header>
    <div className="console-transcript" role="region" aria-label="Saída do programa" tabIndex={shared ? 0 : undefined}>
      <pre className="ws-output" data-empty={!output}>{output || emptyOutput}</pre>
    </div>
    {!shared && inputHistory}
    <form className="console-entry" onSubmit={async event => {
      event.preventDefault();
      if (sending || running) return;
      const value = draft;
      setSending(true);
      try {
        if (await provideInput(value) !== false) setDraft(current => current === value ? '' : current);
      } finally { setSending(false); }
    }}>
      <label htmlFor="console-input">Entrada para leia</label>
      {waiting && <p className="console-waiting" id="console-input-hint">O programa será executado novamente com todas as entradas fornecidas.</p>}
      <div className="console-entry-controls">
        <textarea id="console-input" rows={shared ? 1 : 2} value={draft} onChange={event => setDraft(event.target.value)}
          placeholder="Digite um valor…" aria-describedby={waiting ? 'console-input-hint' : undefined}/>
        <button className="console-entry-action" type="submit" disabled={sending || running}
          data-waiting={waiting}>
          {shared && <Icon name="send"/>}
          {waiting ? 'Enviar entrada e executar novamente' : 'Adicionar entrada'}
        </button>
      </div>
    </form>
    {shared && inputs.length > 0 && inputHistory}
  </section>;
}
