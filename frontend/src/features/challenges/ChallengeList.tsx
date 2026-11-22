import { challengePageSize } from './api';
import { useChallengePage } from './useChallengePage';
import { ChallengeDialog } from './ChallengeDialog';

export function ChallengeList({ close, select, loading, error }: { close: () => void; select: (id: string) => void; loading: boolean; error: string }) {
  const { page, offset, error: listError, change, reload } = useChallengePage();
  return <ChallengeDialog title="Desafios" close={close} wide>
    <div className="challenge-list-status"><span>Todos</span><span>{page ? `${page.total} desafios` : listError ? '' : 'Carregando…'}</span></div>
    {error && <p className="ws-notice" role="alert">{error}</p>}
    {loading && <p role="status" className="challenge-loading">Consultando enunciado…</p>}
    <div className="challenge-list-body">
      {listError ? <div role="alert"><p>{listError}</p><button onClick={reload}>Tentar novamente</button></div> : !page ? <p role="status">Carregando desafios…</p> : page.items.length === 0 ? <p className="ws-empty">Nenhum desafio ativo nesta página.</p> : <>
        <div className="challenge-columns" aria-hidden="true"><span>Título</span></div>
        <ul className="challenge-rows">{page.items.map((item, index) => <li key={item.id}><button onClick={() => select(item.id)} aria-label={`Abrir desafio ${item.title}`}><span>{offset + index + 1}. {item.title}</span></button></li>)}</ul>
      </>}
    </div>
    <footer><button disabled={offset === 0 || !page} onClick={() => change(Math.max(0, offset - challengePageSize))}>Anterior</button><span>{page?.items.length ? `${offset + 1}–${offset + page.items.length}` : '0'} nesta página</span><button disabled={!page || offset + challengePageSize >= page.total} onClick={() => change(offset + challengePageSize)}>Próxima</button></footer>
  </ChallengeDialog>;
}
