import { eraseAlong, moveShape, type Point, type Shape, type Tool } from './model';

export type BoardDraft = {
  id: number;
  tool: Exclude<Tool, 'text'>;
  base: number;
  points: Point[];
  color?: string;
  target?: number;
  settled?: number;
};

export function isBoardTrail(tool: BoardDraft['tool']) {
  return tool === 'pencil' || tool === 'eraser';
}

export function applyBoardDraft(shapes: Shape[], draft: BoardDraft): Shape[] {
  const first = draft.points[0], last = draft.points.at(-1)!;
  const withinBase = (shape: Shape & { revision?: number }) => (shape.revision ?? 0) <= draft.base;
  if (draft.tool === 'pointer') {
    const dx = last.x - first.x, dy = last.y - first.y;
    if (dx === 0 && dy === 0) return shapes;
    return shapes.map(shape => shape.id === draft.target && withinBase(shape) ? moveShape(shape, dx, dy) : shape);
  }
  if (draft.tool === 'eraser') {
    return shapes.map(shape => withinBase(shape) ? eraseAlong(shape, draft.points) : shape);
  }
  // A committed drawing replaces its preview as soon as the snapshot arrives.
  if (shapes.some(shape => shape.id === draft.id)) return shapes;
  return [...shapes, {
    id: draft.id, tool: draft.tool, color: draft.color,
    points: draft.points.length === 1 ? [first, first] : draft.points,
  }];
}
