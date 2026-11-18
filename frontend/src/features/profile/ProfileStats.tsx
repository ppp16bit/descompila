import { useId } from 'react';

// No user statistics are available yet. Empty indicators deliberately differ from a real zero.
export function ProfileStats() {
  const id = useId();
  return <div className="profile-stats">
    <section className="profile-stats-summary" aria-labelledby={`${id}-results`}>
      <h3 id={`${id}-results`}>Desafios</h3>
      <div className="profile-stats-overview">
        <div className="profile-progress" aria-label="Quantidade de desafios resolvidos indisponível">
          <svg className="profile-progress-ring" viewBox="0 0 120 120" aria-hidden="true">
            <circle cx="60" cy="60" r="51" />
          </svg>
          <div className="profile-progress-value"><strong aria-hidden="true">—</strong><span>Resolvidos</span></div>
        </div>
        <dl className="profile-stats-metrics">
          <div><dt>Desafios resolvidos</dt><dd aria-label="Não disponível">—</dd></div>
          <div><dt>Tentativas</dt><dd aria-label="Não disponível">—</dd></div>
          <div><dt>Aprovação</dt><dd aria-label="Não disponível">—</dd></div>
        </dl>
      </div>
      <p className="profile-stats-empty">Sem resultados disponíveis</p>
    </section>
  </div>;
}
