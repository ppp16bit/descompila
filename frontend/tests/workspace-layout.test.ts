import { describe, expect, test } from 'bun:test';
import { computeLayout, defaultLayout, dockPanel, dockTargetAt, expandedConsoleLayout, fitLayout, presetLayout, resizeSplit, visibleTree, type LayoutNode, type LayoutPreset, type PanelId } from '../src/features/workspace-layout/model';
import { visibilityWeights, workspaceHeight } from '../src/features/workspace-layout/motion';

const allPanels: PanelId[] = ['board', 'chat', 'console', 'context', 'diagnostics', 'editor', 'tests'];
function panelIds(tree: LayoutNode | null): PanelId[] {
  if (!tree) return [];
  return tree.kind === 'panel' ? [tree.id] : [...panelIds(tree.first), ...panelIds(tree.second)];
}

describe('geometria do workspace', () => {
  test('presets preservam todos os painéis e são objetos independentes', () => {
    for (const preset of ['default', 'focus', 'challenge', 'tests', 'room'] as LayoutPreset[]) {
      expect(panelIds(presetLayout(preset)).sort()).toEqual(allPanels);
    }
    expect(defaultLayout()).not.toBe(defaultLayout());
    expect(presetLayout('tests')).not.toEqual(defaultLayout());
  });

  test('recolher retira só a geometria e o foco ocupa toda a área disponível', () => {
    const tree = defaultLayout();
    const snapshot = structuredClone(tree);
    const focused = visibleTree(tree, allPanels.filter(id => id !== 'editor'));
    expect(focused).toEqual({ kind: 'panel', id: 'editor' });
    expect(computeLayout(focused, 1280, 720).panels.editor).toEqual({ x: 0, y: 0, width: 1280, height: 720 });
    expect(tree).toEqual(snapshot);
    expect(visibleTree(tree, allPanels)).toBeNull();
    expect(computeLayout(null, 500, 400)).toEqual({ panels: {}, dividers: [] });
  });

  test('retângulos e divisórias permanecem dentro do canvas inclusive com espaço insuficiente', () => {
    for (const [width, height] of [[1280, 720], [390, 600], [80, 60], [3, 3], [0, 0]]) {
      const geometry = computeLayout(defaultLayout(), width, height);
      for (const rect of [...Object.values(geometry.panels), ...geometry.dividers.map(item => item.rect)]) {
        expect(rect.width).toBeGreaterThanOrEqual(0);
        expect(rect.height).toBeGreaterThanOrEqual(0);
        expect(rect.x).toBeGreaterThanOrEqual(0);
        expect(rect.y).toBeGreaterThanOrEqual(0);
        expect(rect.x + rect.width).toBeLessThanOrEqual(width + 1e-8);
        expect(rect.y + rect.height).toBeLessThanOrEqual(height + 1e-8);
      }
    }
  });

  test('redimensionamento é imutável, limitado e altera só a divisão solicitada', () => {
    const tree = defaultLayout();
    const next = resizeSplit(tree, 'context-width', .4);
    expect(next).not.toBe(tree);
    expect(tree.kind === 'split' && tree.ratio).toBe(.22);
    expect(next.kind === 'split' && next.ratio).toBe(.4);
    expect(next.kind === 'split' && tree.kind === 'split' && next.second).toBe(tree.kind === 'split' && tree.second);
    const clamped = resizeSplit(tree, 'context-width', 2);
    expect(clamped.kind === 'split' && clamped.ratio).toBe(.9);
    expect(resizeSplit(tree, 'missing', .2)).toBe(tree);
    expect(resizeSplit(tree, 'context-width', NaN)).toBe(tree);
  });

  test('limites de cada divisão preservam editor, diagnóstico e console em proporções antigas extremas', () => {
    const tree = resizeSplit(resizeSplit(defaultLayout(), 'diagnostics-width', .1), 'editor-height', .9);
    const weights = visibilityWeights(['context', 'tests', 'board', 'chat']);
    const { panels, dividers } = computeLayout(tree, 720, 550, weights);
    expect(panels.editor!.width).toBe(400);
    expect(panels.diagnostics!.width).toBeGreaterThanOrEqual(224);
    expect(panels.console!.height).toBe(192);
    const horizontal = dividers.find(item => item.id === 'diagnostics-width')!;
    const vertical = dividers.find(item => item.id === 'editor-height')!;
    expect(horizontal.min).toBe(400);
    expect(horizontal.max).toBe(horizontal.available - 224);
    expect(vertical.min).toBe(280);
    expect(vertical.max).toBe(vertical.available - 192);
  });

  test('expandir o console aumenta a altura só na coluna do editor', () => {
    const tree = defaultLayout();
    const snapshot = structuredClone(tree);
    const weights = visibilityWeights(['tests', 'diagnostics', 'board', 'chat']);
    const before = computeLayout(tree, 1150, 850, weights).panels;
    const expanded = expandedConsoleLayout(tree, .25);
    const after = computeLayout(expanded, 1150, 850, weights).panels;

    expect(after.context).toEqual(before.context);
    expect(after.console!.x).toBe(after.editor!.x);
    expect(after.console!.width).toBe(after.editor!.width);
    expect(after.console!.height).toBeGreaterThan(before.console!.height);
    expect(panelIds(expanded).sort()).toEqual(allPanels);
    expect(tree).toEqual(snapshot);
  });

  test('espaço apertado empilha as divisões necessárias e amplia a área rolável', () => {
    const tree = defaultLayout();
    const weights = visibilityWeights(['context', 'tests', 'board', 'chat']);
    const narrow = fitLayout(tree, 550, weights, false);
    const height = workspaceHeight(narrow, weights, 420, false);
    const { panels } = computeLayout(narrow, 550, height, weights);
    expect(panels.editor!.width).toBe(550);
    expect(panels.editor!.height).toBeGreaterThanOrEqual(280);
    expect(panels.diagnostics!.y).toBeGreaterThanOrEqual(panels.editor!.height);
    expect(panels.console!.height).toBeGreaterThanOrEqual(192);
    expect(height).toBeGreaterThan(420);
    expect(fitLayout(tree, 1000, weights, false)).toBe(tree);
  });
});

describe('reposicionamento dos painéis', () => {
  test('o ponteiro escolhe uma única borda de outro painel e usa encaixe vertical em telas estreitas', () => {
    const panels = {
      editor: { x: 0, y: 0, width: 400, height: 500 },
      diagnostics: { x: 406, y: 0, width: 260, height: 500 },
    };
    expect(dockTargetAt(panels, 'diagnostics', 5, 240, false)).toEqual({ target: 'editor', edge: 'left' });
    expect(dockTargetAt(panels, 'diagnostics', 5, 240, true)).toEqual({ target: 'editor', edge: 'top' });
    expect(dockTargetAt(panels, 'diagnostics', 250, 499, false)).toEqual({ target: 'editor', edge: 'bottom' });
    expect(dockTargetAt(panels, 'diagnostics', 250, 0, false)).toEqual({ target: 'editor', edge: 'top' });
    expect(dockTargetAt(panels, 'diagnostics', 391, 249, false)).toEqual({ target: 'editor', edge: 'right' });
    expect(dockTargetAt(panels, 'diagnostics', 403, 499, false)).toBeUndefined();
    expect(dockTargetAt(panels, 'diagnostics', 430, 240, false)).toBeUndefined();
  });
  test('dock mantém conteúdo e editor, sem duplicar folhas nem mutar a árvore original', () => {
    const original = defaultLayout();
    const snapshot = structuredClone(original);
    let tree = original;
    for (const moved of allPanels) {
      for (const edge of ['left', 'right', 'top', 'bottom'] as const) {
        const target = moved === 'editor' ? 'context' : 'editor';
        tree = dockPanel(tree, moved, target, edge);
        expect(panelIds(tree).sort()).toEqual(allPanels);
        expect(new Set(computeLayout(tree, 1280, 720).dividers.map(item => item.id)).size).toBe(allPanels.length - 1);
      }
    }
    expect(original).toEqual(snapshot);
  });

  test('arestas controlam posição real; autodock e alvos ausentes preservam a referência', () => {
    const tree = defaultLayout();
    const right = dockPanel(tree, 'console', 'editor', 'right');
    const visible = visibleTree(right, ['context', 'tests', 'diagnostics', 'board', 'chat']);
    const positions = computeLayout(visible, 800, 600).panels;
    expect(positions.console!.x).toBeGreaterThan(positions.editor!.x + positions.editor!.width);
    const bottom = computeLayout(visibleTree(dockPanel(tree, 'editor', 'console', 'bottom'), ['context', 'tests', 'diagnostics', 'board', 'chat']), 800, 600).panels;
    expect(bottom.editor!.y).toBeGreaterThan(bottom.console!.y + bottom.console!.height);
    expect(dockPanel(tree, 'editor', 'editor', 'left')).toBe(tree);
    expect(dockPanel({ kind: 'panel', id: 'editor' }, 'console', 'editor', 'left')).toEqual({ kind: 'panel', id: 'editor' });
  });

  test('editor, lousa e chat coexistem com divisórias redimensionáveis e sem sobreposição', () => {
    const tree = defaultLayout();
    const hidden: PanelId[] = ['context', 'console', 'tests', 'diagnostics'];
    const initial = computeLayout(visibleTree(tree, hidden), 1280, 720);
    expect(Object.keys(initial.panels).sort()).toEqual(['board', 'chat', 'editor']);
    expect(initial.panels.editor!.x + initial.panels.editor!.width).toBeLessThan(initial.panels.board!.x);
    expect(initial.panels.board!.x + initial.panels.board!.width).toBeLessThan(initial.panels.chat!.x);
    expect(initial.dividers.map(item => item.id).sort()).toEqual(['board-width', 'chat-width']);
    const resizedBoard = computeLayout(visibleTree(resizeSplit(tree, 'board-width', .4), hidden), 1280, 720);
    expect(resizedBoard.panels.board!.width).toBeGreaterThan(initial.panels.board!.width);
    expect(resizedBoard.panels.editor!.width).toBeLessThan(initial.panels.editor!.width);
    const resizedChat = computeLayout(visibleTree(resizeSplit(tree, 'chat-width', .6), hidden), 1280, 720);
    expect(resizedChat.panels.chat!.width).toBeGreaterThan(initial.panels.chat!.width);
    expect(resizedChat.panels.editor!.width).toBeGreaterThan(0);
    expect(panelIds(tree).sort()).toEqual(allPanels);
  });

  test('reposicionar lousa e chat mantém o editor e as sete folhas uma única vez', () => {
    const original = defaultLayout();
    const snapshot = structuredClone(original);
    const moved = dockPanel(dockPanel(original, 'board', 'editor', 'bottom'), 'chat', 'board', 'left');
    const hidden: PanelId[] = ['context', 'console', 'tests', 'diagnostics'];
    const geometry = computeLayout(visibleTree(moved, hidden), 1280, 720);
    expect(panelIds(moved).sort()).toEqual(allPanels);
    expect(geometry.panels.editor!.y + geometry.panels.editor!.height).toBeLessThan(geometry.panels.board!.y);
    expect(geometry.panels.chat!.x + geometry.panels.chat!.width).toBeLessThan(geometry.panels.board!.x);
    expect(geometry.panels.editor!.height).toBeGreaterThan(0);
    expect(original).toEqual(snapshot);
  });
});
