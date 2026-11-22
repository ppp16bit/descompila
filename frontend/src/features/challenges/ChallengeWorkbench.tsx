import { useEffect, useState } from 'react';
import type { Challenge, TestCase } from './api';
import { caseLabels } from './evaluation';
import { useEvaluation } from './useEvaluation';

export function ChallengeWorkbench({ challenge, source, tab, onTab, runExample }: {
  challenge: Challenge; source: string; tab: string; onTab: (tab: 'Resultado' | 'Casos de teste') => void;
  runExample: (inputs: string[]) => void;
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
        <button disabled={busy} onClick={() => runExample(current.inputs)}>Executar exemplo</button>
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
    {tab === 'Resultado' && <><h2>Resultado</h2><p role="status">{busy ? 'Avaliando casos…' : evaluation.phase === 'finished' ? 'Avaliação concluída' : 'Aguardando avaliação'}</p>{evaluation.outcomes.map((item, index) => <article className={`challenge-case-result ${item.status === 'passed' ? 'case-passed' : 'case-failed'}`} key={index}><h3>{item.status === 'passed' ? '✓' : '✗'} Caso {index + 1} · {caseLabels[item.status]}</h3><span>Saída esperada</span><pre>{item.expectedOutput || '(saída vazia)'}</pre><span>Saída recebida</span><pre>{item.output || '(saída vazia)'}</pre>{item.diagnostics.map((message, i) => <p className="ws-notice" key={i}>{message}</p>)}</article>)}</>}
    {evaluation.message && <p className="ws-notice" role={evaluation.phase === 'error' ? 'alert' : 'status'}>{evaluation.message}</p>}
    <div className="challenge-evaluation-actions"><button disabled={busy} onClick={() => void evaluate(false)}>Testar solução</button><button disabled={busy || challenge.status === 'archived'} onClick={() => void evaluate(true)}>Enviar solução</button></div>
    <p className="ws-help">Testar inclui os casos personalizados. Enviar registra uma tentativa com os casos do desafio.</p>
  </section>;
}
