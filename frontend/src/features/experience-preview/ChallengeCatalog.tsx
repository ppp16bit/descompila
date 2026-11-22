import { challengePageSize } from '../challenges/api';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import { useChallengePage } from '../challenges/useChallengePage';
import { PreviewIcon as Icon } from './PreviewIcon';
import './challenge-preview.css';

export function ChallengeCatalog({ selectedId, choose, close, loading, error }: {
  selectedId: string | null; choose: (id: string, position: number) => void; close: () => void;
  loading: boolean; error: string;
}) {
  const { page, offset, error: listError, change, reload } = useChallengePage();
  return <ChallengeDialog title="Desafios" close={close}>
    <div className="preview-challenge-catalog">
      <div className="preview-catalog-heading"><span>Escolha um exercício</span>{page ? <span>{page.total} desafios</span> : !listError && <span>Carregando…</span>}</div>
      {error && <p className="preview-catalog-feedback is-error" role="alert">{error}</p>}
      {loading && <p className="preview-catalog-feedback" role="status">Consultando enunciado…</p>}
      {listError ? <div className="preview-catalog-feedback is-error" role="alert"><p>{listError}</p><button type="button" onClick={reload}>Tentar novamente</button></div>
        : !page ? <p className="preview-catalog-feedback" role="status">Carregando desafios…</p>
          : page.items.length === 0 ? <p className="preview-catalog-feedback">Nenhum desafio ativo disponível.</p>
            : <ol className="preview-catalog-list" start={offset + 1}>{page.items.map((challenge, index) =>
              <li key={challenge.id}>
                <button type="button" aria-label={`Abrir desafio ${challenge.title}`} aria-current={selectedId === challenge.id ? 'true' : undefined} onClick={() => choose(challenge.id, offset + index + 1)}>
                  <span className="challenge-number">{String(offset + index + 1).padStart(2, '0')}</span>
                  <span className="preview-catalog-description"><strong>{challenge.title}</strong></span>
                  <Icon name="chevron"/>
                </button>
              </li>)}</ol>}
      {page && page.total > 0 && <footer className="preview-catalog-pagination" aria-label="Paginação de desafios">
        <button type="button" disabled={offset === 0} onClick={() => change(Math.max(0, offset - challengePageSize))}>Anterior</button>
        <span>{offset + 1}–{offset + page.items.length} de {page.total}</span>
        <button type="button" disabled={offset + challengePageSize >= page.total} onClick={() => change(offset + challengePageSize)}>Próxima</button>
      </footer>}
    </div>
  </ChallengeDialog>;
}
