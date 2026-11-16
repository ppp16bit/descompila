import { useState } from 'react';
import type { Simulation, TestCase } from './model';
import { PreviewIcon as Icon } from './PreviewIcon';
export type ResultTab = 'Console' | 'Testes' | 'Resultado' | 'Passo a passo' | 'Entradas';
export function ResultPreview({ run, tab, tests, onTests, onLocate, submitted }: {
  run: Simulation; tab: ResultTab; tests: TestCase[]; onTests: (value: TestCase[]) => void; onLocate: (line: number) => void; submitted: boolean;
}) {
  const [selected, setSelected] = useState<number | null>(null);
  const [custom, setCustom] = useState(false), [input, setInput] = useState(''), [expected, setExpected] = useState('');
  const [step, setStep] = useState(0);
  const steps = [
    { title: 'Uma variável para guardar o valor', text: 'valor é declarado com o tipo numero.', line: 2, value: 'var valor: numero' },
    { title: 'O programa recebe a entrada', text: 'leia recebe o valor 5.', line: 3, value: 'valor = 5' },
    { title: 'A operação transforma o valor', text: 'O valor é multiplicado por três.', line: 5, value: '5 × 3 = 15' },
    { title: 'O resultado aparece na saída', text: 'exiba produz o texto e uma quebra de linha.', line: 5, value: '15\n' },
  ];
  if (tab === 'Passo a passo') return <div className="steps-preview"><div className="step-track">{steps.map((item, i) => <button key={item.title} aria-label={`Passo ${i + 1}`} aria-pressed={step === i} onClick={() => setStep(i)}>{i + 1}</button>)}</div><div className="step-explanation"><span className="eyebrow">Passo {step + 1} de 4</span><h3>{steps[step].title}</h3><p>{steps[step].text}</p><pre>{steps[step].value}</pre><button className="text-button" onClick={() => onLocate(steps[step].line)}>Localizar no código <Icon name="arrow"/></button></div><div className="step-pagination"><button className="secondary-button" disabled={step === 0} onClick={() => setStep(v => v - 1)}>Anterior</button><button className="secondary-button" disabled={step === 3} onClick={() => setStep(v => v + 1)}>Próximo <Icon name="arrow"/></button></div></div>;
  if (tab === 'Testes') return <div className="tests-preview"><div className="result-intro"><div><h3>Pequenos testes, grandes descobertas.</h3><p>Explore as entradas do exemplo antes de testar.</p></div><button className="secondary-button" onClick={() => setCustom(v => !v)}><Icon name="plus"/> Adicionar teste personalizado</button></div><div className="test-table"><div className="test-table-head"><span>Caso</span><span>Entrada</span><span>Saída esperada</span></div>{tests.map((item, i) => <div key={item.id}><span><i className="neutral-dot"/> Caso {i + 1}</span><pre>{item.inputs.length ? item.inputs.join('\n') : 'Sem entrada'}</pre><pre>{item.expected}</pre></div>)}</div>{custom && <form className="custom-test glass" onSubmit={e => { e.preventDefault(); onTests([...tests, { id: Math.max(...tests.map(t => t.id), 0) + 1, inputs: [input], expected }]); setCustom(false); setInput(''); setExpected(''); }}><p>Uma entrada completa, inclusive vazia ou com várias linhas.</p><div><label>Entrada<textarea value={input} onChange={e => setInput(e.target.value)}/></label><label>Saída esperada<textarea value={expected} onChange={e => setExpected(e.target.value)}/></label></div><button className="primary-button">Adicionar teste</button></form>}</div>;
  const passed = run.cases.filter(item => item.status === 'passed').length;
  return <div className="results-preview">
    {!run.cases.length ? <div className="result-empty"><Icon name="challenge"/><h3>Veja o que sua ideia pode fazer.</h3><p>Use Testar solução para conferir os resultados.</p></div> : <>
      <div className="result-summary"><span className={`result-symbol ${passed === run.cases.length ? 'is-success' : 'is-failure'}`}><Icon name={passed === run.cases.length ? 'check' : 'alert'}/></span><div><h3>{passed === run.cases.length ? 'Um passo bem resolvido.' : 'Ainda há algo para descobrir.'}</h3><p>{passed} de {run.cases.length} casos aprovados</p></div></div>
      <div className="case-results">{run.cases.map((item, i) => <div className="case-row" key={item.id}><button onClick={() => setSelected(selected === item.id ? null : item.id)} aria-expanded={selected === item.id} className={item.status === 'passed' ? 'success-text' : 'error-text'}><Icon name={item.status === 'passed' ? 'check' : 'close'}/><span>Caso {i + 1} {item.status === 'passed' ? 'passou' : item.status === 'wrong_output' ? 'falhou' : 'foi interrompido'}</span><span className="case-action">{selected === item.id ? 'Recolher' : 'Ver resultado'} <Icon name="chevron"/></span></button>{(selected === item.id || item.status !== 'passed') && <div className="case-comparison"><div><span>Saída esperada</span><pre>{item.expected || '(vazia)'}</pre></div><div><span>Saída recebida</span><pre className={item.status === 'passed' ? 'success-text' : 'error-text'}>{item.output || '(sem saída)'}</pre></div></div>}</div>)}</div>
    </>}
  </div>;
}
