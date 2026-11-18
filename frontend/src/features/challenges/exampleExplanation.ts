import type { TestCase } from './api';

export type ExampleExplanation = {
  title: string;
  description: string;
  expression?: readonly string[];
  sequence?: readonly string[];
};

// These are explanations of published examples, never execution traces or rules
// inferred from submitted code. A matching title alone cannot confirm a rule.
function matches(example: TestCase, value: string) {
  return example.expectedOutput === value || example.expectedOutput === value + '\n';
}
function numberInput(value: string): number | null {
  if (value.length > 24 || !/^[+-]?(?:\d+(?:\.\d+)?|\.\d+)$/.test(value)) return null;
  const number = Number(value);
  return Number.isFinite(number) && Math.abs(number) <= 1_000_000 ? number : null;
}
function numbers(example: TestCase, count: number): number[] | null {
  if (example.inputs.length !== count) return null;
  const values = example.inputs.map(numberInput);
  return values.every((value): value is number => value !== null) ? values : null;
}
function outputMatches(example: TestCase, values: readonly number[]) {
  return values.length > 0 && values.every(Number.isFinite) && matches(example, values.join('\n'));
}
function shortSequence(values: readonly (number | string)[]): string[] | undefined {
  if (values.some(value => String(value).length > 32 || /[\r\n]/.test(String(value)))) return undefined;
  return values.length <= 8 ? values.map(String) : [...values.slice(0, 6).map(String), '…', String(values.at(-1))];
}
function calculation(example: TestCase, title: string, description: string, expression: string[], result: number): ExampleExplanation | null {
  return Number.isFinite(result) && Math.abs(result) <= Number.MAX_SAFE_INTEGER && matches(example, String(result))
    ? { title, description, expression: [...expression, '=', String(result)] } : null;
}
function fallback(example: TestCase): ExampleExplanation {
  return {
    title: 'Observe a transformação',
    description: example.inputs.length === 0
      ? 'Este exemplo não fornece entradas. Use o enunciado para produzir exatamente a saída mostrada.'
      : example.inputs.length === 1
        ? 'Use a entrada deste exemplo e a regra do enunciado para obter a saída mostrada. Compare também os espaços e as quebras de linha.'
        : 'Considere as entradas na ordem indicada. Aplique a regra do enunciado e compare o resultado com a saída mostrada.',
  };
}

export function explainChallengeExample(title: string, example: TestCase): ExampleExplanation {
  const one = numbers(example, 1), two = numbers(example, 2), three = numbers(example, 3);
  let explanation: ExampleExplanation | null = null;
  if (title === 'Olá, mundo' && example.inputs.length === 0) {
    explanation = {
      title: 'Mostre a mensagem',
      description: example.expectedOutput === ''
        ? 'Este exemplo não fornece entradas e espera uma saída vazia.'
        : 'Este exemplo não fornece entradas. Reproduza a mensagem da saída esperada, preservando a escrita, os espaços e as quebras de linha.',
    };
  } else if (title === 'Variáveis e tipos' && example.inputs.length === 0) {
    const lines = example.expectedOutput.split('\n');
    if (example.expectedOutput.endsWith('\n')) lines.pop();
    if (lines.length > 1) explanation = {
      title: 'Observe cada linha',
      description: `Este exemplo não fornece entradas. A saída apresenta ${lines.length} linhas: mantenha os valores e a ordem em que aparecem, sem alterar os espaços.`,
      sequence: lines.every(line => line.trim() !== '') ? shortSequence(lines) : undefined,
    };
  } else if (title === 'Somando dois números' && two) {
    const [a, b] = two;
    explanation = calculation(example, 'Junte os dois valores', `A soma de ${a} com ${b} é o valor que deve aparecer na saída.`, [String(a), '+', String(b)], a + b);
  } else if ((title === 'Dobro de um número' || title === 'Triplo de um número') && one) {
    const factor = title === 'Dobro de um número' ? 2 : 3, [value] = one;
    explanation = calculation(example, factor === 2 ? 'Multiplique por dois' : 'Multiplique por três', `Multiplique ${value} por ${factor} e exiba o resultado.`, [String(value), '×', String(factor)], value * factor);
  } else if (title === 'Troca de valores' && example.inputs.length === 2) {
    const reversed = [...example.inputs].reverse();
    if (matches(example, reversed.join('\n'))) explanation = {
      title: 'Inverta a ordem', description: 'A segunda entrada aparece primeiro na saída. Depois aparece a primeira entrada.',
      sequence: shortSequence(reversed),
    };
  } else if (title === 'Maior de dois números' && two) {
    const [a, b] = two, greater = Math.max(a, b);
    if (matches(example, String(greater))) explanation = {
      title: 'Compare os valores',
      description: a === b ? 'Os dois valores são iguais. A saída mantém esse valor.' : `${greater} é o maior dos dois valores e deve aparecer na saída.`,
      expression: [String(greater), a === b ? '=' : '>', String(Math.min(a, b))],
    };
  } else if (title === 'Média de notas' && three) {
    const [a, b, c] = three;
    explanation = calculation(example, 'Some e divida por três', 'Primeiro some as três notas. Depois divida o total pela quantidade de notas.', ['(', String(a), '+', String(b), '+', String(c), ')', '÷', '3'], (a + b + c) / 3);
  } else if (title === 'Par ou ímpar' && one && Number.isInteger(one[0]) && one[0] >= 0) {
    const [value] = one, remainder = value % 2, word = remainder === 0 ? 'par' : 'ímpar';
    if (matches(example, word)) explanation = {
      title: 'Observe o que sobra',
      description: remainder === 0 ? `${value} pode ser dividido em pares sem sobrar nenhuma unidade. Por isso, é par.` : `Ao formar pares com ${value}, sobra uma unidade. Por isso, é ímpar.`,
      expression: [String(value), '=', '2', '×', String(Math.floor(value / 2)), '+', String(remainder)],
    };
  } else if (title === 'Número primo' && one && Number.isInteger(one[0]) && one[0] >= 0) {
    const [value] = one;
    let divisor = 0;
    // numberInput bounds value at one million: at most 999 trial divisions.
    for (let candidate = 2; candidate <= Math.sqrt(value); candidate++) {
      if (value % candidate === 0) { divisor = candidate; break; }
    }
    const prime = value >= 2 && divisor === 0;
    if (matches(example, prime ? 'primo' : 'não primo')) explanation = value < 2 ? {
      title: 'Comece pelo valor mínimo',
      description: `${value} é menor que 2. Um número primo precisa ser maior que 1 e ter exatamente dois divisores positivos.`,
      expression: [String(value), '<', '2'],
    } : prime ? {
      title: 'Encontre os divisores',
      description: `${value} tem exatamente dois divisores positivos: 1 e ${value}. Por isso, é primo.`,
      sequence: ['1', String(value)],
    } : {
      title: 'Veja um divisor além de um',
      description: `${value} também é divisível por ${divisor}, além de 1 e dele mesmo. Por isso, não é primo.`,
      expression: [String(value), '=', String(divisor), '×', String(value / divisor)],
    };
  } else if (title === 'Soma até N' && one && Number.isInteger(one[0]) && one[0] >= 1) {
    const [n] = one, result = n * (n + 1) / 2;
    if (matches(example, String(result))) explanation = {
      title: 'Some de um até o valor recebido', description: `Inclua todos os números de 1 até ${n}, inclusive o último, na soma.`,
      expression: n === 1 ? ['1', '=', '1'] : ['1', '+', n === 2 ? '2' : '…', ...(n === 2 ? [] : ['+', String(n)]), '=', String(result)],
      sequence: n <= 8 ? Array.from({ length: n }, (_, index) => String(index + 1)) : ['1', '2', '3', '4', '5', '6', '…', String(n)],
    };
  } else if (title === 'Soma dos pares' && one && Number.isInteger(one[0]) && one[0] >= 1) {
    const [n] = one, count = Math.floor(n / 2), result = count * (count + 1);
    if (matches(example, String(result))) explanation = {
      title: 'Some somente os pares',
      description: count === 0 ? `De 1 até ${n}, não há números pares para somar. A soma é zero.` : `De 1 até ${n}, inclua somente os números divisíveis por dois.`,
      expression: count === 0 ? ['0', '=', '0'] : count === 1 ? ['2', '=', '2'] : ['2', '+', count === 2 ? '4' : '…', ...(count <= 2 ? [] : ['+', String(count * 2)]), '=', String(result)],
      sequence: count === 0 ? undefined : count <= 8 ? Array.from({ length: count }, (_, index) => String((index + 1) * 2)) : ['2', '4', '6', '8', '10', '12', '…', String(count * 2)],
    };
  } else if (title === 'Fatorial' && one && Number.isInteger(one[0]) && one[0] >= 0 && one[0] <= 18) {
    const [n] = one, factors = Array.from({ length: n }, (_, index) => index + 1), result = factors.reduce((product, value) => product * value, 1);
    if (matches(example, String(result))) explanation = {
      title: 'Multiplique os fatores',
      description: n === 0 ? 'O fatorial de zero é definido como 1.' : `Multiplique os números de 1 até ${n}. O produto é o fatorial de ${n}.`,
      expression: n <= 1 ? [String(n) + '!', '=', '1'] : ['1', '×', ...(n <= 5 ? factors.slice(1).flatMap((value, index) => index === 0 ? [String(value)] : ['×', String(value)]) : ['2', '×', '…', '×', String(n)]), '=', String(result)],
    };
  } else if (title === 'Tabuada' && one) {
    const [value] = one, results = Array.from({ length: 10 }, (_, index) => value * (index + 1));
    if (outputMatches(example, results)) explanation = {
      title: 'Repita de um a dez', description: `Multiplique ${value} por cada número de 1 a 10. Cada resultado ocupa uma linha da saída.`,
      expression: [String(value), '×', '1', '=', String(results[0])], sequence: shortSequence(results),
    };
  } else if (title === 'Contagem regressiva' && one && Number.isInteger(one[0]) && one[0] >= 0 && one[0] <= 100) {
    const [n] = one, values = Array.from({ length: n + 1 }, (_, index) => n - index);
    if (outputMatches(example, values)) explanation = {
      title: 'Diminua uma unidade por vez', description: `Comece em ${n} e diminua de um em um até chegar a zero. O zero também aparece na saída.`,
      sequence: shortSequence(values),
    };
  } else if (title === 'Sequência de Fibonacci' && one && Number.isInteger(one[0]) && one[0] >= 1 && one[0] <= 30) {
    const [count] = one, values: number[] = [];
    for (let index = 0; index < count; index++) values.push(index < 2 ? index : values[index - 1] + values[index - 2]);
    if (outputMatches(example, values)) explanation = {
      title: 'Some os dois anteriores', description: `Neste exemplo, a sequência começa com 0 e 1. Cada termo seguinte soma os dois anteriores, até completar ${count} ${count === 1 ? 'termo' : 'termos'}.`,
      sequence: shortSequence(values),
    };
  }
  return explanation ?? fallback(example);
}
