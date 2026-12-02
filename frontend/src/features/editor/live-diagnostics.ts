import { RangeSet, StateEffect, StateField, type EditorState, type Line } from '@codemirror/state';
import { Decoration, EditorView, GutterMarker, hoverTooltip, keymap, lineNumberMarkers, lineNumbers, showTooltip, ViewPlugin, WidgetType, type Tooltip, type ViewUpdate } from '@codemirror/view';
import { MAX_REQUEST_BYTES, MAX_SOURCE_BYTES, utf8Bytes } from '../../execution';
import { checkSource, type DiagnosticHint, type SourceDiagnostic } from '../../lib/api/check-source';

const tokenAtStart = /^(?:[\p{L}_][\p{L}\p{M}\p{Nd}_]*|\p{Nd}+(?:\.\p{Nd}+)?|[<>=!]=|\.\.|"[^"]*"?)/u;
export const inlineDiagnosticClass = 'cm-caminho-diagnostic-inline';

class DiagnosticMarker extends GutterMarker {
  elementClass = 'cm-caminho-diagnostic-number';

  constructor(private line: number) { super(); }

  eq(other: DiagnosticMarker) { return this.line === other.line; }

  toDOM(view: EditorView) {
    const label = view.dom.ownerDocument.createElement('span');
    label.textContent = String(this.line);
    label.title = 'Ver diagnóstico';
    return label;
  }
}

class MissingTokenMarker extends WidgetType {
  toDOM(view: EditorView) {
    const marker = view.dom.ownerDocument.createElement('span');
    marker.className = 'cm-caminho-diagnostic-end';
    marker.setAttribute('aria-hidden', 'true');
    return marker;
  }
}

const underline = Decoration.mark({ class: 'cm-caminho-diagnostic-mark' });
const missingToken = Decoration.widget({ widget: new MissingTokenMarker(), side: 1 });
type LineDiagnostics = Map<string, DiagnosticHint | undefined>;
const setMessages = StateEffect.define<readonly SourceDiagnostic[]>();
const empty = { lines: new Map<number, LineDiagnostics>(), decorations: Decoration.none, gutter: RangeSet.empty };

function decorations(state: EditorState, messages: readonly SourceDiagnostic[]) {
  const lines = new Map<number, LineDiagnostics>();
  const marks = [];
  const positions = new Set<string>();
  for (const message of messages) {
    const line = state.doc.line(Math.min(message.line, state.doc.lines));
    // The compiler counts code points, while CodeMirror positions use UTF-16.
    const points = Array.from(line.text);
    const index = Math.min(message.column - 1, points.length);
    const tail = points.slice(index).join('');
    const length = tail.match(tokenAtStart)?.[0].length ?? points[index]?.length ?? 0;
    const from = line.to - tail.length;
    const to = from + length;
    const previous = lines.get(line.number);
    if (previous) previous.set(message.message, message.hint ?? previous.get(message.message));
    else lines.set(line.number, new Map([[message.message, message.hint]]));
    const range = `${from}:${to}`;
    if (!positions.has(range)) {
      marks.push(from < to ? underline.range(from, to) : missingToken.range(from));
      positions.add(range);
    }
  }
  return {
    lines,
    decorations: Decoration.set(marks, true),
    gutter: RangeSet.of([...lines.keys()].map(line => new DiagnosticMarker(line).range(state.doc.line(line).from)), true),
  };
}

const diagnostics = StateField.define({
  create: () => empty,
  update(value, transaction) {
    for (const effect of transaction.effects) {
      if (effect.is(setMessages)) return decorations(transaction.state, effect.value);
    }
    return transaction.docChanged ? empty : value;
  },
});

const openDiagnostic = StateEffect.define<number | null>();
const openLine = StateField.define<number | null>({
  create: () => null,
  update(line, transaction) {
    for (const effect of transaction.effects) {
      if (effect.is(openDiagnostic)) return effect.value;
    }
    return transaction.docChanged || transaction.selection ? null : line;
  },
});

const liveAnalysis = ViewPlugin.fromClass(class {
  private timer?: ReturnType<typeof setTimeout>;
  private request?: AbortController;

  constructor(private view: EditorView) { this.schedule(); }

  update(update: ViewUpdate) {
    if (update.docChanged) this.schedule();
    if (update.geometryChanged || update.viewportChanged || update.selectionSet ||
        update.startState.field(diagnostics) !== update.state.field(diagnostics) ||
        update.startState.field(openLine) !== update.state.field(openLine)) this.fitMessage();
  }

  destroy() {
    this.cancel();
  }

  private cancel() {
    clearTimeout(this.timer);
    this.request?.abort();
  }

  private schedule() {
    this.cancel();
    const doc = this.view.state.doc;
    if (doc.length === 0 || doc.length > MAX_SOURCE_BYTES) return;
    this.timer = setTimeout(() => { void this.analyze(doc); }, 550);
  }

  private fitMessage() {
    this.view.requestMeasure({
      key: this,
      read(view) {
        const label = view.contentDOM.querySelector<HTMLElement>(`.${inlineDiagnosticClass}`);
        const line = label?.closest('.cm-line');
        if (!label || !line) return null;
        const scroller = view.scrollDOM;
        const right = scroller.getBoundingClientRect().left + scroller.clientWidth;
        const padding = parseFloat(getComputedStyle(line).paddingInlineEnd) || 0;
        const width = right - label.getBoundingClientRect().left - scroller.scrollLeft - padding;
        return { label, width: Math.max(0, Math.floor(width)) };
      },
      write(result) {
        if (result) {
          result.label.style.setProperty('--diagnostic-available', `${result.width}px`);
          result.label.toggleAttribute('data-narrow', result.width < 26);
        }
      },
    });
  }

  private async analyze(doc: EditorState['doc'], canRetry = true) {
    const source = doc.toString();
    if (/^[ \t\r\n]*$/.test(source) || utf8Bytes(source) > MAX_SOURCE_BYTES) return;
    const body = JSON.stringify({ source });
    if (utf8Bytes(body) > MAX_REQUEST_BYTES) return;
    const request = new AbortController();
    this.request = request;
    const result = await checkSource(body, request.signal);
    if (!result || request.signal.aborted || this.view.state.doc !== doc) return;
    if ('messages' in result) {
      this.view.dispatch({ effects: setMessages.of(result.messages) });
    } else if (canRetry) {
      const delay = result.retryAfterMs + Math.floor(Math.random() * 250);
      this.timer = setTimeout(() => { void this.analyze(doc, false); }, delay);
    }
  }
});

class InlineDiagnostic extends WidgetType {
  constructor(private message: string, private hasHint: boolean, private expanded: boolean) { super(); }

  eq(other: InlineDiagnostic) {
    return this.message === other.message && this.hasHint === other.hasHint && this.expanded === other.expanded;
  }

  toDOM(view: EditorView) {
    const document = view.dom.ownerDocument;
    const dom = document.createElement('span');
    dom.className = inlineDiagnosticClass;
    const text = document.createElement('span');
    text.className = 'cm-caminho-diagnostic-text';
    text.setAttribute('role', 'status');
    text.textContent = this.message;
    dom.append(text);

    if (this.hasHint) {
      const button = document.createElement('button');
      button.className = 'cm-caminho-diagnostic-eye';
      button.type = 'button';
      button.tabIndex = -1;
      const action = this.expanded ? 'Ocultar dica' : 'Ver como resolver';
      button.setAttribute('aria-label', action);
      button.setAttribute('aria-expanded', String(this.expanded));
      button.title = `${action} (F8)`;
      const svgNS = 'http://www.w3.org/2000/svg';
      const icon = document.createElementNS(svgNS, 'svg');
      icon.setAttribute('viewBox', '0 0 24 24');
      icon.setAttribute('aria-hidden', 'true');
      const path = document.createElementNS(svgNS, 'path');
      path.setAttribute('d', 'M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Zm13 0a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z');
      icon.append(path);
      button.append(icon);
      button.addEventListener('mousedown', event => event.preventDefault());
      button.addEventListener('click', () => toggleDiagnostic(view, view.posAtDOM(dom)));
      dom.append(button);
    }
    return dom;
  }
}

function hasHints(messages: LineDiagnostics) {
  return Array.from(messages.values()).some(Boolean);
}

function tooltipForLine(line: Line, messages: LineDiagnostics, expanded: boolean): Tooltip {
  return {
    pos: line.from, end: line.to, above: true,
    create(view) {
      const document = view.dom.ownerDocument;
      const dom = document.createElement('div');
      dom.className = 'cm-caminho-diagnostic-hover';
      const showHints = expanded && hasHints(messages);
      const shownGuidance = new Set<string>();
      const shownExamples = new Set<string>();
      if (showHints) {
        dom.classList.add('cm-caminho-diagnostic-details');
        dom.setAttribute('role', 'region');
        dom.setAttribute('aria-label', 'Como resolver');
        const title = document.createElement('strong');
        title.className = 'cm-caminho-diagnostic-title';
        title.textContent = 'Como resolver';
        dom.append(title);
      }
      for (const [text, hint] of messages) {
        const issue = document.createElement('div');
        issue.className = 'cm-caminho-diagnostic-issue';
        const message = document.createElement('p');
        message.textContent = text;
        issue.append(message);
        dom.append(issue);
        if (!showHints || !hint) continue;
        if (!shownGuidance.has(hint.message)) {
          const guidance = document.createElement('p');
          guidance.className = 'cm-caminho-diagnostic-guidance';
          guidance.textContent = hint.message;
          issue.append(guidance);
          shownGuidance.add(hint.message);
        }
        if (hint.example && !shownExamples.has(hint.example)) {
          const example = document.createElement('pre');
          const code = document.createElement('code');
          code.textContent = hint.example;
          example.append(code);
          issue.append(example);
          shownExamples.add(hint.example);
        }
      }
      const closeOnOutsidePointer = (event: PointerEvent) => {
        if (!event.composedPath().includes(view.dom)) closeDiagnostic(view);
      };
      return {
        dom,
        mount() {
          if (expanded) document.addEventListener('pointerdown', closeOnOutsidePointer, true);
        },
        destroy() {
          if (expanded) document.removeEventListener('pointerdown', closeOnOutsidePointer, true);
        },
        getCoords(position) {
          const block = view.lineBlockAt(position);
          const gutter = view.dom.querySelector('.cm-gutters-before');
          const left = (gutter?.getBoundingClientRect().right ?? view.scrollDOM.getBoundingClientRect().left) + 2;
          const top = view.documentTop + block.top;
          return { left, right: left, top, bottom: top + block.height };
        },
      };
    },
  };
}

const diagnosticHover = hoverTooltip((view, pos) => {
  if (view.state.field(openLine) !== null) return null;
  const line = view.state.doc.lineAt(pos);
  const messages = view.state.field(diagnostics).lines.get(line.number);
  return messages?.size ? tooltipForLine(line, messages, false) : null;
}, { hideOnChange: true, hideOn: transaction => transaction.effects.some(effect => effect.is(openDiagnostic)) });

const diagnosticDetails = showTooltip.compute([diagnostics, openLine], state => {
  const pos = state.field(openLine);
  if (pos === null) return null;
  const line = state.doc.lineAt(pos);
  const messages = state.field(diagnostics).lines.get(line.number);
  return messages?.size ? tooltipForLine(line, messages, true) : null;
});

function closeDiagnostic(view: EditorView) {
  if (view.state.field(openLine) === null && !view.state.field(diagnosticHover.active).length) return false;
  view.dispatch({ effects: openDiagnostic.of(null) });
  return true;
}

function toggleDiagnostic(view: EditorView, pos: number) {
  const line = view.state.doc.lineAt(pos);
  if (!view.state.field(diagnostics).lines.has(line.number)) return false;
  const posToOpen = view.state.field(openLine) === line.from ? null : line.from;
  view.dispatch({ effects: openDiagnostic.of(posToOpen) });
  return true;
}

export const liveDiagnostics = [
  diagnostics,
  openLine,
  liveAnalysis,
  lineNumbers({ domEventHandlers: { click: (view, line) => toggleDiagnostic(view, line.from) } }),
  lineNumberMarkers.from(diagnostics, value => value.gutter),
  keymap.of([
    { key: 'F8', run: view => toggleDiagnostic(view, view.state.selection.main.head) },
    { key: 'Escape', run: closeDiagnostic },
  ]),
  EditorView.decorations.from(diagnostics, value => value.decorations),
  EditorView.decorations.compute([diagnostics, openLine, 'selection'], state => {
    const line = state.doc.lineAt(state.selection.main.head);
    const messages = state.field(diagnostics).lines.get(line.number);
    if (!messages?.size) return Decoration.none;
    const widget = new InlineDiagnostic([...messages.keys()].join(' · '), hasHints(messages), state.field(openLine) === line.from);
    return Decoration.set([Decoration.widget({ widget, side: 2 }).range(line.to)]);
  }),
  diagnosticHover,
  diagnosticDetails,
];
