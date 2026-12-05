import { memo, useId, useState } from 'react';
import { useStepPlayback } from './visualizations/useStepPlayback';
import type { ExampleExplanation, TestCase } from '../challenges/api';
import { PreviewIcon } from './PreviewIcon';
import { ChallengeScene, challengeSceneStages } from './visualizations/ChallengeScene';
import './challenge-visual.css';

function Illustration({ number, example, visible }: { number: number; example: TestCase; visible: boolean }) {
  const stages = challengeSceneStages(number, example);
  const { step, last, reduced, playLabel, seek, togglePlay } = useStepPlayback(stages.length, visible);

  return <>
    <div className="challenge-illustration-frame">
      <ChallengeScene number={number} example={example} step={step}/>
    </div>
    {last > 0 && <>
      <div className="challenge-illustration-controls" role="group" aria-label="Controles da visualização">
        {!reduced && <button type="button" className="challenge-visual-play" aria-label={playLabel + ' visualização'}
          aria-disabled={step === last} onClick={togglePlay}>{playLabel}</button>}
        <button type="button" title="Etapa anterior" aria-label="Etapa anterior" aria-disabled={step === 0}
          onClick={() => { if (step > 0) seek(step - 1); }}><PreviewIcon name="back"/></button>
        <button type="button" title="Próxima etapa" aria-label="Próxima etapa" aria-disabled={step === last}
          onClick={() => { if (step < last) seek(step + 1); }}><PreviewIcon name="arrow"/></button>
        <button type="button" title="Reiniciar visualização" aria-label="Reiniciar visualização" onClick={() => seek(0)}>
          <PreviewIcon name="reset"/>
        </button>
      </div>
      <p className="challenge-visual-step" role="status" aria-atomic="true">
        Etapa {step + 1} de {stages.length} <span>{stages[step]}</span>
      </p>
    </>}
  </>;
}

export const ChallengeVisual = memo(function ChallengeVisual({
  cases, examples, visualization, visible = true, exampleIndex, onExampleChange,
}: {
  cases: readonly TestCase[];
  examples?: readonly ExampleExplanation[];
  visualization?: number;
  visible?: boolean;
  exampleIndex?: number;
  onExampleChange?: (index: number) => void;
}) {
  const [localIndex, setLocalIndex] = useState(0);
  const selected = exampleIndex ?? localIndex;
  const setSelected = onExampleChange ?? setLocalIndex;
  const [illustrated, setIllustrated] = useState(true);
  const id = useId();
  const position = Math.min(selected, Math.max(0, cases.length - 1));
  const example = cases[position];
  const explanation = examples?.[position];

  return <figure className="challenge-visual" aria-label="Exemplos do desafio">
    <figcaption><h2>{example ? 'Exemplo ilustrado' : 'Exemplos'}</h2></figcaption>
    {!example ? <p className="challenge-visual-empty">Sem exemplos disponíveis.</p> : <>
      {cases.length > 1 && <div className="challenge-example-tabs" role="tablist" aria-label="Exemplos do desafio">
        {cases.map((_, index) => <button type="button" key={index} role="tab" id={id + '-tab-' + index}
          aria-selected={position === index} aria-controls={id + '-panel'} tabIndex={position === index ? 0 : -1}
          onClick={() => setSelected(index)} onKeyDown={event => {
            const offset = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
            const next = event.key === 'Home' ? 0 : event.key === 'End' ? cases.length - 1
              : offset ? (index + offset + cases.length) % cases.length : null;
            if (next === null) return;
            event.preventDefault();
            setSelected(next);
            document.getElementById(id + '-tab-' + next)?.focus();
          }}>Exemplo {index + 1}</button>)}
      </div>}
      <div id={id + '-panel'} role={cases.length > 1 ? 'tabpanel' : undefined}
        aria-labelledby={cases.length > 1 ? id + '-tab-' + position : undefined} className="challenge-example-content">
        {visualization !== undefined && <div className="challenge-illustration">
          <button type="button" className="challenge-illustration-toggle" aria-expanded={illustrated}
            aria-controls={id + '-illustration'} onClick={() => setIllustrated(!illustrated)}>
            Visualização <PreviewIcon name="chevron"/>
          </button>
          <div id={id + '-illustration'} className="challenge-illustration-content" hidden={!illustrated}>
            <Illustration key={position} number={visualization} example={example} visible={illustrated && visible}/>
          </div>
        </div>}
        {visualization === undefined && explanation && <div className="challenge-explanation">
          <h3>{explanation.title}</h3>
          <p>{explanation.description}</p>
          {explanation.expression && <div className="challenge-expression" aria-label="Conta do exemplo">
            {explanation.expression.map((part, index) => <span key={index}>{part}</span>)}
          </div>}
          {explanation.sequence && <p className="challenge-expression">{explanation.sequence.join(' → ')}</p>}
        </div>}
        <div className="challenge-example-values">
          <section className="challenge-example-field">
            <h3>Entradas fornecidas</h3>
            {example.inputs.length === 0 ? <p className="challenge-no-inputs">Sem entradas.</p>
              : <ol className="challenge-case-inputs">{example.inputs.map((input, index) => <li key={index}>
                {input === '' ? <span className="challenge-empty-value">Texto vazio</span>
                  : /^\s+$/.test(input) && <span className="challenge-empty-value">Espaços em branco</span>}
                <pre>{input}</pre>
              </li>)}</ol>}
          </section>
          <section className="challenge-example-field is-output">
            <h3>Saída esperada</h3>
            {example.expectedOutput === '' && <p className="challenge-no-inputs">Saída vazia.</p>}
            <pre>{example.expectedOutput}</pre>
          </section>
        </div>
      </div>
    </>}
  </figure>;
});
