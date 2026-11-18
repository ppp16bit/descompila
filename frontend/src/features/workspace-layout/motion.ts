import type { LayoutGeometry, LayoutNode, PanelId, Rect } from './model';

export type PanelWeights = Record<PanelId, number>;
export const panelIds: PanelId[] = ['context', 'editor', 'console', 'tests', 'diagnostics', 'board', 'chat'];

export function visibilityWeights(hidden: readonly PanelId[]): PanelWeights {
  return Object.fromEntries(panelIds.map(id => [id, hidden.includes(id) ? 0 : 1])) as PanelWeights;
}

export function mixWeights(start: PanelWeights, end: PanelWeights, progress: number): PanelWeights {
  const t = Math.max(0, Math.min(1, progress));
  return Object.fromEntries(panelIds.map(id => [id, start[id] + (end[id] - start[id]) * t])) as PanelWeights;
}

/** One weighted split tree keeps pane edges and dividers together throughout an opening/closing. */
export function computeMotionLayout(tree: LayoutNode, weights: PanelWeights, width: number, height: number): LayoutGeometry {
  const geometry: LayoutGeometry = { panels: {}, dividers: [] };
  function weight(node: LayoutNode): number {
    return node.kind === 'panel' ? Math.max(0, Math.min(1, weights[node.id])) : Math.max(weight(node.first), weight(node.second));
  }
  function minimum(node: LayoutNode): { width: number; height: number } {
    if (node.kind === 'panel') return { width: 96 * weight(node), height: 96 * weight(node) };
    const first = minimum(node.first), second = minimum(node.second);
    const gap = 6 * Math.min(weight(node.first), weight(node.second));
    return node.axis === 'horizontal'
      ? { width: first.width + gap + second.width, height: Math.max(first.height, second.height) }
      : { width: Math.max(first.width, second.width), height: first.height + gap + second.height };
  }
  function visit(node: LayoutNode, bounds: Rect) {
    if (!weight(node)) return;
    if (node.kind === 'panel') { geometry.panels[node.id] = bounds; return; }
    const firstWeight = weight(node.first), secondWeight = weight(node.second);
    if (!firstWeight) { visit(node.second, bounds); return; }
    if (!secondWeight) { visit(node.first, bounds); return; }
    const horizontal = node.axis === 'horizontal';
    const gap = Math.min(6 * Math.min(firstWeight, secondWeight), horizontal ? bounds.width : bounds.height);
    const available = (horizontal ? bounds.width : bounds.height) - gap;
    const axis = horizontal ? 'width' : 'height';
    const firstMin = minimum(node.first)[axis], secondMin = minimum(node.second)[axis];
    const ratio = node.ratio * firstWeight / (node.ratio * firstWeight + (1 - node.ratio) * secondWeight);
    const desired = available * ratio;
    const firstLength = available >= firstMin + secondMin
      ? Math.max(firstMin, Math.min(available - secondMin, desired))
      : available * firstMin / (firstMin + secondMin);
    const secondLength = available - firstLength;
    const rect = horizontal
      ? { x: bounds.x + firstLength, y: bounds.y, width: gap, height: bounds.height }
      : { x: bounds.x, y: bounds.y + firstLength, width: bounds.width, height: gap };
    geometry.dividers.push({ id: node.id, axis: node.axis, rect, ratio: available ? firstLength / available : .5, bounds });
    visit(node.first, horizontal ? { ...bounds, width: firstLength } : { ...bounds, height: firstLength });
    visit(node.second, horizontal ? { ...bounds, x: rect.x + gap, width: secondLength } : { ...bounds, y: rect.y + gap, height: secondLength });
  }
  visit(tree, { x: 0, y: 0, width: Math.max(0, width), height: Math.max(0, height) });
  return geometry;
}
