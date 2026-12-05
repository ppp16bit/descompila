import { StateEffect, StateField } from '@codemirror/state';
import { Decoration, EditorView, type DecorationSet } from '@codemirror/view';

export const setExecutionLine = StateEffect.define<number | null>();
const lineMarker = Decoration.line({ class: 'cm-execution-line' });

export const executionHighlight = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(value, transaction) {
    if (transaction.docChanged) value = Decoration.none;
    for (const effect of transaction.effects) {
      if (!effect.is(setExecutionLine)) continue;
      const line = effect.value;
      const doc = transaction.state.doc;
      value = line !== null && Number.isInteger(line) && line > 0 && line <= doc.lines
        ? Decoration.set([lineMarker.range(doc.line(line).from)])
        : Decoration.none;
    }
    return value;
  },
  provide: field => EditorView.decorations.from(field),
});
