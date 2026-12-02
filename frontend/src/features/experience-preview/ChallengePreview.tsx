import { PreviewIcon as Icon } from './PreviewIcon';
import type { ReactNode } from 'react';
import type { Challenge } from '../challenges/api';
import { difficultyLabels } from '../challenges/difficulty';
import { ChallengeVisual } from './ChallengeVisual';
import './challenge-preview.css';

export function ChallengePreview({ open, close, openList, challenge, position, tools }: {
  tools?: ReactNode;
  open: boolean; close: () => void; openList: () => void;
  challenge: Challenge | null; position: number | null;
}) {
  return <aside className={`learn-context glass ${open ? 'is-open' : ''}`} aria-label="Enunciado" aria-hidden={!open} inert={!open}>
    <header className="context-heading challenge-statement-heading">{tools}<span><Icon name="book"/>Enunciado</span><button className="icon-button" onClick={openList} aria-label="Lista de desafios" title="Lista de desafios"><Icon name="challenge"/></button><button className="icon-button" onClick={close} aria-label="Recolher enunciado"><Icon name="sidebar"/></button></header>
    <div className="context-scroll">
      {challenge ? <>
        <div className="challenge-kicker" data-difficulty={challenge.difficulty}>
          {position !== null && <span className="eyebrow">Desafio {String(position).padStart(2, '0')}</span>}
          <span className="challenge-difficulty">{difficultyLabels[challenge.difficulty]}</span>
        </div>
        <h1>{challenge.title}</h1>
        <p className="challenge-description challenge-api-description">{challenge.description}</p>
        <ChallengeVisual key={`${challenge.id}:${challenge.updatedAt}`} cases={challenge.testCases} examples={challenge.examples} visualization={challenge.visualization} visible={open}/>
      </> : <div className="challenge-unselected">
        <p>Nenhum desafio selecionado.</p>
        <button className="secondary-button" onClick={openList}><Icon name="challenge"/>Escolher desafio</button>
      </div>}
    </div>
  </aside>;
}
