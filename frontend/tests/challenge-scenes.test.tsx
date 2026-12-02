import { expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { renderToStaticMarkup } from 'react-dom/server';
import type { TestCase } from '../src/features/challenges/api';
import { ChallengeScene, challengeSceneStages } from '../src/features/experience-preview/visualizations/ChallengeScene';

type CatalogFixture = { key: string; title: string; testCases: (TestCase & { hidden?: boolean })[] };
const catalog: CatalogFixture[] = JSON.parse(readFileSync(
  new URL('../../backend/internal/challenges/fixed_catalog.json', import.meta.url), 'utf8',
));

for (const challenge of catalog) {
  test(`${challenge.title} renders each step for each public example`, () => {
    const number = challenge.key === 'hello' ? 1 : Number(challenge.key.slice('lesson-'.length));
    const publicCases = challenge.testCases.filter(example => !example.hidden);
    expect(publicCases.length).toBe(number === 1 ? 1 : 2);
    for (const { inputs, expectedOutput } of publicCases) {
      const example = { inputs, expectedOutput };
      const stages = challengeSceneStages(number, example);
      expect(stages.length).toBeGreaterThan(0);
      for (const [step, label] of stages.entries()) {
        expect(label.trim()).not.toBe('');
        const svg = renderToStaticMarkup(<ChallengeScene number={number} example={example} step={step}/>);
        expect(svg).toContain('role="img"');
        expect(svg).toContain('viewBox=');
        expect(svg).toContain('<title');
        expect(svg).not.toMatch(/\b(?:NaN|Infinity)\b/);
      }
    }
  });
}
