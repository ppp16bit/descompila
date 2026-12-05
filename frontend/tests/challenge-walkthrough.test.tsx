import { expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { renderToStaticMarkup } from 'react-dom/server';
import type { TestCase } from '../src/features/challenges/api';
import { outputLines } from '../src/features/challenges/walkthrough/model';
import { walkthroughSteps } from '../src/features/challenges/walkthrough/steps';
import { WalkthroughBoard } from '../src/features/challenges/walkthrough/WalkthroughBoard';

type Lesson = { key: string; title: string; testCases: (TestCase & { hidden?: boolean })[] };
const catalog: Lesson[] = JSON.parse(readFileSync(
  new URL('../../backend/internal/challenges/fixed_catalog.json', import.meta.url), 'utf8',
));

for (const lesson of catalog) {
  test(`${lesson.title} renders deterministic stages for both public example values and results`, () => {
    const number = lesson.key === 'hello' ? 1 : Number(lesson.key.slice('lesson-'.length));
    const publicCases = lesson.testCases.filter(example => !example.hidden);
    expect(publicCases.length).toBe(number === 1 ? 1 : 2);
    const sequences = publicCases.map(({ inputs, expectedOutput }) => {
      const sample = { inputs, expectedOutput };
      const stages = walkthroughSteps(number, sample);
      expect(stages.length).toBeGreaterThanOrEqual(number === 1 ? 2 : 3);
      expect(walkthroughSteps(number, sample)).toEqual(stages);
      for (const stage of stages) {
        expect(stage.title.trim()).not.toBe('');
        expect(stage.explanation.trim()).not.toBe('');
        expect(stage.rows.length).toBeGreaterThan(0);
        expect(stage.rows.flatMap(row => row.cells).every(cell => typeof cell.value === 'string')).toBe(true);
        expect(stage.rows.flatMap(row => row.cells).length).toBeGreaterThan(0);
        const svg = renderToStaticMarkup(<WalkthroughBoard frame={stage}/>);
        expect(svg).toContain('viewBox=');
        expect(svg).toContain('role="img"');
        expect(svg).not.toMatch(/\b(?:NaN|Infinity|undefined)\b/);
      }
      const final = stages.at(-1)!;
      const expected = outputLines(sample);
      if (number === 21) {
        expect(final.rows.filter(row => ['Total', 'Média'].includes(row.label)).flatMap(row => row.cells.map(cell => cell.value))).toEqual(expected);
      } else if (number === 22 || number === 23) {
        expect(final.rows.map(row => row.cells.map(cell => cell.value).join(number === 22 ? ' ' : ''))).toEqual(expected);
      } else {
        expect(final.rows.find(row => row.label.startsWith('Saída'))?.cells.map(cell => cell.value)).toEqual(expected);
      }
      return stages;
    });
    if (sequences.length === 2) expect(sequences[0]).not.toEqual(sequences[1]);
  });
}
