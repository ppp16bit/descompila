import { describe, expect, test } from 'bun:test';
import { apiErrorMessage, isExecutionResult, responseErrorMessage } from '../src/api';

const partialResult = {
  output: 'antes\n',
  lexicalDiagnostics: [],
  syntacticDiagnostics: [],
  semanticDiagnostics: [],
  runtimeDiagnostics: [],
  events: [{ category: 'read_requested', position: { line: 3, column: 6 } }],
  started: true,
  succeeded: false,
  cancelled: false,
  inputsConsumed: 1,
  inputsRemaining: 0,
  error: { code: 'input_exhausted', message: 'mensagem do servidor' },
};

describe('respostas da API', () => {
  test('aceita resultado parcial com contadores e input_exhausted', () => {
    expect(isExecutionResult(partialResult)).toBe(true);
    expect(apiErrorMessage(partialResult.error)).toContain('Faltou um valor');
    expect(apiErrorMessage(partialResult.error)).toContain('próximo valor');
  });

  test('diferencia erro simples de cota', () => {
    expect(responseErrorMessage(413, { code: 'too_many_inputs', message: 'genérica' }))
      .toContain('256 entradas');
    expect(responseErrorMessage(413, { code: 'input_too_large', message: 'genérica' }))
      .toContain('4.096 bytes');
    expect(responseErrorMessage(413, { code: 'inputs_too_large', message: 'genérica' }))
      .toContain('65.536 bytes');
  });

  test('rejeita como resultado completo uma resposta sem contadores', () => {
    const { inputsConsumed: _consumed, ...withoutCounter } = partialResult;
    expect(isExecutionResult(withoutCounter)).toBe(false);
  });

  test('aceita dicas opcionais e rejeita dicas incompletas', () => {
    const withHint = { ...partialResult, runtimeDiagnostics: [{ message: 'Erro', line: 1, column: 1,
      hint: { code: 'division_by_zero', message: 'Confira o divisor', example: 'escreva 10 / 2' } }] };
    expect(isExecutionResult(withHint)).toBe(true);
    expect(isExecutionResult({ ...withHint, runtimeDiagnostics: [{ ...withHint.runtimeDiagnostics[0], hint: { code: 1 } }] })).toBe(false);
  });
});
