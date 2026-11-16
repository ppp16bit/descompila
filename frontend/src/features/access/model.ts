export type AccessMode = 'login' | 'register';
export type AccessRole = 'aluno' | 'professor';
export type AccessValues = { name: string; password: string; role: AccessRole };
export type AccessErrors = Partial<Record<keyof AccessValues, string>>;

// Form checks for the visual preview, not an authentication or password policy.
export function accessErrors(mode: AccessMode, values: AccessValues): AccessErrors {
  const errors: AccessErrors = {};
  const name = values.name.trim();
  if (!name) errors.name = 'Informe seu nome.';
  else if (Array.from(name).length > 100) errors.name = 'Use até 100 caracteres no nome.';
  if (values.password.length === 0) errors.password = 'Informe sua senha.';
  if (mode === 'register' && values.role !== 'aluno' && values.role !== 'professor') errors.role = 'Selecione Aluno ou Professor.';
  return errors;
}
