import { useState } from 'react';
import type { TestCase } from '../challenges/api';
import { caseLabels, differenceLabels } from '../challenges/evaluation';
import type { Evaluation } from '../challenges/useEvaluation';
import { PreviewIcon as Icon } from './PreviewIcon';

export type ResultTab = 'Console' | 'Passo a passo' | 'Testes' | 'Resultado';

export function TestsPreview({ tests, onAdd, onRemove, removableFrom = 0, canAdd = true, onRun, runDisabled = false, emptyMessage }: {
  tests: TestCase[]; onAdd?: (test: TestCase) => void; onRemove?: (index: number) => void;
  removableFrom?: number; canAdd?: boolean; onRun?: (test: TestCase) => void;
  runDisabled?: boolean; emptyMessage?: string;
}) {
  const [custom, setCustom] = useState(false);
  const [inputs, setInputs] = useState<string[]>([]);
  const [expected, setExpected] = useState('');
  const [finalLineBreak, setFinalLineBreak] = useState(true);
  return <div className="tests-preview">
    <div className="result-intro"><h3>Casos de teste</h3>
      {onAdd && <button className="secondary-button" disabled={!canAdd} onClick={() => setCustom(value => !value)}>
        <Icon name="plus"/> Adicionar teste personalizado
      </button>}
    </div>
    {onAdd && !canAdd && <p className="quiet-note">Limite de 20 testes personalizados. Remova um caso para adicionar outro.</p>}
    {tests.length > 0 && <p className="test-case-guidance">Executar usa as entradas de cada caso automaticamente. Adicione um teste personalizado para experimentar outros valores.</p>}
    {tests.length > 0 ? <div className="test-table">
      <div className="test-table-head"><span>Caso</span><span>Entrada</span><span>Saída esperada</span></div>
      {tests.map((item, index) => <div key={index}><span className="test-case-label"><span><i className="neutral-dot"/> Caso {index + 1}</span>
        {onRun && <button type="button" className="test-case-run" disabled={runDisabled} onClick={() => onRun(item)}>Testar caso {index + 1}</button>}
        {onRemove && index >= removableFrom && <button type="button" className="test-case-run" aria-label={`Remover caso ${index + 1}`} onClick={() => onRemove(index)}>Remover</button>}</span>
        <pre>{item.inputs.length ? item.inputs.map(value => value || '(entrada vazia)').join('\n') : 'Sem entrada'}</pre>
        <pre>{item.expectedOutput || '(saída vazia)'}</pre>
      </div>)}
    </div> : <p className="quiet-note">{emptyMessage ?? 'Escolha um desafio para ver os casos de teste.'}</p>}
    {custom && onAdd && canAdd && <form className="custom-test glass" onSubmit={event => {
      event.preventDefault();
      onAdd({ inputs, expectedOutput: expected && finalLineBreak && !expected.endsWith('\n') ? expected + '\n' : expected });
      setInputs([]); setExpected(''); setCustom(false);
    }}>
      <p>Cada entrada corresponde a uma leitura.</p>
      {inputs.map((value, index) => <label key={index}>Entrada {index + 1}<textarea value={value}
        onChange={event => setInputs(items => items.map((item, i) => i === index ? event.target.value : item))}/></label>)}
      <button type="button" className="secondary-button" onClick={() => setInputs(items => [...items, ''])}>Adicionar entrada</button>
      <label>Saída esperada<textarea value={expected} onChange={event => setExpected(event.target.value)}/></label>
      <label className="test-line-break"><input type="checkbox" checked={finalLineBreak} onChange={event => setFinalLineBreak(event.target.checked)}/> Incluir quebra de linha final, como no comando escreva</label>
      <button className="primary-button">Adicionar teste</button>
    </form>}
  </div>;
}

export function ResultPreview({ evaluation, onTrace, traceBusy = false, idleMessage }: {
  evaluation: Evaluation; onTrace: (inputs: string[], outputLine?: number) => void; traceBusy?: boolean; idleMessage?: string;
}) {
  const [selected, setSelected] = useState<number | null>(null);
  const { outcomes, total, passed, phase, message, submitting } = evaluation;
  const complete = phase === 'finished' && passed === total;
  return <div className="results-preview">
    {phase === 'running' && <p className="quiet-note" role="status">{submitting ? 'Enviando e avaliando solução…' : 'Executando casos de teste…'}</p>}
    {message && <p className={phase === 'error' ? 'error-text' : 'quiet-note'} role={phase === 'error' ? 'alert' : 'status'}>{message}</p>}
    {phase === 'idle' && <p className="result-empty">{idleMessage ?? 'Use Executar para rodar os casos do desafio.'}</p>}
    {outcomes.length > 0 && <>
      <div className="result-summary">
        <span className={'result-symbol ' + (complete ? 'is-success' : 'is-failure')}><Icon name={complete ? 'check' : 'challenge'}/></span>
        <div><h3>{passed} de {total} casos aprovados</h3><p>{total > outcomes.length ? 'O envio inclui casos reservados. Os detalhes mostram os exemplos públicos.' : 'Cada caso usa o mesmo código e suas próprias entradas.'}</p></div>
      </div>
      <div className="case-results">{outcomes.map((item, index) => {
        const open = selected === index || (selected === null && item.status !== 'passed');
        const appearance = item.status === 'passed' ? 'success-text' : 'error-text';
        return <div className="case-row" key={index}><button
          onClick={() => setSelected(open ? -1 : index)} aria-expanded={open} className={appearance}>
          <Icon name={item.status === 'passed' ? 'check' : 'close'}/><span>Caso {index + 1} {caseLabels[item.status]}</span>
          <span className="case-action">{open ? 'Recolher' : 'Ver resultado'} <Icon name="chevron"/></span>
        </button>{open && <div className="case-comparison">
          {item.inputs.length > 0 && <div className="case-inputs"><span>Entradas deste caso</span><ol>{item.inputs.map((value, inputIndex) =>
            <li key={inputIndex}><span>Entrada {inputIndex + 1}</span><pre>{value || '(vazia)'}</pre></li>)}</ol></div>}
          <div><span>Saída esperada</span><pre>{item.expectedOutput || '(saída vazia)'}</pre></div>
          <div><span>Saída recebida</span><pre className={appearance}>{item.output || '(sem saída)'}</pre>
          {item.diagnostics.map((diagnostic, i) => <p key={i}>{diagnostic}</p>)}</div>
          {item.status === 'wrong_output' && <div className="case-difference">
            {item.firstDifference && <>
              <strong>Primeira diferença · linha {item.firstDifference.line} da saída</strong>
              <p>{differenceLabels[item.firstDifference.kind]}</p>
              {item.firstDifference.kind !== 'line_break' && <div className="case-difference-values">
                <div><span>Esperado nesta linha</span><pre>{item.firstDifference.kind === 'extra' ? '(não havia outra linha)' : item.firstDifference.expected || '(linha vazia)'}</pre></div>
                <div><span>Seu programa mostrou</span><pre>{item.firstDifference.kind === 'missing' ? '(linha não exibida)' : item.firstDifference.received || '(linha vazia)'}</pre></div>
              </div>}
            </>}
            <button type="button" className="case-trace-button" disabled={traceBusy}
              onClick={() => onTrace(item.inputs, item.firstDifference?.line)}>
              Reexecutar no passo a passo <Icon name="arrow"/>
            </button>
          </div>}
          {item.status === 'wrong_output' && item.logicHints?.map((hint, i) =>
            <aside className="case-logic-hint" key={`${hint.code}-${hint.line}-${i}`}>
              <strong>Pista para investigar · linha {hint.line}</strong><p>{hint.message}</p>
            </aside>)}
        </div>}</div>;
      })}</div>
    </>}
  </div>;
}
