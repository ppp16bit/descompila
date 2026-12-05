import { useEffect } from 'react';

export const workspaceSectionLabels = {
  free: 'Espaço livre',
  challenge: 'Desafios',
  room: 'Sala',
} as const;

export function usePlatformTitle(page: string) {
  useEffect(() => {
    document.title = `${page} · Descompila`;
  }, [page]);
}
