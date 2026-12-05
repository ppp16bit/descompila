import type { TestCase } from '../api';

export type WalkthroughCell = { value: string; index?: string; tone?: 'active' | 'done' | 'reject' };
export type WalkthroughRow = { label: string; cells: WalkthroughCell[]; kind?: 'value' | 'sequence' | 'decision' | 'grid' };
export type WalkthroughStep = { title: string; explanation: string; rows: WalkthroughRow[]; operation?: string };

export function valueRow(label: string, value: string | number, tone?: WalkthroughCell['tone']): WalkthroughRow {
  return { label, kind: 'value', cells: [{ value: String(value), tone }] };
}

export function sequenceRow(label: string, values: readonly (string | number)[], active?: number, kind: WalkthroughRow['kind'] = 'sequence'): WalkthroughRow {
  return { label, kind, cells: values.map((value, index) => ({ value: String(value), tone: index === active ? 'active' : undefined })) };
}

export function outputLines(example: TestCase) {
  return example.expectedOutput === '' ? [] : example.expectedOutput.replace(/\n$/, '').split('\n');
}
