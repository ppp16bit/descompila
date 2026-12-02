import { useState } from 'react';
import { challengePageSize, type Difficulty } from './api';
import { difficultyLabels, difficultyLevels, groupedChallenges } from './difficulty';
import { useChallengePage } from './useChallengePage';
import { ChallengeDialog } from './ChallengeDialog';

export function ChallengeList({ close, select, loading, error }: { close: () => void; select: (id: string) => void; loading: boolean; error: string }) {
  const { page, offset, error: listError, change, reload } = useChallengePage();
  const [difficulty, setDifficulty] = useState<Difficulty | 'all'>('all');
  const groups = page ? groupedChallenges(page) : [];
  const visibleGroups = difficulty === 'all' ? groups : groups.filter(group => group.level === difficulty);
  return <ChallengeDialog title="Desafios" close={close} wide>
    <div className="challenge-list-status"><span>Escolha um exercício</span><span>{page ? `${page.total} desafios` : listError ? '' : 'Carregando…'}</span></div>
    {page && page.items.length > 0 && <div className="challenge-list-filters" role="group" aria-label="Filtrar desafios por dificuldade">
      {(['all', ...difficultyLevels] as const).map(level => <button type="button" key={level} data-difficulty={level} aria-pressed={difficulty === level} onClick={() => setDifficulty(level)}>{level === 'all' ? 'Todos' : difficultyLabels[level]}</button>)}
    </div>}
    {error && <p className="ws-notice" role="alert">{error}</p>}
    {loading && <p role="status" className="challenge-loading">Consultando enunciado…</p>}
    <div className="challenge-list-body">
      {listError ? <div role="alert"><p>{listError}</p><button onClick={reload}>Tentar novamente</button></div> : !page ? <p role="status">Carregando desafios…</p> : page.items.length === 0 ? <p className="ws-empty">Nenhum desafio ativo nesta página.</p> : <>
        {visibleGroups.length === 0 && <p className="ws-empty">Nenhum desafio deste nível nesta página.</p>}
        {visibleGroups.map(group => <section className="challenge-list-group" data-difficulty={group.level} key={group.level} aria-label={`Desafios de nível ${group.label.toLowerCase()}`}>
          <div className="challenge-list-group-heading"><h3>{group.label}</h3><span>{group.items.length} {group.items.length === 1 ? 'desafio' : 'desafios'}</span></div>
          <ol className="challenge-rows" start={group.items[0].position}>{group.items.map(item => <li key={item.id}>
            <button type="button" onClick={() => select(item.id)} aria-label={`Abrir desafio ${item.title}, nível ${group.label.toLowerCase()}`}><span className="challenge-row-number">{String(item.position).padStart(2, '0')}</span><span className="challenge-row-title">{item.title}</span></button>
          </li>)}</ol>
        </section>)}
      </>}
    </div>
    {page && page.total > challengePageSize && <footer><button disabled={offset === 0} onClick={() => change(Math.max(0, offset - challengePageSize))}>Anterior</button><span>{page.items.length ? `${offset + 1}–${offset + page.items.length}` : '0'} nesta página</span><button disabled={offset + challengePageSize >= page.total} onClick={() => change(offset + challengePageSize)}>Próxima</button></footer>}
  </ChallengeDialog>;
}
