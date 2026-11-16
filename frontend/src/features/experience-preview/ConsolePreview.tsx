import { useEffect, useRef, useState } from 'react';
import type { Action, Simulation } from './model';
import { phaseLabel } from './model';
import { PreviewIcon as Icon } from './PreviewIcon';

export function ConsolePreview({ run, dispatch }: { run: Simulation; dispatch: (action: Action) => void }) {
  const [draft, setDraft] = useState('');
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => { setDraft(''); }, [run.id]);
  useEffect(() => { end.current?.scrollIntoView({ block: 'nearest', behavior: 'instant' }); }, [run.phase, run.answers.length]);
  return <div className="console-preview">
    <div className="console-transcript" role="log" aria-label="Histórico da execução">
      {run.phase === 'idle' ? <div className="console-idle"><Icon name="terminal"/><p>Um espaço para suas ideias.</p><span>Clique em Executar para começar.</span></div> : <>
        <div className="console-system"><span className="console-prompt">›</span><span>Programa iniciado.</span></div>
        {run.answers.map((answer, i) => <div className="console-turn" key={i}><p>{run.prompts[i]}</p><pre><span className="console-prompt">↳</span>{answer === '' ? <span className="muted">(entrada vazia)</span> : answer}</pre></div>)}
        {(run.phase === 'waiting' || run.phase === 'sent') && <p className="current-prompt">{run.phase === 'waiting' ? run.prompts[run.answers.length] : 'Entrada enviada.'}</p>}
        {run.phase === 'running' && <p className="muted">Preparando execução…</p>}
        {run.phase === 'finished' && <><pre className="console-output">{run.output}</pre><p className="console-system success-text"><Icon name="check"/> Programa finalizado.</p></>}
        {run.phase === 'error' && <p className="error-text">A leitura não pôde ser concluída. Consulte o diagnóstico.</p>}
        {run.phase === 'cancelled' && <p className="muted">Execução cancelada. O histórico foi preservado.</p>}
      </>}
      <div ref={end}/>
    </div>
    {run.phase === 'waiting' && <form className="read-request glass" onSubmit={e => { e.preventDefault(); dispatch({ type: 'answer', value: draft }); setDraft(''); }}>
      <div className="waiting-caption"><span className="state-dot"/><strong>Aguardando você</strong><span>A execução está aguardando uma entrada para <code>leia</code>.</span></div>
      <div className="read-field"><label className="visually-hidden" htmlFor="simulated-input">{run.prompts[run.answers.length]}</label><input id="simulated-input" autoFocus value={draft} onChange={e => setDraft(e.target.value)} placeholder="Digite um valor…" autoComplete="off"/><button className="primary-button" type="submit">Enviar entrada <Icon name="arrow"/></button></div>
    </form>}
    <span className="visually-hidden" role="status">{phaseLabel[run.phase]}</span>
  </div>;
}
