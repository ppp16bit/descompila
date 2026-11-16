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
  const output = tokens('var ação: numero\n# leia não executa\nse verdadeiro:\n    exiba "Dobro: ${ação * 2}"\nsenao:\n    exiba "$ação"\ndecidir outro');
  expect(output).toContainEqual(['se', 'keyword']);
  expect(output).toContainEqual(['senao', 'keyword']);
  expect(output).toContainEqual(['numero', 'typeName']);
  expect(output).toContainEqual(['ação', 'variableName']);
  expect(output).toContainEqual(['${', 'operator']);
  expect(output).toContainEqual(['$ação', 'variableName']);
  expect(output).toContainEqual(['# leia não executa', 'comment']);
  expect(output).toContainEqual(['decidir', 'variableName']);
  expect(output).toContainEqual(['outro', 'variableName']);
});
