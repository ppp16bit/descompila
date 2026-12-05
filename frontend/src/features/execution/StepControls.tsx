import type { useStepPlayback } from '../experience-preview/visualizations/useStepPlayback';

export function StepControls({ playback, nextLabel, label }: {
  playback: ReturnType<typeof useStepPlayback>; nextLabel: 'Próxima' | 'Próximo'; label: string;
}) {
  const { step, last, reduced, playLabel, seek, togglePlay } = playback;
  return <div className="walkthrough-controls" role="group" aria-label={label}>
    <button type="button" className="execution-action" onClick={() => seek(step - 1)} disabled={step === 0}>Anterior</button>
    <button type="button" className="execution-action" onClick={() => seek(step + 1)} disabled={step >= last}>{nextLabel}</button>
    <button type="button" className="execution-action" onClick={() => seek(0)}>Reiniciar</button>
    {!reduced && <button type="button" className="execution-action" onClick={togglePlay} aria-disabled={step >= last}>{playLabel}</button>}
  </div>;
}
