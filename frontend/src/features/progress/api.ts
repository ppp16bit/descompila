import { accountResource } from '../../lib/api/accountResources';
import type { Difficulty } from '../challenges/api';

type DifficultyProgress = { total: number; solved: number };
type ProgressSummary = {
  challengeCount: number; solvedChallengeCount: number;
  byDifficulty: Record<Difficulty, DifficultyProgress>;
};

export async function personalProgress(accountId: string, signal: AbortSignal) {
  const progress = await accountResource<{ userId: string; summary: ProgressSummary }>('/api/me/progress', signal);
  if (progress.userId !== accountId) throw new Error('A conta da sessão mudou. Abra o perfil novamente.');
  return progress.summary;
}
