import { expect, test } from 'bun:test';
import { StringStream } from '@codemirror/language';
import { caminhoParser } from '../src/features/editor/language';

function tokens(source: string) {
  const state = caminhoParser.startState!(4);
  const output: [string, string | null][] = [];
  for (const line of source.split('\n')) {
    const stream = new StringStream(line, 4, 4);
    while (!stream.eol()) { stream.start = stream.pos; const style = caminhoParser.token(stream, state); if (style) output.push([stream.current(), style]); }
  }
  return output;
}
test('realce usa palavras atuais, comentários, nomes Unicode e interpolação', () => {
  const output = tokens('var ação: numero\n# leia não executa\nse verdadeiro:\n    escreva "Dobro: ${ação * 2}"\nsenao:\n    escreva "$ação"\ndecidir outro');
  expect(output).toContainEqual(['se', 'keyword']);
  expect(output).toContainEqual(['senao', 'keyword']);
  expect(output).toContainEqual(['numero', 'typeName']);
  expect(output).toContainEqual(['ação', 'variableName']);
  expect(output).toContainEqual(['${', 'operator']);
  expect(output).toContainEqual(['$ação', 'variableName']);
  expect(output).toContainEqual(['# leia não executa', 'comment']);
  expect(output).toContainEqual(['decidir', 'variableName']);
  expect(output).toContainEqual(['outro', 'keyword']);
});

test('realce da V2 distingue chamadas, índices e opções de escolha', () => {
  const output = tokens('funcao f(numero: n) como numero:\n    retorne n\nescolha tamanho(v):\n    caso 1:\n        escreva v[0], linhas(m), colunas(m)');
  for (const word of ['funcao', 'como', 'retorne', 'escolha', 'caso', 'escreva']) expect(output).toContainEqual([word, 'keyword']);
  for (const word of ['tamanho', 'linhas', 'colunas']) expect(output).toContainEqual([word, 'variableName.standard']);
  for (const symbol of ['[', ']', ',']) expect(output).toContainEqual([symbol, 'operator']);
});
