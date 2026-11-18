import { useEffect, useId, useRef, type ReactNode } from 'react';
export function ChallengeDialog({ title, children, close, wide = false }: { title: string; children: ReactNode; close: () => void; wide?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null), id = useId();
  useEffect(() => {
    const origin = document.activeElement as HTMLElement | null; const dialog = ref.current!; dialog.showModal();
    return () => { dialog.close(); if (origin?.isConnected) origin.focus(); };
  }, []);
  return <dialog ref={ref} aria-labelledby={id} className={`challenge-dialog ${wide ? 'challenge-dialog-wide' : ''}`} onCancel={e => { e.preventDefault(); close(); }}>
    <header><h2 id={id}>{title}</h2><button onClick={close} aria-label={`Fechar ${title}`} title={`Fechar ${title}`}>×</button></header>{children}
  </dialog>;
}
