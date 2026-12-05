import { useEffect, useRef } from 'react';

export function useRevealActiveExecutionTab(selected: string | null) {
  const tabList = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const list = tabList.current;
    if (!list || selected === null) return;
    const reveal = () => {
      const tab = list.querySelector('[aria-selected="true"]');
      if (!tab || !list.clientWidth) return;
      const bounds = tab.getBoundingClientRect();
      const viewport = list.getBoundingClientRect();
      if (bounds.left < viewport.left) list.scrollLeft += bounds.left - viewport.left;
      else if (bounds.right > viewport.right) list.scrollLeft += bounds.right - viewport.right;
    };
    reveal();
    const observer = new ResizeObserver(reveal);
    observer.observe(list);
    return () => observer.disconnect();
  }, [selected]);
  return tabList;
}
