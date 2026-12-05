import { useId, useLayoutEffect, useRef, useState } from 'react';
import type { TestCase } from '../challenges/api';
import { TestCaseInputs } from '../challenges/TestCaseInputs';
import { caseLabels, differenceLabels } from '../challenges/evaluation';
import type { Evaluation } from '../challenges/useEvaluation';
import { PreviewIcon as Icon } from './PreviewIcon';

export type ResultTab = 'Console' | 'Passo a passo' | 'Testes' | 'Resultado';

export function TestsPreview({ tests, onAdd, onEdit, onRemove, removableFrom = 0, canAdd = true, onRun, runDisabled = false }: {
  tests: TestCase[]; onAdd?: (test: TestCase) => void; onEdit?: (previous: TestCase, next: TestCase) => void;
  onRemove?: (index: number) => void;
  removableFrom?: number; canAdd?: boolean; onRun?: (test: TestCase) => void;
  runDisabled?: boolean;
}) {
  const [editing, setEditing] = useState<TestCase | 'new' | null>(null);
  const [inputs, setInputs] = useState<string[]>([]);
  const [expected, setExpected] = useState('');
  const [finalLineBreak, setFinalLineBreak] = useState(true);
  const formID = useId();
  const form = useRef<HTMLFormElement>(null);
  const showForm = editing === 'new' ? !!onAdd && canAdd : editing !== null && !!onEdit && tests.includes(editing);

  useLayoutEffect(() => {
    if (showForm) form.current?.focus();
  }, [editing, showForm]);

  function openCase(test?: TestCase) {
    setEditing(test ?? 'new');
    setInputs(test ? [...test.inputs] : []);
    setExpected(test?.expectedOutput ?? '');
    setFinalLineBreak(!test || test.expectedOutput.endsWith('\n'));
  }

  return <div className="tests-preview">
    <div className="result-intro"><h3>Casos de teste</h3>
      {onAdd && <button type="button" className="secondary-button" disabled={!canAdd} aria-expanded={showForm && editing === 'new'}
        aria-controls={formID} onClick={() => openCase()}>
        <Icon name="plus"/> Adicionar teste personalizado
      </button>}
    </div>
    {onAdd && !canAdd && <p className="quiet-note">Limite de 20 testes personalizados. Remova um caso para adicionar outro.</p>}
    {showForm && <form id={formID} ref={form} tabIndex={-1} className="custom-test glass" onSubmit={event => {
      event.preventDefault();
      const test = { inputs, expectedOutput: expected && finalLineBreak && !expected.endsWith('\n') ? expected + '\n' : expected };
      if (editing === 'new') onAdd?.(test);
      else if (editing) onEdit?.(editing, test);
      setEditing(null);
    }}>
      <TestCaseInputs inputs={inputs} onChange={setInputs}/>
      <label className="test-expected-output">Saída esperada<textarea value={expected}
        onChange={event => setExpected(event.target.value)}/></label>
      <label className="test-line-break"><input type="checkbox" checked={finalLineBreak}
        onChange={event => setFinalLineBreak(event.target.checked)}/> Incluir quebra de linha final, como no comando escreva</label>
      <div className="test-form-actions">
        <button type="submit" className="primary-button">Salvar teste</button>
        <button type="button" className="secondary-button" onClick={() => setEditing(null)}>Cancelar</button>
      </div>
    </form>}
    {tests.length > 0 && <p className="test-case-guidance">Executar usa as entradas de cada caso automaticamente. Adicione um teste personalizado para experimentar outros valores.</p>}
    {tests.length > 0 ? <div className="test-table">
      <div className="test-table-head"><span>Caso</span><span>Entradas</span><span>Saída esperada</span></div>
      {tests.map((item, index) => <div key={index}><span className="test-case-label"><span><i className="neutral-dot"/> Caso {index + 1}</span>
        {onRun && <button type="button" className="test-case-run" disabled={runDisabled} onClick={() => onRun(item)}>Testar caso {index + 1}</button>}
        {onEdit && index >= removableFrom && <button type="button" className="test-case-run" aria-label={`Editar caso ${index + 1}`}
          onClick={() => openCase(item)}>Editar</button>}
        {onRemove && index >= removableFrom && <button type="button" className="test-case-run" aria-label={`Remover caso ${index + 1}`} onClick={() => onRemove(index)}>Remover</button>}</span>
        {item.inputs.length ? <ol className="test-case-values">{item.inputs.map((value, position) =>
          <li key={position}><pre>{value || '(texto vazio)'}</pre></li>)}</ol> : <pre>Sem entradas</pre>}
        <pre>{item.expectedOutput || '(saída vazia)'}</pre>
      </div>)}
    </div> : <p className="quiet-note">Escolha um desafio para ver os casos de teste.</p>}
  </div>;
}

export function ResultPreview({ evaluation, onTrace, traceBusy = false }: {
  evaluation: Evaluation; onTrace: (inputs: string[], outputLine?: number, caseNumber?: number) => void; traceBusy?: boolean;
}) {
  const [selected, setSelected] = useState<number | null>(null);
  const { outcomes, total, passed, phase, message, submitting } = evaluation;
  const complete = phase === 'finished' && passed === total;
  return <div className="results-preview">
    {phase === 'running' && <p className="quiet-note" role="status">{submitting ? 'Enviando e avaliando solução…' : 'Executando casos de teste…'}</p>}
    {message && <p className={phase === 'error' ? 'error-text' : 'quiet-note'} role={phase === 'error' ? 'alert' : 'status'}>{message}</p>}
    {phase === 'idle' && <p className="result-empty">Use Executar para rodar os casos do desafio.</p>}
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
          </div>}
          {item.status !== 'not_run' && <button type="button" className="case-trace-button" disabled={traceBusy}
            aria-label={`Ver passo a passo do caso ${index + 1}`}
            onClick={() => onTrace(item.inputs, item.firstDifference?.line, index + 1)}>
            {item.status === 'wrong_output' ? 'Reexecutar no passo a passo' : 'Ver passo a passo'} <Icon name="arrow"/>
          </button>}
          {item.status === 'wrong_output' && item.logicHints?.map((hint, i) =>
            <aside className="case-logic-hint" key={`${hint.code}-${hint.line}-${i}`}>
              <strong>Pista para investigar · linha {hint.line}</strong><p>{hint.message}</p>
            </aside>)}
        </div>}</div>;
      })}</div>
    </>}
  </div>;
}
