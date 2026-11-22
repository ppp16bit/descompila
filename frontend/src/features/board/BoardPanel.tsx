import { lazy, Suspense, useEffect, useState, type ComponentProps } from 'react';

const LoadBoard = lazy(async () => ({ default: (await import('./LocalBoard')).LocalBoard }));

export function BoardPanel(props: ComponentProps<typeof LoadBoard>) {
  const [opened, setOpened] = useState(!props.hidden);
  useEffect(() => {
    if (!props.hidden) setOpened(true);
  }, [props.hidden]);

  if (props.hidden && !opened) return null;
  return <Suspense fallback={null}><LoadBoard {...props} /></Suspense>;
}
