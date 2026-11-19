import { isExecutionResult, type ExecutionResult } from './api';
import type { ProgramInput } from './execution';

export type SharedInputs = { revision: number; inputs: string[] };
export type InputsDraft = { revision: number; items: ProgramInput[]; dirty: boolean; conflict: boolean };
export function inputsDraft(value: SharedInputs, nextId: () => number): InputsDraft {
  return { revision: value.revision, items: value.inputs.map(text => ({ id: nextId(), value: text })), dirty: false, conflict: false };
}
export function mergeInputs(draft: InputsDraft, remote: SharedInputs, nextId: () => number): InputsDraft {
  if (remote.revision <= draft.revision) return draft;
  if (draft.dirty) return { ...draft, conflict: true };
  return inputsDraft(remote, nextId);
}
export type RoomExecutionStatus = {
  id: string; state: 'running' | 'cancelling' | 'finished' | 'interrupted'; participantId: string; participantName: string;
  createdAt: string; finishedAt: string | null; cancellationReason?: string;
};
export type RoomExecutionDetails = {
  status: RoomExecutionStatus;
  snapshot: { source: string; sourceHash: string; inputs: string[]; inputsRevision: number };
  result: ExecutionResult | null;
};
export function roomExecutionDetails(value: unknown): RoomExecutionDetails {
  const v = value as RoomExecutionDetails | null;
  if (!v || typeof v.status?.id !== 'string' || typeof v.snapshot?.source !== 'string' ||
      !Array.isArray(v.snapshot.inputs) || !v.snapshot.inputs.every(item => typeof item === 'string') ||
      (v.result !== null && !isExecutionResult(v.result))) throw new Error('Resposta de execução compartilhada inválida.');
  return v;
}

// A response for a previous ID cannot replace the selected execution.
export class RoomResultSelection {
  id: string | null = null;
  details: RoomExecutionDetails | null = null;
  select(id: string | null) {
    if (id !== this.id) { this.id = id; this.details = null; }
  }
  receive(details: RoomExecutionDetails): boolean {
    if (details.status.id !== this.id) return false;
    this.details = details;
    return true;
  }
}
