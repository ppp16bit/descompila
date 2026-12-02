import type { Challenge } from './api';
import { difficultyLabels } from './difficulty';
import { ChallengeVisual } from '../experience-preview/ChallengeVisual';
export function ChallengeStatement({ challenge, close, openList }: { challenge: Challenge; close: () => void; openList: () => void }) {
  return <aside className="challenge-statement" aria-label="Enunciado do desafio">
    <header><h2>Desafios</h2><button onClick={close} aria-label="Fechar enunciado">×</button></header>
    <div className="challenge-statement-body"><span className="challenge-statement-difficulty" data-difficulty={challenge.difficulty}>{difficultyLabels[challenge.difficulty]}</span><h3>{challenge.title}</h3>{challenge.status === 'archived' && <p className="ws-help">Desafio arquivado.</p>}<h4>Enunciado</h4><p className="challenge-description">{challenge.description}</p>
      <ChallengeVisual key={`${challenge.id}:${challenge.updatedAt}`} cases={challenge.testCases} examples={challenge.examples} visualization={challenge.visualization}/>
      <button className="challenge-all" onClick={openList}>Todos os desafios</button>
    </div>
  </aside>;
}
