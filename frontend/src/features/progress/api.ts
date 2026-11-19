import { accountResource, pageQuery, type ResourcePage } from '../../lib/api/accountResources';

type Counts = {
  attemptCount: number; completedAttemptCount: number; passedAttemptCount: number;
  approvedReviewCount: number; needsRevisionReviewCount: number;
};
export type ProgressSummary = { challengeCount: number; solvedChallengeCount: number; counts: Counts };
type ChallengeProgress = { challengeId: string; title: string; solved: boolean; counts: Counts };

export function personalProgress(signal: AbortSignal, offset = 0) {
  return accountResource<ResourcePage<ChallengeProgress> & { summary: ProgressSummary }>(
    '/api/me/progress?' + pageQuery(offset), signal,
  );
}
