import { useEffect, useState } from 'react';
import { ChallengeError, type ChallengeSummary } from './api';
import { loadOrderedChallenges } from './order';
import { ChallengeDialog } from './ChallengeDialog';

export function ChallengeList({ close, select, loading, error }: { close: () => void; select: (id: string) => void; loading: boolean; error: string }) {
  const [offset, setOffset] = useState(0), [retry, setRetry] = useState(0);
  const [items, setItems] = useState<ChallengeSummary[] | null>(null), [listError, setListError] = useState('');
  useEffect(() => {
    const controller = new AbortController(); setItems(null); setOffset(0); setListError('');
    void loadOrderedChallenges(controller.signal).then(value => { if (!controller.signal.aborted) setItems(value); }).catch(err => { if (!controller.signal.aborted) setListError(err instanceof ChallengeError ? err.message : 'Não foi possível carregar a lista. Tente novamente.'); });
    return () => controller.abort();
  }, [retry]);
  const page = items && { items: items.slice(offset, offset + 20) };
  return <ChallengeDialog title="Desafios" close={close} wide>
    <div className="challenge-list-status"><span>Todos</span><span>{items ? `${items.length} desafios` : 'Carregando…'}</span></div>
    {error && <p className="ws-notice" role="alert">{error}</p>}
    {loading && <p role="status" className="challenge-loading">Consultando enunciado…</p>}
    <div className="challenge-list-body">
      {listError ? <div role="alert"><p>{listError}</p><button onClick={() => setRetry(value => value + 1)}>Tentar novamente</button></div> : !page ? <p role="status">Carregando desafios…</p> : page.items.length === 0 ? <p className="ws-empty">Nenhum desafio ativo nesta página.</p> : <>
        <div className="challenge-columns" aria-hidden="true"><span>Título</span></div>
        <ul className="challenge-rows">{page.items.map((item, index) => <li key={item.id}><button onClick={() => select(item.id)} aria-label={`Abrir desafio ${item.title}`}><span>{offset + index + 1}. {item.title}</span></button></li>)}</ul>
      </>}
    </div>
    <footer><button disabled={offset === 0 || !page} onClick={() => setOffset(Math.max(0, offset - 20))}>Anterior</button><span>{page?.items.length ? `${offset + 1}–${offset + page.items.length}` : '0'} nesta página</span><button disabled={!items || offset + 20 >= items.length} onClick={() => setOffset(offset + 20)}>Próxima</button></footer>
  </ChallengeDialog>;
}
