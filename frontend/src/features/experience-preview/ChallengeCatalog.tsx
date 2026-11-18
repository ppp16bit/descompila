import { useEffect, useState } from 'react';
import { ChallengeError, type ChallengeSummary } from '../challenges/api';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import { loadOrderedChallenges } from '../challenges/order';
import { PreviewIcon as Icon } from './PreviewIcon';
import './challenge-preview.css';

const pageSize = 20;

export function ChallengeCatalog({ selectedId, choose, close, loading, error }: {
  selectedId: string | null; choose: (id: string, position: number) => void; close: () => void;
  loading: boolean; error: string;
}) {
  const [items, setItems] = useState<ChallengeSummary[] | null>(null);
  const [listError, setListError] = useState('');
  const [offset, setOffset] = useState(0), [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setItems(null); setListError(''); setOffset(0);
    void loadOrderedChallenges(controller.signal).then(value => {
      if (!controller.signal.aborted) setItems(value);
    }).catch(reason => {
      if (!controller.signal.aborted) setListError(reason instanceof ChallengeError ? reason.message : 'Não foi possível carregar a lista. Tente novamente.');
    });
    return () => controller.abort();
  }, [retry]);
  const page = items?.slice(offset, offset + pageSize);
  return <ChallengeDialog title="Desafios" close={close}>
    <div className="preview-challenge-catalog">
      <div className="preview-catalog-heading"><span>Escolha um exercício</span>{items ? <span>{items.length} desafios</span> : !listError && <span>Carregando…</span>}</div>
      {error && <p className="preview-catalog-feedback is-error" role="alert">{error}</p>}
      {loading && <p className="preview-catalog-feedback" role="status">Consultando enunciado…</p>}
      {listError ? <div className="preview-catalog-feedback is-error" role="alert"><p>{listError}</p><button type="button" onClick={() => setRetry(value => value + 1)}>Tentar novamente</button></div>
        : !page ? <p className="preview-catalog-feedback" role="status">Carregando desafios…</p>
          : page.length === 0 ? <p className="preview-catalog-feedback">Nenhum desafio ativo disponível.</p>
            : <ol className="preview-catalog-list" start={offset + 1}>{page.map((challenge, index) =>
              <li key={challenge.id}>
                <button type="button" aria-label={`Abrir desafio ${challenge.title}`} aria-current={selectedId === challenge.id ? 'true' : undefined} onClick={() => choose(challenge.id, offset + index + 1)}>
                  <span className="challenge-number">{String(offset + index + 1).padStart(2, '0')}</span>
                  <span className="preview-catalog-description"><strong>{challenge.title}</strong></span>
                  <Icon name="chevron"/>
                </button>
              </li>)}</ol>}
      {items && items.length > 0 && <footer className="preview-catalog-pagination" aria-label="Paginação de desafios">
        <button type="button" disabled={offset === 0} onClick={() => setOffset(value => Math.max(0, value - pageSize))}>Anterior</button>
        <span>{offset + 1}–{Math.min(offset + pageSize, items.length)} de {items.length}</span>
        <button type="button" disabled={offset + pageSize >= items.length} onClick={() => setOffset(value => value + pageSize)}>Próxima</button>
      </footer>}
    </div>
  </ChallengeDialog>;
}
