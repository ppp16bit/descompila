import * as Y from 'yjs';

function object(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
function identifier(value: unknown): boolean {
  return object(value) && Number.isSafeInteger(value.client) && Number.isSafeInteger(value.clock)
    && (value.client as number) >= 0 && (value.clock as number) >= 0;
}
function relativePosition(value: unknown): value is Parameters<typeof Y.createRelativePositionFromJSON>[0] {
  return object(value)
    && (typeof value.tname === 'string' || identifier(value.type))
    && (value.item === undefined || value.item === null || identifier(value.item))
    && (value.assoc === undefined || Number.isSafeInteger(value.assoc));
}

/** Resolve server-associated presence, never a display name or a Yjs client ID guess. */
export function participantCursor(doc: Y.Doc, states: Iterable<unknown>, participantId: string): number | null {
  const source = doc.getText('source');
  for (const state of states) {
    if (!object(state) || !object(state.user) || state.user.participantId !== participantId
      || !object(state.cursor) || !relativePosition(state.cursor.head)) continue;
    try {
      const position = Y.createAbsolutePositionFromRelativePosition(Y.createRelativePositionFromJSON(state.cursor.head), doc);
      if (position?.type === source && position.index >= 0 && position.index <= source.length) return position.index;
    } catch {
      // Transient, malformed or not-yet-synchronized presence has no destination.
    }
  }
  return null;
}
