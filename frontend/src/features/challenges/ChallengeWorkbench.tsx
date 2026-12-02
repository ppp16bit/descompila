import { useEffect, useState } from 'react';
import type { Challenge, TestCase } from './api';
import { caseLabels, differenceLabels, type CaseOutcome, type OutputDifference } from './evaluation';
import { useEvaluation } from './useEvaluation';

function FirstDifference({ value }: { value: OutputDifference }) {
  return <div className="challenge-first-difference">
    <strong>Primeira diferença · linha {value.line}</strong>
    <p>{differenceLabels[value.kind]}</p>
    {value.kind !== 'line_break' && <div className="challenge-difference-values">
      <div><span>Esperado nesta linha</span><pre>{value.kind === 'extra' ? '(não havia outra linha)' : value.expected || '(linha vazia)'}</pre></div>
      <div><span>Seu programa mostrou</span><pre>{value.kind === 'missing' ? '(linha não exibida)' : value.received || '(linha vazia)'}</pre></div>
    </div>}
  </div>;
}

export function CaseResultCard({ item, index, onTrace, disabled = false }: {
  item: CaseOutcome; index: number; onTrace: (inputs: string[], outputLine?: number) => void; disabled?: boolean;
}) {
  return <article className={`challenge-case-result ${item.status === 'passed' ? 'case-passed' : 'case-failed'}`}>
    <h3>{item.status === 'passed' ? '✓' : '✗'} Caso {index + 1} · {caseLabels[item.status]}</h3>
    <span>Entradas usadas</span>{item.inputs.length ? <ol className="challenge-result-inputs">{item.inputs.map((value, inputIndex) => <li key={inputIndex}><span>Entrada {inputIndex + 1}</span><pre>{value || '(vazia)'}</pre></li>)}</ol> : <p>Nenhuma entrada.</p>}
    <div className="challenge-result-outputs"><div><span>Saída esperada</span><pre>{item.expectedOutput || '(saída vazia)'}</pre></div><div><span>Seu programa mostrou</span><pre>{item.output || '(saída vazia)'}</pre></div></div>
    {item.status === 'wrong_output' && item.firstDifference && <FirstDifference value={item.firstDifference}/>}
    {item.status === 'wrong_output' && item.logicHints?.map((hint, i) =>
      <aside className="challenge-logic-hint" key={`${hint.code}-${hint.line}-${i}`}>
        <strong>Pista para investigar · linha {hint.line}</strong><p>{hint.message}</p>
      </aside>)}
    {item.diagnostics.map((message, i) => <p className="ws-notice" key={i}>{message}</p>)}
    {item.status === 'wrong_output' && <button className="challenge-trace-action" disabled={disabled} onClick={() => onTrace(item.inputs, item.firstDifference?.line)}>Reexecutar este caso no passo a passo</button>}
  </article>;
}

export function ChallengeWorkbench({ challenge, source, tab, onTab, runExample, executionBusy = false }: {
  challenge: Challenge; source: string; tab: string; onTab: (tab: 'Resultado' | 'Casos de teste') => void;
  runExample: (inputs: string[], destination?: 'Console' | 'Passo a passo', outputLine?: number) => void; executionBusy?: boolean;
}) {
  const [custom, setCustom] = useState<TestCase[]>([]);
  const [selected, setSelected] = useState(0);
  const { state: evaluation, evaluate: runEvaluation, clear } = useEvaluation();
  const busy = evaluation.phase === 'running';
  const cases = [...challenge.testCases, ...custom];
  function updateCustom(patch: Partial<TestCase>) {
    const customIndex = selected - challenge.testCases.length;
    setCustom(items => items.map((item, index) => index === customIndex ? { ...item, ...patch } : item));
  }
  useEffect(clear, [source, custom, challenge.id]);

  function evaluate(submitting: boolean) {
    if (busy) return;
    onTab('Resultado');
    void runEvaluation(challenge.id, source, custom, submitting);
  }

  const current = cases[selected];
  const visible = ['Enunciado', 'Exemplos', 'Casos de teste', 'Resultado'].includes(tab);
  return <section hidden={!visible} className="challenge-workbench" aria-label="Testes do desafio">
    {tab === 'Enunciado' && <><h2>{challenge.title}</h2><p className="challenge-description">{challenge.description}</p></>}
    {tab === 'Exemplos' && <><h2>Exemplos</h2>{challenge.testCases.map((item, index) => <article key={index}><h3>Exemplo {index + 1}</h3><span>Entradas</span><pre>{item.inputs.length ? item.inputs.map(value => value === '' ? '(texto vazio)' : value).join('\n') : 'Nenhuma entrada'}</pre><span>Saída esperada</span><pre>{item.expectedOutput || '(saída vazia)'}</pre></article>)}</>}
    {tab === 'Casos de teste' && <>
      <h2>Casos de teste</h2>
      <div className="challenge-case-tabs">
        {cases.map((_, index) => <button key={index} aria-pressed={selected === index} onClick={() => setSelected(index)}>Caso {index + 1}</button>)}
      </div>
      {current && <>
        <h3>Entradas</h3>
        {current.inputs.length ? current.inputs.map((value, index) => <pre key={index}>{value === '' ? '(texto vazio)' : value}</pre>) : <p>Nenhuma entrada.</p>}
        <h3>Saída esperada</h3><pre>{current.expectedOutput || '(saída vazia)'}</pre>
        <button disabled={busy || executionBusy} onClick={() => runExample(current.inputs)}>Testar exemplo</button>
      </>}
      <button onClick={() => {
        setCustom(items => [...items, { inputs: [], expectedOutput: '' }]);
        setSelected(cases.length);
      }}>Adicionar teste personalizado</button>
      {selected >= challenge.testCases.length && current && <div className="challenge-custom">
        <p>Cada campo corresponde a uma leitura.</p>
        {current.inputs.map((value, index) => <label key={index}>
          Entrada {index + 1}
          <textarea value={value} onChange={event => updateCustom({ inputs: current.inputs.map((input, i) => i === index ? event.target.value : input) })}/>
        </label>)}
        <button onClick={() => updateCustom({ inputs: [...current.inputs, ''] })}>Adicionar entrada</button>
        <label>Saída esperada<textarea value={current.expectedOutput} onChange={event => updateCustom({ expectedOutput: event.target.value })}/></label>
      </div>}
    </>}
    {tab === 'Resultado' && <><h2>Resultado</h2><p role="status">{busy ? 'Avaliando casos…' : evaluation.phase === 'finished' ? 'Avaliação concluída' : 'Aguardando avaliação'}</p>{evaluation.outcomes.map((item, index) => <CaseResultCard key={index} item={item} index={index} disabled={busy || executionBusy} onTrace={(values, line) => runExample(values, 'Passo a passo', line)}/>)}</>}
    {evaluation.message && <p className="ws-notice" role={evaluation.phase === 'error' ? 'alert' : 'status'}>{evaluation.message}</p>}
    <div className="challenge-evaluation-actions"><button disabled={busy} onClick={() => void evaluate(false)}>Testar solução</button><button disabled={busy || challenge.status === 'archived'} onClick={() => void evaluate(true)}>Enviar solução</button></div>
    <p className="ws-help">Testar inclui os casos personalizados. Enviar registra uma tentativa com os casos do desafio.</p>
  </section>;
}
