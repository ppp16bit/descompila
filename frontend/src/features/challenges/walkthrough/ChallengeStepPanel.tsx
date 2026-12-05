import { useId, useMemo, type ReactNode } from 'react';
import type { Challenge, TestCase } from '../api';
import { StepControls } from '../../execution/StepControls';
import { useStepPlayback } from '../../experience-preview/visualizations/useStepPlayback';
import { WalkthroughBoard } from './WalkthroughBoard';
import { walkthroughSteps } from './steps';
import type { WalkthroughSelection } from './useWalkthroughSelection';
import './walkthrough.css';

function Walkthrough({ number, example, active }: { number: number; example: TestCase; active: boolean }) {
  const frames = useMemo(() => walkthroughSteps(number, example), [number, example]);
  const playback = useStepPlayback(frames.length, active);
  const { step } = playback;
  const frame = frames[step];
  if (!active || !frame) return null;

  return <>
    <div className="execution-trace-progress walkthrough-progress">
      <span>Etapa {step + 1} de {frames.length}</span>
      <progress value={step + 1} max={frames.length} aria-label="Progresso do raciocínio guiado"/>
    </div>
    <article className="walkthrough-stage" aria-live="polite">
      <h3>{frame.title}</h3>
      <WalkthroughBoard key={step} frame={frame}/>
      <p>{frame.explanation}</p>
    </article>
    <StepControls playback={playback} nextLabel="Próxima" label="Etapas do raciocínio guiado"/>
  </>;
}

export function ChallengeStepPanel({ challenge, selection, active, children }: {
  challenge: Challenge | null;
  selection: WalkthroughSelection;
  active: boolean;
  children: ReactNode;
}) {
  const exampleID = useId();
  const number = challenge?.visualization;
  const example = challenge?.testCases[selection.index];
  if (!challenge || number === undefined || !example) return children;
  const guided = selection.mode === 'guided';
  const visible = active && guided;

  return <div className="challenge-step-panel" hidden={!active}>
    <div className="walkthrough-header">
      <div className="walkthrough-modes" role="group" aria-label="Como acompanhar os passos">
        <button type="button" className="execution-action" aria-pressed={guided}
          onClick={() => selection.selectMode('guided')}>Raciocínio guiado</button>
        <button type="button" className="execution-action" aria-pressed={!guided}
          onClick={() => selection.selectMode('execution')}>Minha execução</button>
      </div>
      {guided && challenge.testCases.length > 1 && <label htmlFor={exampleID} className="execution-trace-select walkthrough-example">
        <span className="sr-only">Exemplo público do raciocínio guiado</span>
        <select id={exampleID} value={selection.index} onChange={event => selection.selectExample(Number(event.target.value))}>
          {challenge.testCases.map((_, index) => <option value={index} key={index}>Exemplo {index + 1}</option>)}
        </select>
      </label>}
    </div>
    {visible && <p className="walkthrough-note">Uma forma de raciocinar com o exemplo do desafio.</p>}
    <Walkthrough key={`${challenge.id}:${challenge.updatedAt}:${selection.index}`} number={number} example={example} active={visible}/>
    {children}
  </div>;
}
