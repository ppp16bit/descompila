import { pageQuery, type ResourcePage } from '../../lib/api/accountResources';
import { roomRequest } from '../../room-client';
import { roomExecutionDetails, type RoomExecutionStatus } from '../../room-execution-client';

export type RoomTarget = { roomId: string; title?: string; token: string };

function request<T>(target: RoomTarget, suffix: string, signal: AbortSignal) {
  return roomRequest<T>(`/api/rooms/${encodeURIComponent(target.roomId)}${suffix}`, {
    headers: { Authorization: `Bearer ${target.token}` }, signal, cache: 'no-store',
  });
}

export function executionHistory(target: RoomTarget, offset: number, signal: AbortSignal) {
  return request<ResourcePage<RoomExecutionStatus>>(target, '/history?' + pageQuery(offset), signal);
}

export async function historicalExecution(target: RoomTarget, executionId: string, signal: AbortSignal) {
  const value = roomExecutionDetails(await request(target, '/executions/' + encodeURIComponent(executionId), signal));
  if (value.status.id !== executionId) throw new Error('Não foi possível consultar esta execução.');
  return value;
}
