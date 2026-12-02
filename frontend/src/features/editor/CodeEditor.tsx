import { useEffect, useRef, type RefObject } from 'react';
import { yCollab } from 'y-codemirror.next';
import type * as Y from 'yjs';
import type { WebsocketProvider } from 'y-websocket';
import { Compartment, EditorState } from '@codemirror/state';
import { EditorView, highlightActiveLine, highlightActiveLineGutter, drawSelection, keymap, placeholder } from '@codemirror/view';
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { syntaxHighlighting, HighlightStyle } from '@codemirror/language';
import { tags } from '@lezer/highlight';
import { caminhoIndentation, caminhoLanguage, positionOffset } from './language';
import { remotePresence } from './remote-presence';
import { liveDiagnostics } from './live-diagnostics';
import './collaboration.css';
import './live-diagnostics.css';

export type CodeLocation = { line: number; column: number; key: number };
export function CodeEditor({ initialSource, onChange, location, viewRef, collaboration, readOnly = false, emptyHint }: {
  readOnly?: boolean;
  emptyHint?: string;
  collaboration?: { doc: Y.Doc; provider: WebsocketProvider };
  initialSource: string; onChange: (value: string) => void; location: CodeLocation | null; viewRef: RefObject<EditorView | null>;
}) {
  const editability = useRef(new Compartment());
  const host = useRef<HTMLDivElement>(null);
  const change = useRef(onChange); change.current = onChange;
  useEffect(() => {
    const view = new EditorView({ parent: host.current!, state: EditorState.create({ doc: collaboration ? collaboration.doc.getText('source').toString() : initialSource, extensions: [
      editability.current.of(EditorView.editable.of(!readOnly)), highlightActiveLine(), highlightActiveLineGutter(), drawSelection(), ...(collaboration ? [yCollab(collaboration.doc.getText('source'), collaboration.provider.awareness),remotePresence] : [history()]),
      keymap.of([indentWithTab, ...defaultKeymap, ...historyKeymap]), caminhoLanguage, caminhoIndentation,
      liveDiagnostics,
      ...(emptyHint ? [placeholder(emptyHint)] : []),
      EditorView.contentAttributes.of({ 'aria-label': 'Código Caminho', 'aria-keyshortcuts': 'F8', spellcheck: 'false' }),
      syntaxHighlighting(HighlightStyle.define([
        { tag: tags.keyword, color: 'var(--ws-accent, #a6bb80)' }, { tag: tags.typeName, color: 'var(--ws-accent, #a6bb80)' },
        { tag: tags.string, color: 'var(--ws-gold, #d9b36c)' }, { tag: [tags.number, tags.bool], color: '#b99572' },
        { tag: tags.comment, color: '#999d8f', fontStyle: 'italic' },
      ])),
      EditorView.theme({ '&': { height: '100%', backgroundColor: '#222', color: '#c1c4b0' },
        '.cm-scroller': { overflow: 'auto', fontFamily: 'ui-monospace, monospace', fontSize: '15px', lineHeight: '1.8' },
        '.cm-content': { padding: '20px 0' }, '.cm-line': { padding: '0 20px 0 8px' },
        '.cm-gutters': { backgroundColor: '#222', color: '#929685', border: 'none', padding: '0 8px 0 12px' },
        '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'transparent' },
        '&.cm-focused .cm-activeLine': { backgroundColor: 'var(--ws-active-line, #1c1c1c)' },
        '&.cm-focused .cm-activeLineGutter': { color: 'var(--ws-accent, #a6bb80)' },
        '.cm-placeholder': { color: '#999d8f', fontStyle: 'italic', userSelect: 'none' },
        '&.cm-focused .cm-placeholder': { display: 'none' },
        '.cm-cursor': { borderLeftColor: '#c1c4b0' }, '&.cm-focused .cm-selectionBackground, .cm-selectionBackground': { backgroundColor: '#475239' },
        '&.cm-focused': { outline: 'none' },
      }, { dark: true }),
      EditorView.updateListener.of(update => { if (update.docChanged) change.current(update.state.doc.toString()); }),
    ] }) });
    viewRef.current = view;
    const observer = new ResizeObserver(() => view.requestMeasure()); observer.observe(host.current!);
    return () => { observer.disconnect(); view.destroy(); viewRef.current = null; };
  }, []);
  useEffect(() => { viewRef.current?.dispatch({ effects:editability.current.reconfigure(EditorView.editable.of(!readOnly)) }); },[readOnly,viewRef]);
  useEffect(() => {
    const view = viewRef.current;
    if (!location || !view) return;
    const anchor = positionOffset(view.state.doc.toString(), location.line, location.column);
    view.dispatch({ selection: { anchor }, scrollIntoView: true }); view.focus();
  }, [location, viewRef]);
  return <div className="ws-code" ref={host} />;
}
