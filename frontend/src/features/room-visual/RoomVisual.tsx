import { LocalBoard } from '../board/LocalBoard';
import { useState } from 'react';
import { ChallengeDialog } from '../challenges/ChallengeDialog';

// Isolated visual states, never a collaboration connection or a simulated API.
export function useRoomVisual() {
  const state = new URLSearchParams(location.search).get('visual') ?? '';
  const [dialog, setDialog] = useState(['join', 'create', 'invalid', 'create-error', 'closed'].includes(state) ? state : '');
  const [board, setBoard] = useState(['board', 'upload', 'media'].includes(state));
  const [upload, setUpload] = useState(state === 'upload');
  const room = ['chat', 'board', 'upload', 'media', 'offline', 'readonly', 'closed'].includes(state);
  return { dialog, setDialog, board, setBoard, upload, setUpload, room, media: state === 'media', offline: state === 'offline', readonly: state === 'readonly' };
}
type Visual = ReturnType<typeof useRoomVisual>;
export function RoomDialog({ visual: v }: { visual: Visual }) {
  if (!v.dialog) return null;
  if (v.dialog === 'closed') return <ChallengeDialog title="Sala encerrada" close={() => v.setDialog('')}><div className="room-form"><p>Esta sala não está mais disponível.</p><button className="room-primary" onClick={() => { location.href = '/workspace'; }}>Voltar ao editor</button></div></ChallengeDialog>;
  const create = v.dialog === 'create' || v.dialog === 'create-error';
  return <ChallengeDialog title={create ? 'Criar uma sala' : 'Entrar em uma sala'} close={() => v.setDialog('')}><div className="room-form">
    {v.dialog === 'create-error' && <p className="room-error" role="alert">Não foi possível criar a sala. Verifique sua conexão e tente de novo.</p>}
    {create && <label>Nome da sala<input placeholder="Aula de condicionais" /></label>}
    <label>{create ? 'Código de acesso' : 'Código da sala'}<input readOnly={create} placeholder={create ? '—' : 'ex.: K7P2-9XQA'} aria-invalid={v.dialog === 'invalid'} /></label>
    {v.dialog === 'invalid' && <p className="room-error" role="alert">Não encontramos uma sala com esse código. Confira e tente de novo.</p>}
    <p className="ws-help">{create ? 'Compartilhe este código para os alunos entrarem.' : 'Peça o código ao professor da turma.'}</p>
    <button className="room-primary" disabled>{v.dialog === 'create-error' ? 'Tentar de novo' : create ? 'Criar sala' : 'Entrar'}</button>
    <button onClick={() => v.setDialog(create ? 'join' : 'create')}>{create ? 'Entrar com um código' : 'Criar uma sala'}</button>
  </div></ChallengeDialog>;
}
export const RoomVisual = { Board: LocalBoard };
