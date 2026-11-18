export type AccessMode = 'login' | 'register';
export type AccessRole = 'aluno' | 'professor';
export type AccessValues = { name: string; password: string; role: AccessRole };
export type AccessErrors = Partial<Record<keyof AccessValues, string>>;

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
  else if (length < 15 || length > 128) errors.password = 'Use uma senha com 15 a 128 caracteres.';
  else if (/\p{Cs}/u.test(values.password)) errors.password = 'Confira os caracteres da senha.';

  if (mode === 'register' && values.role !== 'aluno' && values.role !== 'professor') errors.role = 'Selecione Aluno ou Professor.';
  return errors;
}
