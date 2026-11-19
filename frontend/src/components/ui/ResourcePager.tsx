import { pageSize } from '../../lib/api/accountResources';

export function ResourcePager({ offset, count, change }: { offset: number; count: number; change: (offset: number) => void }) {
  if (offset === 0 && count < pageSize) return null;
  return <div className="resource-pager" aria-label="Paginação">
    <button disabled={offset === 0} onClick={() => change(Math.max(0, offset - pageSize))}>Anterior</button>
    <button disabled={count < pageSize} onClick={() => change(offset + pageSize)}>Próxima</button>
  </div>;
}
