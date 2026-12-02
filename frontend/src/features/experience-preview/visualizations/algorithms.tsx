import { Bars, Crystal, Label, Move, Surface, ValueBox, compact, numeric, positionsAfter, valueAt, type SceneData } from './primitives';

function Inventory({ inputs, output, step, final }: SceneData) {
  const items = inputs.filter((_, index) => index % 2 === 0);
  const count = final ? items.length : step > 0 ? Math.ceil(items.length / 2) : 0;
  const pitch = 263 / Math.max(1, items.length);
  const width = Math.min(70, pitch - 6);
  return <>
    <Label x={160} y={33} tone="muted" small>Inventário · {count} de {items.length}</Label>
    {items.map((value, index) => {
      const x = 28 + pitch * (index + 0.5) - width / 2;
      const tone = index < count ? 'accent' : undefined;
      return <g key={index}>
        <Surface x={x} y={50} width={width} height={45} tone={tone}/>
        <path className="scene-line scene-guide" d={'M' + x + ' 61h' + width}/>
        <Label x={x + width / 2} y={81} tone={tone}>{value}</Label>
      </g>;
    })}
    <g className="scene-reveal" data-revealed={final}>
      <Label x={93} y={131} tone="accent" small>Total: {valueAt(output, 0)}</Label>
      <Label x={226} y={131} tone="accent" small>Média: {valueAt(output, 1)}</Label>
    </g>
  </>;
}

function MultiplicationGrid({ output, step, final }: SceneData) {
  const rows = output.map(line => line.trim().split(/\s+/));
  const size = Math.min(31, 108 / Math.max(2, rows.length));
  const x = 160 - rows.length * size / 2;
  const y = 34 + (110 - rows.length * size) / 2;
  return <>
    <Label x={x - 18} y={y - 6} tone="muted">×</Label>
    {rows.map((values, row) => {
      const cellY = y + row * size;
      const active = final || (step > 0 && row === 0);
      return <g key={row}>
        <Label x={x - 17} y={cellY + size / 2 + 5} tone="muted" small>{row + 1}</Label>
        <Label x={x + (row + 0.5) * size} y={y - 6} tone="muted" small>{row + 1}</Label>
        {values.map((value, column) => {
          const cellX = x + column * size;
          return <g key={column}>
            <Surface x={cellX} y={cellY} width={size - 1} height={size - 1} tone={active ? 'accent' : undefined}/>
            <g className="scene-reveal" data-revealed={active}>
              <Label x={cellX + size / 2} y={cellY + size / 2 + 5} small>{value}</Label>
            </g>
          </g>;
        })}
      </g>;
    })}
  </>;
}

function Wall({ inputs, output, step, final }: SceneData) {
  const rows = output.map(line => Array.from(line));
  const columns = Math.max(1, ...rows.map(row => row.length));
  const unit = Math.min(32, 242 / columns, 99 / Math.max(rows.length, 1));
  const x = 160 - columns * unit / 2;
  const y = 38 + (98 - rows.length * unit) / 2;
  return <>
    <Label x={160} y={23} tone="muted" small>{valueAt(inputs, 0)} × {valueAt(inputs, 1)} blocos</Label>
    {rows.map((row, index) => row.map((value, column) => {
      const cellX = x + unit * column;
      const cellY = y + unit * index;
      const shown = final || (step > 0 && (index === 0 || index === rows.length - 1) && value === '+');
      return <g key={index * columns + column}>
        <Surface x={cellX} y={cellY} width={unit - 1.5} height={unit - 1.5}
          tone={value === '+' && shown ? 'accent' : undefined}/>
        <g className="scene-reveal" data-revealed={shown}>
          <Label x={cellX + unit / 2} y={cellY + unit / 2 + 5} small tone={value === '+' ? 'accent' : 'muted'}>
            {value === '.' ? '·' : value}
          </Label>
        </g>
      </g>;
    }))}
  </>;
}

function CharacterSearch({ inputs, output, final }: SceneData) {
  const target = valueAt(inputs, 4);
  const names = inputs.slice(0, 4);
  const match = output[0] === 'Achei' ? names.indexOf(target) : -1;
  return <>
    <Label x={160} y={27} small tone="muted">Procurando: {compact(target, 23)}</Label>
    {names.map((name, index) => {
      const x = 47 + index * 75;
      const found = final && index === match;
      const tone = found ? 'accent' : undefined;
      return <g key={index}>
        <Surface x={x - 31} y={40} width={62} height={66} tone={tone}/>
        <circle className="scene-line" data-tone={tone} cx={x} cy={57} r={6}/>
        <path className="scene-line" data-tone={tone} d={'M' + (x - 11) + ' 78v-4q11-13 22 0v4'}/>
        <Label x={x} y={97} small tone={tone}>{compact(name, 7)}</Label>
        {found && <Label x={x + 19} y={59} small tone="accent">✓</Label>}
      </g>;
    })}
    <Label x={160} y={135} tone={final && match >= 0 ? 'accent' : 'muted'}>{final ? valueAt(output, 0) : 'Ordem dos personagens'}</Label>
  </>;
}

function Train({ inputs, final }: SceneData) {
  return <>
    <path className="scene-line scene-guide" d="M18 111h284M18 116h284"/>
    <path className="scene-line" d="M31 85h258"/>
    {inputs.map((value, index) => {
      const position = final ? inputs.length - 1 - index : index;
      return <Move key={index} x={50 + position * 73} y={73}>
        <Surface x={-29} y={-15} width={58} height={39} tone={final ? 'accent' : undefined}/>
        <Label x={0} y={10}>{value}</Label>
        <circle className="scene-surface" cx={-16} cy={27} r={6}/>
        <circle className="scene-surface" cx={16} cy={27} r={6}/>
      </Move>;
    })}
    <Label x={160} y={140} tone={final ? 'accent' : 'muted'} small>{final ? 'Ordem invertida' : 'Ordem dos vagões'}</Label>
  </>;
}

function CrystalMultiplication({ inputs, output, final }: SceneData) {
  const crystals = inputs.slice(0, 4);
  return <>
    <Label x={160} y={23} small tone="muted">Multiplicador × {valueAt(inputs, 4)}</Label>
    {crystals.map((value, index) => {
      const x = 52 + index * 72;
      return <g key={index}>
        <Crystal x={x} y={43} tone={final ? 'accent' : undefined}/>
        <ValueBox x={x - 25} y={61} width={50} value={value}/>
        <g className="scene-reveal" data-revealed={final}>
          <path className="scene-line" data-tone="accent" d={'M' + x + ' 97v12m-4-4 4 4 4-4'}/>
          <Label x={x} y={134} tone="accent">{valueAt(output, index)}</Label>
        </g>
      </g>;
    })}
  </>;
}

function CombineInventories({ inputs, output, final }: SceneData) {
  const rows = [inputs.slice(0, 3), inputs.slice(3, 6), output];
  return <>
    {rows.map((row, index) => {
      const y = 20 + 42 * index;
      return <g key={index}>
        <Label x={25} y={y + 21} align="start" small tone={index === 2 && final ? 'accent' : 'muted'}>
          {index === 0 ? 'Inventário A' : index === 1 ? 'Inventário B' : 'Combinado'}
        </Label>
        {row.map((value, column) =>
          <ValueBox key={column} x={123 + 59 * column} y={y} width={52} value={index < 2 || final ? value : '—'}
            tone={index === 2 && final ? 'accent' : undefined}/>,
        )}
      </g>;
    })}
  </>;
}

function AboveAverage({ inputs, output, final }: SceneData) {
  const average = numeric(output[0]);
  const marked = new Map<number, string>();
  if (final) inputs.forEach((value, index) => {
    if (numeric(value) > average) marked.set(index, 'Acima');
  });
  return <>
    <Label x={26} y={21} tone={final ? 'accent' : 'muted'} align="start" small>
      {final ? 'Média: ' + valueAt(output, 0) + ' · ' + valueAt(output, 1) + ' acima' : 'Valores recebidos'}
    </Label>
    <Bars values={inputs} marked={marked} average={final ? average : undefined}/>
  </>;
}

function Ordering({ inputs, output, final }: SceneData) {
  return <>
    <Label x={26} y={21} tone={final ? 'accent' : 'muted'} align="start" small>{final ? 'Menor → Maior' : 'Ordem recebida'}</Label>
    <Bars values={inputs} marked={new Map()} positions={final ? positionsAfter(inputs, output) : undefined}/>
  </>;
}

function Duplicates({ inputs, output, final }: SceneData) {
  const repeated = new Set(output.filter(value => /^\d+$/.test(value)).map(value => Number(value)));
  const label = repeated.size ? 'Índices repetidos: ' + [...repeated].join(', ') : 'Sem duplicatas';
  return <>
    {final && inputs.map((value, index) => {
      if (!repeated.has(index)) return null;
      const next = inputs.indexOf(value, index + 1);
      if (next < 0) return null;
      const start = 48 + index * 56;
      const end = 48 + next * 56;
      const middle = (start + end) / 2;
      return <g key={index}>
        <path className="scene-line" data-tone="accent" d={'M' + start + ' 62Q' + middle + ' ' + (15 + index * 9) + ' ' + end + ' 62'}/>
        <Label x={middle} y={34 + index * 4} tone="accent" small>=</Label>
      </g>;
    })}
    {inputs.map((value, index) => <ValueBox key={index} x={25 + index * 56} y={65} width={46} value={value}
      label={String(index)} tone={final && repeated.has(index) ? 'accent' : undefined}/>)}
    <Label x={160} y={140} tone={final ? 'accent' : 'muted'} small>{final ? label : 'Posições do vetor começam em 0'}</Label>
  </>;
}

export function AlgorithmScenes(data: SceneData) {
  switch (data.lesson) {
    case 21: return <Inventory {...data}/>;
    case 22: return <MultiplicationGrid {...data}/>;
    case 23: return <Wall {...data}/>;
    case 24: return <CharacterSearch {...data}/>;
    case 25: return <Train {...data}/>;
    case 26: return <CrystalMultiplication {...data}/>;
    case 27: return <CombineInventories {...data}/>;
    case 28: return <AboveAverage {...data}/>;
    case 29: return <Ordering {...data}/>;
    case 30: return <Duplicates {...data}/>;
    default: return null;
  }
}
