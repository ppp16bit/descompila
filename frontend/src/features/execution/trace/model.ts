import { describeEvent, type ExecutionEvent } from '../../../events';
import type { WalkthroughStep } from '../../challenges/walkthrough/model';
import { eventTitle } from '../event-title';
import { visualRows } from './visual-rows';
import { reconstructExecution } from './state';

export type ExecutionFrame = { start: number; end: number; primary: ExecutionEvent };
export type ExecutionVisual = { step: WalkthroughStep; output: string; outputClipped: boolean };

const expressionEvents = new Set(['unary_operation', 'binary_operation', 'short_circuit', 'element_read']);
const consequences = new Set(['declaration', 'assignment', 'element_write', 'output',
  'decision_condition', 'loop_condition', 'for_range', 'choice']);
const maxEventsPerFrame = 6;

function sameStatement(first: ExecutionEvent, next: ExecutionEvent) {
  const scopes = first.scopePath ?? [];
  const nextScopes = next.scopePath ?? [];
  return first.position.line > 0 && first.position.line === next.position.line &&
    scopes.length === nextScopes.length && scopes.every((scope, index) => scope === nextScopes[index]);
}

export function groupExecutionEvents(events: readonly ExecutionEvent[]): ExecutionFrame[] {
  const frames: ExecutionFrame[] = [];
  for (let start = 0; start < events.length;) {
    let end = start;
    // Combine a short, consecutive chain of operands and the instruction that
    // consumes their result. Branches, iterations, and errors stay observable.
    while (expressionEvents.has(events[end].category) &&
      end + 1 < events.length && end - start + 1 < maxEventsPerFrame) {
      const next = events[end + 1];
      if (!sameStatement(events[start], next) ||
        (!expressionEvents.has(next.category) && !consequences.has(next.category))) break;
      end++;
    }
    frames.push({ start, end, primary: events[end] });
    start = end + 1;
  }
  return frames;
}

export function buildExecutionVisual(events: readonly ExecutionEvent[], frame: ExecutionFrame): ExecutionVisual {
  const { rows, output, outputClipped } = reconstructExecution(events, frame.start, frame.end);
  return {
    step: {
      title: eventTitle(frame.primary.category),
      explanation: describeEvent(frame.primary),
      rows: [...events.slice(frame.start, frame.end + 1).flatMap(visualRows), ...rows],
    },
    output,
    outputClipped,
  };
}
