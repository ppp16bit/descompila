const titles: Record<string, string> = {
  execution_started: 'Início da execução',
  execution_finished: 'Fim da execução',
  declaration: 'Declaração de variável',
  assignment: 'Atribuição',
  read_requested: 'Leitura solicitada',
  read_completed: 'Entrada recebida',
  decision_condition: 'Avaliação da condição',
  decision_branch: 'Decisão',
  for_range: 'Intervalo da repetição',
  loop_condition: 'Condição da repetição',
  loop_iteration: 'Repetição',
  loop_break: 'Interrupção da repetição',
  loop_exit: 'Fim da repetição',
  unary_operation: 'Operação',
  binary_operation: 'Operação',
  short_circuit: 'Avaliação lógica',
  element_read: 'Consulta de posição',
  element_write: 'Alteração de posição',
  choice: 'Escolha de caso',
  function_call: 'Chamada de função',
  function_return: 'Retorno da função',
  output: 'Saída',
  runtime_error: 'Erro de execução',
  cancelled: 'Cancelamento',
};

export function eventTitle(category: string): string {
  return Object.hasOwn(titles, category) ? titles[category] : 'Evento de execução';
}
