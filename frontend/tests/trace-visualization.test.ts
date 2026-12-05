import { expect, test } from 'bun:test';
import { isExecutionEvent, type ExecutionEvent } from '../src/events';
import { findOutputStep } from '../src/features/execution/output-trace';
import { buildExecutionVisual, groupExecutionEvents } from '../src/features/execution/trace/model';

function event(category: string, line: number, data?: unknown, scopePath = [1], bindingScope?: number, canonicalName?: string): ExecutionEvent {
  return { category, position: { line, column: 1 }, data, scopePath, bindingScope, canonicalName };
}

const number = (value: number) => ({ type: 'numero', value });
const text = (value: string) => ({ type: 'texto', value });
const logical = (value: boolean) => ({ type: 'logico', value });

function atEvent(events: ExecutionEvent[], eventIndex = events.length - 1) {
  const frame = groupExecutionEvents(events).find(({ start, end }) => start <= eventIndex && end >= eventIndex)!;
  return buildExecutionVisual(events, frame);
}

test('traces of a sum with a loop and with a compound expression explain their actual operations', () => {
  const loop = [
    event('declaration', 1, { name: 'acumulador', value: number(0) }, [1], 1),
    event('for_range', 2, { iterator: 'passo', start: number(1), end: number(5), step: number(1) }),
    ...[1, 2, 3, 4, 5].flatMap(step => {
      const before = step * (step - 1) / 2;
      const after = before + step;
      return [
        event('loop_iteration', 2, { loop: 'para', loopLine: 2, iteration: step,
          iterator: { name: 'passo', value: number(step) } }, [1, 2], 2),
        event('binary_operation', 3, { operator: '+', operands: [number(before), number(step)], result: number(after) }, [1, 2]),
        event('assignment', 3, { name: 'acumulador', previousValue: number(before), value: number(after) }, [1, 2], 1),
      ];
    }),
    event('loop_exit', 2, { loop: 'para', loopLine: 2, iterations: 5, reason: 'intervalo_concluido' }),
    event('output', 4, { value: number(15), text: '15\n' }),
  ];
  const formula = [
    event('binary_operation', 1, { operator: '+', operands: [number(5), number(1)], result: number(6) }),
    event('binary_operation', 1, { operator: '*', operands: [number(5), number(6)], result: number(30) }),
    event('binary_operation', 1, { operator: '/', operands: [number(30), number(2)], result: number(15) }),
    event('declaration', 1, { name: 'resposta', value: number(15) }, [1], 1),
    event('output', 2, { value: number(15), text: '15\n' }),
  ];
  const loopFrames = groupExecutionEvents(loop);
  const formulaFrames = groupExecutionEvents(formula);
  expect(loopFrames.length).toBeGreaterThan(formulaFrames.length);
  expect(atEvent(loop).output).toBe(atEvent(formula).output);
  const iteration = atEvent(loop, 2);
  expect(iteration.step.rows.some(row => row.label === 'Repetição de para · linha 2')).toBe(true);
  expect(iteration.step.rows.some(row => row.label === 'Repetições de para · linha 2')).toBe(false);
  expect(atEvent(loop, 16).step.rows.find(row => row.label === 'acumulador')?.cells.map(cell => cell.value))
    .toEqual(['10', '→', '15']);
  const formulaStep = atEvent(formula, 0);
  expect(formulaStep.step.rows.filter(row => row.label === 'Operação').map(row => row.cells.at(-1)?.value))
    .toEqual(['6', '30', '15']);
  expect(formulaStep.step.explanation).toContain('resposta');
});

test('grouping preserves scope and error boundaries and maps output provenance to its frame', () => {
  const operation = { operator: '+', operands: [number(1), number(2)], result: number(3) };
  const events = [
    event('binary_operation', 1, operation),
    event('binary_operation', 1, operation, [1, 2]),
    event('binary_operation', 2, operation, [1, 2]),
    event('output', 2, { value: text('a\nb'), text: 'a\nb\n' }, [1, 2]),
    event('binary_operation', 3, operation),
    event('runtime_error', 3, { message: 'Não é possível dividir por zero.' }),
  ];
  const frames = groupExecutionEvents(events);
  expect(frames.map(({ start, end }) => [start, end])).toEqual([[0, 0], [1, 1], [2, 3], [4, 4], [5, 5]]);
  const output = findOutputStep(events, 2);
  const outputFrame = frames.find(({ start, end }) => output && start <= output.index && end >= output.index);
  expect(outputFrame?.primary.category).toBe('output');
  expect(atEvent(events).step.rows[0].cells[0]).toEqual({ value: 'Não é possível dividir por zero.', tone: 'reject' });

  const longExpression = Array.from({ length: 15 }, () => event('binary_operation', 1, operation));
  const groups = groupExecutionEvents(longExpression);
  expect(groups.map(group => group.end - group.start + 1)).toEqual([6, 6, 3]);
});

test('scoped history keeps shadowed bindings and reconstructs function parameters on demand', () => {
  const composed = 'média';
  const decomposed = 'me\u0301dia';
  const events = [
    event('declaration', 1, { name: composed, value: number(4) }, [1], 1, composed),
    event('declaration', 3, { name: decomposed, value: number(2) }, [1, 2], 2, composed),
    event('function_call', 4, { name: 'dobro', scope: 3,
      arguments: [{ name: 'peso', canonicalName: 'peso', value: number(2) }] }, [1, 2]),
    event('function_return', 10, { name: 'dobro', result: number(4) }, [3]),
    event('output', 4, { value: number(4), text: '4\n' }, [1, 2]),
    event('assignment', 6, { name: decomposed, value: number(7), previousValue: number(4) }, [1, 4], 1, composed),
    event('output', 7, { value: number(7), text: '7\n' }),
  ];
  function visible(index: number) {
    return atEvent(events, index).step.rows.find(row => row.label === 'Variáveis neste passo')?.cells
      .map(cell => [cell.index, cell.value]);
  }
  expect(visible(0)).toEqual([[composed, '4']]);
  expect(visible(1)).toEqual([[`${decomposed} · escopo 2`, '2'], [`${composed} · escopo 1`, '4']]);
  expect(visible(3)).toEqual([['peso', '2']]);
  expect(visible(4)).toEqual([[`${composed} · escopo 1`, '4'], [`${decomposed} · escopo 2`, '2']]);
  expect(visible(6)).toEqual([[composed, '7']]);
  expect(visible(0)).toEqual([[composed, '4']]);
  expect(atEvent(events, 3).output).toBe('');
  expect(atEvent(events, 4).output).toBe('4\n');
  expect(atEvent(events).output).toBe('4\n7\n');
  expect(isExecutionEvent({ ...events[0], scopePath: [0] })).toBe(false);
  expect(isExecutionEvent({ ...events[0], scopePath: undefined })).toBe(true);
});

test('large sparse collections render a bounded window with the actual position and previous value', () => {
  const target = { name: 'mapa', indices: [3, 999_999_999] };
  const events = [
    event('declaration', 1, { name: 'mapa', dimensions: [4, 1_000_000_000] }, [1], 1),
    event('element_write', 2, { ...target, value: number(8) }, [1], 1),
    event('element_write', 3, { ...target, value: number(16), previousValue: number(8) }, [1], 1),
    event('read_completed', 4, { ...target, value: number(16) }, [1], 1),
    event('element_read', 5, { ...target, value: number(16) }, [1], 1),
    event('output', 5, { value: number(16), text: '16\n' }),
  ];
  const rows = atEvent(events, 2).step.rows;
  expect(rows[0].cells.map(cell => cell.value)).toEqual(['8', '→', '16']);
  expect(rows[1].cells.length).toBeLessThanOrEqual(8);
  expect(rows[1].cells.at(-1)).toEqual({ index: '[3][999999999]', value: '16', tone: 'active' });
  expect(atEvent(events, 1).step.rows[1].cells.at(-1)?.value).toBe('8');
  expect(atEvent(events, 3).step.rows[0].cells.at(-1)?.value).toBe('mapa[3][999999999]');
  expect(atEvent(events, 3).step.rows[1].cells.at(-1)).toEqual({ index: '[3][999999999]', value: '16', tone: 'active' });
  expect(atEvent(events).step.rows[2].cells.at(-1)?.tone).toBe('active');
  const neverInitialized = atEvent([event('declaration', 1, { name: 'lista', dimensions: [3] }, [1], 1)]);
  expect(neverInitialized.step.rows[1].cells.map(cell => cell.value)).toEqual(['Sem valor', 'Sem valor', 'Sem valor']);
});

test('observed short-circuit, branches and unknown operations remain readable', () => {
  const events = [
    event('short_circuit', 1, { operator: 'e', left: logical(false), result: logical(false) }),
    event('decision_condition', 1, { result: false, branch: 'se' }),
    event('decision_branch', 3, { branch: 'senao se', elseIfIndex: 2 }),
    event('choice', 4, { selector: text('desconhecida'), branch: 'nenhum' }),
    event('future_operation', 5, { name: 'n', previousValue: number(1), result: number(2) }),
  ];
  expect(atEvent(events, 0).step.rows[0].cells.map(cell => cell.value))
    .toEqual(['falso', 'e', 'Lado direito não avaliado', '→', 'falso']);
  expect(atEvent(events, 1).step.rows[1].cells[0]).toEqual({ value: 'Falsa', tone: 'reject' });
  expect(atEvent(events, 2).step.rows[0].cells[0].value).toBe('senao se 2');
  expect(atEvent(events, 3).step.rows[1].cells[0]).toEqual({ value: 'Nenhum', tone: 'reject' });
  expect(atEvent(events).step.rows[0].cells.map(cell => cell.value)).toEqual(['1', '→', '2']);
  expect(atEvent([event('future_operation', 2, null)]).step.rows[0].label).toBe('Operação registrada');
});

test('long output is a bounded exact prefix and traces are isolated', () => {
  const firstLine = 'x'.repeat(8191);
  const longText = firstLine + '🙂\n';
  const long = [event('output', 1, { value: text(longText), text: longText })];
  const short = [event('output', 1, { value: text('outro'), text: 'outro\n' })];
  expect(atEvent(long).output).toBe(firstLine);
  expect(atEvent(long).outputClipped).toBe(true);
  expect(atEvent(short).output).toBe('outro\n');
  expect(atEvent(short).outputClipped).toBe(false);
  expect(atEvent(long).step.rows[0].cells[0].value).toBe('“' + longText + '”');
});
