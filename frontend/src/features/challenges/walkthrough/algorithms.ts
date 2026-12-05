import type { TestCase } from '../api';
import { outputLines, sequenceRow, valueRow, type WalkthroughRow, type WalkthroughStep } from './model';

function result(example: TestCase, explanation: string): WalkthroughStep {
  const lines = outputLines(example);
  return {
    title: 'Resultado do exemplo',
    explanation,
    rows: [lines.length === 1
      ? valueRow('Saída esperada', lines[0], 'done')
      : sequenceRow('Saída esperada, uma linha por caixa', lines)],
  };
}

function indexedRow(label: string, values: readonly (string | number)[], active?: number): WalkthroughRow {
  const row = sequenceRow(label, values, active);
  return { ...row, cells: row.cells.map((cell, index) => ({ ...cell, index: String(index) })) };
}

function inventory(example: TestCase): WalkthroughStep[] {
  const steps: WalkthroughStep[] = [{
    title: 'Comece com o inventário vazio',
    explanation: 'Antes de registrar o primeiro item, o total e a quantidade de itens são zero.',
    rows: [valueRow('Total', 0), valueRow('Quantidade', 0)],
  }];
  let total = 0;
  for (let position = 0; position < example.inputs.length; position += 2) {
    const item = example.inputs[position];
    const answer = example.inputs[position + 1];
    const previous = total;
    total += Number(item);
    steps.push({
      title: 'Registre o item ' + (position / 2 + 1),
      explanation: answer === 's'
        ? 'Some o valor do item ao total e conte mais um item. A resposta «s» indica que haverá outra leitura.'
        : 'Some o valor do último item e conte-o. A resposta «n» encerra o inventário.',
      rows: [
        valueRow('Valor recebido', item, 'active'),
        valueRow('Total atualizado', total, 'done'),
        valueRow('Quantidade', position / 2 + 1, 'done'),
        { label: 'Mais itens?', kind: 'decision', cells: [{ value: answer, tone: 'active' }] },
      ],
      operation: previous + ' + ' + item + ' = ' + total,
    });
    if (answer !== 's') break;
  }
  const [sum, average] = outputLines(example);
  steps.push({
    title: 'Divida o total pela quantidade',
    explanation: 'A média usa todos os itens registrados. Escreva o total na primeira linha e a média na segunda.',
    rows: [valueRow('Total', sum), valueRow('Quantidade', steps.length - 1), valueRow('Média', average, 'done')],
    operation: sum + ' ÷ ' + (steps.length - 1) + ' = ' + average,
  });
  return steps;
}

function gridRows(grid: readonly (readonly string[])[], activeRow = -1, activeColumn = -1): WalkthroughRow[] {
  return grid.map((values, row) => ({
    label: 'Linha ' + (row + 1),
    kind: 'grid',
    cells: values.map((value, column) => ({
      value,
      index: String(column + 1),
      tone: row === activeRow && (activeColumn < 0 || column === activeColumn)
        ? 'active' : value === '—' ? undefined : 'done',
    })),
  }));
}

function multiplicationTable(example: TestCase): WalkthroughStep[] {
  const size = Number(example.inputs[0]);
  const grid = Array.from({ length: size }, () => Array<string>(size).fill('—'));
  const steps: WalkthroughStep[] = [{
    title: 'Marque as linhas e colunas',
    explanation: 'A tabela tem ' + size + ' linhas e ' + size + ' colunas. A contagem das posições começa em 1.',
    rows: gridRows(grid),
  }];
  for (let row = 1; row <= size; row++) {
    for (let column = 1; column <= size; column++) {
      const product = row * column;
      grid[row - 1][column - 1] = String(product);
      const next = column < size ? ' Depois, avance uma coluna.' :
        row < size ? ' A linha terminou. Volte à primeira coluna da próxima linha.' : '';
      steps.push({
        title: 'Linha ' + row + ' · coluna ' + column,
        explanation: 'O número da célula é o produto da posição da linha pela posição da coluna.' + next,
        rows: gridRows(grid, row - 1, column - 1),
        operation: row + ' × ' + column + ' = ' + product,
      });
    }
  }
  steps.push({
    title: 'Tabela preenchida',
    explanation: 'Na saída, escreva uma linha da tabela por linha de texto, com um espaço entre os números.',
    rows: gridRows(outputLines(example).map(line => line.split(' '))),
  });
  return steps;
}

function wall(example: TestCase): WalkthroughStep[] {
  const [width, height] = example.inputs.map(Number);
  const grid = Array.from({ length: height }, () => Array<string>(width).fill('—'));
  const steps: WalkthroughStep[] = [{
    title: 'Reserve o espaço da muralha',
    explanation: 'O desenho tem ' + height + ' linhas e cada linha tem ' + width + ' posições. Percorra uma linha de cada vez.',
    rows: gridRows(grid),
  }];
  for (let row = 0; row < height; row++) {
    const edge = row === 0 || row === height - 1;
    if (width > 1) {
      grid[row][0] = '+';
      steps.push({
        title: 'Comece a linha ' + (row + 1),
        explanation: 'A primeira coluna fica na lateral da muralha. Marque «+» e avance pela linha.',
        rows: gridRows(grid, row, 0),
      });
    }
    for (let column = 0; column < width; column++) {
      grid[row][column] = edge || column === 0 || column === width - 1 ? '+' : '.';
    }
    steps.push({
      title: 'Preencha a linha ' + (row + 1),
      explanation: edge ? 'Toda esta linha pertence à borda, então cada posição recebe «+».'
        : width <= 2 ? 'As posições desta linha ficam nas laterais da muralha e recebem «+».'
        : 'As duas extremidades ficam na borda e recebem «+». As outras posições ficam no interior e recebem «.».',
      rows: gridRows(grid, row),
    });
  }
  steps.push({
    title: 'Desenho completo',
    explanation: 'Leia a grade de cima para baixo. Na saída, os símbolos de cada linha ficam juntos, sem espaços.',
    rows: gridRows(outputLines(example).map(line => Array.from(line))),
  });
  return steps;
}

function characterSearch(example: TestCase): WalkthroughStep[] {
  const target = example.inputs[4];
  const names = example.inputs.slice(0, 4);
  const steps: WalkthroughStep[] = [{
    title: 'Escolha o nome a procurar',
    explanation: 'Guarde a ordem de chegada e comece comparando o nome procurado com o primeiro da lista.',
    rows: [valueRow('Nome procurado', target), indexedRow('Personagens', names)],
  }];
  for (const [position, name] of names.entries()) {
    const found = name === target;
    steps.push({
      title: 'Confira a posição ' + position,
      explanation: found
        ? 'A escrita completa coincide. O personagem foi encontrado e a busca pode terminar.'
        : position + 1 < names.length ? 'A escrita é diferente. Continue para a próxima posição.'
        : 'Este nome também é diferente. A lista terminou sem encontrar o personagem.',
      rows: [
        indexedRow('Personagens', names, position),
        valueRow('Nome procurado', target),
        { label: 'Comparação', kind: 'decision', cells: [{ value: found ? 'Coincide' : 'Diferente', tone: found ? 'done' : 'reject' }] },
      ],
      operation: '«' + name + '» ' + (found ? '=' : '≠') + ' «' + target + '»',
    });
    if (found) break;
  }
  steps.push(result(example, 'O resultado informa se o nome procurado apareceu na lista.'));
  return steps;
}

function reverseTrain(example: TestCase): WalkthroughStep[] {
  const wagons = example.inputs;
  const reversed = Array<string>(wagons.length).fill('—');
  const steps: WalkthroughStep[] = [{
    title: 'Observe a ordem recebida',
    explanation: 'O último vagão da sequência recebida será o primeiro na nova ordem.',
    rows: [indexedRow('Vagões recebidos', wagons), indexedRow('Nova ordem', reversed)],
  }];
  for (let position = wagons.length - 1; position >= 0; position--) {
    const distance = wagons.length - 1 - position;
    const wagon = wagons[position];
    reversed[distance] = wagon;
    steps.push({
      title: 'Leia a posição ' + position,
      explanation: 'Acrescente o vagão ' + wagon + ' à nova sequência.'
        + (position > 0 ? ' Depois, recue uma posição.' : ' Este era o primeiro vagão na sequência original.'),
      rows: [indexedRow('Vagões recebidos', wagons, position), indexedRow('Nova ordem', reversed, distance)],
    });
  }
  steps.push(result(example, 'Escreva os vagões na nova ordem, um por linha.'));
  return steps;
}

function crystalProducts(example: TestCase): WalkthroughStep[] {
  const crystals = example.inputs.slice(0, 4);
  const multiplier = example.inputs[4];
  const products = Array<string>(crystals.length).fill('—');
  const steps: WalkthroughStep[] = [{
    title: 'Identifique o multiplicador',
    explanation: 'O mesmo multiplicador será aplicado a cada cristal. As posições dos resultados seguem as das entradas.',
    rows: [indexedRow('Cristais', crystals), valueRow('Multiplicador', multiplier), indexedRow('Produtos', products)],
  }];
  for (const [position, crystal] of crystals.entries()) {
    const product = Number(crystal) * Number(multiplier);
    products[position] = String(product);
    steps.push({
      title: 'Transforme o cristal da posição ' + position,
      explanation: 'Multiplique o valor destacado e guarde o produto na posição correspondente.',
      rows: [indexedRow('Cristais', crystals, position), valueRow('Multiplicador', multiplier), indexedRow('Produtos', products, position)],
      operation: crystal + ' × ' + multiplier + ' = ' + product,
    });
  }
  steps.push(result(example, 'Os produtos são escritos na mesma ordem dos cristais recebidos.'));
  return steps;
}

function combinedInventories(example: TestCase): WalkthroughStep[] {
  const first = example.inputs.slice(0, 3);
  const second = example.inputs.slice(3, 6);
  const combined = Array<string>(first.length).fill('—');
  const steps: WalkthroughStep[] = [{
    title: 'Alinhe os dois inventários',
    explanation: 'Cada posição do resultado reúne os itens que estão nessa posição em A e em B.',
    rows: [indexedRow('Inventário A', first), indexedRow('Inventário B', second), indexedRow('Combinado', combined)],
  }];
  for (const [position, amount] of first.entries()) {
    const total = Number(amount) + Number(second[position]);
    combined[position] = String(total);
    steps.push({
      title: 'Combine a posição ' + position,
      explanation: 'Some as duas quantidades destacadas e guarde o total na posição correspondente.',
      rows: [
        indexedRow('Inventário A', first, position),
        indexedRow('Inventário B', second, position),
        indexedRow('Combinado', combined, position),
      ],
      operation: amount + ' + ' + second[position] + ' = ' + total,
    });
  }
  steps.push(result(example, 'Escreva cada total na ordem das posições.'));
  return steps;
}

function aboveAverage(example: TestCase): WalkthroughStep[] {
  const scores = example.inputs;
  const values = scores.map(Number);
  const sum = values.reduce((total, value) => total + value, 0);
  const average = sum / scores.length;
  let count = 0;
  const steps: WalkthroughStep[] = [
    {
      title: 'Junte as pontuações',
      explanation: 'Some todas as pontuações antes de verificar quais passam da média.',
      rows: [indexedRow('Pontuações', scores), valueRow('Soma', sum, 'active')],
      operation: scores.join(' + ') + ' = ' + sum,
    },
    {
      title: 'Calcule a média',
      explanation: 'Divida a soma pela quantidade de pontuações. A contagem de valores acima da média começa em zero.',
      rows: [valueRow('Soma', sum), valueRow('Média', average, 'active'), valueRow('Acima da média', count)],
      operation: sum + ' ÷ ' + scores.length + ' = ' + average,
    },
  ];
  for (const [position, score] of values.entries()) {
    const above = score > average;
    if (above) count++;
    steps.push({
      title: 'Compare a pontuação da posição ' + position,
      explanation: above ? 'O valor é maior que a média. Aumente a contagem em uma unidade.'
        : 'O valor é menor ou igual à média. A contagem fica como estava.',
      rows: [
        indexedRow('Pontuações', scores, position),
        valueRow('Média', average),
        valueRow('Acima da média', count, above ? 'done' : undefined),
      ],
      operation: score + ' > ' + average + ' · ' + (above ? 'sim' : 'não'),
    });
  }
  steps.push(result(example, 'A média ocupa a primeira linha, e a quantidade acima dela ocupa a segunda.'));
  return steps;
}

function ordering(example: TestCase): WalkthroughStep[] {
  const blocks = [...example.inputs];
  const steps: WalkthroughStep[] = [{
    title: 'Comece pela ordem recebida',
    explanation: 'Uma estratégia possível é comparar vizinhos e trocar pares fora de ordem. Cada passagem leva o maior valor ainda em comparação para a direita.',
    rows: [indexedRow('Blocos', blocks)],
  }];
  const blocksRow = (first: number, sortedFrom: number): WalkthroughRow => ({
    label: 'Blocos',
    kind: 'sequence',
    cells: blocks.map((value, index) => ({
      value, index: String(index),
      tone: index >= sortedFrom ? 'done' : index === first || index === first + 1 ? 'active' : undefined,
    })),
  });
  for (let end = blocks.length - 1; end > 0; end--) {
    for (let first = 0; first < end; first++) {
      const left = blocks[first];
      const right = blocks[first + 1];
      steps.push({
        title: 'Compare as posições ' + first + ' e ' + (first + 1),
        explanation: Number(left) > Number(right)
          ? 'O vizinho da esquerda é maior. Troque o par para aproximar os valores da ordem crescente.'
          : 'O par já está em ordem. Valores iguais também mantêm suas posições.',
        rows: [blocksRow(first, end + 1)],
        operation: left + ' > ' + right + ' · ' + (Number(left) > Number(right) ? 'sim' : 'não'),
      });
      if (Number(left) > Number(right)) {
        blocks[first] = right;
        blocks[first + 1] = left;
        steps.push({
          title: 'Troque os vizinhos',
          explanation: 'Os dois valores continuam na sequência. O menor fica à esquerda e o maior, à direita.',
          rows: [blocksRow(first, first + 1 === end ? end : end + 1)],
        });
      }
    }
  }
  steps.push(result(example, 'Escreva os blocos em ordem crescente. Todas as ocorrências dos valores repetidos são mantidas.'));
  return steps;
}

function duplicatePositions(example: TestCase): WalkthroughStep[] {
  const values = example.inputs;
  const numbers = values.map(Number);
  const duplicates: number[] = [];
  const steps: WalkthroughStep[] = [{
    title: 'Identifique as posições',
    explanation: 'Numere as posições a partir de zero. Compare cada valor apenas com o que aparece em outras posições.',
    rows: [indexedRow('Valores recebidos', values)],
  }];
  for (const [position, value] of numbers.entries()) {
    const matches = numbers.flatMap((item, index) => index !== position && item === value ? [index] : []);
    if (matches.length > 0) duplicates.push(position);
    steps.push({
      title: 'Verifique a posição ' + position,
      explanation: matches.length === 0 ? 'O valor desta posição não aparece nas demais. Siga adiante.'
        : 'O mesmo valor aparece em outra posição. Registre o índice que você está verificando agora.',
      rows: [
        { label: 'Valores recebidos', kind: 'sequence', cells: values.map((item, index) => ({
          value: item, index: String(index), tone: index === position ? 'active' : matches.includes(index) ? 'done' : undefined,
        })) },
        valueRow('Posições com o mesmo valor', matches.length ? matches.join(', ') : 'Nenhuma'),
        duplicates.length ? sequenceRow('Índices registrados', duplicates) : valueRow('Índices registrados', 'Nenhum'),
      ],
    });
  }
  steps.push(result(example, duplicates.length
    ? 'Os índices registrados já estão em ordem crescente. Cada um ocupa uma linha na saída.'
    : 'Nenhuma posição tem um valor que apareça nas demais. Escreva a mensagem indicada.'));
  return steps;
}

export function algorithmSteps(number: number, example: TestCase): WalkthroughStep[] {
  switch (number) {
    case 21: return inventory(example);
    case 22: return multiplicationTable(example);
    case 23: return wall(example);
    case 24: return characterSearch(example);
    case 25: return reverseTrain(example);
    case 26: return crystalProducts(example);
    case 27: return combinedInventories(example);
    case 28: return aboveAverage(example);
    case 29: return ordering(example);
    case 30: return duplicatePositions(example);
    default: return [];
  }
}
