const keywords = new Set([
  'var', 'numero', 'texto', 'logico', 'verdadeiro', 'falso', 'leia', 'escreva',
  'se', 'senao', 'escolha', 'caso', 'outro', 'para', 'em', 'enquanto', 'repita',
  'pare', 'funcao', 'como', 'retorne', 'e', 'ou', 'nao', 'tamanho', 'linhas', 'colunas',
]);

const tokens = /#[^\n]*|"[^"\n]*"|\p{L}[\p{L}\p{M}\d_]*|\d+(?:\.\d+)?/gu;

for (const code of document.querySelectorAll('[data-caminho]')) {
  const source = code.textContent;
  const highlighted = document.createDocumentFragment();
  let last = 0;
  for (let match = tokens.exec(source); match; match = tokens.exec(source)) {
    const [value] = match;
    highlighted.appendChild(document.createTextNode(source.slice(last, match.index)));
    last = match.index + value.length;
    const kind = value.startsWith('#') ? 'comment'
      : value.startsWith('"') ? 'string'
      : keywords.has(value) ? 'keyword'
      : /^\d/.test(value) ? 'number'
      : null;
    if (!kind) {
      highlighted.appendChild(document.createTextNode(value));
      continue;
    }
    const token = document.createElement('span');
    token.className = 'token-' + kind;
    token.textContent = value;
    highlighted.appendChild(token);
  }
  highlighted.appendChild(document.createTextNode(source.slice(last)));
  code.textContent = '';
  code.appendChild(highlighted);
}

const status = document.getElementById('copy-status');
for (const button of document.querySelectorAll('[data-copy-code]')) {
  const code = document.getElementById(button.dataset.copyCode);
  if (!code) continue;
  button.hidden = false;
  let reset;
  button.addEventListener('click', async () => {
    clearTimeout(reset);
    status.textContent = '';
    try {
      await navigator.clipboard.writeText(code.textContent + '\n');
      button.textContent = 'Copiado';
      button.dataset.copied = '';
      status.textContent = 'Código copiado.';
      reset = setTimeout(() => {
        button.textContent = 'Copiar';
        delete button.dataset.copied;
      }, 1800);
    } catch {
      const selection = window.getSelection();
      selection.selectAllChildren(code);
      button.textContent = 'Selecionado';
      delete button.dataset.copied;
      status.textContent = 'Código selecionado. Use o atalho de cópia do seu dispositivo.';
      reset = setTimeout(() => { button.textContent = 'Copiar'; }, 1800);
    }
  });
}

const navigation = document.querySelectorAll('.header-menu a, .reading-nav a');
function highlightLocation() {
  const target = location.hash;
  for (const link of navigation) {
    if (link.hash === target) link.setAttribute('aria-current', 'location');
    else link.removeAttribute('aria-current');
  }
}
window.addEventListener('hashchange', highlightLocation);
highlightLocation();

const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');
const supportsSmoothScroll = 'scrollBehavior' in document.documentElement.style;

function preparePlayback(demo, steps, render) {
  const caption = demo.querySelector('.program-demo-status');
  const layout = demo.querySelector('.program-demo-layout');
  const code = layout.querySelector('.program-demo-code');
  const expand = layout.querySelector('.program-demo-expand');
  const lines = Array.from(code.querySelectorAll('[data-line]'));
  let stepIndex = 0;

  function followCode(smooth = false) {
    const active = steps[stepIndex].lines;
    const first = lines[active[0] - 1];
    const last = lines[active[active.length - 1] - 1];
    const top = first.offsetTop - 8;
    const bottom = last.offsetTop + last.offsetHeight + 8;
    if (top < code.scrollTop || bottom > code.scrollTop + code.clientHeight) {
      const target = (top + bottom - code.clientHeight) / 2;
      if (smooth && supportsSmoothScroll && typeof code.scrollTo === 'function') {
        code.scrollTo({ top: target, behavior: 'smooth' });
      } else {
        code.scrollTop = target;
      }
    }
  }

  expand.hidden = false;
  expand.addEventListener('click', () => {
    const expanded = layout.classList.toggle('is-expanded');
    expand.setAttribute('aria-expanded', String(expanded));
    expand.textContent = expanded ? 'Recolher código' : 'Código completo';
    if (!expanded) followCode();
  });

  return () => {
    stepIndex = (stepIndex + 1) % steps.length;
    const step = steps[stepIndex];

    demo.classList.toggle('at-start', stepIndex === 0);
    lines.forEach((line, index) => {
      line.classList.toggle('trace-active', step.lines.includes(index + 1));
    });
    caption.textContent = step.description;
    render(step);
    if (!layout.classList.contains('is-expanded') && !code.matches(':hover, :focus')) {
      followCode(!reducedMotion.matches);
    }
  };
}

const gradesDemo = document.getElementById('vetor-notas');
const grades = [8, 6, 9, 5];
const gradeSlots = Array.from(gradesDemo.querySelectorAll('.grade-slot'), slot => ({
  slot,
  bar: slot.querySelector('.grade-bar'),
  value: slot.querySelector('.grade-value'),
}));
const gradesSummary = gradesDemo.querySelector('[data-grades-summary]');
const averageLine = gradesDemo.querySelector('.grades-average');

let sum = 0;
const readings = grades.map((value, index) => {
  sum += value;
  return {
    lines: [5, 6],
    filled: index + 1,
    current: index,
    summary: 'Soma = ' + sum,
    description: 'Guarda ' + value + ' em notas[' + index + ']. A soma passa a ' + sum + '.',
  };
});
const average = sum / grades.length;
const comparisons = grades.map((value, index) => {
  const prints = value > average;
  return {
    lines: prints ? [11, 12] : [11],
    filled: grades.length,
    current: index,
    compared: index,
    showAverage: true,
    summary: 'Média = ' + average,
    description: prints
      ? value + ' > ' + average + '. O programa escreve ' + value + '.'
      : value + ' ≤ ' + average + '. A condição é falsa.',
  };
});
const gradeSteps = [
  { lines: [2, 3], description: 'O vetor começa com quatro posições vazias. A soma é 0.' },
  ...readings,
  {
    lines: [8, 9],
    filled: grades.length,
    showAverage: true,
    summary: 'Média = ' + average,
    description: 'Divide ' + sum + ' por ' + grades.length + ' e escreve “Média: ' + average + '”.',
  },
  ...comparisons,
];
const advanceGrades = preparePlayback(gradesDemo, gradeSteps, ({
  filled = 0, current = -1, compared = -1, showAverage = false, summary = 'Soma = 0',
}) => {
  gradesSummary.textContent = summary;
  averageLine.setAttribute('visibility', showAverage ? 'visible' : 'hidden');

  gradeSlots.forEach(({ slot, bar, value }, index) => {
    const hasValue = index < filled;
    value.textContent = hasValue ? grades[index] : '–';
    bar.style.transform = 'scaleY(' + (hasValue ? grades[index] / 10 : 0) + ')';
    slot.classList.toggle('is-current', index === current);
    slot.classList.toggle('is-above', index <= compared && grades[index] > average);
  });
});

const board = document.getElementById('percurso-robo');
const movements = [
  { lines: [6, 7], row: 0, column: 0, description: 'Início · O robô está na linha 0, coluna 0.' },
  { lines: [26], row: 0, column: 0, blocked: true, description: '1 de 4 · Direita. Há um obstáculo em (0, 1). O robô fica em (0, 0).' },
  { lines: [16], row: 1, column: 0, description: '2 de 4 · Baixo. A casa está livre. O robô chega a (1, 0).' },
  { lines: [20], row: 1, column: 1, description: '3 de 4 · Direita. A coluna aumenta e a linha continua igual. Posição (1, 1).' },
  { lines: [31], row: 2, column: 1, description: '4 de 4 · Baixo. O programa escreve “Robô em (2, 1)”.' },
];
const robot = board.querySelector('.robot-position');
const advanceRobot = preparePlayback(board, movements, ({ row, column, blocked = false }) => {
  board.classList.toggle('is-blocked', blocked);
  robot.style.setProperty('--previous-position', robot.style.transform || 'translate(0px, 0px)');
  robot.style.transform = 'translate(' + column * 40 + 'px, ' + row * 40 + 'px)';
});

const savings = document.getElementById('saldo-cofrinho');
const balance = savings.querySelector('.savings-balance');
const coins = savings.querySelectorAll('.savings-coin');
const options = savings.querySelectorAll('[data-option]');
const savingsSteps = [
  { lines: [4], balance: 0, description: 'O saldo começa em 0. O programa espera a primeira opção.' },
  { lines: [13], option: '1', balance: 20, description: 'Opção 1. O depósito de 20 leva o saldo a 20.' },
  { lines: [2], option: '2', balance: 20, description: 'Opção 2. pode_sacar(20, 5) devolve verdadeiro.' },
  { lines: [18], option: '2', balance: 15, description: 'O saque de 5 é permitido. O saldo passa a 15.' },
  { lines: [22], option: '3', balance: 15, description: 'Opção 3. O programa escreve “Saldo: 15”.' },
  { lines: [24], option: '0', balance: 15, description: 'Opção 0. pare encerra o laço com saldo 15.' },
];
const advanceSavings = preparePlayback(savings, savingsSteps, step => {
  balance.textContent = step.balance;
  coins.forEach((coin, index) => coin.classList.toggle('is-shown', (index + 1) * 5 <= step.balance));
  for (const option of options) {
    option.classList.toggle('is-current', option.dataset.option === step.option);
  }
});

let playback;
function stopPlayback() {
  clearInterval(playback);
  playback = undefined;
}

function syncPlayback() {
  if (document.hidden) {
    stopPlayback();
  } else if (playback === undefined) {
    playback = setInterval(() => {
      advanceGrades();
      advanceRobot();
      advanceSavings();
    }, 3000);
  }
}

document.addEventListener('visibilitychange', syncPlayback);
window.addEventListener('pagehide', stopPlayback);
window.addEventListener('pageshow', syncPlayback);
syncPlayback();
