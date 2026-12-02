import { accountResource, pageQuery, type ResourcePage } from '../../lib/api/accountResources';

type Counts = {
  attemptCount: number; completedAttemptCount: number; passedAttemptCount: number;
  approvedReviewCount: number; needsRevisionReviewCount: number;
};
export type DifficultyProgress = { total: number; solved: number };
export type ProgressSummary = {
  challengeCount: number; solvedChallengeCount: number;
  byDifficulty: { easy: DifficultyProgress; medium: DifficultyProgress; hard: DifficultyProgress };
  counts: Counts;
};
type ChallengeProgress = { challengeId: string; title: string; difficulty: 'easy' | 'medium' | 'hard'; solved: boolean; counts: Counts };

export async function personalProgress(accountId: string, signal: AbortSignal, offset = 0) {
  const progress = await accountResource<ResourcePage<ChallengeProgress> & { userId: string; summary: ProgressSummary }>(
    '/api/me/progress?' + pageQuery(offset), signal,
  );
  if (progress.userId !== accountId) throw new Error('A conta da sessão mudou. Abra o perfil novamente.');
  return progress;
}
