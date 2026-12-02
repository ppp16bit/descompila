import { useId, useState, type FormEvent, type ReactNode } from 'react';
import { MAX_INPUTS, moveProgramInput, validateExecutionPayload, type ExecutionPayload, type ProgramInput } from '../../execution';

export type ContinueInput = {
  snapshot: ExecutionPayload;
  submit: (value: string) => boolean | Promise<boolean>;
  disabled?: boolean;
};

function PendingRead({ snapshot, submit, disabled }: ContinueInput) {
  const id = useId();
  const [draft, setDraft] = useState('');
  const [sending, setSending] = useState(false);
  const [error, setError] = useState('');

  async function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (disabled || sending) return;
    const issue = validateExecutionPayload({ source: snapshot.source, inputs: [...snapshot.inputs, draft] });
    if (issue) { setError(issue.message); return; }
    setSending(true);
    try {
      if (await submit(draft)) setDraft(current => current === draft ? '' : current);
    } finally { setSending(false); }
  }

  return <form className="execution-continue" onSubmit={event => void send(event)}>
    <label htmlFor={id}>Próximo valor para <code>leia</code></label>
    <p id={`${id}-hint`}>O programa será executado de novo com as entradas anteriores e este valor.</p>
    <div className="execution-continue-controls">
      <textarea id={id} rows={1} spellCheck={false} value={draft} aria-invalid={!!error}
        aria-describedby={error ? `${id}-hint ${id}-error` : `${id}-hint`}
        onChange={event => { setDraft(event.target.value); setError(''); }}/>
      <button type="submit" className="execution-action" disabled={disabled || sending}>
        {sending ? 'Enviando…' : 'Enviar valor'}
      </button>
    </div>
    {error && <p className="execution-message" data-tone="warning" id={`${id}-error`} role="alert">{error}</p>}
  </form>;
}

export function InputsEditor({ inputs, onChange, nextID, controls, continuation, waiting = false, compact = false }: {
  inputs: ProgramInput[]; onChange: (inputs: ProgramInput[]) => void; nextID: () => number;
  controls?: ReactNode; continuation?: ContinueInput; waiting?: boolean; compact?: boolean;
}) {
  const id = useId();
  const queued = <>
    {controls}
    {!compact && <p className="execution-muted">Cada <code>leia</code> recebe um item da lista, na ordem.</p>}
    {inputs.length === 0 && <p className="execution-muted">{compact
      ? <>Se o código usar <code>leia</code>, adicione uma entrada.</>
      : 'Nenhuma entrada preparada. Um item em branco conta como texto vazio.'}</p>}
    {inputs.length > 0 && <ol>{inputs.map((input, index) => <li key={input.id}>
      <label htmlFor={`${id}-input-${input.id}`}>Entrada {index + 1}</label>
      <textarea id={`${id}-input-${input.id}`} rows={2} spellCheck={false} value={input.value}
        onChange={event => onChange(inputs.map(item => item.id === input.id ? { ...item, value: event.target.value } : item))}/>
      <div className="ws-input-actions">
        <button type="button" onClick={() => onChange(moveProgramInput(inputs, input.id, -1))} disabled={index === 0}
          aria-label={`Mover entrada ${index + 1} para cima`}>Subir</button>
        <button type="button" onClick={() => onChange(moveProgramInput(inputs, input.id, 1))} disabled={index === inputs.length - 1}
          aria-label={`Mover entrada ${index + 1} para baixo`}>Descer</button>
        <button type="button" onClick={() => onChange(inputs.filter(item => item.id !== input.id))}
          aria-label={`Remover entrada ${index + 1}`}>Remover</button>
      </div>
    </li>)}</ol>}
    <button type="button" className="execution-action ws-add-input" onClick={() => onChange([...inputs, { id: nextID(), value: '' }])}
      disabled={inputs.length >= MAX_INPUTS}>Adicionar entrada</button>
  </>;
  return <section className={`execution-view ws-inputs ${compact ? 'ws-inputs-compact' : ''}`} aria-label="Entradas do programa">
    <h2>{compact ? 'Entradas' : 'Entradas do programa'}</h2>
    {waiting && !continuation && <p className="execution-message" data-tone="waiting" role="status">
      O código ou as entradas mudaram. Execute a versão atual para responder ao próximo <code>leia</code>.
    </p>}
    {continuation && <PendingRead {...continuation}/>}
    {continuation ? <details className="execution-input-queue">
      <summary>Editar entradas preparadas ({inputs.length})</summary>
      <div>{queued}</div>
    </details> : queued}
  </section>;
}
