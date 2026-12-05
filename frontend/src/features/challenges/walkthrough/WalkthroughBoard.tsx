import { useId, type CSSProperties } from 'react';
import { Arrow, compact, Label, Surface } from '../../experience-preview/visualizations/primitives';
import type { WalkthroughCell, WalkthroughRow, WalkthroughStep } from './model';
import '../../experience-preview/visualizations/scene.css';

function Cell({ cell, kind }: { cell: WalkthroughCell; kind: WalkthroughRow['kind'] }) {
  const value = compact(cell.value || 'Texto vazio', 25);
  const index = cell.index === undefined ? undefined : compact(cell.index, 20);
  const decision = kind === 'decision';
  const width = Math.max(kind === 'grid' ? 36 : 44, Array.from(value).length * 8 + (decision ? 46 : 21),
    index === undefined ? 0 : Array.from(index).length * 8 + 12);
  const tone = cell.tone === 'reject' ? 'danger' : cell.tone ? 'accent' : undefined;
  const label = cell.index === undefined ? cell.value : cell.index + ': ' + cell.value;

  return <svg className="walkthrough-cell" data-state={cell.tone} role="img" aria-label={label || 'Texto vazio'}
    width={width} viewBox={`0 0 ${width} ${cell.index === undefined ? 36 : 54}`}>
    <title>{label}</title>
    <Surface x={1} y={2} width={width - 2} height={32} tone={tone}/>
    {decision && <g className="walkthrough-decision" data-tone={tone ?? 'muted'}>
      <path className="scene-line" data-tone={tone} d="M15 9l9 9-9 9-9-9z"/>
      {cell.tone === 'reject' ? <path className="scene-line" data-tone="danger" d="m12 15 6 6m0-6-6 6"/>
        : cell.tone === 'done' ? <path className="scene-line" data-tone="accent" d="m11 18 3 3 5-6"/>
          : cell.tone === 'active' && <circle className="scene-dot" data-tone="accent" cx={15} cy={18} r={2}/>}
    </g>}
    <Label x={decision ? (width + 23) / 2 : width / 2} y={23} small tone={tone}>{value}</Label>
    {index !== undefined && <Label x={width / 2} y={49} small tone="muted">{index}</Label>}
  </svg>;
}

export function WalkthroughBoard({ frame }: { frame: WalkthroughStep }) {
  const id = useId();
  return <figure className="walkthrough-board challenge-scene" aria-label="Estado dos valores nesta etapa">
    {frame.operation && <div className="walkthrough-operation">
      <svg viewBox="0 0 27 16" width="27" height="16" aria-hidden="true">
        <Arrow x={1} y={8} tone="accent"/>
      </svg>
      <span>{frame.operation}</span>
    </div>}
    {frame.rows.map((row, index) => <div key={index} className="walkthrough-row" data-kind={row.kind} role="group"
      aria-labelledby={id + '-row-' + index}>
      <span id={id + '-row-' + index}>{row.label}</span>
      <div style={row.kind === 'grid' ? { '--walkthrough-columns': row.cells.length } as CSSProperties : undefined}>
        {row.cells.map((cell, column) => <Cell key={column} cell={cell} kind={row.kind}/>)}
      </div>
    </div>)}
  </figure>;
}
