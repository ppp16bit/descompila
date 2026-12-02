import { describe, expect, test } from 'bun:test';
import {
  createExecutionPayload,
  inputValues,
  MAX_INPUT_BYTES,
  MAX_INPUTS,
  MAX_TOTAL_INPUT_BYTES,
  moveProgramInput,
  RequestSequence,
  utf8Bytes,
  validateExecutionPayload,
  type ProgramInput,
} from '../src/execution';

function item(id: number, value: string): ProgramInput {
  return { id, value };
}

describe('entradas da execução', () => {
  test('distingue nenhuma entrada de uma entrada vazia', () => {
    expect(createExecutionPayload('escreva 1', [])).toEqual({ source: 'escreva 1', inputs: [] });
    expect(createExecutionPayload('leia nome', [item(1, '')])).toEqual({ source: 'leia nome', inputs: [''] });
  });

  test('preserva o conteúdo e reordena sem trocar identidades', () => {
    const original = [item(10, '  Olá\n'), item(20, ''), item(30, '世界')];
    const moved = moveProgramInput(original, 30, -1);
    expect(moved.map(({ id }) => id)).toEqual([10, 30, 20]);
    expect(inputValues(moved)).toEqual(['  Olá\n', '世界', '']);
    expect(original.map(({ id }) => id)).toEqual([10, 20, 30]);
  });

  test('conta bytes UTF-8, não unidades UTF-16', () => {
    expect(utf8Bytes('a')).toBe(1);
    expect(utf8Bytes('á')).toBe(2);
    expect(utf8Bytes('🙂')).toBe(4);
    const exact = 'á'.repeat(MAX_INPUT_BYTES / 2);
    expect(validateExecutionPayload({ source: '', inputs: [exact] })).toBeNull();
    expect(validateExecutionPayload({ source: '', inputs: [`${exact}á`] })?.code).toBe('input_too_large');
  });

  test('valida quantidade e soma das entradas', () => {
    expect(validateExecutionPayload({ source: '', inputs: Array(MAX_INPUTS + 1).fill('') })?.code)
      .toBe('too_many_inputs');
    const exactTotal = Array(MAX_TOTAL_INPUT_BYTES / MAX_INPUT_BYTES).fill('x'.repeat(MAX_INPUT_BYTES));
    expect(validateExecutionPayload({ source: '', inputs: exactTotal })).toBeNull();
    expect(validateExecutionPayload({ source: '', inputs: [...exactTotal, 'x'] })?.code)
      .toBe('inputs_too_large');
  });
});

describe('proteção de respostas', () => {
  test('invalida uma resposta depois de edição ou nova execução', () => {
    const sequence = new RequestSequence();
    const first = sequence.start();
    sequence.invalidate();
    expect(sequence.isCurrent(first)).toBe(false);
    const second = sequence.start();
    const third = sequence.start();
    expect(sequence.isCurrent(second)).toBe(false);
    expect(sequence.isCurrent(third)).toBe(true);
  });
});
