import { useId, useState } from 'react';
import type { ExampleExplanation, TestCase } from '../challenges/api';
import './challenge-visual.css';

/** Uses published cases as illustrations, never as execution events or editor content. */
const genericExample: ExampleExplanation = {
  title: 'Observe a transformação', description: 'Use o enunciado para entender como as entradas produzem a saída mostrada.',
};

export function ChallengeVisual({ cases, examples }: { cases: readonly TestCase[]; examples?: readonly ExampleExplanation[] }) {
  const [selected, setSelected] = useState(0);
  const id = useId(), position = Math.min(selected, Math.max(0, cases.length - 1));
  const example = cases[position];
  const explanation = examples?.[position] ?? genericExample;
  return <figure className="challenge-visual" aria-label="Exemplo ilustrado do desafio">
    <figcaption><h2>Exemplo ilustrado</h2>{cases.length > 0 && <span>{position + 1} de {cases.length}</span>}</figcaption>
    {!example ? <p className="challenge-visual-empty">Sem exemplos disponíveis.</p> : <>
      {cases.length > 1 && <div className="challenge-example-tabs" role="tablist" aria-label="Exemplos do desafio">
        {cases.map((_, index) => <button type="button" key={index} role="tab" id={`${id}-tab-${index}`} aria-selected={position === index} aria-controls={`${id}-panel`} tabIndex={position === index ? 0 : -1}
          onClick={() => setSelected(index)} onKeyDown={event => {
            if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
            event.preventDefault();
            const next = event.key === 'Home' ? 0 : event.key === 'End' ? cases.length - 1 : (index + (event.key === 'ArrowRight' ? 1 : -1) + cases.length) % cases.length;
            setSelected(next); document.getElementById(`${id}-tab-${next}`)?.focus();
          }}>Exemplo {index + 1}</button>)}
      </div>}
      <div id={`${id}-panel`} role={cases.length > 1 ? 'tabpanel' : undefined} aria-labelledby={cases.length > 1 ? `${id}-tab-${position}` : undefined} className="challenge-example-content">
        <div className="challenge-visual-flow">
          <section className="challenge-visual-node challenge-example-field">
            <span className="challenge-stage-number" aria-hidden="true">1</span>
            <h3>{example.inputs.length === 1 ? 'Entrada fornecida' : 'Entradas fornecidas'}</h3>
            {example.inputs.length === 0 ? <p className="challenge-no-inputs">Este exemplo não fornece entradas.</p> : <>
              <p className="challenge-stage-help">Use estes valores na ordem apresentada.</p>
              <ol className="challenge-case-inputs">{example.inputs.map((input, index) => <li key={index}>
                <span className="challenge-input-position">Entrada {index + 1}</span>
                {input === '' ? <span className="challenge-empty-value">Texto vazio</span> : /^\s+$/.test(input) && <span className="challenge-empty-value">Espaços em branco preservados</span>}
                <pre aria-label={input === '' ? `Entrada ${index + 1}: texto vazio` : `Entrada ${index + 1}`}>{input}</pre>
              </li>)}</ol>
            </>}
          </section>
          <section className="challenge-visual-node challenge-explanation">
            <span className="challenge-stage-number" aria-hidden="true">2</span>
            <h3>{explanation.title}</h3>
            <p>{explanation.description}</p>
            {explanation.expression && <div className="challenge-expression" aria-label="Conta do exemplo">{explanation.expression.map((part, index) => <span key={index} className={/^[+−×÷=<>≤≥→%]$/.test(part) ? 'is-operator' : undefined}>{part}</span>)}</div>}
            {explanation.sequence && <ol className="challenge-sequence" aria-label="Sequência do exemplo">{explanation.sequence.map((value, index) => <li key={index}><span>{value}</span></li>)}</ol>}
          </section>
          <section className="challenge-visual-node challenge-example-field is-output">
            <span className="challenge-stage-number" aria-hidden="true">3</span>
            <h3>Saída esperada</h3>
            {example.expectedOutput === '' && <span className="challenge-empty-value">Saída vazia</span>}
            <pre aria-label={example.expectedOutput === '' ? 'Saída esperada vazia' : 'Saída esperada'}>{example.expectedOutput}</pre>
          </section>
        </div>
        <p className="challenge-example-note">Preserve os espaços e as quebras de linha da saída.</p>
      </div>
    </>}
  </figure>;
}
