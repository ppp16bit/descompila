import { Arrow, Label, Lock, Move, Surface, ValueBox, compact, numeric, valueAt, type SceneData } from './primitives';

function Terminal({ message, final }: { message: string; final: boolean }) {
  return <>
    <Surface x={28} y={25} width={264} height={104}/>
    <path className="scene-line scene-guide" d="M28 53h264"/>
    <Label x={43} y={44} align="start" small tone="muted">Saída do programa</Label>
    <Label x={44} y={98} align="start" tone="accent">›</Label>
    <g className="scene-reveal" data-revealed={final}>
      <Label x={64} y={98} align="start">{compact(message, 23)}</Label>
    </g>
    <g className="scene-reveal" data-revealed={!final}>
      <path className="scene-line" data-tone="accent" d="M64 100h10"/>
    </g>
  </>;
}

function NumberLine({ entered, result, final }: { entered: string; result: string; final: boolean }) {
  const number = numeric(entered);
  const values = [-3, -2, -1, 0, 1].map(offset => number + offset);
  return <>
    <path className="scene-line" d="M30 78h260m-5-4 5 4-5 4m-250-8-5 4 5 4"/>
    {values.map((value, index) => {
      const position = 52 + index * 54;
      return <g key={index}>
        <path className="scene-line" d={'M' + position + ' 73v10'}/>
        <Label x={position} y={107} small>{value}</Label>
      </g>;
    })}
    <Move x={final ? 160 : 214} y={0}>
      <circle className="scene-dot" data-tone="accent" cy={78} r={5}/>
      <path className="scene-line" data-tone="accent" d="M0 64v-12"/>
      <Label x={0} y={41} tone="accent">{final ? result : entered}</Label>
    </Move>
    <Label x={160} y={132} small tone="muted">{final ? 'Uma casa para trás' : 'Número recebido'}</Label>
  </>;
}

function Chests({ inputs, output, step, final }: SceneData) {
  const centers = [89, 231];
  return <>
    {centers.map((center, index) => <g key={center}>
      <Surface x={center - 41} y={58} width={82} height={56}/>
      <path className="scene-line" d={'M' + (center - 41) + ' 72l8-14h66l8 14m-82 0h82'}/>
      <Label x={center} y={135} tone="muted" small>{index === 0 ? 'Baú A' : 'Baú B'}</Label>
    </g>)}
    <path className="scene-line" d="M141 81h37l-5-5m5 5-5 5m6 10h-37l5-5m-5 5 5 5"/>
    {centers.map((_, index) => {
      const destination = step > 0 ? 1 - index : index;
      const value = final ? valueAt(output, destination) : valueAt(inputs, index);
      const y = step === 1 && !final ? (index === 0 ? 45 : 114) : 96;
      return <Move key={index} x={centers[destination]} y={y}>
        <Label x={0} y={0} tone={step > 0 ? 'accent' : undefined}>{compact(value, 8)}</Label>
      </Move>;
    })}
  </>;
}

function Land({ inputs, output, step, final }: SceneData) {
  const columns = Math.min(9, Math.max(1, Math.trunc(numeric(inputs[0], 1))));
  const rows = Math.min(7, Math.max(1, Math.trunc(numeric(inputs[1], 1))));
  const size = Math.min(26, 130 / columns, 90 / rows);
  const x = 35 + (140 - columns * size) / 2;
  const y = 48 + (78 - rows * size) / 2;
  return <>
    <Label x={x + columns * size / 2} y={y - 8} small tone="muted">{valueAt(inputs, 0)} colunas</Label>
    {Array.from({ length: rows }, (_, row) => Array.from({ length: columns }, (_, column) =>
      <Surface key={row * columns + column} x={x + column * size} y={y + row * size} width={size - 1} height={size - 1}
        tone={final || (step > 0 && row === 0) ? 'accent' : undefined}/>,
    ))}
    <Label x={x + columns * size / 2} y={y + rows * size + 15} small tone="muted">{valueAt(inputs, 1)} fileiras</Label>
    <Arrow x={184} y={88} length={23} tone={final ? 'accent' : 'muted'}/>
    <Label x={254} y={75} small tone="muted">Área</Label>
    <ValueBox x={220} y={84} width={68} value={final ? valueAt(output, 0) : '—'} tone={final ? 'accent' : undefined}/>
  </>;
}

function Calendar({ inputs, output, final }: SceneData) {
  return <>
    {['Anos', 'Meses', 'Dias'].map((label, index) => {
      const x = 28 + index * 92;
      return <g key={label}>
        <Surface x={x} y={32} width={80} height={66}/>
        <path className="scene-line" d={'M' + (x + 18) + ' 27v10m44-10v10M' + x + ' 54h80'}/>
        <Label x={x + 40} y={48} small tone="muted">{label}</Label>
        <Label x={x + 40} y={80}>{valueAt(inputs, index)}</Label>
      </g>;
    })}
    <g className="scene-reveal" data-revealed={final}>
      <path className="scene-line" data-tone="accent" d="M68 106v6h184v-6m-92 6v8"/>
      <Label x={160} y={139} tone="accent">{valueAt(output, 0)} dias</Label>
    </g>
  </>;
}

function Thermometers({ inputs, output, final }: SceneData) {
  const celsius = numeric(output[0]);
  const level = Math.min(1, Math.max(0, (celsius + 40) / 140));
  return <>
    {['°F', '°C'].map((unit, index) => {
      const x = 81 + index * 141;
      const active = index === 0 || final;
      const tone = active ? 'accent' : 'muted';
      return <g key={unit}>
        <path className="scene-line" d={'M' + (x - 6) + ' 101v-62a6 6 0 0112 0v62a12 12 0 11-12 0'}/>
        <path className="scene-line" d={'M' + (x + 12) + ' 45h10m-10 12h7m-7 12h10m-10 12h7m-7 12h10'}/>
        <g className="scene-reveal" data-revealed={active}>
          <path className="scene-line scene-heavy" data-tone={tone} d={'M' + x + ' 110V' + (100 - 55 * level)}/>
          <circle cx={x} cy={112} r={6} className="scene-dot" data-tone={tone}/>
        </g>
        <Label x={x + 41} y={73} tone={tone}>{unit}</Label>
        <Label x={x + 41} y={96} tone={tone} small>{active ? valueAt(index === 0 ? inputs : output, 0) : '—'}</Label>
      </g>;
    })}
    <Arrow x={146} y={67} length={26} tone={final ? 'accent' : 'muted'}/>
  </>;
}

function WeightedScore({ inputs, output, final }: SceneData) {
  const weights = [2, 3, 5];
  const starts = [26, 82, 161];
  return <>
    {weights.map((weight, index) => {
      const x = starts[index];
      const width = weight * 23;
      return <g key={weight}>
        <Surface x={x} y={72} width={width} height={17} tone={final ? 'accent' : undefined}/>
        <Label x={x + width / 2} y={60}>{valueAt(inputs, index)}</Label>
        <Label x={x + width / 2} y={108} tone="muted" small>Peso {weight}</Label>
      </g>;
    })}
    <Label x={26} y={35} align="start" tone="muted" small>Pontuações com pesos</Label>
    <g className="scene-reveal" data-revealed={final}>
      <Label x={160} y={137} tone="accent">Pontuação final: {valueAt(output, 0)}</Label>
    </g>
  </>;
}

function Level({ inputs, output, final }: SceneData) {
  const open = output[0] === 'Fase liberada';
  const tone = !final ? 'muted' : open ? 'accent' : 'danger';
  return <>
    <ValueBox x={37} y={58} width={76} value={valueAt(inputs, 0)} label="Pontos"/>
    <Arrow x={132} y={74} length={36} tone={tone}/>
    <Surface x={185} y={32} width={98} height={84} tone={tone}/>
    <Lock x={234} y={60} open={final && open} tone={tone}/>
    <Label x={234} y={98} tone={tone} small>Fase</Label>
    <Label x={160} y={137} tone={tone}>{final ? valueAt(output, 0) : 'Confira a pontuação'}</Label>
  </>;
}

function AppleShop({ inputs, output, final }: SceneData) {
  const count = Math.max(0, Math.trunc(numeric(inputs[0])));
  const icons = Math.min(count, 6);
  return <>
    <Surface x={32} y={34} width={132} height={79}/>
    {Array.from({ length: icons }, (_, index) => {
      const x = 57 + (index % 3) * 39;
      const y = 56 + Math.floor(index / 3) * 29;
      return <g key={index} transform={'translate(' + x + ' ' + y + ')'}>
        <path className="scene-surface" data-tone="accent" d="M0-5C-6-10-13-4-11 4-9 13-5 13 0 9c5 4 9 4 11-5C13-4 6-10 0-5Z"/>
        <path className="scene-line" data-tone="accent" d="M0-5v-7m0 2q6-6 9-3"/>
      </g>;
    })}
    {icons === 0 && <Label x={98} y={79} tone="muted" small>Cesto vazio</Label>}
    <Label x={98} y={134} tone="muted" small>{count} maçãs</Label>
    <Arrow x={177} y={76} length={22} tone={final ? 'accent' : 'muted'}/>
    <path className="scene-surface" data-tone={final ? 'accent' : undefined} d="M224 45h65v60h-65l-18-30z"/>
    <circle className="scene-dot" cx={220} cy={75} r={2}/>
    <Label x={255} y={67} tone="muted" small>Total</Label>
    <Label x={255} y={90} tone={final ? 'accent' : 'muted'}>{final ? valueAt(output, 0) : '—'}</Label>
    <Label x={255} y={128} tone="muted" small>Moedas</Label>
  </>;
}

function Scoreboard({ inputs, output, final }: SceneData) {
  const winner = valueAt(output, 0);
  const tie = numeric(inputs[1]) === numeric(inputs[3]);
  return <>
    {[0, 2].map((index, side) => {
      const x = side === 0 ? 23 : 182;
      const name = valueAt(inputs, index);
      const tone = final && !tie && winner === name ? 'accent' : undefined;
      return <g key={index}>
        <Surface x={x} y={34} width={115} height={70} tone={tone}/>
        <Label x={x + 57.5} y={54} small>{compact(name, 14)}</Label>
        <Label x={x + 57.5} y={86} tone={tone}>{valueAt(inputs, index + 1)}</Label>
      </g>;
    })}
    <Label x={160} y={75} tone="muted">×</Label>
    <Label x={160} y={132} tone={final ? 'accent' : 'muted'}>{final
      ? (tie ? 'Empate' : 'Venceu: ' + compact(winner, 21))
      : 'Placar da partida'}</Label>
  </>;
}

export function Fundamentals(data: SceneData) {
  switch (data.lesson) {
    case 1: return <Terminal message={valueAt(data.output, 0)} final={data.final}/>;
    case 2: return <NumberLine entered={valueAt(data.inputs, 0)} result={valueAt(data.output, 0)} final={data.final}/>;
    case 3: return <Chests {...data}/>;
    case 4: return <Land {...data}/>;
    case 5: return <Calendar {...data}/>;
    case 6: return <Thermometers {...data}/>;
    case 7: return <WeightedScore {...data}/>;
    case 8: return <Level {...data}/>;
    case 9: return <AppleShop {...data}/>;
    case 10: return <Scoreboard {...data}/>;
    default: return null;
  }
}
