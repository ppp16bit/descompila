import type { LocalProfileValue } from './LocalProfile';

export type ProfileDetails = LocalProfileValue & { description: string; photo: string | null };
export const emptyProfile: ProfileDetails = { name: '', role: 'aluno', description: '', photo: null };

export function photoIssue(file: Pick<File, 'type' | 'size'>): string | null {
  if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type)) return 'Escolha uma imagem PNG, JPG ou WebP.';
  if (file.size > 2 * 1024 * 1024) return 'Escolha uma imagem de até 2 MB.';
  return null;
}
