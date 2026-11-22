import { useCallback, useEffect, useRef, useState } from 'react';
import { RoomError, roomRequest, type Membership } from '../../room-client';
import type { Shape } from './model';

type VersionedShape = Shape & { revision: number };
type BoardSnapshot = { revision: number; shapes: VersionedShape[]; realtime?: boolean };
type BoardChange = { id: number; revision: number; drawing: Shape | null };
type BoardPatch = { changes: BoardChange[] } | { clearRevision: number };

function revisionOf(shape: Shape) {
  return (shape as Partial<VersionedShape>).revision ?? 0;
}

function drawingChanges(before: Shape[], after: Shape[]) {
  const previous = new Map(before.map(shape => [shape.id, shape]));
  const changes: BoardChange[] = [];
  for (const shape of after) {
    const old = previous.get(shape.id);
    previous.delete(shape.id);
    if (old === shape) continue;
    const { revision: _revision, ...drawing } = shape as Partial<VersionedShape> & Shape;
    changes.push({ id: shape.id, revision: old ? revisionOf(old) : 0, drawing });
  }
  for (const shape of previous.values()) {
    changes.push({ id: shape.id, revision: revisionOf(shape), drawing: null });
  }
  return changes;
}

export function useRoomBoard(membership: Membership | undefined, enabled: boolean) {
  const path = membership && '/api/rooms/' + encodeURIComponent(membership.roomId) + '/board';
  const authorization = membership && 'Bearer ' + membership.resumeToken;
  const current = useRef<BoardSnapshot | null>(null);
  const request = useRef<AbortController | null>(null);
  const refreshOnRevision = useRef<(revision: number) => void>(() => {});
  const [board, setBoard] = useState<BoardSnapshot | null>(null);
  const [pending, setPending] = useState<Shape[] | null>(null);
  const [readError, setReadError] = useState('');
  const [writeError, setWriteError] = useState('');

  const accept = useCallback((snapshot: BoardSnapshot | undefined) => {
    if (!snapshot || (current.current && snapshot.revision < current.current.revision)) return;
    current.current = snapshot;
    setBoard(snapshot);
  }, []);

  useEffect(() => {
    if (!path || !authorization || !enabled) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    let reading = false;
    let latestRevision = 0;
    async function refresh() {
      clearTimeout(timer);
      reading = true;
      const announced = latestRevision;
      try {
        const revision = current.current?.revision;
        const snapshot = await roomRequest<BoardSnapshot | undefined>(
          path + (revision === undefined ? '' : '?revision=' + revision),
          { headers: { Authorization: authorization! }, signal: controller.signal, cache: 'no-store' },
        );
        if (!controller.signal.aborted) {
          accept(snapshot);
          setReadError('');
        }
      } catch (error) {
        if (controller.signal.aborted) return;
        setReadError(error instanceof RoomError ? error.message : 'Não foi possível atualizar a lousa.');
      }
      reading = false;
      if (controller.signal.aborted) return;
      if (latestRevision > announced && latestRevision > (current.current?.revision ?? -1)) void refresh();
      else timer = setTimeout(refresh, current.current?.realtime ? 5000 : 700);
    }
    refreshOnRevision.current = revision => {
      if (revision <= latestRevision || revision <= (current.current?.revision ?? -1)) return;
      latestRevision = revision;
      if (!reading) void refresh();
    };
    void refresh();
    return () => {
      controller.abort();
      clearTimeout(timer);
      refreshOnRevision.current = () => {};
    };
  }, [accept, authorization, enabled, path]);

  useEffect(() => () => request.current?.abort(), []);
  const notify = useCallback((revision: number) => refreshOnRevision.current(revision), []);

  async function write(patch: BoardPatch, preview: Shape[]) {
    if (!path || !authorization || !enabled || !board || request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setPending(preview);
    setWriteError('');
    try {
      const snapshot = await roomRequest<BoardSnapshot>(path, {
        method: 'PATCH',
        headers: { Authorization: authorization, 'Content-Type': 'application/json' },
        body: JSON.stringify(patch),
        signal: controller.signal,
      });
      if (!controller.signal.aborted) {
        accept(snapshot);
        return snapshot.revision;
      }
    } catch (error) {
      if (!controller.signal.aborted) {
        setWriteError(error instanceof RoomError ? error.message : 'Não foi possível confirmar a alteração. Confira a lousa antes de tentar de novo.');
      }
    } finally {
      request.current = null;
      if (!controller.signal.aborted) setPending(null);
    }
  }

  return membership ? {
    shapes: pending ?? board?.shapes ?? [],
    revision: board?.revision ?? 0,
    realtime: board?.realtime === true,
    notify,
    editable: enabled && board !== null && pending === null,
    message: writeError || readError || (!enabled ? 'Conecte-se à sala para editar a lousa.' : !board ? 'Carregando lousa…' : ''),
    commit(before: Shape[], after: Shape[]) {
      const changes = drawingChanges(before, after);
      if (changes.length) return write({ changes }, after);
    },
    clear() {
      if (board) void write({ clearRevision: board.revision }, []);
    },
  } : null;
}
