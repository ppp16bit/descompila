import { StreamLanguage, type StreamParser } from '@codemirror/language';

const keywords = new Set('var se senao para em enquanto repita pare leia exiba e ou nao'.split(' '));
const types = new Set(['numero', 'texto', 'logico']);
type State = { string: boolean; interpolation: boolean };
// Highlighting only. Syntax and semantics are always validated by Caminho.
export const caminhoParser: StreamParser<State> = {
  startState: () => ({ string: false, interpolation: false }),
  token(stream, state) {
    if (state.string) {
      if (stream.match('${')) { state.string = false; state.interpolation = true; return 'operator'; }
      if (stream.match(/^\$[\p{L}_][\p{L}\p{N}_]*/u)) return 'variableName';
      if (stream.peek() === '$') { stream.next(); return 'string'; }
      while (!stream.eol()) { const c = stream.next(); if (c === '"') { state.string = false; break; } if (stream.peek() === '$') break; }
      if (stream.eol()) state.string = false;
      return 'string';
    }
    if (stream.eatSpace()) return null;
    if (state.interpolation && stream.eat('}')) { state.interpolation = false; state.string = true; return 'operator'; }
    if (stream.eat('#')) { stream.skipToEnd(); return 'comment'; }
    if (stream.eat('"')) { state.string = true; return 'string'; }
    if (stream.match(/^\d+(?:\.\d+)?/)) return 'number';
    if (stream.match(/^[\p{L}_][\p{L}\p{N}_]*/u)) {
      const word = stream.current();
      return keywords.has(word) ? 'keyword' : types.has(word) ? 'typeName' : ['verdadeiro', 'falso'].includes(word) ? 'bool' : 'variableName';
    }
    if (stream.match(/^(?:>=|<=|==|!=|\.\.|[+*/=<>():-])/)) return 'operator';
    stream.next(); return null;
  },
  languageData: { commentTokens: { line: '#' } },
};
export const caminhoLanguage = StreamLanguage.define(caminhoParser);

// Backend columns count Unicode code points; CodeMirror positions count UTF-16.
export function positionOffset(source: string, line: number, column: number) {
  const lines = source.split('\n');
  const index = Math.max(0, Math.min(lines.length - 1, line - 1));
  return lines.slice(0, index).reduce((sum, item) => sum + item.length + 1, 0)
    + Array.from(lines[index]).slice(0, Math.max(0, column - 1)).join('').length;
}
