import { expect, test } from 'bun:test';
import { insertNewlineAndIndent } from '@codemirror/commands';
import { EditorState } from '@codemirror/state';
import { caminhoIndentation, caminhoLanguage } from '../src/features/editor/language';

function pressEnter(source: string, position = source.length) {
  let state = EditorState.create({
    doc: source, selection: { anchor: position }, extensions: [caminhoLanguage, caminhoIndentation],
  });
  expect(insertNewlineAndIndent({ state, dispatch: transaction => { state = transaction.state; } })).toBe(true);
  return state;
}

test.each([
  ['se verdadeiro:', 4],
  ['senao se valor > 0:', 4],
  ['senao:', 4],
  ['para passo em 1..3:', 4],
  ['enquanto verdadeiro:', 4],
  ['repita:', 4],
  ['escolha opcao:', 4],
  ['    caso 1:', 8],
  ['    outro:', 8],
  ['funcao dobro(numero: n) como numero:', 4],
  ['    se valor == "a#b": # abre o bloco', 8],
  ['\tse verdadeiro:', 12],
  ['\tescreva "tabulação existente"', 8],
  ['    escreva "Corpo do bloco"', 4],
  ['var total: numero', 0],
  ['var total:', 0],
  ['# se verdadeiro:', 0],
  ['se verdadeiro # só um comentário:', 0],
  ['se texto == "aberto:', 0],
  ['seção:', 0],
  ['enquanto verdadeiro', 0],
] as const)('Enter após %s indenta a próxima linha em %i colunas', (source, spaces) => {
  const next = pressEnter(source);
  expect(next.doc.toString()).toBe(source + '\n' + ' '.repeat(spaces));
  expect(next.selection.main.head).toBe(next.doc.length);
});

test('Enter antes do fim do cabeçalho mantém o nível atual', () => {
  const source = '    se pontos > 0:';
  const next = pressEnter(source, source.indexOf(':'));
  expect(next.doc.toString()).toBe('    se pontos > 0\n    :');
});
