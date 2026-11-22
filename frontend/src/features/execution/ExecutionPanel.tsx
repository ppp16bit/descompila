import { useEffect, useState, type ReactNode } from 'react';
import { apiErrorMessage } from '../../api';
import { describeEvent } from '../../events';
import type { ProgramInput } from '../../execution';
import type { ExecutionState } from './session';
import { stages, resultLabel } from './results';
import { InputsEditor } from './InputsEditor';
import { eventTitle } from './event-title';
import { ExecutionConsole, type ProvideInput } from './ExecutionConsole';

export type ExecutionTab = 'Console' | 'Entradas' | 'Saída' | 'Diagnósticos' | 'Passos' | 'Enunciado' | 'Exemplos' | 'Casos de teste' | 'Resultado' | 'Participantes';
export function ExecutionPanel({ state, inputs, onInputs, nextID, tab, setTab, locate, close, cancel, shared = false, positionsAvailable = true, controls, challengeContent, participants, provideInput }: {
  challengeContent?: ReactNode; participants?: ReactNode; provideInput?: ProvideInput;
  controls?: ReactNode;
  shared?: boolean; positionsAvailable?: boolean;
  state: ExecutionState; inputs: ProgramInput[]; onInputs: (inputs: ProgramInput[]) => void; nextID: () => number;
  tab: ExecutionTab; setTab: (tab: ExecutionTab) => void; locate: (line: number, column: number) => void; close: () => void; cancel: () => void;
}) {
  const [step, setStep] = useState(0);
  const result = state.result;
  const tabs: ExecutionTab[] = challengeContent
    ? ['Enunciado', 'Exemplos', 'Casos de teste', 'Resultado', 'Diagnósticos', 'Passos']
    : shared ? ['Console', 'Entradas', 'Saída', 'Diagnósticos', 'Passos', 'Participantes']
    : ['Console', 'Entradas', 'Saída', 'Diagnósticos', 'Passos'];
  useEffect(() => setStep(0), [result]);
  return <>
    <header className="ws-execution-header">
    {state.phase==='running'&&<button className="ws-cancel-run" onClick={cancel}>{shared?'Cancelar execução':'Cancelar requisição'}</button>}
    <div className="ws-tabs" role="tablist" aria-label="Painel de execução">{tabs.map(item => <button key={item} role="tab" id={`tab-${item}`} aria-selected={item === tab} aria-controls="execution-tabpanel" tabIndex={item === tab ? 0 : -1}
      onKeyDown={e => { if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) { e.preventDefault(); const i = tabs.indexOf(item); const target = e.key === 'Home' ? 0 : e.key === 'End' ? tabs.length - 1 : (i + (e.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length; setTab(tabs[target]); document.getElementById(`tab-${tabs[target]}`)?.focus(); } }} onClick={() => setTab(item)}>{item === 'Passos' ? 'Passo a passo' : item}</button>)}</div>
      <button className="ws-panel-close" onClick={close} aria-label={tab==='Diagnósticos'?'Fechar diagnósticos':'Fechar painel de execução'} title="Fechar painel">×</button>
    </header>
    {tab==='Entradas'&&controls}
    <div className="ws-panel-content" id="execution-tabpanel" role="tabpanel" aria-labelledby={`tab-${tab}`} tabIndex={0}>
      {state.message && <p role="alert" className="ws-notice">{state.message}</p>}
      {result?.error && !(shared && tab === 'Console' && result.error.code === 'input_exhausted') &&
        <p role="alert" className="ws-notice">{apiErrorMessage(result.error)}</p>}
      {tab === 'Entradas' && <InputsEditor inputs={inputs} onChange={onInputs} nextID={nextID} />}
      {challengeContent}
      {tab === 'Console' && <ExecutionConsole shared={shared} state={state} inputs={inputs} provideInput={provideInput ?? (value => onInputs([...inputs, {id:nextID(), value}]))}/>}
      {tab === 'Participantes' && participants}
      {(tab === 'Saída' || (tab === 'Resultado' && result)) && <>
        <h2>Saída do programa</h2>
        <p className="ws-help" role="status">{result ? resultLabel(result) : state.phase === 'running' ? 'Executando…' : state.phase === 'local_cancelled' ? 'Consulta cancelada neste navegador' : 'Aguardando execução'}</p>
        {result ? <pre className="ws-output">{result.output === '' ? 'O programa não produziu saída.' : result.output}</pre> : <p className="ws-empty">{state.phase === 'running' ? 'A saída aparecerá quando a API responder.' : 'Execute seu código para ver o resultado aqui.'}</p>}
        {result && <p className="ws-help">Entradas: {result.inputsConsumed} consumidas · {result.inputsRemaining} restantes. </p>}
      </>}
      {tab === 'Diagnósticos' && <><h2 className="sr-only">Diagnósticos</h2>{!positionsAvailable ? <p className="ws-empty">O código foi editado. Execute novamente para atualizar os diagnósticos.</p> : !result ? <p className="ws-empty">Execute para verificar seu programa.</p> : stages.every(([key]) => result[key].length === 0) ? <p className="ws-empty">Nenhum diagnóstico nesta execução.</p> : stages.map(([key, label]) => result[key].length > 0 && <section className="ws-diagnostic-group" key={key}><h3>{label}</h3><ul>{result[key].map((item, i) => <li key={i}><p>{item.message}</p><button disabled={!positionsAvailable} onClick={() => locate(item.line, item.column)}>Linha {item.line}, coluna {item.column} ↗</button></li>)}</ul></section>)}</>}
      {tab === 'Passos' && <><h2 className="sr-only">Caminho da execução concluída</h2>
        {result?.events.length ? <>
          <ol className="ws-steps">{result.events.map((event, i) => <li key={i} className={step === i ? 'is-selected' : ''}><button onClick={() => setStep(i)} aria-pressed={step === i}><span>Etapa {i + 1} — {eventTitle(event.category)}</span>{describeEvent(event)}</button><button disabled={!positionsAvailable} className="ws-position" onClick={() => locate(event.position.line, event.position.column)}>Linha {event.position.line}, coluna {event.position.column} ↗</button></li>)}</ol></> : <p className="ws-empty">{result ? 'Esta execução não gerou eventos.' : 'Os passos aparecerão após a execução.'}</p>}
      </>}
      {state.snapshot && result && <details className="ws-snapshot"><summary>Código e entradas executados</summary><pre>{state.snapshot.source}</pre><ol>{state.snapshot.inputs.map((value, i) => <li key={i}><span>Entrada {i + 1}{value === '' ? ' (vazia)' : ''}</span><pre>{value}</pre></li>)}</ol>{state.snapshot.inputs.length === 0 && <p>Nenhuma entrada: []</p>}</details>}
    </div>
    {tab === 'Passos' && result && result.events.length > 0 && <footer className="ws-step-controls"><button onClick={() => setStep(Math.max(0, step - 1))} disabled={step === 0}>Anterior</button><span>{step + 1} de {result.events.length}</span><button onClick={() => setStep(Math.min(result.events.length - 1, step + 1))} disabled={step === result.events.length - 1}>Próxima</button></footer>}
  </>;
}
