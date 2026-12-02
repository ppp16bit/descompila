import { useEffect, useId, useRef, type ReactNode } from 'react';
import type { ProgramInput } from '../../execution';
import { ExecutionConsole, ExecutionFeedback } from './ExecutionConsole';
import { DiagnosticHint } from './DiagnosticHint';
import type { ContinueInput } from './InputsEditor';
import { ExecutionSteps } from './ExecutionSteps';
import { isWaitingForInput, stages } from './results';
import type { ExecutionState } from './session';

const executionTabs = ['Console', 'Diagnósticos', 'Passo a passo'] as const;
const challengeTabs = ['Enunciado', 'Exemplos', 'Casos de teste', 'Resultado'] as const;
export type ExecutionTab = typeof executionTabs[number] | typeof challengeTabs[number];

export function useRevealActiveExecutionTab(selected: string | null) {
  const tabList = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const list = tabList.current;
    if (!list || selected === null) return;
    const reveal = () => {
      const tab = list.querySelector('[aria-selected="true"]');
      if (!tab || !list.clientWidth) return;
      const bounds = tab.getBoundingClientRect();
      const viewport = list.getBoundingClientRect();
      if (bounds.left < viewport.left) list.scrollLeft += bounds.left - viewport.left;
      else if (bounds.right > viewport.right) list.scrollLeft += bounds.right - viewport.right;
    };
    reveal();
    const observer = new ResizeObserver(reveal);
    observer.observe(list);
    return () => observer.disconnect();
  }, [selected]);
  return tabList;
}

export function ExecutionPanel({ state, inputs, onInputs, nextID, tab, setTab, locate, close, cancel,
  shared = false, positionsAvailable = true, controls, challengeContent, continuation, traceOutputLine,
  sourceChanged, inputsChanged }: {
  challengeContent?: ReactNode; continuation?: ContinueInput; controls?: ReactNode;
  traceOutputLine?: number;
  shared?: boolean; positionsAvailable?: boolean;
  sourceChanged?: boolean; inputsChanged?: boolean;
  state: ExecutionState; inputs: ProgramInput[]; onInputs?: (inputs: ProgramInput[]) => void; nextID: () => number;
  tab: ExecutionTab; setTab: (tab: ExecutionTab) => void; locate: (line: number, column: number) => void;
  close: () => void; cancel: () => void;
}) {
  const id = useId();
  const { result } = state;
  const tabs: readonly ExecutionTab[] = challengeContent ? [...executionTabs, ...challengeTabs] : executionTabs;
  const selected = tabs.includes(tab) ? tab : 'Console';
  const tabList = useRevealActiveExecutionTab(selected);
  const tabID = (item: ExecutionTab) => `${id}-tab-${tabs.indexOf(item)}`;

  function navigate(item: ExecutionTab) {
    setTab(item);
    document.getElementById(tabID(item))?.focus();
  }

  return <>
    <header className="ws-execution-header">
      {state.phase === 'running' && <button type="button" className="ws-cancel-run"
        onClick={cancel}>{shared ? 'Cancelar execução' : 'Cancelar requisição'}</button>}
      <div ref={tabList} className="ws-tabs" role="tablist" aria-label="Painel de execução">
        {tabs.map((item, i) => <button type="button" key={item} role="tab" id={tabID(item)}
          aria-selected={item === selected} aria-controls={`${id}-panel`} tabIndex={item === selected ? 0 : -1}
          onKeyDown={e => {
            const offset = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
            const target = e.key === 'Home' ? 0 : e.key === 'End' ? tabs.length - 1
              : offset ? (i + offset + tabs.length) % tabs.length : -1;
            if (target < 0) return;
            e.preventDefault();
            navigate(tabs[target]);
          }} onClick={() => setTab(item)}>{item}</button>)}
      </div>
      <button type="button" className="ws-panel-close" onClick={close}
        aria-label={selected === 'Diagnósticos' ? 'Fechar diagnósticos' : 'Fechar painel de execução'}
        title="Fechar painel">×</button>
    </header>
    <div className="ws-panel-content" id={`${id}-panel`} role="tabpanel" aria-labelledby={tabID(selected)} tabIndex={0}>
      {selected !== 'Console' && <ExecutionFeedback state={state}/>}
      {selected === 'Console' && <ExecutionConsole state={state} navigate={navigate}
        inputs={inputs} onInputs={onInputs} nextID={nextID} controls={controls}
        continuation={continuation} waiting={isWaitingForInput(state)}
        sourceChanged={sourceChanged} inputsChanged={inputsChanged}/>}
      {selected === 'Diagnósticos' && <>
        <h2 className="sr-only">Diagnósticos</h2>
        {!positionsAvailable ? <p className="ws-empty">O código foi editado. Execute novamente para atualizar os diagnósticos.</p>
          : !result ? <p className="ws-empty">Execute para verificar seu programa.</p>
          : stages.every(([key]) => result[key].length === 0) ? <p className="ws-empty">Nenhum diagnóstico nesta execução.</p>
          : stages.map(([key, label]) => result[key].length > 0 && <section className="ws-diagnostic-group" key={key}>
            <h3>{label}</h3><ul>{result[key].map((item, i) => <li key={i}>
              <p>{item.message}</p>
              {item.hint && <DiagnosticHint hint={item.hint}/>}
              {item.line > 0 && <button type="button" onClick={() => locate(item.line, item.column)}>
                Linha {item.line}, coluna {item.column} ↗
              </button>}
            </li>)}</ul>
          </section>)}
      </>}
      <ExecutionSteps state={state} active={selected === 'Passo a passo'} locate={positionsAvailable ? locate : undefined} targetOutputLine={traceOutputLine}/>
      {challengeContent}
    </div>
  </>;
}
