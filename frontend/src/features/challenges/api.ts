export type ChallengeSummary = { id: string; title: string; status: 'active' | 'archived'; testCaseCount: number; createdAt: string; updatedAt: string };
export type TestCase = { inputs: string[]; expectedOutput: string };
export type Challenge = Omit<ChallengeSummary, 'testCaseCount'> & { description: string; initialSource: string; testCases: TestCase[] };
export type ChallengePage = { items: ChallengeSummary[]; limit: number; offset: number };
export class ChallengeError extends Error {}
function object(value: unknown): value is Record<string, unknown> { return !!value && typeof value === 'object' && !Array.isArray(value); }
function identity(value: unknown) {
  return object(value) && typeof value.id === 'string' && typeof value.title === 'string' &&
    (value.status === 'active' || value.status === 'archived') && typeof value.createdAt === 'string' && typeof value.updatedAt === 'string';
}
export function isChallenge(value: unknown): value is Challenge {
  return identity(value) && object(value) && typeof value.description === 'string' && typeof value.initialSource === 'string' &&
    Array.isArray(value.testCases) && value.testCases.every(item => object(item) && Array.isArray(item.inputs) && item.inputs.every(input => typeof input === 'string') && typeof item.expectedOutput === 'string');
}
async function request(path: string, signal: AbortSignal): Promise<unknown> {
  let response: Response;
  try { response = await fetch('/api/challenges' + path, { signal }); }
  catch (error) { if (signal.aborted) throw error; throw new ChallengeError('Não foi possível conectar à API. Confira a conexão e tente novamente.'); }
  if (!response.ok) throw new ChallengeError(response.status === 404 ? 'Este desafio não existe mais. Volte à lista para escolher outro.' : 'Não foi possível carregar os desafios. Tente novamente.');
  return response.json().catch(() => { throw new ChallengeError('A API retornou uma resposta inválida. Tente novamente.'); });
}
export const challengesAPI = {
  async list(offset: number, signal: AbortSignal): Promise<ChallengePage> {
    const value = await request(`?status=active&limit=20&offset=${offset}`, signal);
    if (!object(value) || value.limit !== 20 || value.offset !== offset || !Array.isArray(value.items) || !value.items.every(item => identity(item) && object(item) && Number.isInteger(item.testCaseCount) && (item.testCaseCount as number) >= 0)) throw new ChallengeError('A API retornou uma lista inválida. Tente novamente.');
    return value as ChallengePage;
  },
  async get(id: string, signal: AbortSignal): Promise<Challenge> {
    const value = await request('/' + encodeURIComponent(id), signal);
    if (!isChallenge(value)) throw new ChallengeError('A API retornou um desafio inválido. Tente novamente.');
    return value;
  },
};
