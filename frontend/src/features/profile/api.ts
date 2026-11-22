import { ResourceError } from '../../lib/api/accountResources';

const profilePath = '/api/me/profile';
type ProfileText = { name: string; description: string };

function validPhotoVersion(version: unknown): version is string {
  return typeof version === 'string' && /^[0-9a-f]{24}$/.test(version);
}

function profilePhotoUrl(version: string) {
  return version ? `${profilePath}/photo?v=${encodeURIComponent(version)}` : null;
}

async function profileRequest(accountId: string, path: string, signal: AbortSignal, init?: RequestInit) {
  const headers = new Headers(init?.headers);
  headers.set('X-Profile-Account', accountId);
  const response = await fetch(profilePath + path, { ...init, headers, signal, credentials: 'same-origin', cache: 'no-store' });
  const value = await response.json().catch(() => null);
  signal.throwIfAborted();
  if (!response.ok) {
    throw new ResourceError(response.status, value?.code,
      typeof value?.message === 'string' ? value.message : 'Não foi possível acessar o perfil. Tente novamente.');
  }
  if (value?.userId !== accountId) throw new Error('A conta da sessão mudou. Abra o perfil novamente.');
  return value;
}

function readProfile(value: Record<string, unknown>) {
  if (typeof value.name !== 'string' || !value.name || typeof value.description !== 'string' ||
    (value.photoVersion !== '' && !validPhotoVersion(value.photoVersion))) throw new Error('O servidor retornou um perfil inválido.');
  return { name: value.name, description: value.description, photo: profilePhotoUrl(value.photoVersion) };
}

export async function loadAccountProfile(accountId: string, signal: AbortSignal) {
  return readProfile(await profileRequest(accountId, '', signal));
}

export async function updateAccountProfile(accountId: string, { name, description }: ProfileText, signal: AbortSignal) {
  return readProfile(await profileRequest(accountId, '', signal, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name, description }),
  }));
}

export async function uploadProfilePhoto(accountId: string, file: File, signal: AbortSignal) {
  const value = await profileRequest(accountId, '/photo', signal, {
    method: 'PUT', headers: { 'Content-Type': file.type }, body: file,
  });
  if (!validPhotoVersion(value.photoVersion)) throw new Error('O servidor retornou uma foto inválida.');
  return profilePhotoUrl(value.photoVersion);
}
