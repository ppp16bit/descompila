import { useId, useLayoutEffect, useMemo, useState } from 'react';
import { Icon } from '../../components/ui/Icon';
import { describeEvent, executionStepFacts, type ExecutionEvent } from '../../events';
import { eventTitle } from './event-title';
import { findOutputStep } from './output-trace';
import type { ExecutionState } from './session';

const noEvents: readonly ExecutionEvent[] = [];

export function ExecutionSteps({ state, locate, active, targetOutputLine }: {
  state: ExecutionState; locate?: (line: number, column: number) => void; active: boolean;
  targetOutputLine?: number;
}) {
  const selectID = useId();
  const [selected, setSelected] = useState(0);
  const events = state.result?.events ?? noEvents;
  const source = state.snapshot?.source;
  const target = useMemo(() => targetOutputLine ? findOutputStep(events, targetOutputLine) : null,
    [events, targetOutputLine]);
  const lines = useMemo(() => source?.split(/\r?\n/), [source]);
  const options = useMemo(() => active && events.map((event, index) =>
    <option key={index} value={index}>{index + 1} · {eventTitle(event.category)}</option>
  ), [active, events]);
  useLayoutEffect(() => setSelected(target?.index ?? 0), [events, targetOutputLine]);

  if (!active) return null;
  if (events.length === 0) return <p className="execution-muted">
    {state.result ? 'Esta execução não registrou passos. Consulte os diagnósticos se ela foi interrompida.'
      : state.phase === 'running' ? 'Os passos aparecerão quando a execução terminar.' : 'Execute um programa para acompanhar seus passos.'}
  </p>;

  const index = Math.min(selected, events.length - 1);
  const event = events[index];
  const { line, column } = event.position;
  const location = Number.isInteger(line) && line > 0 && Number.isInteger(column) && column > 0;
  const sourceLine = location ? lines?.[line - 1] : undefined;
  const facts = executionStepFacts(event);
  const canLocate = locate && location;

  return <section className="execution-trace" aria-label="Passo a passo da execução">
    {targetOutputLine && target && <p className="execution-muted" role="status">
      {target.matched
        ? `O passo ${target.index + 1} gerou a linha ${targetOutputLine} da saída que ficou diferente.`
        : events[target.index]?.category === 'output'
          ? `A linha ${targetOutputLine} esperada não apareceu. O passo ${target.index + 1} foi o último a gerar saída.`
          : `A linha ${targetOutputLine} esperada não apareceu. O programa não gerou saída.`}
    </p>}
    <div className="execution-trace-toolbar">
      <div className="execution-trace-progress">
        <span>Passo {index + 1} de {events.length}</span>
        <progress value={index + 1} max={events.length} aria-label="Progresso no passo a passo"/>
      </div>
      <div className="execution-trace-nav">
        <label htmlFor={selectID} className="execution-trace-select">
          <span className="sr-only">Ir para um passo</span>
          <select id={selectID} value={index} onChange={event => setSelected(Number(event.target.value))}>
            {options}
          </select>
        </label>
        <div className="execution-trace-direction" aria-label="Navegar entre passos" role="group">
          <button type="button" className="execution-action execution-trace-previous"
            onClick={() => setSelected(index - 1)} disabled={index === 0}>
            <Icon name="chevron"/><span>Anterior</span>
          </button>
          <button type="button" className="execution-action execution-trace-next"
            onClick={() => setSelected(index + 1)} disabled={index + 1 === events.length}>
            <span>Próximo</span><Icon name="chevron"/>
          </button>
        </div>
      </div>
    </div>
    <article className="execution-trace-step" aria-live="polite" aria-atomic="true">
      <div className="execution-trace-explanation">
        <h3>{eventTitle(event.category)}</h3>
        <p>{describeEvent(event)}</p>
        {facts.length > 0 && <dl>{facts.map(fact => <div key={fact.label}>
          <dt>{fact.label}</dt><dd>{fact.value}</dd>
        </div>)}</dl>}
      </div>
      {(sourceLine !== undefined || canLocate) && <div className="execution-trace-source">
        {canLocate ? <button type="button" className="execution-action execution-locate"
          onClick={() => locate(line, column)}>Ir para a linha {line} <Icon name="arrow"/></button>
          : <span>Linha {line} do código executado</span>}
        {sourceLine !== undefined && <pre><code>{sourceLine}</code></pre>}
      </div>}
    </article>
  </section>;
}
