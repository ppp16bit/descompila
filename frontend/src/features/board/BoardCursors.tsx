import { useSyncExternalStore, type CSSProperties } from 'react';
import { Icon } from '../../components/ui/Icon';
import type { BoardStream } from './BoardStream';

export function BoardCursors({ stream, viewWidth, viewHeight, width, height, size }: {
  stream: BoardStream;
  viewWidth: number;
  viewHeight: number;
  width: number;
  height: number;
  size: CSSProperties;
}) {
  const cursors = useSyncExternalStore(stream.subscribeCursors, stream.getCursors, stream.getCursors);
  return <div className="board-cursors" style={size} aria-hidden="true">
    {cursors.map(({ id, x, y, name, color }) => {
      if (x < 0 || y < 0 || x > viewWidth || y > viewHeight) return null;
      const left = x / viewWidth, top = y / viewHeight;
      return <div key={id} className="board-remote-cursor"
        style={{ transform: `translate3d(${left * width}px,${top * height}px,0)`, '--presence-color': color } as CSSProperties}
        data-label-left={left > .55} data-label-above={top > .82}>
        <Icon name="pointer" />
        <span>{name}</span>
      </div>;
    })}
  </div>;
}
