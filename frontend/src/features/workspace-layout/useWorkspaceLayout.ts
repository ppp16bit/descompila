import { useLayoutEffect, useRef, useState, type CSSProperties } from 'react';
import { flushSync } from 'react-dom';
import { computeLayout, defaultLayout, dockPanel, presetLayout, resizeSplit, visibleTree, type LayoutNode, type PanelId } from './model';
import { useLayoutMotion } from './useLayoutMotion';
import { panelIds as panels } from './motion';

export type LayoutPreset = 'default' | 'focus' | 'challenge' | 'tests' | 'room' | 'custom';
export type DockEdge = 'left' | 'right' | 'top' | 'bottom';
export type RailMotion = { canvasWidth: number; startWidth: number; targetWidth: number; header: number; footer: number; viewportWidth: number };

// Keep the desktop arrangement intact; a narrow viewport projects it into a scrollable stack.
function stack(node: LayoutNode): LayoutNode {
  return node.kind === 'panel' ? node : { ...node, axis: 'vertical', first: stack(node.first), second: stack(node.second) };
}
function count(node: LayoutNode | null): number {
  return !node ? 0 : node.kind === 'panel' ? 1 : count(node.first) + count(node.second);
}

function editorChrome(width: number, viewport: number) {
  return { header: width < 320 ? (viewport <= 700 ? 140 : 120) : width < 520 ? 96 : viewport <= 700 ? 52 : 44, footer: width < 520 ? 84 : 44 };
}

export function useWorkspaceLayout(hidden: PanelId[], railMotion: RailMotion | null = null) {
  const root = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });
  const [viewportWidth, setViewportWidth] = useState(() => window.innerWidth);
  const [tree, setTree] = useState(defaultLayout);
  const [preset, setPreset] = useState<LayoutPreset>('default');
  const [focus, setFocus] = useState(false);
  const [dragging, setDragging] = useState<PanelId | null>(null);
  const [resizing, setResizing] = useState(false);
  const motionRequested = useRef(false);
  const measured = useRef({ width: 0, height: 0 });
  const custom = useRef({ tree, hidden: [...hidden] });
  const hiddenKey = hidden.join(',');
  useLayoutEffect(() => {
    if (preset === 'custom') custom.current = { tree, hidden: [...hidden] };
  }, [tree, preset, hiddenKey]);

  useLayoutEffect(() => {
    const element = root.current!;
    const measure = () => {
      const width = element.clientWidth, height = element.clientHeight;
      if (measured.current.width !== width || measured.current.height !== height) {
        motionRequested.current = false;
        measured.current = { width, height };
        setSize({ width, height });
      }
    };
    measure();
    // Publish external measurements before paint, rather than one frame behind the CSS rail.
    const observer = new ResizeObserver(() => flushSync(measure));
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  useLayoutEffect(() => {
    const resize = () => setViewportWidth(window.innerWidth);
    window.addEventListener('resize', resize);
    return () => window.removeEventListener('resize', resize);
  }, []);

  const hiddenPanels = focus ? panels.filter(panel => panel !== 'editor') : hidden;
  const visible = visibleTree(tree, hiddenPanels);
  // Opening navigation must not switch a desktop split into a mobile stack midway through its animation.
  const narrow = viewportWidth <= 900;
  const projectedTree = narrow ? stack(tree) : tree;
  const geometry = computeLayout(narrow && visible ? stack(visible) : visible, size.width,
    narrow ? Math.max(size.height, count(visible) * 320) : size.height);
  const style: Record<string, string> = {};
  const editorWidth = geometry.panels.editor?.width ?? size.width;
  let chrome = editorChrome(editorWidth, viewportWidth);
  if (railMotion && railMotion.viewportWidth === viewportWidth && railMotion.startWidth !== railMotion.targetWidth) {
    const endWidth = Math.max(0, Math.round(railMotion.canvasWidth + railMotion.startWidth - railMotion.targetWidth));
    const endLayout = computeLayout(narrow && visible ? stack(visible) : visible, endWidth,
      narrow ? Math.max(size.height, count(visible) * 320) : size.height);
    const target = editorChrome(endLayout.panels.editor?.width ?? endWidth, viewportWidth);
    const progress = Math.max(0, Math.min(1, (railMotion.canvasWidth - size.width) / (railMotion.targetWidth - railMotion.startWidth)));
    const interpolate = (start: number, end: number) => {
      // Reserve room before controls wrap; release it only after there is enough width again.
      const t = end >= start ? Math.min(1, progress * 2) : Math.max(0, (progress - .5) * 2);
      return start + (end - start) * t;
    };
    chrome = { header: interpolate(railMotion.header, target.header), footer: interpolate(railMotion.footer, target.footer) };
  }
  const compactEditor = chrome.header >= (viewportWidth <= 700 ? 96 : 72) && chrome.footer >= 72;
  style['--dock-header'] = `${chrome.header}px`;
  style['--dock-footer'] = `${chrome.footer}px`;
  for (const panel of panels) {
    const rect = geometry.panels[panel] ?? { x: 0, y: 0, width: 0, height: 0 };
    for (const [key, value] of Object.entries(rect)) style[`--dock-${panel}-${key}`] = `${value}px`;
  }
  useLayoutMotion(root, tree, projectedTree, narrow, hiddenPanels, size, geometry,
    style['--dock-header'], style['--dock-footer'], motionRequested, resizing);

  function choose(value: LayoutPreset) {
    motionRequested.current = true;
    setFocus(value === 'focus');
    setPreset(value);
    if (value === 'custom') setTree(custom.current.tree);
    else if (value !== 'focus') setTree(presetLayout(value));
    return value === 'custom' ? custom.current.hidden : null;
  }
  function restore(value: LayoutPreset, storedTree: LayoutNode, hidden: PanelId[]) {
    motionRequested.current = false;
    beforeExpansion.current = null;
    setTree(storedTree);
    setPreset(value);
    setFocus(value === 'focus');
    if (value === 'custom') custom.current = { tree: storedTree, hidden: [...hidden] };
  }
  function customize() { motionRequested.current = true; setFocus(false); setPreset('custom'); }
  function resize(id: string, ratio: number) {
    motionRequested.current = false;
    setTree(current => resizeSplit(current, id, ratio));
    setPreset('custom');
  }
  function dock(panel: PanelId, target: PanelId, edge: DockEdge) {
    if (panel !== target) {
      setTree(current => dockPanel(current, panel, target, edge));
      customize();
    }
    setDragging(null);
  }
  const beforeExpansion = useRef<LayoutNode | null>(null);
  function expandConsole(expand: boolean) {
    if (!expand && beforeExpansion.current) {
      setTree(beforeExpansion.current);
      beforeExpansion.current = null;
    } else if (expand) {
      beforeExpansion.current = tree;
      setTree({kind:'split',id:'console-expanded',axis:'vertical',ratio:.25,
        first:visibleTree(tree, ['console'])!,second:{kind:'panel',id:'console'}});
    }
    customize();
  }
  return { root, geometry, style: style as CSSProperties, compactEditor, ready: size.width > 0 && size.height > 0,
    consoleExpanded: tree.kind === 'split' && tree.id === 'console-expanded', preset, focus, dragging, setDragging,
    resizing, setResizing, tree, choose, restore, customize, resize, dock, expandConsole,
    visible: (panel: PanelId) => Boolean(geometry.panels[panel]) };
}
