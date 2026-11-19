import { useId } from 'react';
import { useResource } from '../../lib/api/useResource';
import { personalProgress } from '../progress/api';

export function ProfileStats({ accountId }: { accountId?: string } = {}) {
  const id = useId();
  const progress = useResource(accountId ?? null, signal => personalProgress(signal));
  const summary = progress.value?.summary;
  const solved = summary?.solvedChallengeCount;
  const ratio = summary && summary.challengeCount > 0 ? solved! / summary.challengeCount : 0;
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
          {([
            ['Desafios resolvidos', solved],
            ['Tentativas', summary?.counts.attemptCount],
            ['Tentativas aprovadas', summary?.counts.passedAttemptCount],
          ] as const).map(([label, value]) => <div key={label}><dt>{label}</dt>
            <dd aria-label={value === undefined ? 'Não disponível' : undefined}>{value ?? '—'}</dd>
          </div>)}
        </dl>
      </div>
      {progress.loading && <p className="profile-stats-empty" role="status">Carregando progresso…</p>}
      {progress.error && <p className="profile-stats-empty" role="alert">{progress.error} <button onClick={progress.retry}>Tentar novamente</button></p>}
      {!accountId && <p className="profile-stats-empty">Sem resultados disponíveis</p>}
    </section>
  </div>;
}
