import type { TestCase } from '../api';
import { outputLines, sequenceRow, valueRow, type WalkthroughRow, type WalkthroughStep } from './model';

function decision(label: string, passed: boolean): WalkthroughRow {
  return { label, kind: 'decision', cells: [{ value: passed ? 'Sim' : 'Não', tone: passed ? 'done' : 'reject' }] };
}

function finalStep(example: TestCase, explanation: string): WalkthroughStep {
  return { title: 'Resultado', explanation, rows: [sequenceRow('Saída', outputLines(example))] };
}

function midnight(example: TestCase): WalkthroughStep[] {
  const [start, end] = example.inputs.map(Number);
  const nextDay = end <= start;
  const hours = [valueRow('Partida', `${start} h`), valueRow('Chegada', `${end} h`)];
  const steps: WalkthroughStep[] = [
    { title: 'Marque os dois horários', explanation: 'A hora de partida inicia a contagem da duração da missão.', rows: hours },
    { title: 'Compare a chegada com a partida',
      explanation: nextDay ? (start === end ? 'Horas iguais indicam que passou um dia inteiro.' : 'A chegada tem um número menor no relógio. Ela aconteceu no dia seguinte.') : 'A hora da chegada vem depois da partida no mesmo dia.',
      rows: [...hours, decision('Dia seguinte?', nextDay)] },
  ];
  if (nextDay) steps.push({ title: 'Conte até a meia-noite', explanation: 'Primeiro conte as horas que faltavam para o dia terminar.',
    operation: `24 − ${start} = ${24 - start}`, rows: [valueRow('Até 0 h', 24 - start, 'active')] });
  steps.push({ title: 'Calcule a duração',
    explanation: nextDay ? 'Acrescente as horas da meia-noite até a chegada.' : 'Conte quantas horas se passaram entre a partida e a chegada.',
    operation: nextDay ? `${24 - start} + ${end} = ${24 - start + end}` : `${end} − ${start} = ${end - start}`,
    rows: [valueRow(nextDay ? 'Antes da meia-noite' : 'Partida', nextDay ? 24 - start : start), valueRow(nextDay ? 'Após a meia-noite' : 'Chegada', end, 'active')] });
  return [...steps, finalStep(example, 'A saída informa a duração em horas.')];
}

function podium(example: TestCase): WalkthroughStep[] {
  const remaining = example.inputs.map(Number);
  const ordered: number[] = [];
  const steps: WalkthroughStep[] = [{ title: 'Receba as pontuações',
    explanation: 'Uma estratégia é preencher o pódio colocando a menor pontuação disponível em cada posição.',
    rows: [sequenceRow('Pontuações', remaining)] }];
  while (remaining.length > 0) {
    let lowest = 0;
    for (let i = 1; i < remaining.length; i++) {
      const left = remaining[lowest], right = remaining[i];
      const replaces = right < left;
      steps.push({ title: 'Compare duas pontuações',
        explanation: replaces ? `${right} é menor. Ela passa a ser a candidata da vez.`
          : right === left ? 'As duas pontuações são iguais. Podemos manter a primeira como candidata e guardar a outra para a próxima vaga.'
            : `${left} continua sendo a menor candidata.`,
        rows: [valueRow('Candidata', left, replaces ? undefined : 'active'), valueRow('Comparada', right, replaces ? 'active' : undefined)],
        operation: `${right} ${right === left ? '=' : replaces ? '<' : '>'} ${left}` });
      if (replaces) lowest = i;
    }
    ordered.push(remaining.splice(lowest, 1)[0]);
    steps.push({ title: `Preencha a posição ${ordered.length}`,
      explanation: `A menor pontuação disponível era ${ordered.at(-1)}. Retire uma ocorrência e guarde-a na ordem final.`,
      rows: [sequenceRow('Em ordem', ordered, ordered.length - 1),
        ...(remaining.length ? [sequenceRow('Ainda disponíveis', remaining)] : [])] });
  }
  return [...steps, finalStep(example, 'Mostre as pontuações do menor para o maior, incluindo todas as ocorrências empatadas.')];
}

function triangle(example: TestCase): WalkthroughStep[] {
  const lengths = example.inputs.map(Number);
  const positive = lengths.every(length => length > 0);
  const checks = lengths.map((length, index) => ({ length, index,
    others: lengths.filter((_, i) => i !== index).reduce((total, value) => total + value, 0) }));
  const steps: WalkthroughStep[] = [{ title: 'Confira os comprimentos',
    explanation: 'Cada vareta precisa ter um comprimento maior que zero.',
    rows: [sequenceRow('Varetas', lengths), decision('Todas positivas?', positive)] }];
  if (positive) steps.push(...checks.map(({ length, others, index }) => ({
    title: `Compare a vareta ${index + 1} com as outras`,
    explanation: length < others ? 'As outras duas juntas são mais compridas que a vareta em destaque.'
      : length === others ? 'A igualdade deixa as três varetas em linha reta. Um triângulo precisa de uma diferença estrita.'
        : 'As outras duas juntas são curtas demais para alcançar as pontas desta vareta.',
    rows: [sequenceRow('Varetas', lengths, index), decision('Menor que a soma?', length < others)],
    operation: `${length} ${length < others ? '<' : length === others ? '=' : '>'} ${others}`,
  })));
  return [...steps, finalStep(example, 'As três comparações precisam ser atendidas para que as varetas formem um triângulo.')];
}

function secretDoor(example: TestCase): WalkthroughStep[] {
  const [code, key] = example.inputs;
  const codeValid = Number(code) === 246;
  const steps: WalkthroughStep[] = [
    { title: 'Leia o código', explanation: 'A primeira trava é conferida antes da leitura da chave.', rows: [valueRow('Código lido', code, 'active')] },
    { title: 'Confira a primeira trava', explanation: codeValid
      ? 'O código está correto. Agora podemos ler o número da chave.' : 'O código está incorreto. A tentativa termina aqui.',
      rows: [valueRow('Código lido', code), valueRow('Código da trava', 246), decision('Código correto?', codeValid)] },
  ];
  if (codeValid) steps.push({ title: 'Confira a segunda trava',
    explanation: Number(key) === 81 ? 'A chave tem o número esperado e libera a porta.' : 'A chave tem outro número e a porta fica fechada.',
    rows: [valueRow('Chave lida', key), valueRow('Chave da trava', 81), decision('Chave correta?', Number(key) === 81)] });
  return [...steps, finalStep(example, 'A mensagem indica o resultado da última verificação feita.')];
}

function achievement(example: TestCase): WalkthroughStep[] {
  const [missions, points] = example.inputs.map(Number);
  return [
    { title: 'Receba os dois valores', explanation: 'Há três maneiras de liberar a conquista. Basta atender a uma delas.',
      rows: [valueRow('Missões', missions), valueRow('Pontos', points)] },
    { title: 'Confira os requisitos individuais', explanation: 'Dez missões já bastam. Cem pontos também bastam por conta própria.',
      rows: [decision(`${missions} de 10 missões`, missions >= 10), decision(`${points} de 100 pontos`, points >= 100)] },
    { title: 'Confira o requisito combinado', explanation: 'Neste caminho, as duas metas precisam ser alcançadas juntas.',
      rows: [decision(`${missions} de 5 missões`, missions >= 5), decision(`${points} de 60 pontos`, points >= 60),
        decision('Combinação atingida?', missions >= 5 && points >= 60)] },
    finalStep(example, 'Libere a conquista quando uma das três maneiras de obtê-la estiver completa.'),
  ];
}

function staircase(example: TestCase): WalkthroughStep[] {
  const last = Number(example.inputs[0]);
  const emitted = outputLines(example);
  return [
    { title: 'Encontre o último degrau', explanation: 'A sequência começa no degrau 1 e termina no número recebido.',
      rows: [valueRow('Primeiro degrau', 1), valueRow('Último degrau', last, 'active')] },
    ...emitted.map((value, index) => ({ title: `Registre o degrau ${value}`,
      explanation: index + 1 === last ? 'Este é o último degrau. Depois de registrá-lo, a contagem encerra.'
        : `Depois de registrar ${value}, avance para ${Number(value) + 1}.`,
      rows: [valueRow('Degrau atual', value, 'active'), sequenceRow('Já registrados', emitted.slice(0, index + 1), index)],
    })),
    finalStep(example, 'A sequência mantém todos os degraus de 1 até o limite, incluindo o último.'),
  ];
}

function safeDivision(example: TestCase): WalkthroughStep[] {
  const [dividend, ...divisors] = example.inputs;
  const firstValid = divisors.findIndex(value => Number(value) !== 0);
  const checked = divisors.slice(0, firstValid < 0 ? divisors.length : firstValid + 1);
  return [
    { title: 'Guarde o número da divisão', explanation: 'Este é o valor que vai ser dividido. As próximas entradas tentam fornecer um divisor.',
      rows: [valueRow('Número a dividir', dividend, 'active'), sequenceRow('Divisores recebidos', checked)] },
    ...checked.map((value, index) => ({ title: `Confira o divisor ${index + 1}`,
      explanation: Number(value) === 0 ? 'Dividir por zero não é definido. Leia outro divisor.'
        : 'Este divisor é diferente de zero. A divisão pode ser feita.',
      rows: [sequenceRow('Divisores recebidos', checked, index), decision(`${value} é diferente de zero?`, Number(value) !== 0)],
    })),
    ...(firstValid < 0 ? [] : [{ title: 'Faça a divisão',
      explanation: 'Use o número guardado e o primeiro divisor que passou pela verificação.',
      operation: `${dividend} ÷ ${checked[firstValid]} = ${outputLines(example)[0]}`,
      rows: [valueRow('Dividendo', dividend), valueRow('Divisor aceito', checked[firstValid], 'done')],
    }]),
    finalStep(example, 'Mostre o resultado da divisão após encontrar um divisor válido.'),
  ];
}

function collectedCoins(example: TestCase): WalkthroughStep[] {
  let total = 0;
  return [
    { title: 'Comece com zero moedas', explanation: 'O total acumula as moedas de todas as fases já processadas.',
      rows: [sequenceRow('Moedas por fase', example.inputs), valueRow('Total', total, 'active')] },
    ...example.inputs.map((value, index) => {
      const previous = total;
      total += Number(value);
      return { title: `Some as moedas da fase ${index + 1}`,
        explanation: Number(value) === 0 ? 'Esta fase não trouxe moedas. O total permanece igual.'
          : 'Adicione as moedas desta fase ao total acumulado até aqui.',
        rows: [sequenceRow('Moedas por fase', example.inputs, index), valueRow('Novo total', total, 'done')],
        operation: `${previous} + ${value} = ${total}` };
    }),
    finalStep(example, 'Ao terminar a última fase, escreva o total acumulado.'),
  ];
}

function groupedCrystals(example: TestCase): WalkthroughStep[] {
  let inside = 0, outside = 0;
  return [
    { title: 'Inicie as duas contagens', explanation: 'Cada cristal será contado uma única vez. Os limites 10 e 20 pertencem ao primeiro grupo.',
      rows: [valueRow('De 10 a 20', inside), valueRow('Fora do intervalo', outside)] },
    ...example.inputs.map((value, index) => {
      const within = Number(value) >= 10 && Number(value) <= 20;
      if (within) inside++;
      else outside++;
      return { title: `Separe o cristal ${index + 1}`,
        explanation: within ? `O tamanho ${value} está dentro do intervalo. Acrescente um ao primeiro grupo.`
          : `O tamanho ${value} está fora do intervalo. Acrescente um ao segundo grupo.`,
        rows: [sequenceRow('Tamanhos', example.inputs, index), valueRow('De 10 a 20', inside, within ? 'active' : undefined),
          valueRow('Fora do intervalo', outside, within ? undefined : 'active')] };
    }),
    finalStep(example, 'Mostre primeiro a quantidade dentro do intervalo e depois a quantidade fora dele.'),
  ];
}

function temperatureRecords(example: TestCase): WalkthroughStep[] {
  let highest = Number(example.inputs[0]), lowest = highest;
  return [
    { title: 'Use a primeira temperatura como referência', explanation: 'Com uma só leitura, ela é tanto a maior quanto a menor temperatura registrada.',
      rows: [sequenceRow('Leituras', example.inputs, 0), valueRow('Maior', highest, 'active'), valueRow('Menor', lowest, 'active')] },
    ...example.inputs.slice(1).map((value, index) => {
      const temperature = Number(value), newHigh = temperature > highest, newLow = temperature < lowest;
      const previousHigh = highest, previousLow = lowest;
      if (newHigh) highest = temperature;
      if (newLow) lowest = temperature;
      return { title: `Compare a leitura ${index + 2}`,
        explanation: newHigh ? `${value} é maior que ${previousHigh} e passa a ser o máximo.`
          : newLow ? `${value} é menor que ${previousLow} e passa a ser o mínimo.`
            : `${value} está entre os valores registrados, contando os empates. Os extremos permanecem iguais.`,
        rows: [sequenceRow('Leituras', example.inputs, index + 1), valueRow('Maior', highest, newHigh ? 'active' : undefined),
          valueRow('Menor', lowest, newLow ? 'active' : undefined)] };
    }),
    finalStep(example, 'Mostre a maior temperatura na primeira linha e a menor na segunda.'),
  ];
}

export function logicSteps(number: number, example: TestCase): WalkthroughStep[] {
  switch (number) {
    case 11: return midnight(example);
    case 12: return podium(example);
    case 13: return triangle(example);
    case 14: return secretDoor(example);
    case 15: return achievement(example);
    case 16: return staircase(example);
    case 17: return safeDivision(example);
    case 18: return collectedCoins(example);
    case 19: return groupedCrystals(example);
    case 20: return temperatureRecords(example);
    default: return [];
  }
}
