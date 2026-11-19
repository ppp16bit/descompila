export type ResourcePage<T> = { items: T[]; limit: number; offset: number };
export const pageSize = 20;
export const pageQuery = (offset: number) => `limit=${pageSize}&offset=${offset}`;

export class ResourceError extends Error {
  constructor(readonly status: number, readonly code: string | undefined, message: string) { super(message); }
}

const messages: Record<string, string> = {
  invalid_session: 'Entre na sua conta para continuar.',
  room_closed: 'A sala está encerrada.',
};

export async function accountResource<T>(path: string, signal: AbortSignal, method = 'GET', body?: unknown): Promise<T> {
  const response = await fetch(path, {
    method, signal, credentials: 'same-origin', cache: 'no-store',
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });
  if (response.status === 204) return undefined as T;
  const value = await response.json().catch(() => null);
  signal.throwIfAborted();
  if (!response.ok) {
    const code = typeof value?.code === 'string' ? value.code : undefined;
    const message = code && Object.hasOwn(messages, code) ? messages[code]
      : response.status === 401 ? 'Entre na sua conta para continuar.'
      : response.status === 403 ? 'Sua conta não tem acesso a esta ação.'
      : response.status === 404 ? 'Este recurso está indisponível.'
      : 'A solicitação não foi concluída. Tente novamente.';
    throw new ResourceError(response.status, code, message);
  }
  if (!value || typeof value !== 'object') throw new Error('O servidor retornou uma resposta inválida.');
  return value as T;
}

export function resourceMessage(error: unknown) {
  return error instanceof Error && !(error instanceof TypeError)
    ? error.message : 'Não foi possível acessar o servidor. Tente novamente.';
}
