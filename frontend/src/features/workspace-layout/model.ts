export type PanelId = 'context' | 'editor' | 'console' | 'tests' | 'diagnostics' | 'board' | 'chat';
export type Axis = 'horizontal' | 'vertical';
export type DockEdge = 'left' | 'right' | 'top' | 'bottom';
export type LayoutPreset = 'default' | 'focus' | 'challenge' | 'tests' | 'room';
export type LayoutNode =
  | { kind: 'panel'; id: PanelId }
  | { kind: 'split'; id: string; axis: Axis; ratio: number; first: LayoutNode; second: LayoutNode };
export type Node = LayoutNode;
export type Rect = { x: number; y: number; width: number; height: number };
export type Divider = { id: string; axis: Axis; rect: Rect; ratio: number; bounds: Rect };
export type LayoutGeometry = { panels: Partial<Record<PanelId, Rect>>; dividers: Divider[] };

const GAP = 6;
const MIN_PANEL_SIZE = 96;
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

function minimumSize(node: LayoutNode): { width: number; height: number } {
  if (node.kind === 'panel') return { width: MIN_PANEL_SIZE, height: MIN_PANEL_SIZE };
  const first = minimumSize(node.first);
  const second = minimumSize(node.second);
  return node.axis === 'horizontal'
    ? { width: first.width + GAP + second.width, height: Math.max(first.height, second.height) }
    : { width: Math.max(first.width, second.width), height: first.height + GAP + second.height };
}

/** On constrained viewports minimum sizes yield proportionally, never overflowing the canvas. */
export function computeLayout(tree: LayoutNode | null, width: number, height: number): LayoutGeometry {
  const geometry: LayoutGeometry = { panels: {}, dividers: [] };
  function visit(node: LayoutNode, bounds: Rect) {
    if (node.kind === 'panel') {
      geometry.panels[node.id] = bounds;
      return;
    }
    const horizontal = node.axis === 'horizontal';
    const length = horizontal ? bounds.width : bounds.height;
    const gap = Math.min(GAP, length);
    const available = length - gap;
    const firstMinimum = minimumSize(node.first)[horizontal ? 'width' : 'height'];
    const secondMinimum = minimumSize(node.second)[horizontal ? 'width' : 'height'];
    const desired = available * (Number.isFinite(node.ratio) ? node.ratio : .5);
    const firstLength = available >= firstMinimum + secondMinimum
      ? Math.max(firstMinimum, Math.min(available - secondMinimum, desired))
      : available * firstMinimum / (firstMinimum + secondMinimum);
    const secondLength = available - firstLength;
    const dividerRect = horizontal
      ? { x: bounds.x + firstLength, y: bounds.y, width: gap, height: bounds.height }
      : { x: bounds.x, y: bounds.y + firstLength, width: bounds.width, height: gap };
    geometry.dividers.push({ id: node.id, axis: node.axis, rect: dividerRect, ratio: available ? firstLength / available : .5, bounds });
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
  if (tree.id === id) return { ...tree, ratio: Math.max(.1, Math.min(.9, ratio)) };
  const first = resizeSplit(tree.first, id, ratio);
  const second = resizeSplit(tree.second, id, ratio);
  return first === tree.first && second === tree.second ? tree : { ...tree, first, second };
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
  function insert(node: LayoutNode): LayoutNode {
    if (node.kind === 'panel') {
      if (node.id !== target) return node;
      const before = edge === 'left' || edge === 'top';
      return split(splitId, edge === 'left' || edge === 'right' ? 'horizontal' : 'vertical', .5,
        before ? panel(moved) : node, before ? node : panel(moved));
    }
    const first = insert(node.first);
    const second = insert(node.second);
    return first === node.first && second === node.second ? node : { ...node, first, second };
  }
  return insert(remaining);
}
