import { useRef, type CSSProperties } from 'react';

export function Divider({ label, dividerId, axis, value, style, onChange, onResizing }: {
  dividerId?: string;
  label: string; axis: 'horizontal' | 'vertical'; value: number; style?: CSSProperties;
  onChange: (delta: number, startValue: number) => void; onResizing: (active: boolean) => void;
}) {
  const start = useRef<{ pointer: number; value: number } | null>(null);
  return <div className={`workspace-divider divider-${axis}`} role="separator" tabIndex={0}
    data-layout-divider={dividerId}
    aria-label={label} aria-orientation={axis === 'horizontal' ? 'vertical' : 'horizontal'}
    aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(value * 100)} style={style}
    onPointerDown={event => {
      if (event.button !== 0) return;
      event.preventDefault();
      event.currentTarget.setPointerCapture(event.pointerId);
      start.current = { pointer: axis === 'horizontal' ? event.clientX : event.clientY, value };
      onResizing(true);
    }}
    onPointerMove={event => {
      if (!start.current) return;
      const pointer = axis === 'horizontal' ? event.clientX : event.clientY;
      onChange(pointer - start.current.pointer, start.current.value);
    }}
    onPointerUp={event => {
      start.current = null;
      if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId);
      onResizing(false);
    }}
    onPointerCancel={() => { start.current = null; onResizing(false); }}
    onLostPointerCapture={() => { start.current = null; onResizing(false); }}
    onKeyDown={event => {
      const negative = axis === 'horizontal' ? 'ArrowLeft' : 'ArrowUp';
      const positive = axis === 'horizontal' ? 'ArrowRight' : 'ArrowDown';
      if (event.key !== negative && event.key !== positive) return;
      event.preventDefault();
      onChange((event.key === negative ? -1 : 1) * (event.shiftKey ? 32 : 12), value);
    }}/>;
}
