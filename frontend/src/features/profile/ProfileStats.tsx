import { useId } from 'react';
import { useResource } from '../../lib/api/useResource';
import { personalProgress } from '../progress/api';
import { difficultyLabels, difficultyLevels } from '../challenges/difficulty';

export function ProfileStats({ accountId }: { accountId: string }) {
  const id = useId();
  const progress = useResource(accountId, signal => personalProgress(accountId, signal));
  const summary = progress.value;
  const solved = summary?.solvedChallengeCount;
  const ratio = summary && summary.challengeCount > 0 ? summary.solvedChallengeCount / summary.challengeCount : 0;
  return <div className="profile-stats">
    <section className="profile-stats-summary" aria-labelledby={`${id}-results`}>
      <h3 id={`${id}-results`}>Desafios</h3>
      <div className="profile-stats-overview">
        <div className="profile-progress" aria-label={summary ? `${solved} de ${summary.challengeCount} desafios resolvidos` : 'Quantidade de desafios resolvidos indisponível'}>
          <svg className="profile-progress-ring" viewBox="0 0 120 120" aria-hidden="true">
            <circle cx="60" cy="60" r="51" />
            {ratio > 0 && <circle className="profile-progress-completed" cx="60" cy="60" r="51" pathLength="100"
              strokeDasharray={`${ratio * 100} 100`} transform="rotate(-90 60 60)" />}
          </svg>
          <div className="profile-progress-value"><strong aria-hidden="true">{solved ?? '—'}</strong><span>Resolvidos</span></div>
        </div>
        <dl className="profile-stats-metrics">
          {difficultyLevels.map(level => {
            const value = summary?.byDifficulty?.[level];
            return <div key={level} data-difficulty={level}><dt>{difficultyLabels[level]}</dt>
              <dd aria-label={value ? `${value.solved} de ${value.total} desafios resolvidos` : 'Não disponível'}>
                {value ? `${value.solved}/${value.total}` : '—'}
              </dd>
            </div>;
          })}
        </dl>
      </div>
      {progress.loading && <p className="profile-stats-empty" role="status">Carregando progresso…</p>}
      {progress.error && <p className="profile-stats-empty" role="alert">{progress.error} <button onClick={progress.retry}>Tentar novamente</button></p>}
    </section>
  </div>;
}
