import { useEffect, useRef, type ReactNode } from 'react';
import { apiErrorMessage } from '../../api';
import type { ProgramInput } from '../../execution';
import { DiagnosticHint } from './DiagnosticHint';
import { InputsEditor, type ContinueInput } from './InputsEditor';
import { hasDiagnostics, isWaitingForInput, resultLabel } from './results';
import type { ExecutionState } from './session';
import './execution-console.css';

export type ExecutionDestination = 'Diagnósticos' | 'Passo a passo';

function RunStatus({ state }: { state: ExecutionState }) {
  const { result, phase } = state;
  const label = isWaitingForInput(state) ? 'Aguardando entrada'
    : result ? resultLabel(result)
    : phase === 'running' ? 'Executando…'
    : phase === 'local_cancelled' ? 'Consulta cancelada'
    : phase === 'error' ? 'Execução interrompida'
    : 'Aguardando execução';
  const tone = isWaitingForInput(state) || phase === 'running' ? 'waiting'
    : result?.succeeded ? 'success'
    : result || phase === 'error' ? 'warning'
    : 'neutral';
  return <p className="execution-status" data-tone={tone} role="status">{label}</p>;
}

export function ExecutionFeedback({ state, inputPromptVisible = false }: {
  state: ExecutionState; inputPromptVisible?: boolean;
}) {
  const { message, phase } = state;
  const error = inputPromptVisible && isWaitingForInput(state) ? null : state.result?.error;
  return <>
    {message && <p className="execution-message" data-tone={phase === 'error' ? 'warning' : 'neutral'}
      role={phase === 'error' ? 'alert' : 'status'}>{message}</p>}
    {error && <div className="execution-error"><p className="execution-message" data-tone="warning"
      role="alert">{apiErrorMessage(error)}</p>{error.hint && <DiagnosticHint hint={error.hint}/>}</div>}
  </>;
}

function NextExecutionAction({ state, navigate }: {
  state: ExecutionState; navigate: (destination: ExecutionDestination) => void;
}) {
  if (isWaitingForInput(state)) return null;
  if (state.result && hasDiagnostics(state.result)) return <button type="button" className="execution-action"
    onClick={() => navigate('Diagnósticos')}>Ver diagnósticos</button>;
  if (state.result?.events.length) return <button type="button" className="execution-action"
    onClick={() => navigate('Passo a passo')}>Ver passo a passo</button>;
  return null;
}

function outputPlaceholder(state: ExecutionState) {
  return state.phase === 'running' ? 'A saída aparecerá quando a execução terminar.'
    : isWaitingForInput(state) ? 'O programa ainda não exibiu nada.'
    : state.result ? 'O programa não produziu saída.'
    : 'Execute seu código para ver a saída.';
}

function OutputText({ state }: { state: ExecutionState }) {
  return state.result?.output ? <pre className="ws-output console-output execution-output">{state.result.output}</pre>
    : <p className="execution-output execution-muted">{outputPlaceholder(state)}</p>;
}

export function ExecutionConsole({ state, navigate, inputs, onInputs, nextID, controls, continuation,
  waiting = false, sourceChanged = false, inputsChanged = false }: {
  state: ExecutionState; navigate: (destination: ExecutionDestination) => void;
  inputs: ProgramInput[]; onInputs?: (inputs: ProgramInput[]) => void; nextID: () => number;
  controls?: ReactNode; continuation?: ContinueInput; waiting?: boolean;
  sourceChanged?: boolean; inputsChanged?: boolean;
}) {
  const { result, snapshot } = state;
  const outdated = !!result && (sourceChanged || inputsChanged);
  const flowTone = isWaitingForInput(state) || state.phase === 'running' ? 'waiting'
    : result?.succeeded ? 'success' : result || state.phase === 'error' ? 'error' : 'idle';
  const outputPanel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!result || isWaitingForInput(state) || !outputPanel.current) return;
    const scroller = outputPanel.current.closest<HTMLElement>('.bottom-content, .ws-panel-content');
    if (!scroller) return;
    const output = outputPanel.current.getBoundingClientRect();
    const viewport = scroller.getBoundingClientRect();
    if (output.top < viewport.bottom && output.bottom <= viewport.bottom) return;
    scroller.scrollBy({ top: output.top - viewport.top - 8,
      behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  }, [result]);
  return <section className="execution-view execution-console" aria-label="Console da execução">
    <header className="execution-view-heading">
      <RunStatus state={state}/>
      {!continuation && <NextExecutionAction state={state} navigate={navigate}/>}
    </header>
    <ExecutionFeedback state={state} inputPromptVisible={!!continuation}/>
    <div className="execution-flow" data-tone={flowTone}>
      <div className="execution-flow-pane execution-flow-input">
        <InputsEditor compact inputs={inputs} onChange={onInputs} nextID={nextID}
          controls={controls} continuation={continuation} waiting={waiting}/>
      </div>
      <div className="execution-flow-pane execution-flow-result" ref={outputPanel}>
        <h2>Saída {result ? 'da última execução' : 'do programa'}</h2>
        {outdated && <p className="execution-flow-stale" role="status">{sourceChanged && inputsChanged
          ? 'O código e as entradas mudaram. Execute novamente para atualizar esta saída.'
          : sourceChanged ? 'O código mudou. Execute novamente para atualizar esta saída.'
          : 'As entradas mudaram. Execute novamente para atualizar esta saída.'}</p>}
        <OutputText state={state}/>
        {snapshot && result && <details className="execution-flow-snapshot">
          <summary>Código e entradas desta saída</summary>
          <div className="execution-flow-snapshot-content">
            <div><h3>Código executado</h3><pre>{snapshot.source}</pre></div>
            <div><h3>Entradas usadas ({snapshot.inputs.length})</h3>
              {snapshot.inputs.length ? <ol>{snapshot.inputs.map((value, index) => <li key={index}>
                <span>Entrada {index + 1}</span><pre>{value || '(vazia)'}</pre>
              </li>)}</ol> : <p>Nenhuma entrada usada.</p>}
            </div>
          </div>
        </details>}
        {result && (result.inputsConsumed > 0 || result.inputsRemaining > 0) && <dl className="execution-counts">
          <div><dt>Entradas lidas</dt><dd>{result.inputsConsumed}</dd></div>
          <div><dt>Entradas restantes</dt><dd>{result.inputsRemaining}</dd></div>
        </dl>}
      </div>
    </div>
  </section>;
}
