import { eventRecord, formatEventValue, parseEventValue, type ExecutionEvent } from '../../../events';
import { valueRow, type WalkthroughCell, type WalkthroughRow } from '../../challenges/walkthrough/model';

type EventValue = NonNullable<ReturnType<typeof parseEventValue>>;

type Binding = {
  name: string;
  key: string;
  value?: EventValue;
  collection?: { dimensions: number[]; cells: Map<string, EventValue> };
};

const maxOutputCharacters = 8192;
const maxVisibleVariables = 12;
const maxVisibleCollections = 3;
const maxVisibleCells = 8;

export function indicesIn(value: unknown): number[] | undefined {
  return Array.isArray(value) && value.length > 0 && value.length <= 2 &&
    value.every(index => Number.isSafeInteger(index) && index >= 0) ? value : undefined;
}

export function indexLabel(indices: number[]) {
  return indices.map(index => `[${index}]`).join('');
}

function collectionRows(binding: Binding, focus: number[] | undefined, label: string): WalkthroughRow[] {
  const { dimensions, cells } = binding.collection!;
  const width = dimensions.at(-1)!;
  if (width === 0 || dimensions[0] === 0) return [valueRow(label, 'Sem posições')];
  const matrix = dimensions.length === 2;
  const selected = focus?.length === dimensions.length && focus.every((index, axis) => index < dimensions[axis])
    ? focus : undefined;
  const row = matrix ? selected?.[0] ?? 0 : undefined;
  const total = Math.min(width, maxVisibleCells);
  const current = selected?.at(-1);
  const first = current === undefined ? 0 : Math.min(Math.max(0, current - Math.floor(total / 2)), width - total);
  const visibleCells = Array.from({ length: total }, (_, offset): WalkthroughCell => {
    const column = first + offset;
    const index = row === undefined ? [column] : [row, column];
    const value = cells.get(index.join(','));
    return { value: value ? formatEventValue(value) : 'Sem valor', index: indexLabel(index),
      tone: column === current ? 'active' : undefined };
  });
  const portion = total < width || matrix && dimensions[0] > 1 ? ' · trecho' : '';
  return [{ label: `${label} · ${dimensions.join(' × ')}${portion}`, cells: visibleCells, kind: 'sequence' }];
}

export function reconstructExecution(events: readonly ExecutionEvent[], start: number, end: number) {
  // Each binding and initialized position is stored once. Frames never hold
  // copies of each other, so revisiting a frame or moving backwards is cheap
  // for the bounded prefix supplied by the API.
  const scopes = new Map<number, Map<string, Binding>>();
  let focused: Binding | undefined;
  let focusedIndices: number[] | undefined;
  let output = '';
  let outputClipped = false;

  function variablesFor(scope: number) {
    let variables = scopes.get(scope);
    if (!variables) scopes.set(scope, variables = new Map());
    return variables;
  }

  for (let index = 0; index <= end; index++) {
    const event = events[index];
    const data = eventRecord(event.data);
    if (!data) continue;
    if (event.category === 'output' && typeof data.text === 'string') {
      const available = maxOutputCharacters - output.length;
      outputClipped ||= data.text.length > available;
      if (available > 0) output += data.text.slice(0, available);
    }
    if (event.category === 'function_call' && typeof data.scope === 'number' &&
      Number.isSafeInteger(data.scope) && data.scope > 0 && Array.isArray(data.arguments)) {
      for (const argument of data.arguments) {
        const parameter = eventRecord(argument);
        const assigned = parseEventValue(parameter?.value);
        if (typeof parameter?.name !== 'string' || !assigned) continue;
        const name = parameter.name;
        const key = typeof parameter.canonicalName === 'string' ? parameter.canonicalName : name;
        variablesFor(data.scope).set(key, { name, key, value: assigned });
      }
    }
    // Old runs without binding metadata still have per-event diagrams. Keep
    // their unscoped values out of the reconstructed table.
    if (!event.bindingScope) continue;
    const valueData = event.category === 'loop_iteration' ? eventRecord(data.iterator) : data;
    if (typeof valueData?.name !== 'string') continue;

    const name = valueData.name;
    const key = event.canonicalName || name;
    const indices = indicesIn(valueData.indices);
    const variables = variablesFor(event.bindingScope);
    let binding = variables.get(key);
    switch (event.category) {
      case 'declaration': {
        const dimensions = indicesIn(data.dimensions);
        const initial = parseEventValue(data.value);
        binding = { name, key, value: initial ?? undefined,
          collection: dimensions ? { dimensions, cells: new Map() } : undefined };
        variables.set(key, binding);
        break;
      }
      case 'read_requested':
        break;
      case 'assignment':
      case 'read_completed':
      case 'loop_iteration': {
        // Indexed reads already emitted a write with the received value. Keep
        // the cell in view while showing the input event that followed it.
        if (indices && binding?.collection) break;
        const assigned = parseEventValue(valueData.value);
        if (!assigned || indices || binding?.collection) continue;
        if (!binding) variables.set(key, binding = { name, key });
        binding.value = assigned;
        break;
      }
      case 'element_read':
      case 'element_write': {
        const value = parseEventValue(data.value);
        const collection = binding?.collection;
        if (!collection || !value || indices?.length !== collection.dimensions.length ||
          !indices.every((coordinate, index) => coordinate < collection.dimensions[index])) continue;
        collection.cells.set(indices.join(','), value);
        break;
      }
      default: continue;
    }
    if (index >= start && binding) {
      focused = binding;
      focusedIndices = indices;
    }
  }

  const activePath = events[end]?.scopePath ?? [];
  const visible = activePath.flatMap(scope => Array.from(scopes.get(scope)?.values() ?? [], binding => ({ scope, binding })));
  // Keep the current value or collection in view even in a crowded scope.
  const focusIndex = visible.findIndex(item => item.binding === focused);
  if (focusIndex > 0) visible.unshift(...visible.splice(focusIndex, 1));
  const counts = new Map<string, number>();
  for (const { binding } of visible) counts.set(binding.key, (counts.get(binding.key) ?? 0) + 1);
  const label = (binding: Binding, scope: number) => (counts.get(binding.key) ?? 0) > 1
    ? `${binding.name} · escopo ${activePath.indexOf(scope) + 1}` : binding.name;
  const scalars = visible.filter(item => !item.binding.collection);
  const collections = visible.filter(item => item.binding.collection);
  const rows: WalkthroughRow[] = [];
  if (scalars.length > 0) rows.push({
    label: 'Variáveis neste passo', kind: 'sequence',
    cells: scalars.slice(0, maxVisibleVariables).map(({ binding, scope }) => ({
      index: label(binding, scope), value: binding.value ? formatEventValue(binding.value) : 'Sem valor',
      tone: binding === focused ? 'active' : undefined,
    })),
  });
  for (const { scope, binding } of collections.slice(0, maxVisibleCollections)) {
    rows.push(...collectionRows(binding, binding === focused ? focusedIndices : undefined, label(binding, scope)));
  }
  if (scalars.length > maxVisibleVariables || collections.length > maxVisibleCollections) {
    rows.push(valueRow('Exibição parcial', 'Há mais variáveis neste passo'));
  }
  if (outputClipped) {
    const finalCodeUnit = output.charCodeAt(output.length - 1);
    if (finalCodeUnit >= 0xD800 && finalCodeUnit <= 0xDBFF) output = output.slice(0, -1);
  }
  return { rows, output, outputClipped };
}
