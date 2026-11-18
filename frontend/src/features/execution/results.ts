import type { ExecutionResult } from '../../api';
export const stages = [
  ['lexicalDiagnostics', 'Léxico'], ['syntacticDiagnostics', 'Sintaxe'],
  ['semanticDiagnostics', 'Semântica'], ['runtimeDiagnostics', 'Execução'],
] as const;
export function hasDiagnostics(result: ExecutionResult) { return stages.some(([key]) => result[key].length > 0); }
export function resultLabel(result: ExecutionResult) {
  return result.succeeded ? 'Execução concluída' : result.cancelled ? 'Cancelamento confirmado pelo servidor' : 'Execução interrompida';
}
