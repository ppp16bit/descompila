/** Visual fixtures only. Nothing in this module interprets or submits source code. */
export type Mode = 'challenge' | 'free' | 'room';
export type Scenario = 'success' | 'wrong_output' | 'error';
export type Phase = 'idle' | 'running' | 'waiting' | 'sent' | 'finished' | 'error' | 'cancelled';
export type TestCase = { id: number; inputs: string[]; expected: string };
export type CaseResult = TestCase & { status: 'passed' | 'wrong_output' | 'execution_error'; output: string };
export type Diagnostic = { stage: string; message: string; line: number; column: number };
export type Snapshot = { source: string; inputs: string[] };
export type Simulation = {
  id: number; phase: Phase; mode: Mode; scenario: Scenario; cases: CaseResult[];
  output: string; answers: string[]; prompts: string[]; diagnostics: Diagnostic[];
  snapshot: Snapshot | null;
};
export const initialSource = '';
export const initialCases: TestCase[] = [
  { id: 1, inputs: ['5'], expected: '15\n' },
  { id: 2, inputs: ['8'], expected: '24\n' },
  { id: 3, inputs: ['5'], expected: '15\n' },
];
export function idleSimulation(id = 0): Simulation {
  return { id, phase: 'idle', mode: 'challenge', scenario: 'success', cases: [], output: '', answers: [], prompts: [], diagnostics: [], snapshot: null };
}
export type Action =
  | { type: 'start'; mode: Mode; scenario: Scenario; source: string; inputs: string[]; multipleReads: boolean }
  | { type: 'advance'; id: number; tests: TestCase[] }
  | { type: 'answer'; value: string }
  | { type: 'cancel' }
  | { type: 'reset' };
export function simulationReducer(state: Simulation, action: Action): Simulation {
  switch (action.type) {
    case 'start': return {
      ...idleSimulation(state.id + 1), phase: 'running', mode: action.mode, scenario: action.scenario,
      prompts: action.multipleReads ? ['Digite seu nome:', 'Digite sua idade:'] : ['Digite sua idade:'],
      snapshot: { source: action.source, inputs: [...action.inputs] },
    };
    case 'advance': {
      if (action.id !== state.id || !['running', 'sent'].includes(state.phase)) return state;
      if (state.mode === 'room' && state.scenario !== 'error') return { ...state, phase: 'waiting' };
      if (state.scenario === 'error') return {
        ...state, phase: 'error', diagnostics: [{ stage: 'Execução', message: 'O valor informado não pôde ser convertido para número.', line: 3, column: 6 }],
        cases: action.tests.map(item => ({ ...item, inputs: [...item.inputs], status: 'execution_error', output: '' })),
      };
      return { ...state, phase: 'finished', output: action.tests[0]?.expected ?? '', cases: action.tests.map((item, index) => {
        const failed = state.scenario === 'wrong_output' && index === Math.min(2, action.tests.length - 1);
        return { ...item, inputs: [...item.inputs], status: failed ? 'wrong_output' : 'passed', output: failed ? '12\n' : item.expected };
      }) };
    }
    case 'answer': {
      if (state.phase !== 'waiting') return state;
      const answers = [...state.answers, action.value];
      const finished = answers.length === state.prompts.length;
      return { ...state, answers, phase: finished ? 'finished' : 'sent', output: finished ?
        state.prompts.length === 1 ? `Você tem ${answers[0]} anos.\n` : `Olá, ${answers[0]}. Você tem ${answers[1]} anos.\n` : '' };
    }
    case 'cancel': return ['running', 'waiting', 'sent'].includes(state.phase) ? { ...state, phase: 'cancelled' } : state;
    case 'reset': return idleSimulation(state.id + 1);
  }
}
export const phaseLabel: Record<Phase, string> = {
  idle: 'Pronto para começar', running: 'Executando', waiting: 'Aguardando entrada', sent: 'Entrada enviada',
  finished: 'Execução concluída', error: 'Execução interrompida', cancelled: 'Execução cancelada',
};
export const busy = (phase: Phase) => ['running', 'waiting', 'sent'].includes(phase);
