import { Arrow, Bars, Crystal, Label, Lock, Move, Surface, ValueBox, numeric, positionsAfter, valueAt, type SceneData } from './primitives';

function Clock({ x, hour, active }: { x: number; hour: string; active: boolean }) {
  const angle = (numeric(hour) % 12) * 30;
  const tone = active ? 'accent' : 'muted';
  return <g transform={'translate(' + x + ' 63)'}>
    <circle r={33} className="scene-surface" data-tone={tone}/>
    <path className="scene-line" d="M0-29v4m29 25h-4m-25 29v-4m-29-25h4"/>
    <path className="scene-line" data-tone={tone} d="M0 0v-21"/>
    <path className="scene-line" data-tone={tone} d="M0 0v-14" transform={'rotate(' + angle + ')'}/>
    <circle r={2.5} className="scene-dot" data-tone={tone}/>
    <Label x={0} y={53} tone={tone} small>{hour}h</Label>
  </g>;
}

function Midnight({ inputs, output, step, final }: SceneData) {
  const crossesMidnight = numeric(inputs[1]) <= numeric(inputs[0]);
  return <>
    <Clock x={65} hour={valueAt(inputs, 0)} active/>
    <Clock x={255} hour={valueAt(inputs, 1)} active={final}/>
    <Arrow x={115} y={63} length={90} tone={step > 0 ? 'accent' : 'muted'}/>
    {crossesMidnight && <g>
      <circle className="scene-surface" data-tone={step > 0 ? 'accent' : undefined} cx={160} cy={63} r={5}/>
      <Label x={160} y={47} small tone={step > 0 ? 'accent' : 'muted'}>00h</Label>
    </g>}
    <Label x={160} y={135} tone={final ? 'accent' : 'muted'}>
      {final ? valueAt(output, 0) + (output[0] === '1' ? ' hora' : ' horas') : 'Início → Fim'}
    </Label>
  </>;
}

function Podium({ inputs, output, final }: SceneData) {
  const positions = positionsAfter(inputs, output);
  const scores = output.map(value => numeric(value));
  const min = Math.min(...scores);
  const max = Math.max(...scores);
  const height = (index: number) => final ? 27 + 26 * (((scores[index] ?? min) - min) / (max - min || 1)) : 27;
  return <>
    {[0, 1, 2].map(index => {
      const level = height(index);
      return <g key={index}>
        <Surface x={36 + index * 84} y={111 - level} width={80} height={level}
          tone={final && index === 2 ? 'accent' : undefined}/>
        <Label x={76 + index * 84} y={103} small tone="muted">{index + 1}</Label>
      </g>;
    })}
    {inputs.map((value, index) => {
      const position = final ? positions[index] : index;
      return <Move key={index} x={76 + position * 84} y={102 - height(position)}>
        <Label x={0} y={0} tone={final && position === 2 ? 'accent' : undefined}>{value}</Label>
      </Move>;
    })}
    <Label x={160} y={133} tone={final ? 'accent' : 'muted'} small>{final ? 'Menor → Maior' : 'Pontuações recebidas'}</Label>
  </>;
}

function Triangle({ inputs, output, final }: SceneData) {
  const sides = inputs.map(value => numeric(value));
  const largest = Math.max(1, ...sides);
  const formed = output[0] === 'Forma um triângulo';
  if (!formed || !final) {
    return <>
      {sides.map((side, index) => {
        const y = 38 + index * 28;
        return <g key={index}>
          <path className="scene-line scene-heavy" data-tone={final ? 'danger' : 'accent'} d={'M73 ' + y + 'h' + Math.max(2, 143 * side / largest)}/>
          <Label x={231} y={y + 5} align="start" small>{valueAt(inputs, index)}</Label>
        </g>;
      })}
      <Label x={160} y={135} tone={final ? 'danger' : 'muted'}>{final ? valueAt(output, 0) : 'Três lados'}</Label>
    </>;
  }
  const [base, left, right] = sides;
  const projection = (base * base + left * left - right * right) / (2 * base);
  const height = Math.sqrt(Math.max(0, left * left - projection * projection));
  const minX = Math.min(0, projection);
  const maxX = Math.max(base, projection);
  const scale = Math.min(144 / (maxX - minX), 66 / Math.max(height, 1));
  const a = 160 - (maxX + minX) * scale / 2;
  const b = a + base * scale;
  const c = a + projection * scale;
  const top = 104 - height * scale;
  return <>
    <polygon className="scene-surface" data-tone="accent" points={[a + ',104', b + ',104', c + ',' + top].join(' ')}/>
    <Label x={(a + b) / 2} y={98} small>{base}</Label>
    <Label x={(a + c) / 2 - 12} y={(top + 104) / 2} small>{left}</Label>
    <Label x={(b + c) / 2 + 12} y={(top + 104) / 2} small>{right}</Label>
    <Label x={160} y={135} tone="accent">{valueAt(output, 0)}</Label>
  </>;
}

function SecretDoor({ inputs, output, step, final }: SceneData) {
  const isOpen = output[0] === 'Porta aberta';
  const unlocked = final && isOpen;
  const tone = final && !isOpen ? 'danger' : unlocked ? 'accent' : 'muted';
  return <>
    <ValueBox x={34} y={26} width={85} value={valueAt(inputs, 0)} label="Código" tone={step > 0 && inputs.length < 2 ? 'danger' : undefined}/>
    {inputs.length > 1 && <ValueBox x={34} y={89} width={85} value={valueAt(inputs, 1)} label="Chave" tone={step > 0 ? tone : undefined}/>}
    <Arrow x={137} y={70} length={30} tone={tone}/>
    <Surface x={185} y={24} width={86} height={90} tone={tone}/>
    <path className="scene-line" data-tone={tone} d={unlocked ? 'M185 24l44 13v65l-44 12' : 'M194 33h68v73h-68Z'}/>
    <Lock x={unlocked ? 245 : 228} y={59} open={unlocked} tone={tone}/>
    <Label x={229} y={135} tone={tone} small>{final ? valueAt(output, 0) : 'Porta fechada'}</Label>
  </>;
}

function Achievement({ inputs, output, final }: SceneData) {
  const reached = output[0] === 'Conquista liberada';
  const tone = !final ? 'muted' : reached ? 'accent' : 'danger';
  return <>
    <ValueBox x={31} y={36} width={81} value={valueAt(inputs, 0)} label="Missões"/>
    <ValueBox x={123} y={36} width={81} value={valueAt(inputs, 1)} label="Pontos"/>
    <Arrow x={213} y={52} length={20} tone={tone}/>
    <path className="scene-surface" data-tone={tone} d="M262 25l10 5 12 0 4 11 7 9-5 10-1 12-11 4-10 7-10-6-12-2-3-10-8-9 5-11 3-12 10-2z"/>
    <Lock x={266} y={51} open={final && reached} tone={tone}/>
    <Label x={160} y={129} tone={tone}>{final ? valueAt(output, 0) : 'Requisitos da conquista'}</Label>
  </>;
}

function Stairs({ output, step, final }: SceneData) {
  const visible = final ? output.length : step > 0 ? Math.ceil(output.length / 2) : 0;
  const width = 252 / Math.max(1, output.length);
  const rise = 82 / Math.max(1, output.length);
  return <>
    {output.map((value, index) => {
      const x = 34 + width * index;
      const height = 17 + rise * index;
      const y = 121 - height;
      const active = index < visible;
      return <g key={index}>
        <Surface x={x} y={y} width={width - 1} height={height} tone={active ? 'accent' : undefined}/>
        <g className="scene-reveal" data-revealed={active}>
          <Label x={x + width / 2} y={y - 7} tone="accent" small>{value}</Label>
        </g>
      </g>;
    })}
    <Label x={160} y={141} small tone="muted">{visible} de {output.length} degraus</Label>
  </>;
}

function SafeDivision({ inputs, output, step, final }: SceneData) {
  const denominators = inputs.slice(1);
  const width = Math.min(56, 250 / Math.max(1, denominators.length));
  return <>
    <Label x={27} y={37} align="start" small tone="muted">Número a dividir</Label>
    <ValueBox x={235} y={17} width={60} value={valueAt(inputs, 0)}/>
    <Label x={27} y={65} align="start" small tone="muted">Tentativas de divisor</Label>
    {denominators.map((value, index) => {
      const zero = numeric(value) === 0;
      const tone = step > 0 ? (zero ? 'danger' : 'accent') : undefined;
      return <ValueBox key={index} x={27 + index * (width + 7)} y={75} width={width} value={step > 0 ? (zero ? '× ' : '✓ ') + value : value} tone={tone}/>;
    })}
    <Label x={160} y={135} tone={final ? 'accent' : 'muted'}>{final ? 'Resultado: ' + valueAt(output, 0) : 'Divisor diferente de zero'}</Label>
  </>;
}

function CoinCollection({ inputs, output, step, final }: SceneData) {
  const visible = final ? inputs.length : step > 0 ? Math.ceil(inputs.length / 2) : 0;
  return <>
    {inputs.map((value, index) => {
      const x = 43 + index * 58;
      const tone = index < visible ? 'accent' : undefined;
      return <Move key={index} x={x} y={index < visible ? 65 : 48}>
        <circle className="scene-surface" data-tone={tone} r={20}/>
        <circle className="scene-line scene-guide" r={15.5}/>
        <Label x={0} y={5} tone={tone}>{value}</Label>
      </Move>;
    })}
    <path className="scene-line" d="M24 86v14h272V86"/>
    <Label x={160} y={130} tone={final ? 'accent' : 'muted'}>
      {final ? 'Total: ' + valueAt(output, 0) + ' moedas' : visible + ' de ' + inputs.length + ' valores coletados'}
    </Label>
  </>;
}

function CrystalGroups({ inputs, output, final }: SceneData) {
  let inside = 0;
  let outside = 0;
  return <>
    <path className="scene-line scene-guide" d="M78 104H299"/>
    <Label x={22} y={44} align="start" small tone="muted">{final ? '10 a 20' : 'Cristais recebidos'}</Label>
    {final && <Label x={22} y={89} align="start" small tone="muted">Fora</Label>}
    {inputs.map((value, index) => {
      const number = numeric(value);
      const inRange = number >= 10 && number <= 20;
      const order = inRange ? inside++ : outside++;
      return <Move key={index} x={final ? 115 + order * 36 : 55 + index * 52} y={final ? (inRange ? 38 : 82) : 69}>
        <Crystal x={0} y={0} tone={inRange && final ? 'accent' : undefined}/>
        <Label x={0} y={25} small>{value}</Label>
      </Move>;
    })}
    <Label x={160} y={134} tone={final ? 'accent' : 'muted'} small>{final
      ? valueAt(output, 0) + ' dentro · ' + valueAt(output, 1) + ' fora'
      : 'Intervalo de 10 a 20'}</Label>
  </>;
}

function TemperatureRecords({ inputs, output, final }: SceneData) {
  const marked = new Map<number, string>();
  if (final) {
    const highest = inputs.indexOf(output[0]);
    const lowest = inputs.indexOf(output[1]);
    marked.set(highest, highest === lowest ? 'Mín/Máx' : 'Máx');
    if (lowest !== highest) marked.set(lowest, 'Mín');
  }
  return <>
    <Label x={26} y={21} tone="muted" align="start" small>Temperaturas (°C)</Label>
    <Bars values={inputs} marked={marked}/>
  </>;
}

export function LogicScenes(data: SceneData) {
  switch (data.lesson) {
    case 11: return <Midnight {...data}/>;
    case 12: return <Podium {...data}/>;
    case 13: return <Triangle {...data}/>;
    case 14: return <SecretDoor {...data}/>;
    case 15: return <Achievement {...data}/>;
    case 16: return <Stairs {...data}/>;
    case 17: return <SafeDivision {...data}/>;
    case 18: return <CoinCollection {...data}/>;
    case 19: return <CrystalGroups {...data}/>;
    case 20: return <TemperatureRecords {...data}/>;
    default: return null;
  }
}
