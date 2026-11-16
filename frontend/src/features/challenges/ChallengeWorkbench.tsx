import { useEffect, useRef, useState } from 'react';
import { isChallenge, type Challenge, type TestCase } from './api';
import { executeProgram } from '../../lib/api/execute';
import { isExecutionResult, type ExecutionResult } from '../../api';

type CaseOutcome = { status: string; output: string; diagnostics: string[] };
type Evaluation = { source: string; cases: TestCase[]; results: CaseOutcome[]; submitted: boolean };
function diagnosticMessages(result: ExecutionResult): string[] {
  return [...result.lexicalDiagnostics, ...result.syntacticDiagnostics, ...result.semanticDiagnostics, ...result.runtimeDiagnostics]
    .map(item => `Linha ${item.line}, coluna ${item.column}: ${item.message}`)
    .concat(result.error ? [result.error.message] : []);
}

export function ChallengeWorkbench({ challenge, source, tab, onTab, runExample }: {
  challenge: Challenge; source: string; tab: string; onTab: (tab: 'Resultado' | 'Casos de teste') => void;
  runExample: (inputs: string[]) => void;
}) {
  const [custom, setCustom] = useState<TestCase[]>([]);
  const [selected, setSelected] = useState(0);
  const [evaluation, setEvaluation] = useState<Evaluation | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const pending = useRef<AbortController | null>(null);
  const cases = [...challenge.testCases, ...custom];
  function updateCustom(patch: Partial<TestCase>) {
    const customIndex = selected - challenge.testCases.length;
    setCustom(items => items.map((item, index) => index === customIndex ? { ...item, ...patch } : item));
  }
  useEffect(() => () => pending.current?.abort(), []);
  useEffect(() => {
    pending.current?.abort();
    pending.current = null;
    setBusy(false);
    setEvaluation(null);
    setMessage('');
  }, [source, custom]);

  async function evaluate(submitted: boolean) {
    if (busy || pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    const snapshot = cases.map(item => ({ inputs: [...item.inputs], expectedOutput: item.expectedOutput }));
    setBusy(true);
    setMessage('');
    setEvaluation(null);
    onTab('Resultado');
    try {
      let results: CaseOutcome[];
      let evaluatedCases = snapshot;
      if (submitted) {
        const response = await fetch(`/api/challenges/${encodeURIComponent(challenge.id)}/attempts`, {
          method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ source }), signal: controller.signal,
        });
        const body = await response.json();
        if (!Array.isArray(body.results) || !isChallenge(body.snapshot) || body.source !== source || body.results.length !== body.snapshot.testCases.length) {
          throw new Error('Não foi possível enviar a solução. Tente novamente.');
        }
        results = body.results.map((item: Record<string, unknown>) => {
          const result = { ...item, events: [] };
          if (typeof item.status !== 'string' || !isExecutionResult(result)) throw new Error('Resposta de avaliação inválida.');
          return { status: item.status, output: result.output, diagnostics: diagnosticMessages(result) };
        });
        evaluatedCases = body.snapshot.testCases;
        if (!response.ok) setMessage('A avaliação foi interrompida. Os resultados disponíveis foram preservados.');
      } else {
        results = [];
        for (const item of snapshot) {
          controller.signal.throwIfAborted();
          const result: ExecutionResult = await executeProgram({ source, inputs: item.inputs }, controller.signal);
          if (!isExecutionResult(result)) throw new Error('Resposta de execução inválida.');
          results.push({ status: result.succeeded ? result.output === item.expectedOutput ? 'passed' : 'wrong_output' : 'execution_error', output: result.output, diagnostics: diagnosticMessages(result) });
          if (!controller.signal.aborted) setEvaluation({ source, cases: snapshot, results: [...results], submitted: false });
        }
      }
      if (!controller.signal.aborted) setEvaluation({ source, cases: evaluatedCases, results, submitted });
    } catch {
      if (!controller.signal.aborted) setMessage('Não foi possível concluir a avaliação. Confira sua conexão e tente novamente.');
    } finally {
      if (pending.current === controller) { setBusy(false); pending.current = null; }
    }
  }

  const current = cases[selected];
  const visible = ['Enunciado', 'Exemplos', 'Casos de teste', 'Resultado'].includes(tab);
  const labels: Record<string, string> = { passed: 'passou', wrong_output: 'falhou', execution_error: 'erro de execução', limit_exceeded: 'limite atingido', cancelled: 'cancelado', not_run: 'não executado' };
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
    {tab === 'Resultado' && <><h2>Resultado</h2><p role="status">{busy ? 'Avaliando casos…' : evaluation ? evaluation.submitted ? 'Solução enviada e avaliada' : 'Testes concluídos' : 'Aguardando execução'}</p>{evaluation?.results.map((item, index) => <article className={`challenge-case-result ${item.status === 'passed' ? 'case-passed' : 'case-failed'}`} key={index}><h3>{item.status === 'passed' ? '✓' : '✗'} Caso {index + 1} · {labels[item.status] || 'resultado indisponível'}</h3><span>Saída esperada</span><pre>{evaluation.cases[index]?.expectedOutput || '(saída vazia)'}</pre><span>Saída recebida</span><pre>{item.output || '(saída vazia)'}</pre>{item.diagnostics.map((message, i) => <p className="ws-notice" key={i}>{message}</p>)}</article>)}</>}
    {message && <p className="ws-notice" role="alert">{message}</p>}
    <div className="challenge-evaluation-actions"><button disabled={busy} onClick={() => void evaluate(false)}>Testar solução</button><button disabled={busy || challenge.status === 'archived'} onClick={() => void evaluate(true)}>Enviar solução</button></div>
    <p className="ws-help">Testar inclui os casos personalizados. Enviar registra uma tentativa com os casos do desafio.</p>
  </section>;
}
