import { Suspense, useEffect, useState, type ReactNode } from 'react';

export function DeferredPanel({ visible, fallback = null, children }: {
  visible: boolean; fallback?: ReactNode; children: ReactNode;
}) {
  const [opened, setOpened] = useState(visible);
  useEffect(() => {
    if (visible) setOpened(true);
  }, [visible]);

  if (!visible && !opened) return null;
  return <Suspense fallback={visible ? fallback : null}>{children}</Suspense>;
}
