import { computeLayout, minimumSize, type LayoutNode, type PanelId, type PanelWeights } from './model';

export type { PanelWeights } from './model';
export const panelIds: PanelId[] = ['context', 'editor', 'console', 'tests', 'diagnostics', 'board', 'chat'];

export function visibilityWeights(hidden: readonly PanelId[]): PanelWeights {
  return Object.fromEntries(panelIds.map(id => [id, hidden.includes(id) ? 0 : 1])) as PanelWeights;
}

export function mixWeights(start: PanelWeights, end: PanelWeights, progress: number): PanelWeights {
  const t = Math.max(0, Math.min(1, progress));
  return Object.fromEntries(panelIds.map(id => [id, start[id] + (end[id] - start[id]) * t])) as PanelWeights;
}

export function computeMotionLayout(tree: LayoutNode, weights: PanelWeights, width: number, height: number) {
  return computeLayout(tree, width, height, weights);
}

/** Extend the scroll area rather than compressing a visible panel below its minimum height. */
export function workspaceHeight(tree: LayoutNode, weights: PanelWeights, height: number, singleColumn: boolean) {
  const stackHeight = singleColumn ? Object.values(weights).reduce((sum, value) => sum + value, 0) * 320 : 0;
  return Math.max(height, minimumSize(tree, weights).height, stackHeight);
}
