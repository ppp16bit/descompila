import type { ExecutionPayload } from '../../execution';

export function snapshotChanges(snapshot: ExecutionPayload | null, source: string, inputs?: readonly string[]) {
  return {
    source: snapshot !== null && snapshot.source !== source,
    inputs: snapshot !== null && inputs !== undefined &&
      (snapshot.inputs.length !== inputs.length || snapshot.inputs.some((value, index) => value !== inputs[index])),
  };
}
