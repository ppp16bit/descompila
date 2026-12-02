import type { ChallengePage, ChallengeSummary, Difficulty } from './api';

export const difficultyLevels: readonly Difficulty[] = ['easy', 'medium', 'hard'];
export const difficultyLabels: Record<Difficulty, string> = {
  easy: 'Fácil', medium: 'Médio', hard: 'Difícil',
};

export function groupedChallenges(page: ChallengePage) {
  const positioned = page.items.map((challenge, index) => ({ ...challenge, position: page.offset + index + 1 }));
  return difficultyLevels.map(level => ({
    level, label: difficultyLabels[level],
    items: positioned.filter((challenge: ChallengeSummary) => challenge.difficulty === level),
  })).filter(group => group.items.length > 0);
}
