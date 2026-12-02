import type { ExecutionEvent } from '../../events';

export type OutputStep = { index: number; matched: boolean };

export function findOutputStep(events: readonly ExecutionEvent[], outputLine: number): OutputStep | null {
  if (!events.length || !Number.isInteger(outputLine) || outputLine < 1) return null;
  let nextLine = 1;
  let lastOutput = -1;
  for (let index = 0; index < events.length; index++) {
    const event = events[index];
    if (event.category !== 'output') continue;
    lastOutput = index;
    const data = event.data;
    const text = data && typeof data === 'object' && 'text' in data && typeof data.text === 'string'
      ? data.text : '';
    const newlines = text.match(/\n/g)?.length ?? 0;
    const lines = text ? newlines + (text.endsWith('\n') ? 0 : 1) : 1;
    if (outputLine < nextLine + lines) return { index, matched: true };
    nextLine += lines;
  }
  return { index: lastOutput >= 0 ? lastOutput : events.length - 1, matched: false };
}
