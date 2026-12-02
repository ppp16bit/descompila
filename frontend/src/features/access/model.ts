export type AccessMode = 'login' | 'register';
export type AccessRole = 'aluno' | 'professor';
export type AccessValues = { name: string; password: string; role: AccessRole };
export type AccessErrors = Partial<Record<keyof AccessValues, string>>;

const minPasswordCharacters = 8;
const maxPasswordCharacters = 128;
export const passwordLengthHint = `De ${minPasswordCharacters} a ${maxPasswordCharacters} caracteres.`;
export const passwordLengthError = `Use uma senha com ${minPasswordCharacters} a ${maxPasswordCharacters} caracteres.`;

export function accessName(value: string) {
  return value.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '').normalize('NFC');
}

export function accessErrors(mode: AccessMode, values: AccessValues): AccessErrors {
  const errors: AccessErrors = {};
  const name = accessName(values.name);
  if (!name) errors.name = 'Informe seu nome.';
  else if (Array.from(name).length > 100) errors.name = 'Use até 100 caracteres no nome.';
  else if (/[\p{Cc}\p{Cs}]/u.test(name)) errors.name = 'Use um nome sem caracteres de controle.';

  const length = Array.from(values.password).length;
  if (values.password.length === 0) errors.password = 'Informe sua senha.';
  else if (length < minPasswordCharacters || length > maxPasswordCharacters) errors.password = passwordLengthError;
  else if (/\p{Cs}/u.test(values.password)) errors.password = 'Confira os caracteres da senha.';

  if (mode === 'register' && values.role !== 'aluno' && values.role !== 'professor') errors.role = 'Selecione Aluno ou Professor.';
  return errors;
}
