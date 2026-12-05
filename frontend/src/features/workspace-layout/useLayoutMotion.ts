import { useLayoutEffect, useRef, type RefObject } from 'react';
import { panelSide, visibleTree, type LayoutGeometry, type LayoutNode, type PanelId } from './model';
import { computeMotionLayout, mixWeights, panelIds, visibilityWeights, workspaceHeight, type PanelWeights } from './motion';

type Target = {
  tree: LayoutNode;
  projectedTree: LayoutNode;
  axes: string;
  hidden: string;
  width: number;
  height: number;
  header: string;
  footer: number;
  contextWidth?: number;
};

function splitAxes(node: LayoutNode | null): string {
  return node?.kind === 'split' ? (node.axis === 'horizontal' ? 'h' : 'v') + splitAxes(node.first) + splitAxes(node.second) : '';
}

/** Animate only deliberate layout changes. Measurement and pointer resizing always apply directly. */
export function useLayoutMotion(root: RefObject<HTMLDivElement | null>, tree: LayoutNode, projectedTree: LayoutNode, narrow: boolean,
  hidden: PanelId[], size: { width: number; height: number }, geometry: LayoutGeometry,
  header: string, footer: number, requested: RefObject<boolean>, resizing: boolean) {
  const previous = useRef<Target | null>(null);
  const weights = useRef<PanelWeights>(visibilityWeights(hidden));
  const currentFooter = useRef(footer);
  const frame = useRef<number | null>(null);
  const fade = useRef<Animation | null>(null);
  const finish = useRef<() => void>(() => {});
  const hiddenKey = hidden.join(',');
  const axes = splitAxes(projectedTree);

  function stop() {
    if (frame.current !== null) cancelAnimationFrame(frame.current);
    frame.current = null;
    fade.current?.cancel(); fade.current = null;
    const element = root.current;
    if (!element) return;
    element.dataset.layoutAnimating = 'false';
    element.removeAttribute('data-context-sliding');
    element.removeAttribute('data-chat-sliding');
    element.style.removeProperty('--dock-context-slide-width');
    element.style.removeProperty('--dock-chat-slide-width');
    element.style.removeProperty('--dock-chat-slide-height');
  }

  useLayoutEffect(() => {
    const element = root.current!;
    const before = previous.current;
    const target: Target = {
      tree, projectedTree, axes, hidden: hiddenKey, ...size, header, footer, contextWidth: geometry.panels.context?.width,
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
    const startFooter = currentFooter.current;
    function applyFooter(height: number) {
      currentFooter.current = height;
      element.style.setProperty('--dock-footer', `${height}px`);
      element.dataset.compactFooter = String(height >= 72);
    }
    function fadeLayout() {
      element.dataset.layoutAnimating = 'true';
      const animation = element.animate([{ opacity: .86 }, { opacity: 1 }], { duration: 160, easing: 'ease-out' });
      fade.current = animation;
      animation.onfinish = () => {
        if (fade.current !== animation) return;
        fade.current = null;
        if (frame.current === null) element.dataset.layoutAnimating = 'false';
      };
    }
    finish.current = () => {
      stop();
      weights.current = nextWeights;
      applyFooter(footer);
      apply(geometry, nextWeights);
    };
    if (!animate || !changed) { finish.current(); return; }

    let startWeights = { ...weights.current };
    const sameTreeAndHeader = before.tree === tree && before.header === header;
    const contextToggle = sameTreeAndHeader && startWeights.context !== nextWeights.context &&
      panelIds.every(panel => panel === 'context' || startWeights[panel] === nextWeights[panel]);
    const closingContext = contextToggle && nextWeights.context === 0;
    // Use the projection where the sidebar has space until it has finished closing.
    const motionTree = closingContext ? before.projectedTree : projectedTree;
    const withoutContext = [...hidden, 'context'] as const;
    const otherAxesChanged = contextToggle && splitAxes(visibleTree(before.projectedTree, withoutContext)) !==
      splitAxes(visibleTree(projectedTree, withoutContext));
    const canResizeInPlace = contextToggle || (sameTreeAndHeader && before.axes === axes && before.footer === footer);
    const chatTarget = startWeights.chat < nextWeights.chat ? geometry.panels.chat : undefined;
    if (!canResizeInPlace) {
      // A topology change places the panes at their destination before revealing the chat.
      startWeights = chatTarget ? { ...nextWeights, chat: startWeights.chat } : nextWeights;
      weights.current = startWeights;
      applyFooter(footer);
      apply(geometry, startWeights);
      fadeLayout();
      if (!chatTarget) return;
    } else if (otherAxesChanged && !closingContext) {
      fadeLayout();
    }

    const contextWidth = target.contextWidth ?? before.contextWidth;
    if (canResizeInPlace && startWeights.context !== nextWeights.context && contextWidth !== undefined) {
      element.dataset.contextSliding = 'true';
      element.style.setProperty('--dock-context-slide-width', `${contextWidth}px`);
    }
    if (chatTarget) {
      element.dataset.chatSliding = panelSide(chatTarget, geometry.panels.editor) ?? 'right';
      element.style.setProperty('--dock-chat-slide-width', `${chatTarget.width}px`);
      element.style.setProperty('--dock-chat-slide-height', `${chatTarget.height}px`);
    }
    const start = performance.now();
    element.dataset.layoutAnimating = 'true';
    function draw(time: number) {
      const progress = Math.min(1, Math.max(0, (time - start) / 180));
      const eased = 1 - (1 - progress) ** 3;
      const values = mixWeights(startWeights, nextWeights, eased);
      weights.current = values;
      if (canResizeInPlace) {
        const height = workspaceHeight(motionTree, values, size.height, narrow);
        apply(computeMotionLayout(motionTree, values, size.width, height), values);
        if (startFooter !== footer) applyFooter(startFooter + (footer - startFooter) * eased);
      } else {
        element.style.setProperty('--dock-chat-opacity', String(values.chat ** 2));
      }
      if (progress < 1) frame.current = requestAnimationFrame(draw);
      else {
        finish.current();
        if (otherAxesChanged && closingContext) fadeLayout();
      }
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
