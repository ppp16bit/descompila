import { useEffect, useState } from 'react';
import { describeEvent, type ExecutionEvent } from '../../events';
import { eventTitle } from '../execution/event-title';
import { PreviewIcon as Icon } from './PreviewIcon';

export function ExecutionSteps({ events, locate }: { events: ExecutionEvent[]; locate?: (line: number, column: number) => void }) {
  const [step, setStep] = useState(0);
  useEffect(() => setStep(0), [events]);
  if (!events.length) return <p className="quiet-note">Os passos aparecerão após a execução.</p>;
  const index = Math.min(step, events.length - 1);
  const event = events[index];
  const first = Math.max(0, Math.min(index - 2, events.length - 5));
  return <div className="steps-preview">
    <div className="step-track">{events.slice(first, first + 5).map((_, offset) => {
      const number = first + offset + 1;
      return <button key={number} aria-label={'Passo ' + number} aria-pressed={index === number - 1} onClick={() => setStep(number - 1)}>{number}</button>;
    })}</div>
    <div className="step-explanation">
      <span className="eyebrow">Passo {index + 1} de {events.length}</span>
      <h3>{eventTitle(event.category)}</h3><p>{describeEvent(event)}</p>
      {locate && event.position.line > 0 && <button className="text-button" onClick={() => locate(event.position.line, event.position.column)}>
        Localizar no código <Icon name="arrow"/>
      </button>}
    </div>
    <div className="step-pagination">
      <button className="secondary-button" disabled={index === 0} onClick={() => setStep(index - 1)}>Anterior</button>
      <button className="secondary-button" disabled={index === events.length - 1} onClick={() => setStep(index + 1)}>Próximo <Icon name="arrow"/></button>
    </div>
  </div>;
}
