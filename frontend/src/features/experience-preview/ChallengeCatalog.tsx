import { useState } from 'react';
import { challengePageSize, type Difficulty } from '../challenges/api';
import { difficultyLabels, difficultyLevels, groupedChallenges } from '../challenges/difficulty';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import { useChallengePage } from '../challenges/useChallengePage';
import { PreviewIcon as Icon } from './PreviewIcon';
import './challenge-preview.css';

export function ChallengeCatalog({ selectedId, choose, close, loading, error }: {
  selectedId: string | null; choose: (id: string, position: number) => void; close: () => void;
  loading: boolean; error: string;
}) {
  const { page, offset, error: listError, change, reload } = useChallengePage();
  const [difficulty, setDifficulty] = useState<Difficulty | 'all'>('all');
  const groups = page ? groupedChallenges(page) : [];
  const visibleGroups = difficulty === 'all' ? groups : groups.filter(group => group.level === difficulty);
  return <ChallengeDialog title="Desafios" close={close}>
    <div className="preview-challenge-catalog">
      <div className="preview-catalog-heading"><span>Escolha um exercício</span>{page ? <span>{page.total} desafios</span> : !listError && <span>Carregando…</span>}</div>
      {page && page.items.length > 0 && <div className="preview-catalog-filters" role="group" aria-label="Filtrar desafios por dificuldade">
        {(['all', ...difficultyLevels] as const).map(level => <button type="button" key={level} data-difficulty={level} aria-pressed={difficulty === level} onClick={() => setDifficulty(level)}>{level === 'all' ? 'Todos' : difficultyLabels[level]}</button>)}
      </div>}
      {error && <p className="preview-catalog-feedback is-error" role="alert">{error}</p>}
      {loading && <p className="preview-catalog-feedback" role="status">Consultando enunciado…</p>}
      {listError ? <div className="preview-catalog-feedback is-error" role="alert"><p>{listError}</p><button type="button" onClick={reload}>Tentar novamente</button></div>
        : !page ? <p className="preview-catalog-feedback" role="status">Carregando desafios…</p>
          : page.items.length === 0 ? <p className="preview-catalog-feedback">Nenhum desafio ativo disponível.</p>
            : visibleGroups.length === 0 ? <p className="preview-catalog-feedback">Nenhum desafio deste nível nesta página.</p>
            : <div className="preview-catalog-groups">{visibleGroups.map(group =>
              <section className="preview-catalog-group" data-difficulty={group.level} key={group.level} aria-label={`Desafios de nível ${group.label.toLowerCase()}`}>
                <div className="preview-catalog-group-heading"><h3>{group.label}</h3><span>{group.items.length} {group.items.length === 1 ? 'desafio' : 'desafios'}</span></div>
                <ol className="preview-catalog-list" start={group.items[0].position}>{group.items.map(challenge =>
                  <li key={challenge.id}>
                    <button type="button" aria-label={`Abrir desafio ${challenge.title}, nível ${group.label.toLowerCase()}`} aria-current={selectedId === challenge.id ? 'true' : undefined} onClick={() => choose(challenge.id, challenge.position)}>
                      <span className="challenge-number">{String(challenge.position).padStart(2, '0')}</span>
                      <span className="preview-catalog-description"><strong>{challenge.title}</strong></span>
                      <Icon name="chevron"/>
                    </button>
                  </li>)}</ol>
              </section>)}</div>}
      {page && page.total > challengePageSize && <footer className="preview-catalog-pagination" aria-label="Paginação de desafios">
        <button type="button" disabled={offset === 0} onClick={() => change(Math.max(0, offset - challengePageSize))}>Anterior</button>
        <span>{offset + 1}–{offset + page.items.length} de {page.total}</span>
        <button type="button" disabled={offset + challengePageSize >= page.total} onClick={() => change(offset + challengePageSize)}>Próxima</button>
      </footer>}
    </div>
  </ChallengeDialog>;
}
