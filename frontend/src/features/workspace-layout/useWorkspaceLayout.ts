import { useLayoutEffect, useMemo, useRef, useState, type CSSProperties } from 'react';
import { flushSync } from 'react-dom';
import { computeLayout, CONSOLE_EXPANSION_SPLIT, defaultLayout, dockPanel, expandedConsoleLayout, fitLayout, MAX_RAIL_WIDTH, presetLayout, resizeSplit, type DockEdge, type LayoutNode, type PanelId, type PanelWeights } from './model';
import { useLayoutMotion } from './useLayoutMotion';
import { panelIds as panels, visibilityWeights, workspaceHeight } from './motion';

export type LayoutPreset = 'default' | 'focus' | 'challenge' | 'tests' | 'room' | 'custom';
export type { DockEdge } from './model';
export type RailMotion = { canvasWidth: number; startWidth: number; targetWidth: number; footer: number; viewportWidth: number };

function arrange(tree: LayoutNode, width: number, height: number, viewport: number, weights: PanelWeights) {
  const narrow = viewport <= 900;
  // Leave space for the expanded rail, canvas borders, padding and scrollbar when choosing axes.
  const usableWidth = Math.min(width, Math.max(0, viewport - MAX_RAIL_WIDTH - 28));
  const projectedTree = fitLayout(tree, usableWidth, weights, narrow);
  const geometry = computeLayout(projectedTree, width, workspaceHeight(projectedTree, weights, height, narrow), weights);
  return { projectedTree, geometry, narrow };
}

function editorFooter(width: number) {
  return width < 520 ? 84 : 44;
}

export function useWorkspaceLayout(hidden: PanelId[], railMotion: RailMotion | null = null, unavailable: PanelId[] = []) {
  const root = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });
  const [viewportWidth, setViewportWidth] = useState(() => window.innerWidth);
  const [tree, setTree] = useState(defaultLayout);
  const [expandedEditorRatio, setExpandedEditorRatio] = useState<number | null>(null);
  const displayTree = useMemo(() => expandedEditorRatio === null ? tree : expandedConsoleLayout(tree, expandedEditorRatio),
    [tree, expandedEditorRatio]);
  const [preset, setPreset] = useState<LayoutPreset>('default');
  const [focus, setFocus] = useState(false);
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

  const hiddenPanels = focus ? panels.filter(panel => panel !== 'editor')
    : panels.filter(panel => hidden.includes(panel) || unavailable.includes(panel));
  const weights = visibilityWeights(hiddenPanels);
  const { projectedTree, geometry, narrow } = arrange(displayTree, size.width, size.height, viewportWidth, weights);
  const style: Record<string, string> = {};
  const editorWidth = geometry.panels.editor?.width ?? size.width;
  let footer = editorFooter(editorWidth);
  if (railMotion && railMotion.viewportWidth === viewportWidth && railMotion.startWidth !== railMotion.targetWidth) {
    const endWidth = Math.max(0, Math.round(railMotion.canvasWidth + railMotion.startWidth - railMotion.targetWidth));
    const endLayout = arrange(displayTree, endWidth, size.height, viewportWidth, weights).geometry;
    const target = editorFooter(endLayout.panels.editor?.width ?? endWidth);
    const progress = Math.max(0, Math.min(1, (railMotion.canvasWidth - size.width) / (railMotion.targetWidth - railMotion.startWidth)));
    const t = target >= railMotion.footer ? Math.min(1, progress * 2) : Math.max(0, (progress - .5) * 2);
    footer = railMotion.footer + (target - railMotion.footer) * t;
  }
  const compactFooter = footer >= 72;
  style['--dock-header'] = viewportWidth <= 700 ? '52px' : '44px';
  style['--dock-footer'] = `${footer}px`;
  for (const panel of panels) {
    const rect = geometry.panels[panel] ?? { x: 0, y: 0, width: 0, height: 0 };
    for (const [key, value] of Object.entries(rect)) style[`--dock-${panel}-${key}`] = `${value}px`;
  }
  const finishMotion = useLayoutMotion(root, displayTree, projectedTree, narrow, hiddenPanels, size, geometry,
    style['--dock-header'], style['--dock-footer'], motionRequested, resizing);

  function choose(value: LayoutPreset) {
    motionRequested.current = true;
    setFocus(value === 'focus');
    setExpandedEditorRatio(null);
    setPreset(value);
    if (value === 'custom') setTree(custom.current.tree);
    else if (value !== 'focus') setTree(presetLayout(value));
    return value === 'custom' ? custom.current.hidden : null;
  }
  function restore(value: LayoutPreset, storedTree: LayoutNode, hidden: PanelId[]) {
    motionRequested.current = false;
    const legacyExpanded = storedTree.kind === 'split' && storedTree.id === CONSOLE_EXPANSION_SPLIT;
    const normalTree = legacyExpanded ? dockPanel(storedTree, 'console', 'editor', 'bottom') : storedTree;
    setTree(normalTree);
    setExpandedEditorRatio(legacyExpanded ? storedTree.ratio : null);
    setPreset(value);
    setFocus(value === 'focus');
    if (value === 'custom') custom.current = { tree: normalTree, hidden: [...hidden] };
  }
  function customize() { motionRequested.current = true; setFocus(false); setPreset('custom'); }
  function resize(id: string, ratio: number) {
    motionRequested.current = false;
    if (id === CONSOLE_EXPANSION_SPLIT && expandedEditorRatio !== null) setExpandedEditorRatio(ratio);
    else setTree(current => resizeSplit(current, id, ratio));
    setPreset('custom');
  }
  function previewDock(panel: PanelId, target: PanelId, edge: DockEdge) {
    const next = dockPanel(tree, panel, target, edge);
    if (next === tree) return;
    return arrange(next, size.width, size.height, viewportWidth, weights).geometry.panels[panel];
  }
  function dock(panel: PanelId, target: PanelId, edge: DockEdge) {
    if (panel !== target) {
      setTree(current => dockPanel(current, panel, target, edge));
      setExpandedEditorRatio(null);
      customize();
    }
  }
  function expandConsole(expand: boolean) {
    if (expand === (expandedEditorRatio !== null)) return;
    setExpandedEditorRatio(expand ? .25 : null);
    customize();
  }
  return { root, geometry, style: style as CSSProperties, compactFooter, ready: size.width > 0 && size.height > 0,
    consoleExpanded: expandedEditorRatio !== null, preset, focus, narrow, viewportWidth,
    resizing, setResizing, tree, choose, restore, customize, resize, dock, previewDock, finishMotion, expandConsole,
    visible: (panel: PanelId) => Boolean(geometry.panels[panel]) };
}
