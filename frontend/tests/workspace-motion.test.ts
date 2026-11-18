import { describe, expect, test } from 'bun:test';
import { computeMotionLayout, mixWeights } from '../src/features/workspace-layout/motion';
import { computeLayout, defaultLayout, presetLayout, visibleTree, type LayoutGeometry, type LayoutNode, type PanelId, type Rect } from '../src/features/workspace-layout/model';

const ids: PanelId[] = ['editor', 'context', 'console', 'tests', 'diagnostics', 'board', 'chat'];
type Weights = Record<PanelId, number>;
const weights = (values: Partial<Weights> = {}): Weights => ({ editor: 1, context: 0, console: 0, tests: 0, diagnostics: 0, board: 0, chat: 0, ...values });
const epsilon = 1e-7;

function assertBoundsAndSeparation(geometry: LayoutGeometry, width: number, height: number) {
  const panes = Object.values(geometry.panels) as Rect[];
  for (const rect of [...panes, ...geometry.dividers.map(divider => divider.rect)]) {
    expect(rect.width).toBeGreaterThanOrEqual(0);
    expect(rect.height).toBeGreaterThanOrEqual(0);
    expect(rect.x).toBeGreaterThanOrEqual(-epsilon);
    expect(rect.y).toBeGreaterThanOrEqual(-epsilon);
    expect(rect.x + rect.width).toBeLessThanOrEqual(width + epsilon);
    expect(rect.y + rect.height).toBeLessThanOrEqual(height + epsilon);
  }
  for (let i = 0; i < panes.length; i++) for (let j = i + 1; j < panes.length; j++) {
    const a = panes[i], b = panes[j];
    const overlapWidth = Math.min(a.x + a.width, b.x + b.width) - Math.max(a.x, b.x);
    const overlapHeight = Math.min(a.y + a.height, b.y + b.height) - Math.max(a.y, b.y);
    expect(overlapWidth <= epsilon || overlapHeight <= epsilon).toBe(true);
  }
}

function leaves(node: LayoutNode): PanelId[] {
  return node.kind === 'panel' ? [node.id] : [...leaves(node.first), ...leaves(node.second)];
}
function findSplit(node: LayoutNode, id: string): Extract<LayoutNode, { kind: 'split' }> | null {
  if (node.kind === 'panel') return null;
  return node.id === id ? node : findSplit(node.first, id) ?? findSplit(node.second, id);
}
function assertDividerEdges(tree: LayoutNode, geometry: LayoutGeometry) {
  for (const divider of geometry.dividers) {
    const split = findSplit(tree, divider.id)!;
    expect(split).not.toBeNull();
    const first = leaves(split.first).flatMap(id => geometry.panels[id] ? [geometry.panels[id]!] : []);
    const second = leaves(split.second).flatMap(id => geometry.panels[id] ? [geometry.panels[id]!] : []);
    expect(first.length).toBeGreaterThan(0);
    expect(second.length).toBeGreaterThan(0);
    if (divider.axis === 'horizontal') {
      expect(Math.max(...first.map(rect => rect.x + rect.width))).toBeCloseTo(divider.rect.x, 7);
      expect(Math.min(...second.map(rect => rect.x))).toBeCloseTo(divider.rect.x + divider.rect.width, 7);
    } else {
      expect(Math.max(...first.map(rect => rect.y + rect.height))).toBeCloseTo(divider.rect.y, 7);
      expect(Math.min(...second.map(rect => rect.y))).toBeCloseTo(divider.rect.y + divider.rect.height, 7);
    }
  }
}

describe('animação coordenada do workspace', () => {
  test('extremos coincidem com o layout estático para todos os conjuntos de painéis visíveis', () => {
    for (const preset of ['default', 'challenge', 'tests', 'room'] as const) {
      const tree = presetLayout(preset);
      for (let mask = 0; mask < 2 ** ids.length; mask++) {
        const state = Object.fromEntries(ids.map((id, index) => [id, (mask >> index) & 1])) as Weights;
        const hidden = ids.filter(id => state[id] === 0);
        expect(computeMotionLayout(tree, state, 1280, 720)).toEqual(computeLayout(visibleTree(tree, hidden), 1280, 720));
      }
    }
  });

  test('quadros intermediários não sobrepõem painéis e mantêm divisórias nas bordas reais', () => {
    for (const tree of [defaultLayout(), presetLayout('tests'), presetLayout('room')]) {
      const original = structuredClone(tree);
      for (const [width, height] of [[1280, 720], [390, 600], [80, 60]]) {
        for (const alpha of [.3, .5, .7]) {
          const state = weights({ context: alpha, console: 1 - alpha, tests: .5, diagnostics: .3, board: alpha, chat: 1 - alpha });
          const originalWeights = { ...state };
          const geometry = computeMotionLayout(tree, state, width, height);
          assertBoundsAndSeparation(geometry, width, height);
          assertDividerEdges(tree, geometry);
          expect(geometry.dividers).toHaveLength(Object.keys(geometry.panels).length - 1);
          expect(state).toEqual(originalWeights);
        }
      }
      expect(tree).toEqual(original);
    }
  });

  test('console surge na borda inferior e cresce sem viajar a partir da origem', () => {
    const tree = defaultLayout();
    let previousEditorHeight = 720;
    for (const alpha of [.03, .3, .5, .7, 1]) {
      const geometry = computeMotionLayout(tree, weights({ console: alpha }), 1280, 720);
      const editor = geometry.panels.editor!, console = geometry.panels.console!;
      expect(console.x).toBe(0);
      expect(console.y).toBeGreaterThan(0);
      expect(console.height).toBeGreaterThan(0);
      expect(console.width).toBe(1280);
      expect(console.y + console.height).toBeCloseTo(720, 7);
      expect(editor.height).toBeLessThan(previousEditorHeight);
      previousEditorHeight = editor.height;
      assertDividerEdges(tree, geometry);
    }
  });

  test('reverter a direção a partir do peso atual mantém continuidade e chega ao estado recolhido', () => {
    const tree = defaultLayout();
    const current = weights({ context: 1, console: .42 });
    const target = weights({ context: 1 });
    expect(mixWeights(current, target, 0)).toEqual(current);
    const next = mixWeights(current, target, .001);
    const before = computeMotionLayout(tree, current, 1280, 720);
    const after = computeMotionLayout(tree, next, 1280, 720);
    for (const id of ['editor', 'console'] as const) for (const key of ['x', 'y', 'width', 'height'] as const) {
      expect(Math.abs(before.panels[id]![key] - after.panels[id]![key])).toBeLessThan(1);
    }
    expect(after.panels.editor!.height).toBeGreaterThan(before.panels.editor!.height);
    expect(after.panels.console!.height).toBeLessThan(before.panels.console!.height);
    expect(mixWeights(current, target, 1)).toEqual(target);
    expect(current.console).toBe(.42);
    expect(computeMotionLayout(tree, mixWeights(current, target, 1), 1280, 720)).toEqual(computeLayout(visibleTree(tree, ['console', 'tests', 'diagnostics', 'board', 'chat']), 1280, 720));
  });

  test('lousa e chat abrem juntos, respeitam bordas e podem reverter a partir do quadro atual', () => {
    const tree = defaultLayout();
    const current = weights({ board: .42, chat: .65 });
    const target = weights({ board: 1, chat: 1 });
    for (const progress of [0, .001, .3, .5, .7, 1]) {
      const geometry = computeMotionLayout(tree, mixWeights(current, target, progress), 1280, 720);
      expect(Object.keys(geometry.panels).sort()).toEqual(['board', 'chat', 'editor']);
      assertBoundsAndSeparation(geometry, 1280, 720);
      assertDividerEdges(tree, geometry);
    }
    const interrupted = mixWeights(current, target, .5);
    const close = weights();
    expect(mixWeights(interrupted, close, 0)).toEqual(interrupted);
    const before = computeMotionLayout(tree, interrupted, 1280, 720);
    const after = computeMotionLayout(tree, mixWeights(interrupted, close, .001), 1280, 720);
    for (const id of ['editor', 'board', 'chat'] as const) for (const key of ['x', 'y', 'width', 'height'] as const) {
      expect(Math.abs(before.panels[id]![key] - after.panels[id]![key])).toBeLessThan(1);
    }
    const final = computeMotionLayout(tree, mixWeights(interrupted, close, 1), 1280, 720);
    expect(Object.keys(final.panels)).toEqual(['editor']);
    expect(final.panels.editor).toEqual({ x: 0, y: 0, width: 1280, height: 720 });
  });
});
