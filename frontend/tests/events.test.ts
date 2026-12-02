import { describe, expect, test } from 'bun:test';
import { describeEvent, executionStepFacts, type ExecutionEvent } from '../src/events';
import { eventTitle } from '../src/features/execution/event-title';
import { findOutputStep } from '../src/features/execution/output-trace';

function event(category: string, data?: unknown): ExecutionEvent {
  return { category, position: { line: 1, column: 1 }, data };
}

const number = (value: number) => ({ type: 'numero', value });
const logical = (value: boolean) => ({ type: 'logico', value });
const text = (value: string) => ({ type: 'texto', value });

test('localiza a linha divergente no passo que a exibiu', () => {
  const events = [event('execution_started'), event('output', { text: 'um\ndois\n' }),
    event('assignment'), event('output', { text: 'três\n' }), event('execution_finished')];
  expect(findOutputStep(events, 1)).toEqual({ index: 1, matched: true });
  expect(findOutputStep(events, 2)).toEqual({ index: 1, matched: true });
  expect(findOutputStep(events, 3)).toEqual({ index: 3, matched: true });
  expect(findOutputStep(events, 4)).toEqual({ index: 3, matched: false });
  expect(findOutputStep([event('execution_started'), event('execution_finished')], 1))
    .toEqual({ index: 1, matched: false });
  expect(findOutputStep([], 1)).toBeNull();
});

describe('explicações de eventos', () => {
  test('para decrescente mantém intervalo, iterador, saídas e motivo de término', () => {
    const messages = [
      event('for_range', { iterator: 'i', start: number(5), end: number(1), step: number(-1), direction: 'decrescente' }),
      ...[5, 4, 3, 2, 1].flatMap((value, index) => [
        event('loop_iteration', { loop: 'para', iteration: index + 1, iterator: { name: 'i', value: number(value) } }),
        event('output', { value: number(value) }),
      ]),
      event('loop_exit', { loop: 'para', reason: 'intervalo_concluido', iterations: 5 }),
    ].map(describeEvent);
    expect(messages[0]).toBe('O laço “para” percorre i de 5 até 1, diminuindo 1 a cada repetição.');
    expect(messages[1]).toBe('1ª repetição: i vale 5.');
    expect(messages[2]).toBe('Exibiu 5.');
    expect(messages[9]).toBe('5ª repetição: i vale 1.');
    expect(messages[10]).toBe('Exibiu 1.');
    expect(messages[11]).toBe('O laço “para” terminou porque chegou ao fim do intervalo.');
  });

  test('declaração, atribuição, comparação e decisão mostram valores', () => {
    expect(describeEvent(event('declaration', { name: 'idade', type: 'numero', initialized: true, value: number(12) })))
      .toBe('A variável idade foi criada com o valor 12.');
    expect(describeEvent(event('declaration', { name: 'nome', type: 'texto', initialized: false })))
      .toBe('A variável nome foi criada, ainda sem valor.');
    expect(describeEvent(event('assignment', { name: 'idade', previousValue: number(12), value: number(13) })))
      .toBe('A variável idade agora vale 13.');
    expect(describeEvent(event('binary_operation', { operator: '>', operands: [number(13), number(10)], result: logical(true) })))
      .toBe('Comparação: 13 > 10 é verdadeiro.');
    expect(describeEvent(event('decision_condition', { branch: 'se', result: true })))
      .toBe('A condição do ramo “se” foi verdadeira.');
    expect(describeEvent(event('decision_branch', { branch: 'se' })))
      .toBe('O programa entrou no ramo “se”.');
  });

  test('operações, texto, leitura, pare e falhas têm frases próprias', () => {
    expect(describeEvent(event('binary_operation', { operator: '+', operands: [number(2), number(3)], result: number(5) })))
      .toBe('Operação: 2 + 3 = 5.');
    expect(describeEvent(event('output', { value: text('Olá') }))).toBe('Exibiu “Olá”.');
    expect(describeEvent(event('read_requested', { name: 'nome', type: 'texto' }))).toBe('O programa pediu um valor para nome.');
    expect(describeEvent(event('read_completed', { name: 'nome', value: text('Ana') }))).toBe('nome recebeu “Ana”.');
    expect(describeEvent(event('loop_break', { loop: 'para', iteration: 2 }))).toBe('O comando “pare” interrompeu o laço “para”.');
    expect(describeEvent(event('loop_exit', { loop: 'para', reason: 'pare', iterations: 2 }))).toBe('O laço “para” terminou por causa de “pare”.');
    expect(describeEvent(event('runtime_error', { message: 'Não é possível dividir um número por zero.' })))
      .toBe('A execução parou: Não é possível dividir um número por zero.');
  });

  test('passos da V2 identificam a posição, o caso, o laço e os valores da chamada', () => {
    const cell = { name: 'grade', indices: [1, 2], value: number(5) };
    expect(describeEvent(event('element_write', cell))).toBe('grade[1][2] recebeu 5.');
    expect(describeEvent(event('element_read', cell))).toBe('A consulta de grade[1][2] encontrou 5.');
    expect(describeEvent(event('choice', { selector: number(5), branch: 'caso' }))).toBe('O caso 5 foi escolhido.');
    expect(describeEvent(event('choice', { selector: number(8), branch: 'outro' }))).toContain('bloco “outro”');
    expect(describeEvent(event('choice', { selector: number(8), branch: 'nenhum' }))).toContain('Nenhum caso correspondeu a 8');
    expect(describeEvent(event('choice', { selector: number(8) }))).toBe('Evento de execução registrado.');
    expect(describeEvent(event('loop_break', { loop: 'enquanto', loopLine: 4 }))).toContain('“enquanto” da linha 4');
    expect(describeEvent(event('function_call', { name: 'dobro', arguments: [{ name: 'n', value: number(2) }] })))
      .toBe('Chamada de dobro(n = 2).');
    expect(describeEvent(event('function_return', { name: 'dobro', result: number(4) }))).toBe('dobro devolveu 4.');
    expect(describeEvent(event('function_return', { name: 'avisar' }))).toBe('A tarefa avisar terminou.');
    expect(eventTitle('function_call')).toBe('Chamada de função');
  });

  test('dados ausentes e categorias desconhecidas não viram fatos inventados', () => {
    expect(describeEvent(event('loop_iteration'))).toBe('Evento de execução registrado.');
    expect(describeEvent(event('future_category', { value: number(99) }))).toBe('Evento de execução registrado.');
    expect(executionStepFacts(event('future_category', { type: 'numero' }))).toEqual([]);
    expect(executionStepFacts(event('assignment', { value: text('José') }))).toEqual([]);
  });

  test('o passo a passo distingue valores anteriores e o efeito de condições', () => {
    expect(executionStepFacts(event('assignment', { previousValue: number(0), value: number(8) }))).toEqual([
      { label: 'Valor anterior', value: '0' }, { label: 'Novo valor', value: '8' },
    ]);
    expect(executionStepFacts(event('decision_condition', { branch: 'se', result: false })))
      .toEqual([{ label: 'Efeito', value: 'Pula este bloco' }]);
    expect(executionStepFacts(event('loop_condition', { loop: 'repita', result: true })))
      .toEqual([{ label: 'Efeito', value: 'Executa a próxima repetição' }]);
  });
});
