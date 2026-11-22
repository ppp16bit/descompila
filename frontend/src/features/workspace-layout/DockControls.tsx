import { useEffect, useRef, useState, type MouseEvent, type PointerEvent } from 'react';
import { dockTargetAt, type DockEdge, type PanelId, type Rect } from './model';
import type { useWorkspaceLayout } from './useWorkspaceLayout';
import { panelNames } from './LayoutMenu';

type DockLayout = Pick<ReturnType<typeof useWorkspaceLayout>, 'root' | 'geometry' | 'narrow' | 'previewDock' | 'finishMotion'>;
type Dock = (panel: PanelId, target: PanelId, edge: DockEdge) => void;
type Preview = { panel: PanelId; target: PanelId; edge: DockEdge; viewport: Rect; slot: Rect };
type Gesture = {
  panel: PanelId; pointer: number; handle: HTMLButtonElement;
  startX: number; startY: number; x: number; y: number;
  active: boolean; frame: number | null;
};

const sameRect = (a: Rect, b: Rect) => a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height;

export function usePanelDrag(layout: DockLayout, onDock: Dock) {
  const [panel, setPanel] = useState<PanelId | null>(null);
  const [preview, setPreview] = useState<Preview>();
  const gesture = useRef<Gesture | null>(null);
  const ignoreClick = useRef(false);
  const latest = useRef({ layout, onDock });
  latest.current = { layout, onDock };

  function readPreview(current: Gesture, canvas: HTMLDivElement): Preview | undefined {
    const { geometry, narrow, previewDock } = latest.current.layout;
    const bounds = canvas.getBoundingClientRect();
    const viewport = { x: bounds.left + canvas.clientLeft, y: bounds.top + canvas.clientTop,
      width: canvas.clientWidth, height: canvas.clientHeight };
    const x = current.x - viewport.x, y = current.y - viewport.y;
    if (x < 0 || y < 0 || x >= viewport.width || y >= viewport.height || !geometry.panels[current.panel]) return;
    const target = dockTargetAt(geometry.panels, current.panel, x + canvas.scrollLeft, y + canvas.scrollTop, narrow);
    if (!target) return;
    const slot = previewDock(current.panel, target.target, target.edge);
    if (!slot) return;
    return { panel: current.panel, ...target, viewport,
      slot: { ...slot, x: slot.x - canvas.scrollLeft, y: slot.y - canvas.scrollTop } };
  }

  function update(current: Gesture) {
    const canvas = latest.current.layout.root.current;
    if (!canvas) return;
    const next = readPreview(current, canvas);
    setPreview(previous => previous && next && previous.panel === next.panel && previous.target === next.target &&
      previous.edge === next.edge && sameRect(previous.viewport, next.viewport) && sameRect(previous.slot, next.slot) ? previous : next);

    const bounds = canvas.getBoundingClientRect();
    const offset = current.y - bounds.top;
    const margin = Math.min(42, bounds.height / 4);
    if (current.frame !== null || current.x < bounds.left || current.x >= bounds.right || offset < 0 || offset >= bounds.height) return;
    const delta = offset < margin ? -Math.ceil((margin - offset) / 3)
      : offset > bounds.height - margin ? Math.ceil((offset - bounds.height + margin) / 3) : 0;
    const nextScroll = Math.max(0, Math.min(canvas.scrollHeight - canvas.clientHeight, canvas.scrollTop + delta));
    if (!delta || nextScroll === canvas.scrollTop) return;
    current.frame = requestAnimationFrame(() => {
      current.frame = null;
      if (gesture.current !== current) return;
      canvas.scrollTop = nextScroll;
      update(current);
    });
  }

  function stop() {
    const current = gesture.current;
    if (!current) return;
    gesture.current = null;
    if (current.frame !== null) cancelAnimationFrame(current.frame);
    if (current.handle.hasPointerCapture(current.pointer)) current.handle.releasePointerCapture(current.pointer);
  }

  function cancel() {
    stop();
    setPanel(null);
    setPreview(undefined);
  }

  useEffect(() => {
    const canvas = latest.current.layout.root.current;
    function scroll() { if (gesture.current?.active) update(gesture.current); }
    function escape(event: KeyboardEvent) {
      if (!gesture.current?.active || event.key !== 'Escape') return;
      event.preventDefault();
      event.stopPropagation();
      cancel();
    }
    canvas?.addEventListener('scroll', scroll, { passive: true });
    window.addEventListener('blur', cancel);
    document.addEventListener('keydown', escape, true);
    return () => {
      canvas?.removeEventListener('scroll', scroll);
      window.removeEventListener('blur', cancel);
      document.removeEventListener('keydown', escape, true);
      stop();
    };
  }, []);

  const sourceVisible = panel === null || !!layout.geometry.panels[panel];
  useEffect(() => { if (!sourceVisible) cancel(); }, [sourceVisible]);

  function start(moved: PanelId, event: PointerEvent<HTMLButtonElement>) {
    if (!event.isPrimary || event.button !== 0 || gesture.current) return;
    ignoreClick.current = false;
    const { pointerId: pointer, clientX: x, clientY: y, currentTarget: handle } = event;
    handle.setPointerCapture(pointer);
    gesture.current = { panel: moved, pointer, handle, startX: x, startY: y, x, y, active: false, frame: null };
  }

  function move(event: PointerEvent<HTMLButtonElement>) {
    const current = gesture.current;
    if (!current || current.pointer !== event.pointerId) return;
    current.x = event.clientX;
    current.y = event.clientY;
    if (!current.active) {
      if (Math.hypot(current.x - current.startX, current.y - current.startY) < 6) return;
      current.active = true;
      ignoreClick.current = true;
      latest.current.layout.finishMotion();
      setPanel(current.panel);
    }
    update(current);
  }

  function drop(event: PointerEvent<HTMLButtonElement>) {
    const current = gesture.current;
    if (!current || current.pointer !== event.pointerId) return;
    current.x = event.clientX;
    current.y = event.clientY;
    const canvas = latest.current.layout.root.current;
    const destination = current.active && canvas ? readPreview(current, canvas) : undefined;
    cancel();
    if (destination) latest.current.onDock(current.panel, destination.target, destination.edge);
  }

  function cancelPointer(event: PointerEvent<HTMLButtonElement>) {
    if (gesture.current?.pointer === event.pointerId) cancel();
  }

  return {
    panel, preview, cancel,
    handle(moved: PanelId) {
      return {
        onPointerDown: (event: PointerEvent<HTMLButtonElement>) => start(moved, event),
        onPointerMove: move, onPointerUp: drop, onPointerCancel: cancelPointer, onLostPointerCapture: cancelPointer,
        onClick: (event: MouseEvent<HTMLButtonElement>) => {
          if (ignoreClick.current && event.detail > 0) { ignoreClick.current = false; return; }
          event.currentTarget.closest('.workspace-personalizable')?.querySelector<HTMLButtonElement>('.workspace-layout-menu > button')?.click();
        },
      };
    },
  };
}

export function DockHandle({ panel, drag }: { panel: PanelId; drag: ReturnType<typeof usePanelDrag> }) {
  return <button type="button" className="workspace-dock-handle" data-dragging={drag.panel === panel}
    aria-label={`Arrastar painel ${panelNames[panel]}`} title="Arraste para encaixar. Clique para abrir Layout."
    {...drag.handle(panel)}><span aria-hidden="true">⠿</span></button>;
}

export function DockPreview({ preview }: { preview: Preview }) {
  const { viewport, slot } = preview;
  return <div className="workspace-drop-layer" aria-hidden="true"
    style={{ left: viewport.x, top: viewport.y, width: viewport.width, height: viewport.height }}>
    <div className="workspace-dock-preview" data-panel={preview.panel} data-target={preview.target} data-edge={preview.edge}
      style={{ left: slot.x + 4, top: slot.y + 4, width: Math.max(0, slot.width - 8), height: Math.max(0, slot.height - 8) }}>
      <span><i>⠿</i>{panelNames[preview.panel]}</span>
    </div>
  </div>;
}
