import { expect, test } from 'bun:test';
import { accessErrors, type AccessValues } from '../src/features/access/model';

const values = (patch: Partial<AccessValues> = {}): AccessValues => ({ name: 'Ana', password: ' senha de exemplo ', role: 'aluno', ...patch });

test('formulário de acesso exige nome e senha sem criar política fictícia de autenticação', () => {
  expect(accessErrors('login', values({ name: '', password: '' }))).toEqual({ name: 'Informe seu nome.', password: 'Informe sua senha.' });
  expect(accessErrors('register', values({ name: ' \n\t ' }))).toEqual({ name: 'Informe seu nome.' });
  expect(accessErrors('login', values({ password: 'a' }))).toEqual({});
});
test('nome conta caracteres Unicode após trim e não modifica os dados do formulário', () => {
  const data = values({ name: `  ${'😀'.repeat(100)}\n` });
  expect(accessErrors('register', data)).toEqual({});
  expect(data.name).toBe(`  ${'😀'.repeat(100)}\n`);
  expect(accessErrors('login', values({ name: '😀'.repeat(101) }))).toEqual({ name: 'Use até 100 caracteres no nome.' });
});
test('senha preserva espaços e Unicode; erros não incluem os valores fornecidos', () => {
  const data = values({ name: '', password: ' á 😀\n ' });
  const before = { ...data };
  expect(accessErrors('register', data)).toEqual({ name: 'Informe seu nome.' });
  expect(data).toEqual(before);
  expect(accessErrors('login', values({ password: '   ' }))).toEqual({});
});
test('cadastro aceita somente as duas identificações visuais previstas', () => {
  for (const role of ['aluno', 'professor'] as const) expect(accessErrors('register', values({ role }))).toEqual({});
  expect(accessErrors('register', values({ role: 'admin' as AccessValues['role'] }))).toEqual({ role: 'Selecione Aluno ou Professor.' });
});
