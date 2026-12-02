import { useLayoutEffect, useRef, type RefObject } from 'react';
import type { LayoutGeometry, LayoutNode, PanelId } from './model';
import { computeMotionLayout, mixWeights, panelIds, visibilityWeights, workspaceHeight, type PanelWeights } from './motion';

type Target = {
  tree: LayoutNode;
  axes: string;
  hidden: string;
  width: number;
  height: number;
  header: string;
  footer: string;
  contextWidth?: number;
};

function splitAxes(node: LayoutNode): string {
  return node.kind === 'panel' ? '' : (node.axis === 'horizontal' ? 'h' : 'v') + splitAxes(node.first) + splitAxes(node.second);
}

/** Animate only deliberate layout changes. Measurement and pointer resizing always apply directly. */
export function useLayoutMotion(root: RefObject<HTMLDivElement | null>, tree: LayoutNode, projectedTree: LayoutNode, narrow: boolean,
  hidden: PanelId[], size: { width: number; height: number }, geometry: LayoutGeometry,
  header: string, footer: string, requested: RefObject<boolean>, resizing: boolean) {
  const previous = useRef<Target | null>(null);
  const weights = useRef<PanelWeights>(visibilityWeights(hidden));
  const frame = useRef<number | null>(null);
  const fade = useRef<Animation | null>(null);
  const finish = useRef<() => void>(() => {});
  const hiddenKey = hidden.join(',');
  const axes = splitAxes(projectedTree);

  function stop() {
    if (frame.current !== null) cancelAnimationFrame(frame.current);
    frame.current = null;
    fade.current?.cancel(); fade.current = null;
    if (root.current) {
      root.current.dataset.layoutAnimating = 'false';
      root.current.removeAttribute('data-context-sliding');
      root.current.style.removeProperty('--dock-context-slide-width');
    }
  }

  useLayoutEffect(() => {
    const element = root.current!;
    const before = previous.current;
    const target: Target = {
      tree, axes, hidden: hiddenKey, ...size, header, footer, contextWidth: geometry.panels.context?.width,
    };
    const nextWeights = visibilityWeights(hidden);
    const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
    const animate = requested.current && before && size.width > 0 && size.height > 0 &&
      before.width === size.width && before.height === size.height && !resizing && !reduced;
    const changed = before && (before.tree !== tree || before.hidden !== hiddenKey);
    previous.current = size.width > 0 && size.height > 0 ? target : null;
    requested.current = true;
    stop();

    function apply(layout: LayoutGeometry, values: PanelWeights) {
      for (const id of panelIds) {
        const rect = layout.panels[id] ?? { x: 0, y: 0, width: 0, height: 0 };
        for (const [key, value] of Object.entries(rect)) element.style.setProperty(`--dock-${id}-${key}`, `${value}px`);
        element.style.setProperty(`--dock-${id}-opacity`, String(values[id] ** 2));
      }
      const dividers = new Map(layout.dividers.map(item => [item.id, item]));
      element.querySelectorAll<HTMLElement>('[data-layout-divider]').forEach(divider => {
        const value = dividers.get(divider.dataset.layoutDivider!);
        divider.style.visibility = value ? 'visible' : 'hidden';
        if (value) for (const [key, number] of Object.entries(value.rect)) divider.style.setProperty(key === 'x' ? 'left' : key === 'y' ? 'top' : key, `${number}px`);
      });
    }
    finish.current = () => { stop(); weights.current = nextWeights; apply(geometry, nextWeights); };
    if (!animate || !changed) { finish.current(); return; }

    if (before.tree !== tree || before.axes !== axes || before.header !== header || before.footer !== footer) {
      // Different docking topologies swap atomically; a short fade avoids panes crossing each other.
      weights.current = nextWeights; apply(geometry, nextWeights);
      element.dataset.layoutAnimating = 'true';
      const animation = element.animate([{ opacity: .86 }, { opacity: 1 }], { duration: 160, easing: 'ease-out' });
      fade.current = animation;
      animation.onfinish = () => { if (fade.current === animation) { fade.current = null; element.dataset.layoutAnimating = 'false'; } };
      return;
    }

    const startWeights = { ...weights.current };
    const contextWidth = target.contextWidth ?? before.contextWidth;
    if (startWeights.context !== nextWeights.context && contextWidth !== undefined) {
      element.dataset.contextSliding = 'true';
      element.style.setProperty('--dock-context-slide-width', `${contextWidth}px`);
    }
    const start = performance.now();
    element.dataset.layoutAnimating = 'true';
    function draw(time: number) {
      const progress = Math.min(1, Math.max(0, (time - start) / 180));
      const values = mixWeights(startWeights, nextWeights, 1 - (1 - progress) ** 3);
      weights.current = values;
      const height = workspaceHeight(projectedTree, values, size.height, narrow);
      apply(computeMotionLayout(projectedTree, values, size.width, height), values);
      if (progress < 1) frame.current = requestAnimationFrame(draw);
      else finish.current();
    }
    draw(start);
  }, [tree, narrow, hiddenKey, axes, size.width, size.height, header, footer, resizing]);

  useLayoutEffect(() => {
    const media = matchMedia('(prefers-reduced-motion: reduce)');
    const reduce = () => { if (media.matches) finish.current(); };
    media.addEventListener('change', reduce);
    return () => { media.removeEventListener('change', reduce); stop(); };
  }, []);
  return () => finish.current();
}
