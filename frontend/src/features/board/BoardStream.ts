import type { WebsocketProvider } from 'y-websocket';
import { isBoardTrail, type BoardDraft } from './boardDraft';
import type { Point } from './model';

const boardMessage = 4;
const sampleInterval = 32;
const encoder = new TextEncoder();
const decoder = new TextDecoder();

type Cursor = Point & { id: number; name: string; color: string };
type Event = { revision: number } | {
  clientId: number;
  name?: string;
  color?: string;
  cursor?: Point;
  draft?: BoardDraft & { offset: number };
};

export class BoardStream {
  private provider: WebsocketProvider | undefined;
  private cursorListeners = new Set<() => void>();
  private draftListeners = new Set<() => void>();
  private cursors: Cursor[] = [];
  private drafts = new Map<number, BoardDraft>();
  private draftList: BoardDraft[] = [];
  private lastCursor: Point | null = null;
  private pendingCursor: Point | null | undefined;
  private pendingDraft: BoardDraft | null | undefined;
  private sentDraft: BoardDraft | undefined;
  private pendingSettle: { id: number; revision: number } | undefined;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private lastSample = -Infinity;

  getCursors = () => this.cursors;
  getDrafts = () => this.draftList;
  subscribeCursors = (listener: () => void) => {
    this.cursorListeners.add(listener);
    return () => { this.cursorListeners.delete(listener); };
  };
  subscribeDrafts = (listener: () => void) => {
    this.draftListeners.add(listener);
    return () => { this.draftListeners.delete(listener); };
  };

  watch(provider: WebsocketProvider, onRevision: (revision: number) => void) {
    this.provider = provider;
    provider.messageHandlers[boardMessage] = (_, input) => {
      if (this.provider !== provider) return;
      let event: Event;
      try {
        event = JSON.parse(decoder.decode(input.arr.subarray(input.pos)));
      } catch {
        return;
      }
      if (!event || typeof event !== 'object') return;
      if ('revision' in event) onRevision(event.revision);
      else this.receive(event);
    };
    this.send({ watch: true });
    return () => {
      this.send({ watch: false });
      provider.messageHandlers[boardMessage] = () => {};
      this.provider = undefined;
      this.reset();
    };
  }

  cursor(point: Point | null) {
    if (!this.provider || (this.lastCursor?.x === point?.x && this.lastCursor?.y === point?.y)) return;
    this.lastCursor = point;
    this.pendingCursor = point;
    if (point === null) this.flush();
    else this.schedule();
  }

  draft(value: BoardDraft | null) {
    if (!this.provider) return;
    this.pendingDraft = value;
    this.schedule();
  }

  complete(id: number, revision?: number) {
    const current = this.pendingDraft === undefined ? this.sentDraft : this.pendingDraft;
    if (current?.id !== id) return;
    if (revision !== undefined) this.pendingSettle = { id, revision };
    else this.pendingDraft = null;
    this.flush();
  }

  flush() {
    clearTimeout(this.timer);
    this.timer = undefined;
    const socket = this.provider?.ws;
    if (!socket || socket.readyState !== WebSocket.OPEN) return;
    if (socket.bufferedAmount > 64 * 1024) {
      this.schedule(sampleInterval);
      return;
    }
    const next = this.pendingDraft;
    let draft: (BoardDraft & { offset: number }) | null | undefined;
    if (next) {
      const sent = this.sentDraft;
      const append = isBoardTrail(next.tool) && sent?.id === next.id &&
        next.points[sent.points.length - 1] === sent.points.at(-1);
      const offset = append ? sent.points.length : 0;
      if (next.points.length > offset) draft = { ...next, offset, points: next.points.slice(offset) };
    } else if (next === null && this.sentDraft) draft = null;
    if (this.pendingCursor !== undefined || draft !== undefined || this.pendingSettle) {
      this.send({ cursor: this.pendingCursor, draft, settle: this.pendingSettle });
      this.lastSample = performance.now();
    }
    if (next !== undefined) this.sentDraft = next ?? undefined;
    this.pendingCursor = undefined;
    this.pendingDraft = undefined;
    this.pendingSettle = undefined;
  }

  private schedule(delay = Math.max(0, sampleInterval - (performance.now() - this.lastSample))) {
    if (this.timer === undefined) this.timer = setTimeout(() => this.flush(), delay);
  }

  private send(command: object) {
    const socket = this.provider?.ws;
    if (!socket || socket.readyState !== WebSocket.OPEN) return;
    const payload = encoder.encode(JSON.stringify(command));
    const message = new Uint8Array(payload.length + 1);
    message[0] = boardMessage;
    message.set(payload, 1);
    socket.send(message);
  }

  private receive(event: Exclude<Event, { revision: number }>) {
    const { clientId, cursor, name, color, draft } = event;
    if (!Number.isSafeInteger(clientId)) return;
    const current = this.cursors.find(value => value.id === clientId);
    const next = cursor && typeof name === 'string' && typeof color === 'string' ? { ...cursor, id: clientId, name, color } : undefined;
    if (current?.x !== next?.x || current?.y !== next?.y || current?.name !== next?.name || current?.color !== next?.color) {
      this.cursors = this.cursors.filter(value => value.id !== clientId);
      if (next) this.cursors.push(next);
      this.cursorListeners.forEach(listener => listener());
    }

    const previous = this.drafts.get(clientId);
    if (draft) {
      if (draft.offset !== 0 && (previous?.id !== draft.id || previous.points.length !== draft.offset)) return;
      if (previous?.id === draft.id && draft.offset === previous.points.length && !draft.points.length && previous.settled === draft.settled) return;
      const points = draft.offset === 0 ? draft.points : [...previous!.points, ...draft.points];
      this.drafts.set(clientId, { ...draft, points });
    } else if (!this.drafts.delete(clientId)) return;
    this.draftList = Array.from(this.drafts.values());
    this.draftListeners.forEach(listener => listener());
  }

  private reset() {
    clearTimeout(this.timer);
    this.timer = undefined;
    this.pendingCursor = undefined;
    this.lastCursor = null;
    this.pendingDraft = undefined;
    this.sentDraft = undefined;
    this.pendingSettle = undefined;
    this.lastSample = -Infinity;
    this.cursors = [];
    this.drafts.clear();
    this.draftList = [];
    this.cursorListeners.forEach(listener => listener());
    this.draftListeners.forEach(listener => listener());
  }
}
