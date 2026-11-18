import { challengesAPI, type ChallengeSummary } from './api';

// Product order for this demonstration; it is not an API sort field.
export const challengeTitles = [
  'Olá, mundo', 'Somando dois números', 'Variáveis e tipos', 'Troca de valores',
  'Par ou ímpar', 'Maior de dois números', 'Pode participar?', 'Tabuada',
  'Nota e conceito', 'Soma até N', 'Número primo', 'Fatorial',
  'Sequência de Fibonacci', 'Média de notas', 'Contagem regressiva', 'Soma dos pares',
] as const;
const rank = new Map<string, number>(challengeTitles.map((title, index) => [title, index]));
export function orderChallenges(items: ChallengeSummary[]): ChallengeSummary[] {
  // Stable sorting also preserves the received order for unknown or duplicate titles.
  return [...items].sort((a, b) => (rank.get(a.title) ?? Number.MAX_SAFE_INTEGER) - (rank.get(b.title) ?? Number.MAX_SAFE_INTEGER));
}
export async function loadOrderedChallenges(signal: AbortSignal, list = challengesAPI.list) {
  const items: ChallengeSummary[] = [];
  for (let offset = 0; ; offset += 20) {
    signal.throwIfAborted();
    const page = await list(offset, signal);
    signal.throwIfAborted();
    items.push(...page.items);
    if (page.items.length < 20) return orderChallenges(items);
  }
}
