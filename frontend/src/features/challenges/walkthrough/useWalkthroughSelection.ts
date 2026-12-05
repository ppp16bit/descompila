import { useCallback, useState } from 'react';
import type { Challenge } from '../api';

type Mode = 'guided' | 'execution';
type Selection = { key: string | undefined; index: number; mode?: Mode };

export function useWalkthroughSelection(challenge: Challenge | null, preferExecution = false) {
  const key = challenge ? challenge.id + ':' + challenge.updatedAt : undefined;
  const available = challenge?.visualization !== undefined && challenge.testCases.length > 0;
  const [value, setValue] = useState<Selection>();
  const current = value?.key === key ? value : undefined;

  const selectExample = useCallback((index: number) => {
    setValue(value => ({ key, index, mode: value?.key === key ? value?.mode : undefined }));
  }, [key]);

  const selectMode = useCallback((mode?: Mode) => {
    setValue(value => ({ key, mode, index: value?.key === key ? value?.index ?? 0 : 0 }));
  }, [key]);

  return {
    index: current?.index ?? 0,
    mode: available ? current?.mode ?? (preferExecution ? 'execution' : 'guided') : 'execution',
    selectExample,
    selectMode,
  };
}

export type WalkthroughSelection = ReturnType<typeof useWalkthroughSelection>;
