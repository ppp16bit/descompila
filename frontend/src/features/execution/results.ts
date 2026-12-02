import type { ExecutionResult } from '../../api';
import type { ExecutionState } from './session';
export const stages = [
	['lexicalDiagnostics', 'Caracteres'], ['syntacticDiagnostics', 'Escrita do código'],
	['semanticDiagnostics', 'Valores e variáveis'], ['runtimeDiagnostics', 'Durante a execução'],
] as const;
export function hasDiagnostics(result: ExecutionResult) { return stages.some(([key]) => result[key].length > 0); }
export function isWaitingForInput(state: ExecutionState) {
  return state.phase === 'finished' && state.result?.error?.code === 'input_exhausted';
}
export function resultLabel(result: ExecutionResult) {
  return result.succeeded ? 'Execução concluída' : result.cancelled ? 'Cancelamento confirmado pelo servidor' : 'Execução interrompida';
}
