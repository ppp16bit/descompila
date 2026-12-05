import { eventRecord, formatEventValue, parseEventValue, type ExecutionEvent } from '../../../events';
import { valueRow, type WalkthroughRow } from '../../challenges/walkthrough/model';
import { eventTitle } from '../event-title';
import { indexLabel, indicesIn } from './state';

type EventData = Record<string, unknown>;

function display(value: unknown): string | undefined {
  const parsed = parseEventValue(value);
  return parsed ? formatEventValue(parsed) : undefined;
}

function changeRow(label: string, before: string, after: string): WalkthroughRow {
  return { label, kind: 'sequence', cells: [
    { index: 'Antes', value: before }, { value: '→' }, { index: 'Depois', value: after, tone: 'active' },
  ] };
}

function operationRow(data: EventData): WalkthroughRow | undefined {
  const operands = Array.isArray(data.operands) ? data.operands.map(display) : [];
  const result = display(data.result);
  if (typeof data.operator !== 'string' || !result ||
    (operands.length !== 1 && operands.length !== 2) || operands.some(part => part === undefined)) return;
  const sequence = operands.length === 1 ? [data.operator, operands[0]!] : [operands[0]!, data.operator, operands[1]!];
  const comparison = ['<', '<=', '>', '>=', '==', '!='].includes(data.operator);
  const logical = ['e', 'ou', 'nao'].includes(data.operator);
  return {
    label: comparison ? 'Comparação' : logical ? 'Operação lógica' : 'Operação',
    kind: 'sequence',
    cells: [...sequence.map(value => ({ value })), { value: '→' }, { value: result, tone: 'active' }],
  };
}

export function visualRows(event: ExecutionEvent): WalkthroughRow[] {
  const data = eventRecord(event.data) ?? {};
  const name = typeof data.name === 'string' ? data.name : undefined;
  const indices = indicesIn(data.indices);
  const target = name ? name + (indices ? indexLabel(indices) : '') : undefined;
  const value = display(data.value);
  const loopLine = typeof data.loopLine === 'number' && data.loopLine > 0 ? ` · linha ${data.loopLine}` : '';
  switch (event.category) {
    case 'binary_operation':
    case 'unary_operation': {
      const row = operationRow(data);
      if (row) return [row];
      break;
    }
    case 'short_circuit': {
      const left = display(data.left);
      const result = display(data.result);
      if (typeof data.operator === 'string' && left && result) return [{
        label: 'Avaliação lógica', kind: 'sequence',
        cells: [{ value: left }, { value: data.operator }, { value: 'Lado direito não avaliado' },
          { value: '→' }, { value: result, tone: 'active' }],
      }];
      break;
    }
    case 'declaration': {
      const dimensions = indicesIn(data.dimensions);
      if (name && dimensions) return [valueRow(`Coleção ${name}`, dimensions.join(' × '), 'active')];
      if (name && (value || data.initialized === false)) return [valueRow(name, value ?? 'Sem valor', 'active')];
      break;
    }
    case 'assignment':
    case 'element_write':
      if (target && value) return [changeRow(target, display(data.previousValue) ?? 'Sem valor', value)];
      break;
    case 'element_read':
      if (target && value) return [valueRow(target, value, 'active')];
      break;
    case 'read_requested':
      if (target) return [valueRow('Aguardando entrada', target, 'active')];
      break;
    case 'read_completed':
      if (target && value) return [{
        label: 'Entrada', kind: 'sequence',
        cells: [{ value }, { value: '→' }, { value: target, tone: 'active' }],
      }];
      break;
    case 'decision_condition':
    case 'loop_condition':
      if (typeof data.result === 'boolean') return [{
        label: event.category === 'loop_condition' && typeof data.loop === 'string'
          ? `Condição de ${data.loop}${loopLine}` : 'Condição',
        kind: 'decision', cells: [{ value: data.result ? 'Verdadeira' : 'Falsa', tone: data.result ? 'done' : 'reject' }],
      }];
      break;
    case 'decision_branch':
      if (typeof data.branch === 'string') {
        const noBranch = data.branch === 'nenhum';
        const branch = data.branch === 'senao se' && typeof data.elseIfIndex === 'number'
          ? `senao se ${data.elseIfIndex}` : data.branch;
        return [{ label: 'Bloco escolhido', kind: 'decision', cells: [
          { value: noBranch ? 'Nenhum' : branch, tone: noBranch ? 'reject' : 'done' },
        ] }];
      }
      break;
    case 'choice': {
      const selector = display(data.selector);
      if (selector && typeof data.branch === 'string') return [
        valueRow('Valor da escolha', selector),
        { label: 'Bloco escolhido', kind: 'decision',
          cells: [{ value: data.branch === 'nenhum' ? 'Nenhum' : data.branch,
            tone: data.branch === 'nenhum' ? 'reject' : 'done' }] },
      ];
      break;
    }
    case 'for_range': {
      const start = display(data.start), end = display(data.end), step = display(data.step);
      if (typeof data.iterator === 'string' && start && end && step) return [{
        label: `Intervalo de ${data.iterator}${loopLine}`, kind: 'sequence',
        cells: [{ index: 'Início', value: start }, { index: 'Fim', value: end }, { index: 'Passo', value: step }],
      }];
      break;
    }
    case 'loop_iteration':
    case 'loop_break': {
      if (!Number.isInteger(data.iteration) || typeof data.loop !== 'string') break;
      const iterator = eventRecord(data.iterator);
      const current = display(iterator?.value);
      return [
        valueRow(`Repetição de ${data.loop}${loopLine}`, String(data.iteration), 'active'),
        ...(typeof iterator?.name === 'string' && current ? [valueRow(iterator.name, current, 'active')] : []),
      ];
    }
    case 'loop_exit':
      if (Number.isInteger(data.iterations) && typeof data.loop === 'string') return [
        valueRow(`Repetições de ${data.loop}${loopLine}`, String(data.iterations), 'done'),
      ];
      break;
    case 'function_call': {
      if (!name) break;
      const args = Array.isArray(data.arguments) ? data.arguments.slice(0, 12) : [];
      return [valueRow('Função chamada', name, 'active'), ...args.flatMap(argument => {
        const parameter = eventRecord(argument);
        const received = display(parameter?.value);
        return typeof parameter?.name === 'string' && received ? [valueRow(parameter.name, received)] : [];
      })];
    }
    case 'function_return':
      if (name) return [valueRow(`Retorno de ${name}`, display(data.result) ?? 'Tarefa concluída', 'done')];
      break;
    case 'output':
      if (value) return [valueRow('Valor exibido', value, 'done')];
      break;
    case 'runtime_error':
      return [valueRow('Erro', typeof data.message === 'string' ? data.message : 'Execução interrompida', 'reject')];
    case 'execution_started':
    case 'execution_finished':
    case 'cancelled':
      return [valueRow('Estado', eventTitle(event.category))];
  }
  const label = target ?? eventTitle(event.category);
  const current = value ?? display(data.result);
  const previous = display(data.previousValue);
  if (previous && current) return [changeRow(label, previous, current)];
  if (current) return [valueRow(label, current)];
  return [valueRow('Operação registrada', label)];
}
