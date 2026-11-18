import { expect, test } from 'bun:test';
import { explainChallengeExample as explain } from '../src/features/challenges/exampleExplanation';
import type { TestCase } from '../src/features/challenges/api';

test('explica cálculos somente quando correspondem ao caso publicado', () => {
  const cases = [
    ['Somando dois números', ['2', '3'], '5\n', ['2', '+', '3', '=', '5']],
    ['Dobro de um número', ['5'], '10', ['5', '×', '2', '=', '10']],
    ['Triplo de um número', ['8'], '24\n', ['8', '×', '3', '=', '24']],
    ['Maior de dois números', ['8', '3'], '8\n', ['8', '>', '3']],
    ['Maior de dois números', ['4', '4'], '4\n', ['4', '=', '4']],
    ['Média de notas', ['7', '8', '9'], '8\n', ['(', '7', '+', '8', '+', '9', ')', '÷', '3', '=', '8']],
    ['Par ou ímpar', ['5'], 'ímpar\n', ['5', '=', '2', '×', '2', '+', '1']],
    ['Par ou ímpar', ['8'], 'par\n', ['8', '=', '2', '×', '4', '+', '0']],
  ] as const;
  for (const [title, inputs, expectedOutput, expression] of cases) {
    expect(explain(title, { inputs: [...inputs], expectedOutput }).expression).toEqual(expression);
    for (const invalid of ['outra regra\n', ' ' + expectedOutput, expectedOutput + '\n\n']) {
      expect(explain(title, { inputs: [...inputs], expectedOutput: invalid }).title).toBe('Observe a transformação');
    }
  }
});

test('somas e fatorial ilustram valores concretos sem executar uma solução', () => {
  const sum = explain('Soma até N', { inputs: ['5'], expectedOutput: '15\n' });
  expect(sum.sequence).toEqual(['1', '2', '3', '4', '5']);
  expect(sum.expression?.at(-1)).toBe('15');
  const even = explain('Soma dos pares', { inputs: ['10'], expectedOutput: '30\n' });
  expect(even.sequence).toEqual(['2', '4', '6', '8', '10']);
  expect(even.expression?.at(-1)).toBe('30');
  expect(explain('Soma dos pares', { inputs: ['1'], expectedOutput: '0\n' }).description).toContain('não há números pares');
  expect(explain('Fatorial', { inputs: ['5'], expectedOutput: '120\n' }).expression).toEqual(['1', '×', '2', '×', '3', '×', '4', '×', '5', '=', '120']);
  expect(explain('Fatorial', { inputs: ['0'], expectedOutput: '1\n' }).expression).toEqual(['0!', '=', '1']);
});

test('mensagens e valores publicados não recebem nomes ou tipos presumidos', () => {
  const message: TestCase = { inputs: [], expectedOutput: '  Boa tarde, á 😀!\n' };
  const greeting = explain('Olá, mundo', message);
  expect(greeting.title).toBe('Mostre a mensagem');
  expect(greeting.description).toContain('mensagem da saída esperada');
  expect(greeting.description).not.toContain('Olá, mundo');
  expect(message.expectedOutput).toBe('  Boa tarde, á 😀!\n');
  expect(explain('Olá, mundo', { inputs: [], expectedOutput: '' }).description).toContain('saída vazia');
  const variables = explain('Variáveis e tipos', { inputs: [], expectedOutput: '  10  \nAna 😀\nverdadeiro\n' });
  expect(variables.title).toBe('Observe cada linha');
  expect(variables.sequence).toEqual(['  10  ', 'Ana 😀', 'verdadeiro']);
  expect(variables.description).toContain('3 linhas');
  expect(variables.description).not.toMatch(/idade|nome|numero|texto|logico/);
  expect(explain('Variáveis e tipos', { inputs: [], expectedOutput: '\n\n' }).description).toContain('2 linhas');
  expect(explain('Variáveis e tipos', { inputs: [], expectedOutput: '\n\n' }).sequence).toBeUndefined();
  expect(explain('Variáveis e tipos', { inputs: ['1'], expectedOutput: '1\n2\n' }).title).toBe('Observe a transformação');
  expect(explain('Variáveis e tipos', { inputs: [], expectedOutput: '1\n' }).title).toBe('Observe a transformação');
});

test('primalidade só é ilustrada quando a classificação publicada corresponde', () => {
  for (const value of [2, 7, 997]) {
    const example = { inputs: [String(value)], expectedOutput: 'primo\n' };
    const explanation = explain('Número primo', example);
    expect(explanation.sequence).toEqual(['1', String(value)]);
    expect(explanation.description).toContain('exatamente dois divisores');
    expect(explain('Número primo', { ...example, expectedOutput: 'não primo\n' }).title).toBe('Observe a transformação');
  }
  for (const value of [8, 9, 1_000_000]) {
    const explanation = explain('Número primo', { inputs: [String(value)], expectedOutput: 'não primo\n' });
    expect(explanation.title).toBe('Veja um divisor além de um');
    const [number, , factor, , quotient] = explanation.expression!;
    expect(Number(factor)).toBeGreaterThan(1);
    expect(Number(factor)).toBeLessThan(value);
    expect(Number(factor) * Number(quotient)).toBe(Number(number));
    expect(explain('Número primo', { inputs: [String(value)], expectedOutput: 'primo\n' }).title).toBe('Observe a transformação');
  }
  for (const value of [0, 1]) {
    expect(explain('Número primo', { inputs: [String(value)], expectedOutput: 'não primo' }).expression).toEqual([String(value), '<', '2']);
  }
  for (const value of ['-7', '7.5', '1000001', '1000000000000000000000000']) {
    expect(explain('Número primo', { inputs: [value], expectedOutput: 'não primo\n' }).title).toBe('Observe a transformação');
  }
  expect(explain('Número primo', { inputs: ['7'], expectedOutput: 'primo\n\n' }).title).toBe('Observe a transformação');
});

test('repetições conferem a sequência inteira antes de ilustrá-la', () => {
  const table: TestCase = { inputs: ['3'], expectedOutput: '3\n6\n9\n12\n15\n18\n21\n24\n27\n30\n' };
  expect(explain('Tabuada', table).sequence).toEqual(['3', '6', '9', '12', '15', '18', '…', '30']);
  expect(explain('Tabuada', { ...table, expectedOutput: table.expectedOutput.replace('24', '99') }).title).toBe('Observe a transformação');
  expect(explain('Contagem regressiva', { inputs: ['3'], expectedOutput: '3\n2\n1\n0\n' }).sequence).toEqual(['3', '2', '1', '0']);
  expect(explain('Contagem regressiva', { inputs: ['3'], expectedOutput: '3\n2\n1\n' }).title).toBe('Observe a transformação');
  expect(explain('Sequência de Fibonacci', { inputs: ['6'], expectedOutput: '0\n1\n1\n2\n3\n5\n' }).sequence).toEqual(['0', '1', '1', '2', '3', '5']);
  expect(explain('Sequência de Fibonacci', { inputs: ['6'], expectedOutput: '1\n1\n2\n3\n5\n8\n' }).title).toBe('Observe a transformação');
});

test('a inversão mantém textos vazios, espaços, Unicode e linhas sem normalização', () => {
  const cases = [
    { inputs: ['4', '9'], expectedOutput: '9\n4\n' },
    { inputs: ['', 'á 😀'], expectedOutput: 'á 😀\n\n' },
    { inputs: ['  ', 'outro\ntexto'], expectedOutput: 'outro\ntexto\n  \n' },
  ];
  for (const example of cases) {
    const before = structuredClone(example);
    expect(explain('Troca de valores', example).title).toBe('Inverta a ordem');
    expect(example).toEqual(before);
  }
  expect(explain('Troca de valores', cases[0]).sequence).toEqual(['9', '4']);
  expect(explain('Troca de valores', cases[2]).sequence).toBeUndefined();
  expect(explain('Troca de valores', { inputs: ['a', 'b'], expectedOutput: 'a\nb\n' }).title).toBe('Observe a transformação');
});

test('não deduz idade mínima, faixas de notas nem regras por títulos desconhecidos', () => {
  for (const title of ['Pode participar?', 'Nota e conceito', 'Um desafio criado por outra pessoa']) {
    const explanation = explain(title, { inputs: ['20'], expectedOutput: 'pode participar\n' });
    expect(explanation.title).toBe('Observe a transformação');
    expect(explanation.expression).toBeUndefined();
    expect(explanation.sequence).toBeUndefined();
    expect(explanation.description).not.toMatch(/18|idade mínima|aprovad|nota mínima/);
  }
  expect(explain('Olá, mundo', { inputs: [], expectedOutput: 'Olá, mundo\n' }).description).toContain('não fornece entradas');
  expect(explain('Outro', { inputs: [''], expectedOutput: '' }).description).toContain('Use a entrada');
});

test('dados grandes ou não numéricos não criam sequências ou cálculos ilimitados', () => {
  const titles = ['Fatorial', 'Sequência de Fibonacci', 'Contagem regressiva', 'Soma até N', 'Soma dos pares', 'Tabuada', 'Par ou ímpar'];
  for (const title of titles) for (const input of ['100000000000000000000000000000000000', 'Infinity', 'NaN', '', '  ', 'á\n😀', '1e1000']) {
    expect(explain(title, { inputs: [input], expectedOutput: '0\n' }).title).toBe('Observe a transformação');
  }
  expect(explain('Fatorial', { inputs: ['100'], expectedOutput: '0\n' }).title).toBe('Observe a transformação');
  expect(explain('Sequência de Fibonacci', { inputs: ['10000'], expectedOutput: '0\n' }).title).toBe('Observe a transformação');
  const large = explain('Soma até N', { inputs: ['1000000'], expectedOutput: '500000500000\n' });
  expect(large.sequence).toHaveLength(8);
  expect(large.sequence?.at(-1)).toBe('1000000');
});

test('coleções usadas na ilustração não compartilham nem modificam entradas do caso', () => {
  const example: TestCase = { inputs: ['2', '3'], expectedOutput: '5\n' };
  const before = structuredClone(example), first = explain('Somando dois números', example), second = explain('Somando dois números', example);
  expect(first.expression).not.toBe(second.expression);
  expect(example).toEqual(before);
  expect(explain('Somando dois números', { inputs: ['2', '3'], expectedOutput: '5\n\n' }).title).toBe('Observe a transformação');
});
