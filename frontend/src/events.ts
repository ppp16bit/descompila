export type ExecutionEvent = {
  category: string;
  position: { line: number; column: number };
  data?: unknown;
};

type Value = { type: 'numero' | 'texto' | 'logico'; value: number | string | boolean };

function object(value: unknown): Record<string, unknown> | null {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
    ? value as Record<string, unknown> : null;
}

function value(value: unknown): Value | null {
  const data = object(value);
  if (!data) return null;
  if (data.type === 'numero' && typeof data.value === 'number' && Number.isFinite(data.value)) return data as Value;
  if (data.type === 'texto' && typeof data.value === 'string') return data as Value;
  if (data.type === 'logico' && typeof data.value === 'boolean') return data as Value;
  return null;
}

function show(value: Value): string {
  if (value.type === 'texto') return value.value === '' ? 'texto vazio' : `“${value.value}”`;
  if (value.type === 'logico') return value.value ? 'verdadeiro' : 'falso';
  return String(value.value);
}

function ordinal(number: unknown): string | null {
  return typeof number === 'number' && Number.isInteger(number) && number > 0 ? `${number}ª` : null;
}

function loopName(value: unknown): string | null {
  return value === 'para' || value === 'enquanto' || value === 'repita' ? value : null;
}

function branchName(value: unknown, index: unknown): string | null {
  if (value === 'se' || value === 'senao') return `“${value}”`;
  if (value === 'senao se') return ordinal(index) ? `${ordinal(index)} alternativa “senao se”` : '“senao se”';
  return null;
}

const comparisonOperators = new Set(['>', '<', '>=', '<=', '==', '!=']);
const fallback = 'Evento de execução registrado.';

export function isExecutionEvent(event: unknown): event is ExecutionEvent {
  const item = object(event);
  const position = item && object(item.position);
  return Boolean(item && typeof item.category === 'string' && position &&
    typeof position.line === 'number' && typeof position.column === 'number');
}

type StepFact = { label: string; value: string };

export function executionStepFacts(event: ExecutionEvent): StepFact[] {
  const data = object(event.data);
  if (!data) return [];
  switch (event.category) {
    case 'declaration':
    case 'read_requested': {
      const type = data.type;
      return type === 'numero' || type === 'texto' || type === 'logico'
        ? [{ label: 'Tipo de valor', value: type }] : [];
    }
    case 'assignment': {
      const before = value(data.previousValue);
      const after = value(data.value);
      return before && after ? [
        { label: 'Valor anterior', value: show(before) },
        { label: 'Novo valor', value: show(after) },
      ] : [];
    }
    case 'decision_condition':
      return typeof data.result === 'boolean' && branchName(data.branch, data.elseIfIndex)
        ? [{ label: 'Efeito', value: data.result ? 'Entra neste bloco' : 'Pula este bloco' }] : [];
    case 'loop_condition':
      return typeof data.result === 'boolean' && loopName(data.loop)
        ? [{ label: 'Efeito', value: data.result ? 'Executa a próxima repetição' : 'Sai do laço' }] : [];
    case 'loop_exit':
      return typeof data.iterations === 'number' && Number.isInteger(data.iterations) && data.iterations >= 0
        ? [{ label: 'Repetições realizadas', value: String(data.iterations) }] : [];
    default:
      return [];
  }
}

export function describeEvent(event: ExecutionEvent): string {
  const data = object(event.data);
  switch (event.category) {
    case 'execution_started': return 'O programa começou.';
    case 'execution_finished': return 'O programa terminou.';
    case 'declaration': {
      if (typeof data?.name !== 'string') break;
      if (Array.isArray(data.dimensions) && data.dimensions.length) {
        return `A coleção ${data.name} foi criada com dimensões ${data.dimensions.join(' × ')} e elementos do tipo ${data.type}.`;
      }
      const initial = value(data.value);
      if (initial) return `A variável ${data.name} foi criada com o valor ${show(initial)}.`;
      if (data.initialized === false) return `A variável ${data.name} foi criada, ainda sem valor.`;
      break;
    }
    case 'assignment': {
      const next = value(data?.value);
      if (typeof data?.name === 'string' && next) return `A variável ${data.name} agora vale ${show(next)}.`;
      break;
    }
    case 'read_requested': {
      if (typeof data?.name === 'string') return `O programa pediu um valor para ${data.name}.`;
      break;
    }
    case 'read_completed': {
      const received = value(data?.value);
      if (typeof data?.name === 'string' && received) return `${data.name} recebeu ${show(received)}.`;
      break;
    }
    case 'decision_condition': {
      const branch = branchName(data?.branch, data?.elseIfIndex);
      if (branch && typeof data?.result === 'boolean') return `A condição do ramo ${branch} foi ${data.result ? 'verdadeira' : 'falsa'}.`;
      break;
    }
    case 'decision_branch': {
      if (data?.branch === 'nenhum') return 'Nenhum bloco da decisão foi escolhido.';
      const branch = branchName(data?.branch, data?.elseIfIndex);
      if (branch) return `O programa entrou no ramo ${branch}.`;
      break;
    }
    case 'for_range': {
      const start = value(data?.start);
      const end = value(data?.end);
      const step = value(data?.step);
      if (typeof data?.iterator === 'string' && start && end && step &&
          (data?.direction === 'crescente' || data?.direction === 'decrescente')) {
        const direction = data.direction === 'crescente' ? 'aumentando' : 'diminuindo';
        const stepSize = step.type === 'numero' && typeof step.value === 'number'
          ? String(Math.abs(step.value)) : show(step);
        return `O laço “para” percorre ${data.iterator} de ${show(start)} até ${show(end)}, ${direction} ${stepSize} a cada repetição.`;
      }
      break;
    }
    case 'loop_condition': {
      const loop = loopName(data?.loop);
      if (loop && typeof data?.result === 'boolean') return `A condição de “${loop}” foi ${data.result ? 'verdadeira' : 'falsa'}.`;
      break;
    }
    case 'loop_iteration': {
      const count = ordinal(data?.iteration);
      const iterator = object(data?.iterator);
      const current = value(iterator?.value);
      if (count && typeof iterator?.name === 'string' && current) return `${count} repetição: ${iterator.name} vale ${show(current)}.`;
      const loop = loopName(data?.loop);
      if (count && loop) return `${count} repetição do laço “${loop}”.`;
      break;
    }
    case 'loop_break': {
      const loop = loopName(data?.loop);
      if (loop) {
        const line = typeof data?.loopLine === 'number' ? ` da linha ${data.loopLine}` : '';
        return `O comando “pare” interrompeu o laço “${loop}”${line}.`;
      }
      break;
    }
    case 'loop_exit': {
      const loop = loopName(data?.loop);
      if (!loop) break;
      if (data?.reason === 'intervalo_concluido') return `O laço “${loop}” terminou porque chegou ao fim do intervalo.`;
      if (data?.reason === 'condicao_falsa') return `O laço “${loop}” terminou porque a condição ficou falsa.`;
      if (data?.reason === 'pare') return `O laço “${loop}” terminou por causa de “pare”.`;
      break;
    }
    case 'unary_operation':
    case 'binary_operation': {
      const operands = Array.isArray(data?.operands) ? data.operands.map(value) : [];
      const result = value(data?.result);
      if (typeof data?.operator !== 'string' || !result || !operands.length || operands.some((item) => !item)) break;
      const expression = operands.map((item) => show(item!)).join(` ${data.operator} `);
      if (comparisonOperators.has(data.operator)) return `Comparação: ${expression} é ${show(result)}.`;
      return `Operação: ${operands.length === 1 ? `${data.operator} ${expression}` : expression} = ${show(result)}.`;
    }
    case 'short_circuit': {
      const left = value(data?.left);
      const result = value(data?.result);
      if (typeof data?.operator === 'string' && left && result) return `Como o lado esquerdo vale ${show(left)}, “${data.operator}” não precisou avaliar o outro lado; o resultado foi ${show(result)}.`;
      break;
    }
    case 'element_read':
    case 'element_write': {
      const element = value(data?.value);
      if (!element || typeof data?.name !== 'string' || !Array.isArray(data.indices)) break;
      const name = data.name + data.indices.map(index => `[${index}]`).join('');
      return event.category === 'element_read'
        ? `A consulta de ${name} encontrou ${show(element)}.` : `${name} recebeu ${show(element)}.`;
    }
    case 'choice': {
      const selector = value(data?.selector);
      if (!selector) break;
      if (data?.branch === 'caso') return `O caso ${show(selector)} foi escolhido.`;
      if (data?.branch === 'outro') return `O valor ${show(selector)} seguiu pelo bloco “outro”.`;
      if (data?.branch === 'nenhum') return `Nenhum caso correspondeu a ${show(selector)}. O programa seguiu adiante.`;
      break;
    }
    case 'function_call': {
      if (typeof data?.name !== 'string') break;
      const args = Array.isArray(data.arguments) ? data.arguments : [];
      const parameters = args.flatMap(arg => {
        const parameter = object(arg);
        const received = value(parameter?.value);
        return typeof parameter?.name === 'string' && received ? [`${parameter.name} = ${show(received)}`] : [];
      });
      return `Chamada de ${data.name}(${parameters.join(', ')}).`;
    }
    case 'function_return': {
      if (typeof data?.name !== 'string') break;
      const result = value(data.result);
      return result ? `${data.name} devolveu ${show(result)}.` : `A tarefa ${data.name} terminou.`;
    }
    case 'output': {
      const displayed = value(data?.value);
      if (displayed) return `Exibiu ${show(displayed)}.`;
      break;
    }
    case 'runtime_error': {
      if (typeof data?.message === 'string' && data.message) return `A execução parou: ${data.message}`;
      break;
    }
    case 'cancelled': return 'A execução foi cancelada.';
  }
  return fallback;
}
