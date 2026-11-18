import { expect, test } from 'bun:test';
import { accessErrors, accessName, type AccessValues } from '../src/features/access/model';

const values = (patch: Partial<AccessValues> = {}): AccessValues => ({ name: 'Ana', password: ' senha de exemplo ', role: 'aluno', ...patch });

test('formulário exige os campos de acesso e respeita o formato de senha do servidor', () => {
  expect(accessErrors('login', values({ name: '', password: '' }))).toEqual({ name: 'Informe seu nome.', password: 'Informe sua senha.' });
  expect(accessErrors('register', values({ name: ' \n\t ' }))).toEqual({ name: 'Informe seu nome.' });
  for (const mode of ['login', 'register'] as const) {
    expect(accessErrors(mode, values({ password: '😀'.repeat(14) })).password).toBe('Use uma senha com 15 a 128 caracteres.');
    expect(accessErrors(mode, values({ password: '😀'.repeat(15) }))).toEqual({});
    expect(accessErrors(mode, values({ password: 'a'.repeat(128) }))).toEqual({});
    expect(accessErrors(mode, values({ password: 'a'.repeat(129) })).password).toBeDefined();
  }
});
test('nome conta caracteres Unicode após trim e não modifica os dados do formulário', () => {
  const data = values({ name: `  ${'😀'.repeat(100)}\n` });
  expect(accessErrors('register', data)).toEqual({});
  expect(data.name).toBe(`  ${'😀'.repeat(100)}\n`);
  expect(accessName('  Ana a\u0301  ')).toBe('Ana á');
  expect(accessErrors('login', values({ name: '😀'.repeat(101) }))).toEqual({ name: 'Use até 100 caracteres no nome.' });
  expect(accessErrors('register', values({ name: 'Ana\tSilva' })).name).toBeDefined();
});
test('senha preserva espaços e Unicode; erros não incluem os valores fornecidos', () => {
  const data = values({ name: '', password: ' minha senha á 😀\n ' });
  const before = { ...data };
  expect(accessErrors('register', data)).toEqual({ name: 'Informe seu nome.' });
  expect(data).toEqual(before);
  expect(accessErrors('login', values({ password: ' '.repeat(15) }))).toEqual({});
});
test('cadastro aceita somente as duas identificações visuais previstas', () => {
  for (const role of ['aluno', 'professor'] as const) expect(accessErrors('register', values({ role }))).toEqual({});
  expect(accessErrors('register', values({ role: 'admin' as AccessValues['role'] }))).toEqual({ role: 'Selecione Aluno ou Professor.' });
});
