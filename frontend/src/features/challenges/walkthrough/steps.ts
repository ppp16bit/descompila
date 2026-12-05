import type { TestCase } from '../api';
import { algorithmSteps } from './algorithms';
import { fundamentalSteps } from './fundamentals';
import { logicSteps } from './logic';
import type { WalkthroughStep } from './model';

export function walkthroughSteps(number: number, example: TestCase): WalkthroughStep[] {
  if (number <= 10) return fundamentalSteps(number, example);
  if (number <= 20) return logicSteps(number, example);
  return algorithmSteps(number, example);
}
