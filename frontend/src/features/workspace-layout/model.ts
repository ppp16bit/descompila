export type PanelId = 'context' | 'editor' | 'console' | 'tests' | 'diagnostics' | 'board' | 'chat';
export type Axis = 'horizontal' | 'vertical';
export type DockEdge = 'left' | 'right' | 'top' | 'bottom';
export type LayoutPreset = 'default' | 'focus' | 'challenge' | 'tests' | 'room';
export type LayoutNode =
  | { kind: 'panel'; id: PanelId }
  | { kind: 'split'; id: string; axis: Axis; ratio: number; first: LayoutNode; second: LayoutNode };
export type Node = LayoutNode;
export type Rect = { x: number; y: number; width: number; height: number };
export type Divider = { id: string; axis: Axis; rect: Rect; ratio: number; bounds: Rect; available: number; min: number; max: number };
export type LayoutGeometry = { panels: Partial<Record<PanelId, Rect>>; dividers: Divider[] };
export type PanelWeights = Record<PanelId, number>;

const GAP = 6;
const MIN_RATIO = .1;
const MAX_RATIO = .9;
export const MIN_RAIL_WIDTH = 56;
export const MAX_RAIL_WIDTH = 240;
export const CONSOLE_EXPANSION_SPLIT = 'console-expanded';
const panelMinimums: Record<PanelId, { width: number; height: number }> = {
  editor: { width: 400, height: 280 },
  context: { width: 228, height: 200 },
  console: { width: 248, height: 192 },
  tests: { width: 248, height: 200 },
  diagnostics: { width: 224, height: 164 },
  board: { width: 304, height: 280 },
  chat: { width: 260, height: 228 },
};
const panel = (id: PanelId): LayoutNode => ({ kind: 'panel', id });
function split(id: string, axis: Axis, ratio: number, first: LayoutNode, second: LayoutNode): LayoutNode {
  return { kind: 'split', id, axis, ratio, first, second };
}
const editorWithBoard = () => split('board-width', 'horizontal', .55, panel('editor'), panel('board'));
const withChat = (body: LayoutNode) => split('chat-width', 'horizontal', .76, body, panel('chat'));

/** Presets describe placement. Visibility is owned by the workspace, including focus mode. */
export function defaultLayout(): LayoutNode {
  return split('context-width', 'horizontal', .22, panel('context'),
    withChat(split('editor-height', 'vertical', .66,
      split('diagnostics-width', 'horizontal', .76, editorWithBoard(), panel('diagnostics')),
      split('results-width', 'horizontal', .5, panel('console'), panel('tests')))));
}

export function presetLayout(preset: LayoutPreset): LayoutNode {
  switch (preset) {
    case 'challenge':
      return split('context-width', 'horizontal', .24, panel('context'),
        withChat(split('editor-height', 'vertical', .7, editorWithBoard(),
          split('results-width', 'horizontal', .5, panel('tests'),
            split('diagnostics-width', 'horizontal', .6, panel('console'), panel('diagnostics'))))));
    case 'tests':
      return split('context-width', 'horizontal', .2, panel('context'),
        withChat(split('tests-width', 'horizontal', .54,
          split('editor-height', 'vertical', .7, editorWithBoard(), panel('console')),
          split('tests-height', 'vertical', .65, panel('tests'), panel('diagnostics')))));
    case 'room':
      return split('context-width', 'horizontal', .8,
        withChat(split('editor-height', 'vertical', .65,
          split('diagnostics-width', 'horizontal', .8, editorWithBoard(), panel('diagnostics')),
          split('results-width', 'horizontal', .7, panel('console'), panel('tests')))), panel('context'));
    case 'default':
    case 'focus':
      return defaultLayout();
  }
}

/** Prunes hidden leaves without discarding their placement in the original tree. */
export function visibleTree(tree: LayoutNode, hidden: ReadonlySet<PanelId> | readonly PanelId[]): LayoutNode | null {
  const hiddenPanels = hidden instanceof Set ? hidden : new Set(hidden);
  function prune(node: LayoutNode): LayoutNode | null {
    if (node.kind === 'panel') return hiddenPanels.has(node.id) ? null : node;
    const first = prune(node.first);
    const second = prune(node.second);
    if (!first) return second;
    if (!second) return first;
    return first === node.first && second === node.second ? node : { ...node, first, second };
  }
  return prune(tree);
}

function weight(node: LayoutNode, weights?: PanelWeights): number {
  if (!weights) return 1;
  if (node.kind === 'panel') return Math.max(0, Math.min(1, weights[node.id]));
  return Math.max(weight(node.first, weights), weight(node.second, weights));
}

export function minimumSize(node: LayoutNode | null, weights?: PanelWeights): { width: number; height: number } {
  if (!node) return { width: 0, height: 0 };
  if (node.kind === 'panel') {
    const size = panelMinimums[node.id], visibility = weight(node, weights);
    return { width: size.width * visibility, height: size.height * visibility };
  }
  const first = minimumSize(node.first, weights), second = minimumSize(node.second, weights);
  const gap = GAP * Math.min(weight(node.first, weights), weight(node.second, weights));
  return node.axis === 'horizontal'
    ? { width: first.width + gap + second.width, height: Math.max(first.height, second.height) }
    : { width: Math.max(first.width, second.width), height: first.height + gap + second.height };
}

/** Stack only the splits that cannot fit their visible panels at a useful width. */
export function fitLayout(tree: LayoutNode, width: number, weights: PanelWeights, singleColumn: boolean): LayoutNode {
  if (tree.kind === 'panel') return tree;
  const firstMin = minimumSize(tree.first, weights).width;
  const secondMin = minimumSize(tree.second, weights).width;
  const bothVisible = firstMin > 0 && secondMin > 0;
  const axis = singleColumn || (bothVisible && width < firstMin + secondMin + GAP) ? 'vertical' : tree.axis;
  let firstWidth = width, secondWidth = width;
  if (axis === 'horizontal' && bothVisible) {
    const available = width - GAP;
    firstWidth = Math.max(firstMin, Math.min(available - secondMin, available * tree.ratio));
    secondWidth = available - firstWidth;
  }
  const first = fitLayout(tree.first, firstWidth, weights, singleColumn);
  const second = fitLayout(tree.second, secondWidth, weights, singleColumn);
  return axis === tree.axis && first === tree.first && second === tree.second ? tree : { ...tree, axis, first, second };
}

/** Computes the same geometry for resting panels and the intermediate frames of visibility changes. */
export function computeLayout(tree: LayoutNode | null, width: number, height: number, weights?: PanelWeights): LayoutGeometry {
  const geometry: LayoutGeometry = { panels: {}, dividers: [] };
  function visit(node: LayoutNode, bounds: Rect) {
    if (!weight(node, weights)) return;
    if (node.kind === 'panel') {
      geometry.panels[node.id] = bounds;
      return;
    }
    const firstWeight = weight(node.first, weights), secondWeight = weight(node.second, weights);
    if (!firstWeight) { visit(node.second, bounds); return; }
    if (!secondWeight) { visit(node.first, bounds); return; }
    const horizontal = node.axis === 'horizontal';
    const dimension = horizontal ? 'width' : 'height';
    const length = bounds[dimension];
    const gap = Math.min(GAP * Math.min(firstWeight, secondWeight), length);
    const available = length - gap;
    const firstMinimum = minimumSize(node.first, weights)[dimension];
    const secondMinimum = minimumSize(node.second, weights)[dimension];
    const ratio = Number.isFinite(node.ratio) ? node.ratio : .5;
    const weightedRatio = firstWeight === secondWeight ? ratio
      : ratio * firstWeight / (ratio * firstWeight + (1 - ratio) * secondWeight);
    const desired = available * weightedRatio;
    const firstLength = available >= firstMinimum + secondMinimum
      ? Math.max(firstMinimum, Math.min(available - secondMinimum, desired))
      : available * firstMinimum / (firstMinimum + secondMinimum);
    const secondLength = available - firstLength;
    const dividerRect = horizontal
      ? { x: bounds.x + firstLength, y: bounds.y, width: gap, height: bounds.height }
      : { x: bounds.x, y: bounds.y + firstLength, width: bounds.width, height: gap };
    geometry.dividers.push({
      id: node.id, axis: node.axis, rect: dividerRect, bounds, ratio: available ? firstLength / available : .5, available,
      min: Math.min(firstLength, Math.max(firstMinimum, available * MIN_RATIO)),
      max: Math.max(firstLength, Math.min(available - secondMinimum, available * MAX_RATIO)),
    });
    const firstRect = horizontal ? { ...bounds, width: firstLength } : { ...bounds, height: firstLength };
    const secondRect = horizontal
      ? { ...bounds, x: dividerRect.x + gap, width: secondLength }
      : { ...bounds, y: dividerRect.y + gap, height: secondLength };
    visit(node.first, firstRect);
    visit(node.second, secondRect);
  }
  if (tree) visit(tree, { x: 0, y: 0, width: Number.isFinite(width) ? Math.max(0, width) : 0, height: Number.isFinite(height) ? Math.max(0, height) : 0 });
  return geometry;
}

export function resizeSplit(tree: LayoutNode, id: string, ratio: number): LayoutNode {
  if (tree.kind === 'panel' || !Number.isFinite(ratio)) return tree;
  if (tree.id === id) {
    const next = Math.max(MIN_RATIO, Math.min(MAX_RATIO, ratio));
    return next === tree.ratio ? tree : { ...tree, ratio: next };
  }
  const first = resizeSplit(tree.first, id, ratio);
  const second = resizeSplit(tree.second, id, ratio);
  return first === tree.first && second === tree.second ? tree : { ...tree, first, second };
}

export function panelSide(panel: Rect | undefined, reference: Rect | undefined): DockEdge | undefined {
  if (!panel || !reference) return;
  if (panel.x + panel.width <= reference.x) return 'left';
  if (reference.x + reference.width <= panel.x) return 'right';
  return panel.y < reference.y ? 'top' : 'bottom';
}

export function dockTargetAt(panels: LayoutGeometry['panels'], moved: PanelId, x: number, y: number, singleColumn: boolean) {
  const hit = (Object.entries(panels) as [PanelId, Rect][]).find(([id, rect]) =>
    id !== moved && rect.width > 0 && rect.height > 0 &&
    x >= rect.x && x < rect.x + rect.width && y >= rect.y && y < rect.y + rect.height);
  if (!hit) return;
  const [target, rect] = hit;
  const across = (x - rect.x) / rect.width, down = (y - rect.y) / rect.height;
  const vertical = singleColumn || Math.min(down, 1 - down) <= Math.min(across, 1 - across);
  const edge: DockEdge = vertical ? (down < .5 ? 'top' : 'bottom') : (across < .5 ? 'left' : 'right');
  return { target, edge };
}

function containsPanel(tree: LayoutNode, id: PanelId): boolean {
  return tree.kind === 'panel' ? tree.id === id : containsPanel(tree.first, id) || containsPanel(tree.second, id);
}

function removePanel(tree: LayoutNode, id: PanelId): LayoutNode | null {
  if (tree.kind === 'panel') return tree.id === id ? null : tree;
  const first = removePanel(tree.first, id);
  const second = removePanel(tree.second, id);
  if (!first) return second;
  if (!second) return first;
  return first === tree.first && second === tree.second ? tree : { ...tree, first, second };
}

export function expandedConsoleLayout(tree: LayoutNode, editorRatio: number): LayoutNode {
  const remaining = removePanel(tree, 'console');
  if (!remaining) return tree;
  function visit(node: LayoutNode): LayoutNode {
    if (node.kind === 'panel') {
      return node.id === 'editor'
        ? split(CONSOLE_EXPANSION_SPLIT, 'vertical', editorRatio, node, panel('console'))
        : node;
    }
    const first = visit(node.first);
    const second = visit(node.second);
    return first === node.first && second === node.second ? node : { ...node, first, second };
  }
  return visit(remaining);
}

/** Moves a leaf beside another leaf while preserving every panel, including the editor. */
export function dockPanel(tree: LayoutNode, moved: PanelId, target: PanelId, edge: DockEdge): LayoutNode {
  if (moved === target || !containsPanel(tree, moved) || !containsPanel(tree, target)) return tree;
  const remaining = removePanel(tree, moved);
  if (!remaining) return tree;
  const usedIds = new Set<string>();
  function collectIds(node: LayoutNode) {
    usedIds.add(node.id);
    if (node.kind === 'split') { collectIds(node.first); collectIds(node.second); }
  }
  collectIds(remaining);
  const baseId = `dock-${moved}-${target}`;
  let splitId = baseId;
  for (let suffix = 1; usedIds.has(splitId); suffix++) splitId = `${baseId}-${suffix}`;
  const movedShare = target === 'editor' && moved !== 'board' ? .34
    : moved === 'editor' && target !== 'board' ? .66 : .5;
  function insert(node: LayoutNode): LayoutNode {
    if (node.kind === 'panel') {
      if (node.id !== target) return node;
      const before = edge === 'left' || edge === 'top';
      return split(splitId, edge === 'left' || edge === 'right' ? 'horizontal' : 'vertical', before ? movedShare : 1 - movedShare,
        before ? panel(moved) : node, before ? node : panel(moved));
    }
    const first = insert(node.first);
    const second = insert(node.second);
    return first === node.first && second === node.second ? node : { ...node, first, second };
  }
  return insert(remaining);
}
