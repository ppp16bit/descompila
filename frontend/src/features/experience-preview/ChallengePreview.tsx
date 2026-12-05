import { PreviewIcon as Icon } from './PreviewIcon';
import { lazy, type ReactNode } from 'react';
import { DeferredPanel } from '../../components/ui/DeferredPanel';
import type { Challenge } from '../challenges/api';
import { difficultyLabels } from '../challenges/difficulty';
import './challenge-preview.css';

const ChallengeVisual = lazy(async () => ({ default: (await import('./ChallengeVisual')).ChallengeVisual }));

export function ChallengePreview({ id, open, closeButton, openList, challenge, position, tools, exampleIndex, onExampleChange }: {
  id: string;
  tools?: ReactNode; closeButton: ReactNode;
  open: boolean; openList: () => void;
  challenge: Challenge | null; position: number | null;
  exampleIndex?: number; onExampleChange?: (index: number) => void;
}) {
  return <aside id={id} className={`learn-context glass ${open ? 'is-open' : ''}`} aria-label="Enunciado" aria-hidden={!open} inert={!open}>
    <header className="context-heading challenge-statement-heading">
      {tools}
      <span><Icon name="book"/>Enunciado</span>
      <button className="icon-button" onClick={openList} aria-label="Lista de desafios" title="Lista de desafios"><Icon name="challenge"/></button>
      {closeButton}
    </header>
    <div className="context-scroll">
      {challenge ? <>
        <div className="challenge-kicker" data-difficulty={challenge.difficulty}>
          {position !== null && <span className="eyebrow">Desafio {String(position).padStart(2, '0')}</span>}
          <span className="challenge-difficulty">{difficultyLabels[challenge.difficulty]}</span>
        </div>
        <h1>{challenge.title}</h1>
        <p className="challenge-description challenge-api-description">{challenge.description}</p>
        <DeferredPanel visible={open} fallback={<p className="quiet-note" role="status">Carregando exemplo…</p>}>
          <ChallengeVisual key={`${challenge.id}:${challenge.updatedAt}`} cases={challenge.testCases} examples={challenge.examples} visualization={challenge.visualization}
            visible={open} exampleIndex={exampleIndex} onExampleChange={onExampleChange}/>
        </DeferredPanel>
      </> : <div className="challenge-unselected">
        <p>Nenhum desafio selecionado.</p>
        <button className="secondary-button" onClick={openList}><Icon name="challenge"/>Escolher desafio</button>
      </div>}
    </div>
  </aside>;
}
