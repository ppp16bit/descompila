import { useState } from 'react';
import { useAccount } from '../access/AccountProvider';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import type { Role, RoomSession } from './session';
import './room-entry.css';

export function RoomEntry({ session, close, initialCreate = false }: {
  session: RoomSession; close: () => void; initialCreate?: boolean;
}) {
  const [create, setCreate] = useState(initialCreate);
  const [name, setName] = useState('');
  const [role, setRole] = useState<Role>('aluno');
  const [code, setCode] = useState('');
  const access = useAccount();
  const user = access?.session?.user;
  const state = session.getSnapshot();
  const busy = state.busy || access?.checking;

  return <ChallengeDialog title={create ? 'Criar uma sala' : 'Entrar em uma sala'} close={close}>
    <form className="room-form" onSubmit={event => {
      event.preventDefault();
      if (!busy) void session.enter(user?.name ?? name, user?.role ?? role, create ? undefined : code);
    }}>
      {state.message && <p className="room-error" role="alert">{state.message}</p>}
      <label>Seu nome
        <input autoComplete="nickname" required readOnly={!!user} value={user?.name ?? name} onChange={event => setName(event.target.value)}/>
      </label>
      <label>Identificação visual
        <select disabled={!!user} value={user?.role ?? role} onChange={event => setRole(event.target.value as Role)}>
          <option value="aluno">Aluno</option>
          <option value="professor">Professor</option>
        </select>
      </label>
      {!create && <label>Código da sala
        <input required value={code} onChange={event => setCode(event.target.value)} placeholder="Código de acesso"/>
      </label>}
      <button className="room-primary" disabled={busy}>{state.busy ? 'Conectando…' : create ? 'Criar sala' : 'Entrar'}</button>
      <button type="button" disabled={state.busy} onClick={() => setCreate(!create)}>{create ? 'Entrar com um código' : 'Criar uma sala'}</button>
    </form>
  </ChallengeDialog>;
}
