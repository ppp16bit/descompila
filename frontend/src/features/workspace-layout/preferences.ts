import { accountResource } from '../../lib/api/accountResources';
import type { LayoutNode, PanelId } from './model';
import { panelIds } from './motion';
import type { LayoutPreset } from './useWorkspaceLayout';

export type LayoutContext = 'free' | 'challenge' | 'room';
export type LayoutPreference = {
  version: 1;
  preset: LayoutPreset;
  tree: LayoutNode;
  hiddenPanels: PanelId[];
  railWidth: number;
};

function isPreference(value: unknown): value is LayoutPreference {
  if (!value || typeof value !== 'object') return false;
  const item = value as LayoutPreference;
  if (item.version !== 1 || !['default', 'focus', 'challenge', 'tests', 'room', 'custom'].includes(item.preset) ||
    !Number.isFinite(item.railWidth) || item.railWidth < 56 || item.railWidth > 320 ||
    !Array.isArray(item.hiddenPanels) || new Set(item.hiddenPanels).size !== item.hiddenPanels.length ||
    item.hiddenPanels.some(id => id === 'editor' || !panelIds.includes(id))) return false;
  const nodes = new Set<string>();
  const leaves = new Set<PanelId>();
  function valid(node: LayoutNode, depth: number): boolean {
    if (!node || typeof node.id !== 'string' || !/^[A-Za-z0-9_-]{1,64}$/.test(node.id) ||
      depth > 6 || nodes.has(node.id)) return false;
    nodes.add(node.id);
    if (node.kind === 'panel' && panelIds.includes(node.id)) { leaves.add(node.id); return true; }
    return node.kind === 'split' && !panelIds.includes(node.id as PanelId) &&
      (node.axis === 'horizontal' || node.axis === 'vertical') &&
      typeof node.ratio === 'number' && node.ratio >= .1 && node.ratio <= .9 &&
      valid(node.first, depth + 1) && valid(node.second, depth + 1);
  }
  return valid(item.tree, 0) && leaves.size === panelIds.length;
}

export async function layoutPreference(context: LayoutContext, signal: AbortSignal) {
  const result = await accountResource<{ context: LayoutContext; layout: unknown }>('/api/me/layouts/' + context, signal);
  if (result.context !== context || (result.layout !== null && !isPreference(result.layout))) {
    throw new Error('Não foi possível restaurar este layout.');
  }
  return result.layout;
}
export function savePreference(context: LayoutContext, value: LayoutPreference | null, signal: AbortSignal) {
  return accountResource('/api/me/layouts/' + context, signal, value ? 'PUT' : 'DELETE', value ?? undefined);
}
