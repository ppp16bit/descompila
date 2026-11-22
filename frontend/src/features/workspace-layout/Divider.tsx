import { useEffect, useRef, type CSSProperties, type PointerEvent } from 'react';

export function Divider({ label, dividerId, axis, value, min, max, style, onChange, onResizing }: {
  dividerId?: string;
  label: string; axis: 'horizontal' | 'vertical'; value: number; min: number; max: number; style?: CSSProperties;
  onChange: (value: number) => void; onResizing: (active: boolean) => void;
}) {
  const start = useRef<{ id: number; position: number; value: number } | null>(null);
  const disabled = max - min < 1;
  const position = (event: PointerEvent) => axis === 'horizontal' ? event.clientX : event.clientY;
  function change(next: number) {
    const bounded = Math.max(min, Math.min(max, next));
    if (Math.abs(bounded - value) >= .25) onChange(bounded);
  }
  function finish(event: PointerEvent<HTMLDivElement>) {
    if (start.current?.id !== event.pointerId) return;
    start.current = null;
    if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId);
    onResizing(false);
  }
  useEffect(() => () => { if (start.current) onResizing(false); }, [onResizing]);
  return <div className={`workspace-divider divider-${axis}`} role="separator" tabIndex={disabled ? -1 : 0}
    data-layout-divider={dividerId}
    data-at-limit={!disabled && (value - min < 1 || max - value < 1)}
    aria-label={label} aria-orientation={axis === 'horizontal' ? 'vertical' : 'horizontal'}
    aria-disabled={disabled} aria-valuemin={Math.round(min)} aria-valuemax={Math.round(max)}
    aria-valuenow={Math.round(value)} aria-valuetext={`${Math.round(value)} pixels`} style={style}
    onPointerDown={event => {
      if (disabled || !event.isPrimary || event.button !== 0 || start.current) return;
      event.preventDefault();
      event.currentTarget.setPointerCapture(event.pointerId);
      start.current = { id: event.pointerId, position: position(event), value };
      onResizing(true);
    }}
    onPointerMove={event => {
      if (start.current?.id !== event.pointerId) return;
      change(start.current.value + position(event) - start.current.position);
    }}
    onPointerUp={finish}
    onPointerCancel={finish}
    onLostPointerCapture={finish}
    onKeyDown={event => {
      if (disabled) return;
      const negative = axis === 'horizontal' ? 'ArrowLeft' : 'ArrowUp';
      const positive = axis === 'horizontal' ? 'ArrowRight' : 'ArrowDown';
      const step = event.shiftKey ? 32 : 12;
      const next = { [negative]: value - step, [positive]: value + step, Home: min, End: max }[event.key];
      if (next === undefined) return;
      event.preventDefault();
      change(next);
    }}/>;
}
