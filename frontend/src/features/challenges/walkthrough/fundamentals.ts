import type { TestCase } from '../api';
import { outputLines, sequenceRow, valueRow, type WalkthroughCell, type WalkthroughRow, type WalkthroughStep } from './model';

function chestValues(a: string, temporary: string, b: string, active?: number): WalkthroughRow {
  const values = [a, temporary, b];
  const labels = ['Baú A', 'Auxiliar', 'Baú B'];
  return {
    label: 'Valores guardados', kind: 'sequence',
    cells: values.map((value, index) => ({ value, index: labels[index], tone: index === active ? 'active' : undefined })),
  };
}

function condition(label: string, accepted: boolean): WalkthroughRow {
  const tone: WalkthroughCell['tone'] = accepted ? 'done' : 'reject';
  return { label, kind: 'decision', cells: [{ value: accepted ? 'Sim' : 'Não', tone }] };
}

export function fundamentalSteps(number: number, example: TestCase): WalkthroughStep[] {
  const input = example.inputs;
  const output = outputLines(example);
  const result = (title: string, explanation: string, rows: WalkthroughRow[] = [], operation?: string): WalkthroughStep => ({
    title, explanation, operation,
    rows: [...rows, { label: 'Saída esperada', kind: 'sequence', cells: output.map(value => ({ value, tone: 'done' })) }],
  });

  switch (number) {
    case 1: {
      const text = output[0];
      return [
        { title: 'Prepare a mensagem', explanation: 'A mensagem já está definida no enunciado. A saída começa vazia.',
          rows: [valueRow('Mensagem', text, 'active'), valueRow('Saída', 'Vazia')] },
        result('Exiba a mensagem', 'Uma escrita leva o texto à saída e termina a linha.'),
      ];
    }
    case 2: {
      const house = Number(input[0]);
      const previous = house - 1;
      return [
        { title: 'Localize o peão', explanation: 'O número recebido identifica a casa de partida.',
          rows: [sequenceRow('Casas do tabuleiro', [previous, house, house + 1], 1)] },
        { title: 'Dê um passo para trás', explanation: 'Uma casa à esquerda tem número uma unidade menor. Isso também vale ao partir do zero.',
          rows: [sequenceRow('Casas do tabuleiro', [previous, house, house + 1], 0)], operation: `${house} − 1 = ${previous}` },
        result('Registre a casa anterior', 'A saída contém apenas o número da casa em que o peão chegou.'),
      ];
    }
    case 3: {
      const [a, b] = input;
      const empty = 'Vazio';
      return [
        { title: 'Confira os baús', explanation: 'Cada baú começa com o valor de uma das duas leituras.',
          rows: [chestValues(a, empty, b)] },
        { title: 'Preserve o valor do baú A', explanation: 'Guarde uma cópia em um espaço auxiliar antes de trocar o conteúdo de A.',
          rows: [chestValues(a, a, b, 1)], operation: 'Baú A → Auxiliar' },
        { title: 'Copie B para A', explanation: 'A recebe o valor de B. O conteúdo antigo de A continua guardado no espaço auxiliar.',
          rows: [chestValues(b, a, b, 0)], operation: 'Baú B → Baú A' },
        { title: 'Complete a troca', explanation: 'Passe para B o valor que estava guardado no espaço auxiliar.',
          rows: [chestValues(b, a, a, 2)], operation: 'Auxiliar → Baú B' },
        result('Mostre os dois baús', 'Escreva o novo valor de A na primeira linha e o novo valor de B na segunda.', [chestValues(b, a, a)]),
      ];
    }
    case 4: {
      const [width, height] = input.map(Number);
      const dimensions = [valueRow('Largura', width), valueRow('Altura', height)];
      const squaresPerRow = Array.from({ length: Math.min(height, 6) }, () => width);
      return [
        { title: 'Leia as dimensões', explanation: 'A largura informa quantos quadrados cabem em cada fileira. A altura informa quantas fileiras existem.',
          rows: dimensions },
        { title: 'Preencha a primeira fileira', explanation: 'O total da primeira fileira é igual à largura. As outras fileiras têm a mesma quantidade.',
          rows: [sequenceRow('Quadrados por fileira', squaresPerRow, 0, 'grid'),
            valueRow('Quadrados contados', width, 'active')] },
        { title: 'Junte fileiras iguais', explanation: 'Multiplique a quantidade de quadrados de uma fileira pelo número de fileiras.',
          rows: [sequenceRow('Quadrados por fileira', squaresPerRow, undefined, 'grid'),
            valueRow('Área', width * height, 'done')], operation: `${width} × ${height} = ${width * height}` },
        result('Escreva a área', 'O resultado é a quantidade de quadrados que ocupa o retângulo inteiro.'),
      ];
    }
    case 5: {
      const [years, months, days] = input.map(Number);
      const yearDays = years * 365;
      const monthDays = months * 30;
      const periods = sequenceRow('Anos, meses e dias', [years, months, days]);
      return [
        { title: 'Separe os períodos', explanation: 'As entradas trazem anos completos, meses restantes e dias restantes.',
          rows: [periods] },
        { title: 'Converta os anos em dias', explanation: 'Para a estimativa, cada ano contribui com 365 dias.',
          rows: [periods, valueRow('Dias dos anos', yearDays, 'active')], operation: `${years} × 365 = ${yearDays}` },
        { title: 'Converta os meses em dias', explanation: 'Conte 30 dias por mês. Se a entrada dos meses for zero, essa parte contribui com zero dias.',
          rows: [valueRow('Dias dos anos', yearDays), valueRow('Dias dos meses', monthDays, 'active')],
          operation: `${months} × 30 = ${monthDays}` },
        result('Some as três contribuições', 'Junte os dias dos anos, os dias dos meses e os dias restantes.',
          [sequenceRow('Parcelas em dias', [yearDays, monthDays, days])], `${yearDays} + ${monthDays} + ${days}`),
      ];
    }
    case 6: {
      const fahrenheit = Number(input[0]);
      const offset = fahrenheit - 32;
      const scaled = offset * 5;
      return [
        { title: 'Leia a temperatura', explanation: 'O valor recebido está em graus Fahrenheit.',
          rows: [valueRow('Fahrenheit', input[0], 'active')] },
        { title: 'Ajuste o ponto de partida', explanation: 'Subtraia 32. Assim, o valor que marca 32 °F passa a zero nessa conta.',
          rows: [valueRow('Temperatura ajustada', offset, 'active')], operation: `${fahrenheit} − 32 = ${offset}` },
        { title: 'Multiplique por cinco', explanation: 'A conversão segue com a multiplicação do valor ajustado por 5.',
          rows: [valueRow('Produto', scaled, 'active')], operation: `${offset} × 5 = ${scaled}` },
        result('Divida por nove', 'A divisão completa a conversão. Escreva apenas o valor em graus Celsius.', [], `${scaled} ÷ 9`),
      ];
    }
    case 7: {
      const scores = input.map(Number);
      const weights = [2, 3, 5];
      const products = scores.map((score, index) => score * weights[index]);
      const total = products.reduce((sum, product) => sum + product, 0);
      const scoreRow = sequenceRow('Pontuação por etapa', scores);
      const weightRow = sequenceRow('Peso por etapa', weights);
      return [
        { title: 'Associe etapas e pesos', explanation: 'Cada pontuação tem um peso. A posição diz qual peso combina com cada etapa.',
          rows: [scoreRow, weightRow] },
        { title: 'Aplique os pesos', explanation: 'Multiplique cada pontuação por seu próprio peso. As três contribuições podem ser diferentes.',
          rows: [scoreRow, weightRow, sequenceRow('Contribuição de cada etapa', products)] },
        { title: 'Some as contribuições', explanation: 'O total reúne as três pontuações já multiplicadas pelos pesos.',
          rows: [sequenceRow('Contribuições', products), valueRow('Soma ponderada', total, 'active')],
          operation: `${products.join(' + ')} = ${total}` },
        result('Calcule o resultado ponderado', 'Divida a soma ponderada por 10, o total dos três pesos.', [weightRow], `${total} ÷ 10`),
      ];
    }
    case 8: {
      const points = Number(input[0]);
      const unlocked = points > 10;
      const check = condition('Fez mais de 10 pontos?', unlocked);
      return [
        { title: 'Observe a pontuação', explanation: 'Use o número recebido para decidir se a próxima fase pode ser aberta.',
          rows: [valueRow('Pontos', points), valueRow('Limite', 10)] },
        { title: 'Verifique a condição', explanation: 'A regra pede mais de 10 pontos. Uma pontuação igual a 10 mantém a fase bloqueada.',
          rows: [valueRow('Pontos', points), check], operation: `${points} > 10?` },
        result('Siga a decisão', unlocked ? 'A pontuação passou do limite. A próxima fase está liberada.'
          : 'A pontuação ficou no limite ou abaixo dele. A próxima fase está bloqueada.', [check]),
      ];
    }
    case 9: {
      const count = Number(input[0]);
      const discounted = count >= 12;
      const price = discounted ? 2 : 3;
      const quantity = valueRow('Maçãs', count);
      const check = condition('São 12 maçãs ou mais?', discounted);
      return [
        { title: 'Confira a quantidade', explanation: 'O número de maçãs determina qual preço vale para toda a compra.',
          rows: [quantity, valueRow('Mínimo para desconto', 12)] },
        { title: 'Escolha o preço por maçã', explanation: discounted ? 'A compra atingiu a quantidade para pagar 2 moedas por maçã.'
          : 'A compra tem menos de 12 maçãs. Cada uma custa 3 moedas.',
          rows: [quantity, check, valueRow('Moedas por maçã', price, 'active')], operation: `${count} ≥ 12?` },
        result('Calcule o custo total', 'Multiplique a quantidade adquirida pelo preço de cada maçã.',
          [quantity, valueRow('Moedas por maçã', price)], `${count} × ${price}`),
      ];
    }
    case 10: {
      const [first, firstGoals, second, secondGoals] = input;
      const left = Number(firstGoals);
      const right = Number(secondGoals);
      const tie = left === right;
      const winner = left > right ? first : second;
      const score = (highlight: boolean): WalkthroughRow => ({
        label: 'Placar', kind: 'sequence', cells: [
          { value: firstGoals, index: first, tone: highlight && left >= right ? 'active' : undefined },
          { value: secondGoals, index: second, tone: highlight && right >= left ? 'active' : undefined },
        ],
      });
      return [
        { title: 'Monte o placar', explanation: 'Associe cada nome ao número de gols da própria equipe.', rows: [score(false)] },
        { title: 'Compare os gols', explanation: tie ? 'As duas equipes marcaram a mesma quantidade de gols.'
          : `A equipe ${winner} marcou mais gols.`, rows: [score(true), condition('Os gols são iguais?', tie)],
          operation: `${left} ${tie ? '=' : left > right ? '>' : '<'} ${right}` },
        result('Anuncie o resultado', tie ? 'Com o placar igual, escreva Empate.' : 'Escreva somente o nome da equipe que fez mais gols.'),
      ];
    }
    default: return [];
  }
}
