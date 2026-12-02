import type { ReactNode } from 'react';

export type SceneData = {
  lesson: number;
  inputs: readonly string[];
  output: readonly string[];
  step: number;
  final: boolean;
};

type Tone = 'muted' | 'accent' | 'danger';

export function valueAt(values: readonly string[], index: number) {
  return values[index] ?? '—';
}

export function numeric(value: string | undefined, fallback = 0) {
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
}

export function compact(value: string, maxLength: number) {
  const chars = Array.from(value);
  return chars.length > maxLength ? chars.slice(0, maxLength - 1).join('') + '…' : value;
}

export function Move({ x, y, children }: { x: number; y: number; children: ReactNode }) {
  return <g className="scene-move" style={{ transform: 'translate(' + x + 'px, ' + y + 'px)' }}>{children}</g>;
}

export function Label({ x, y, children, tone, small = false, align = 'middle' }: {
  x: number; y: number; children: ReactNode; tone?: Tone; small?: boolean; align?: 'start' | 'middle' | 'end';
}) {
  return <text x={x} y={y} textAnchor={align} className={small ? 'scene-small-label' : undefined} data-tone={tone}>{children}</text>;
}

export function Surface({ x, y, width, height, tone, className }: {
  x: number; y: number; width: number; height: number; tone?: Tone; className?: string;
}) {
  return <rect x={x} y={y} width={width} height={height} rx={4} className={'scene-surface' + (className ? ' ' + className : '')} data-tone={tone}/>;
}

export function ValueBox({ x, y, value, label, width = 48, tone }: {
  x: number; y: number; value: string; label?: string; width?: number; tone?: Tone;
}) {
  return <g>
    <Surface x={x} y={y} width={width} height={32} tone={tone}/>
    <Label x={x + width / 2} y={y + 21} tone={tone}>{compact(value, Math.max(4, Math.floor(width / 9)))}</Label>
    {label && <Label x={x + width / 2} y={y + 48} tone="muted" small>{label}</Label>}
  </g>;
}

export function Arrow({ x, y, length = 24, tone = 'muted' }: { x: number; y: number; length?: number; tone?: Tone }) {
  return <path className="scene-line" data-tone={tone}
    d={'M' + x + ' ' + y + 'h' + length + 'm-6 -5l6 5-6 5'}/>;
}

export function Lock({ x, y, open, tone }: { x: number; y: number; open: boolean; tone?: Tone }) {
  return <g transform={'translate(' + x + ' ' + y + ')'}>
    <path className="scene-line" data-tone={tone} d={open ? 'M-7 0v-9a7 7 0 0114 0v3' : 'M-7 0v-7a7 7 0 0114 0v7'}/>
    <rect x={-12} y={0} width={24} height={17} rx={3} className="scene-surface" data-tone={tone}/>
    <path className="scene-line" data-tone={tone} d="M0 6v5"/>
  </g>;
}

export function Crystal({ x, y, tone }: { x: number; y: number; tone?: Tone }) {
  return <path className="scene-surface" data-tone={tone} d={'M' + x + ' ' + (y - 13) + 'l10 13-10 13-10-13z'}/>;
}

export function positionsAfter(before: readonly string[], after: readonly string[]) {
  const used = new Set<number>();
  return before.map((value, index) => {
    const match = after.findIndex((item, destination) => value === item && !used.has(destination));
    if (match === -1) return index;
    used.add(match);
    return match;
  });
}

export function Bars({ values, positions, marked, average }: {
  values: readonly string[]; positions?: readonly number[]; marked: ReadonlyMap<number, string>; average?: number;
}) {
  const numbers = values.map(value => numeric(value));
  const low = Math.min(0, ...numbers, average ?? 0);
  const high = Math.max(0, ...numbers, average ?? 0);
  const y = (number: number) => 101 - 49 * ((number - low) / (high - low || 1));
  const zero = y(0);
  const pitch = 268 / Math.max(values.length, 1);
  const averageY = average === undefined ? undefined : y(average);
  return <g className="scene-chart">
    <path className="scene-line scene-guide" d={'M24 ' + zero + 'h272'}/>
    {averageY !== undefined && <path className="scene-line scene-reference-line" data-tone="accent" d={'M24 ' + averageY + 'h272'}/>}
    {values.map((value, index) => {
      const barY = y(numbers[index]);
      const center = 26 + pitch * ((positions?.[index] ?? index) + 0.5);
      const positive = numbers[index] >= 0;
      const annotation = marked.get(index);
      return <Move key={index} x={center} y={0}>
        <Surface x={-12} y={Math.min(barY, zero) - (barY === zero ? 2 : 0)} width={24}
          height={Math.max(2, Math.abs(barY - zero))} tone={annotation ? 'accent' : undefined}/>
        <Label x={0} y={positive ? barY - 8 : barY + 16} small={values.length > 4}>{value}</Label>
        {annotation && <Label x={0} y={140} tone="accent" small>{annotation}</Label>}
      </Move>;
    })}
  </g>;
}
