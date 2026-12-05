import { useEffect, useId, useLayoutEffect, useMemo, type RefObject } from 'react';
import type { EditorView } from '@codemirror/view';
import { Icon } from '../../components/ui/Icon';
import type { ExecutionEvent } from '../../events';
import { WalkthroughBoard } from '../challenges/walkthrough/WalkthroughBoard';
import { setExecutionLine } from '../editor/execution-highlight';
import { useStepPlayback } from '../experience-preview/visualizations/useStepPlayback';
import { eventTitle } from './event-title';
import { findOutputStep } from './output-trace';
import type { ExecutionState } from './session';
import { StepControls } from './StepControls';
import { buildExecutionVisual, groupExecutionEvents } from './trace/model';

const noEvents: readonly ExecutionEvent[] = [];

export function ExecutionSteps({ state, locate, active, editor, sourceChanged, targetOutputLine, caseNumber }: {
  state: ExecutionState; locate?: (line: number, column: number) => void; active: boolean;
  editor?: RefObject<EditorView | null>; sourceChanged?: boolean; targetOutputLine?: number; caseNumber?: number;
}) {
  const selectID = useId();
  const events = state.result?.events ?? noEvents;
  const source = state.snapshot?.source;
  const partial = state.result?.traceTruncated;
  const frames = useMemo(() => groupExecutionEvents(events), [events]);
  const playback = useStepPlayback(frames.length, active);
  const { step, seek, pause } = playback;
  const target = useMemo(() => {
    const match = targetOutputLine ? findOutputStep(events, targetOutputLine) : null;
    if (!match) return null;
    return { ...match, frameIndex: frames.findIndex(frame => frame.end >= match.index) };
  }, [events, frames, targetOutputLine]);
  const lines = useMemo(() => source?.split(/\r?\n/), [source]);
  const options = useMemo(() => active && frames.map(({ primary }, index) =>
    <option key={index} value={index}>{index + 1} · {eventTitle(primary.category)}</option>
  ), [active, frames]);
  useLayoutEffect(() => seek(target?.frameIndex ?? 0), [frames, targetOutputLine, target, seek]);
  useEffect(() => {
    if (sourceChanged) pause();
  }, [sourceChanged, pause]);

  const index = Math.max(0, Math.min(step, frames.length - 1));
  const frame = frames[index];
  const visual = useMemo(() => active && frame ? buildExecutionVisual(events, frame) : null, [active, frame, events]);
  const { line, column } = frame?.primary.position ?? { line: 0, column: 0 };
  const location = Number.isInteger(line) && line > 0 && Number.isInteger(column) && column > 0;
  const sourceLine = location ? lines?.[line - 1] : undefined;

  useEffect(() => {
    if (!active || sourceChanged || !location || source === undefined || !editor) return;
    const view = editor.current;
    if (!view || view.state.doc.toString() !== source) return;
    view.dispatch({ effects: setExecutionLine.of(line) });
    return () => {
      if (editor.current === view) view.dispatch({ effects: setExecutionLine.of(null) });
    };
  }, [active, editor, location, line, source, sourceChanged]);

  if (!active) return null;
  if (!visual) return <p className="execution-muted" role="status">
    {partial ? 'O limite de coleta foi atingido antes de registrar um passo. Confira a saída no Console.'
      : state.result ? 'Esta execução não registrou passos. Consulte o Console para conferir o resultado.'
      : state.phase === 'running' ? 'Os passos aparecerão quando a execução terminar.' : 'Execute um programa para acompanhar seus passos.'}
  </p>;

  const canLocate = !sourceChanged && locate && location;
  return <section className="execution-trace" aria-label="Passo a passo da execução">
    {sourceChanged && <p className="execution-stale" role="status">
      O código mudou após esta execução. Os passos mostram a versão executada.
    </p>}
    {partial && <p className="execution-muted" role="status">
      O limite de coleta foi atingido. Confira no Console a saída disponível da execução.
    </p>}
    {targetOutputLine && target && <p className="execution-muted" role="status">
      {target.matched
        ? `O passo ${target.frameIndex + 1} gerou a linha ${targetOutputLine} da saída que ficou diferente.`
        : partial ? `O trecho registrado não inclui a linha ${targetOutputLine} da saída.`
        : events[target.index]?.category === 'output'
          ? `A linha ${targetOutputLine} esperada não apareceu. O passo ${target.frameIndex + 1} foi o último a gerar saída.`
          : `A linha ${targetOutputLine} esperada não apareceu. O programa não gerou saída.`}
    </p>}
    <div className="execution-trace-toolbar">
      <div className="execution-trace-progress">
        <span>{caseNumber !== undefined && `Caso ${caseNumber} · `}Passo {index + 1} de {frames.length}</span>
        <progress value={index + 1} max={frames.length} aria-label="Progresso no passo a passo"/>
      </div>
      <div className="execution-trace-nav">
        <label htmlFor={selectID} className="execution-trace-select">
          <span className="sr-only">Ir para um passo</span>
          <select id={selectID} value={index} onChange={event => seek(Number(event.target.value))}>
            {options}
          </select>
        </label>
        <StepControls playback={playback} nextLabel="Próximo" label="Navegar entre passos"/>
      </div>
    </div>
    <article className="execution-trace-step">
      <div className="execution-trace-explanation" aria-live="polite" aria-atomic="true">
        <h3>{visual.step.title}</h3>
        <p>{visual.step.explanation}</p>
      </div>
      {(sourceLine !== undefined || canLocate) && <div className="execution-trace-source">
        {canLocate ? <button type="button" className="execution-action execution-locate"
          onClick={() => locate(line, column)}>Ir para a linha {line} <Icon name="arrow"/></button>
          : <span>Linha {line} do código executado</span>}
        {sourceLine !== undefined && <pre><code>{sourceLine}</code></pre>}
      </div>}
      {visual.step.rows.length > 0 && <div className="execution-trace-board">
        <WalkthroughBoard key={index} frame={visual.step}/>
      </div>}
      {visual.output !== '' && <section className="execution-trace-output" aria-label="Saída até este passo">
        <span>Saída até este passo</span>
        <pre>{visual.output}</pre>
        {visual.outputClipped && <p>Parte da saída foi omitida nesta visualização.</p>}
      </section>}
    </article>
  </section>;
}
