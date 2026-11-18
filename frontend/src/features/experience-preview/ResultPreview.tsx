import { useState } from 'react';
import type { TestCase } from '../challenges/api';
import { caseLabels } from '../challenges/evaluation';
import type { Evaluation } from '../challenges/useEvaluation';
import { PreviewIcon as Icon } from './PreviewIcon';

export type ResultTab = 'Console' | 'Testes' | 'Resultado' | 'Passo a passo' | 'Entradas';

export function TestsPreview({ tests, onAdd }: { tests: TestCase[]; onAdd?: (test: TestCase) => void }) {
  const [custom, setCustom] = useState(false);
  const [inputs, setInputs] = useState<string[]>([]);
  const [expected, setExpected] = useState('');
  return <div className="tests-preview">
    <div className="result-intro"><h3>Casos de teste</h3>
      {onAdd && <button className="secondary-button" onClick={() => setCustom(value => !value)}>
        <Icon name="plus"/> Adicionar teste personalizado
      </button>}
    </div>
    {tests.length > 0 ? <div className="test-table">
      <div className="test-table-head"><span>Caso</span><span>Entrada</span><span>Saída esperada</span></div>
      {tests.map((item, index) => <div key={index}><span><i className="neutral-dot"/> Caso {index + 1}</span>
        <pre>{item.inputs.length ? item.inputs.map(value => value || '(entrada vazia)').join('\n') : 'Sem entrada'}</pre>
        <pre>{item.expectedOutput || '(saída vazia)'}</pre>
      </div>)}
    </div> : <p className="quiet-note">Escolha um desafio para ver os casos de teste.</p>}
    {custom && onAdd && <form className="custom-test glass" onSubmit={event => {
      event.preventDefault();
      onAdd({ inputs, expectedOutput: expected });
      setInputs([]); setExpected(''); setCustom(false);
    }}>
      <p>Cada entrada corresponde a uma leitura.</p>
      {inputs.map((value, index) => <label key={index}>Entrada {index + 1}<textarea value={value}
        onChange={event => setInputs(items => items.map((item, i) => i === index ? event.target.value : item))}/></label>)}
      <button type="button" className="secondary-button" onClick={() => setInputs(items => [...items, ''])}>Adicionar entrada</button>
      <label>Saída esperada<textarea value={expected} onChange={event => setExpected(event.target.value)}/></label>
      <button className="primary-button">Adicionar teste</button>
    </form>}
  </div>;
}

export function ResultPreview({ evaluation }: { evaluation: Evaluation }) {
  const [selected, setSelected] = useState<number | null>(null);
  const { outcomes, total, phase, message, submitting } = evaluation;
  const passed = outcomes.filter(item => item.status === 'passed').length;
  const complete = phase === 'finished' && passed === total;
  return <div className="results-preview">
    {phase === 'running' && <p className="quiet-note" role="status">{submitting ? 'Enviando e avaliando solução…' : 'Executando casos de teste…'}</p>}
    {message && <p className={phase === 'error' ? 'error-text' : 'quiet-note'} role={phase === 'error' ? 'alert' : 'status'}>{message}</p>}
    {phase === 'idle' && <p className="result-empty">Use Testar solução para conferir os resultados.</p>}
    {outcomes.length > 0 && <>
      <div className="result-summary">
        <span className={'result-symbol ' + (complete ? 'is-success' : 'is-failure')}><Icon name={complete ? 'check' : 'challenge'}/></span>
        <div><h3>{passed} de {total} casos aprovados</h3></div>
      </div>
      <div className="case-results">{outcomes.map((item, index) => {
        const open = selected === index || (selected === null && item.status !== 'passed');
        const appearance = item.status === 'passed' ? 'success-text' : 'error-text';
        return <div className="case-row" key={index}><button
          onClick={() => setSelected(open ? -1 : index)} aria-expanded={open} className={appearance}>
          <Icon name={item.status === 'passed' ? 'check' : 'close'}/><span>Caso {index + 1} {caseLabels[item.status]}</span>
          <span className="case-action">{open ? 'Recolher' : 'Ver resultado'} <Icon name="chevron"/></span>
        </button>{open && <div className="case-comparison">
          <div><span>Saída esperada</span><pre>{item.expectedOutput || '(saída vazia)'}</pre></div>
          <div><span>Saída recebida</span><pre className={appearance}>{item.output || '(sem saída)'}</pre>
          {item.diagnostics.map((diagnostic, i) => <p key={i}>{diagnostic}</p>)}</div>
        </div>}</div>;
      })}</div>
    </>}
  </div>;
}
