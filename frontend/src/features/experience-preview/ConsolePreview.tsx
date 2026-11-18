import { useEffect, useId, useRef, useState } from 'react';
import { apiErrorMessage } from '../../api';
import { resultLabel } from '../execution/results';
import type { ExecutionState } from '../execution/session';
import { PreviewIcon as Icon } from './PreviewIcon';

export function ConsolePreview({ run, provideInput }: {
  run: ExecutionState; provideInput?: (value: string) => void;
}) {
  const id = useId();
  const [draft, setDraft] = useState('');
  const end = useRef<HTMLDivElement>(null);
  const result = run.result;
  const status = result ? resultLabel(result) : run.phase === 'running' ? 'Executando…' : '';
  useEffect(() => { setDraft(''); }, [run.snapshot]);
  useEffect(() => {
    if (end.current?.checkVisibility()) end.current.scrollIntoView({ block: 'nearest', behavior: 'instant' });
  }, [result]);
  return <div className="console-preview">
    <div className="console-transcript" role="log" aria-label="Histórico da execução">
      {run.phase === 'idle' && <div className="console-idle"><Icon name="terminal"/><p>Clique em Executar para rodar seu código.</p></div>}
      {status && <p className="console-system" role="status">{provideInput ? 'Entrada necessária para leia' : status}</p>}
      {run.snapshot && run.snapshot.inputs.length > 0 && <details className="console-turn">
        <summary>Entradas fornecidas</summary>
        <ol>{run.snapshot.inputs.map((value, index) => <li key={index}><pre>{value || '(entrada vazia)'}</pre></li>)}</ol>
      </details>}
      {result && <pre className="console-output">{result.output || 'Nenhuma saída.'}</pre>}
      {result?.error && !provideInput && <p className="error-text" role="alert">{apiErrorMessage(result.error)}</p>}
      {run.message && <p className={run.phase === 'error' ? 'error-text' : 'muted'} role="status">{run.message}</p>}
      <div ref={end}/>
    </div>
    {provideInput && <form className="read-request glass" onSubmit={event => {
      event.preventDefault(); provideInput(draft); setDraft('');
    }}>
      <div className="waiting-caption"><span className="state-dot"/><strong>Forneça a próxima entrada</strong>
        <span>O programa será executado novamente com todas as entradas fornecidas.</span></div>
      <div className="read-field">
        <label className="visually-hidden" htmlFor={id}>Entrada para leia</label>
        <input id={id} value={draft} onChange={event => setDraft(event.target.value)} placeholder="Digite um valor…" autoComplete="off"/>
        <button className="primary-button" type="submit">Enviar entrada <Icon name="arrow"/></button>
      </div>
    </form>}
  </div>;
}
