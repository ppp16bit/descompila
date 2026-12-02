import { passwordLengthError, type AccessRole, type AccessValues } from './model';

export type Account = { id: string; name: string; role: AccessRole; createdAt: string };
export type AccountSession = { user: Account; expiresAt: string };
type LoginValues = Pick<AccessValues, 'name' | 'password'>;

const unavailable = 'Não foi possível acessar o servidor. Tente novamente.';
const messages: Record<string, string> = {
  invalid_credentials: 'Nome ou senha inválidos.',
  invalid_name: 'Use um nome com 1 a 100 caracteres, sem caracteres de controle.',
  invalid_password: passwordLengthError,
  invalid_role: 'Selecione Aluno ou Professor.',
  name_unavailable: 'Esse nome de acesso já está em uso.',
  invalid_session: 'Sua sessão expirou. Entre novamente.',
  cross_origin_request: 'Abra o acesso pelo mesmo endereço da plataforma.',
  access_rate_limited: 'Aguarde um momento antes de tentar novamente.',
  access_busy: 'Aguarde um momento antes de tentar novamente.',
};

export class AccessError extends Error {
  constructor(readonly code: string, message = unavailable, readonly status?: number) { super(message); }
}

export function accessMessage(error: unknown) {
  return error instanceof AccessError ? error.message : unavailable;
}

function record(value: unknown): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) throw new AccessError('unavailable');
  return value as Record<string, unknown>;
}

function parseUser(value: unknown): Account {
  const { id, name, role, createdAt } = record(value);
  if (typeof id !== 'string' || !id || typeof name !== 'string' || !name ||
    (role !== 'aluno' && role !== 'professor') || typeof createdAt !== 'string') {
    throw new AccessError('unavailable');
  }
  return { id, name, role, createdAt };
}

async function request(path: string, method: 'GET' | 'POST', signal: AbortSignal, body?: LoginValues | AccessValues) {
  let response: Response;
  try {
    response = await fetch('/api/auth/' + path, {
      method, signal, credentials: 'same-origin', cache: 'no-store',
      ...(body && { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
    });
  } catch {
    signal.throwIfAborted();
    throw new AccessError('unavailable');
  }
  if (!response.ok) {
    const failure: unknown = await response.json().catch(() => null);
    signal.throwIfAborted();
    const code = failure && typeof failure === 'object' && 'code' in failure ? failure.code : null;
    if (typeof code === 'string' && Object.hasOwn(messages, code)) throw new AccessError(code, messages[code], response.status);
    throw new AccessError('unavailable');
  }
  return response;
}

async function json(response: Response): Promise<Record<string, unknown>> {
  return record(await response.json().catch(() => null));
}

async function parseSession(response: Response): Promise<AccountSession> {
  const { user, expiresAt } = await json(response);
  if (typeof expiresAt !== 'string' || !Number.isFinite(Date.parse(expiresAt))) throw new AccessError('unavailable');
  return { user: parseUser(user), expiresAt };
}

export async function registerAccount({ name, password, role }: AccessValues, signal: AbortSignal) {
  const response = await request('register', 'POST', signal, { name, password, role });
  return parseUser((await json(response)).user);
}

export async function loginAccount({ name, password }: LoginValues, signal: AbortSignal) {
  const response = await request('login', 'POST', signal, { name, password });
  return parseSession(response);
}

export async function getAccountSession(signal: AbortSignal): Promise<AccountSession | null> {
  try {
    return await parseSession(await request('session', 'GET', signal));
  } catch (error) {
    if (error instanceof AccessError && error.status === 401 && error.code === 'invalid_session') return null;
    throw error;
  }
}

export async function logoutAccount(signal: AbortSignal) {
  const response = await request('logout', 'POST', signal);
  if (response.status !== 204) throw new AccessError('unavailable');
}
