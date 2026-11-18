import type { ReactNode } from 'react';
import { ExecutionPanel, type ExecutionTab } from '../execution/ExecutionPanel';
import { snapshotChanges } from '../execution/snapshot';
import type { RoomSession } from './session';
import './room-workspace.css';

export function RoomWorkspaceExecution({ session, source, tab, setTab, locate, close, tools }: {
  session: RoomSession; source: string; tab: ExecutionTab; setTab: (tab: ExecutionTab) => void;
  locate: (line: number, column: number) => void; close: () => void; tools?: ReactNode;
}) {
  const state = session.getSnapshot();
  const changes = snapshotChanges(state.execution.snapshot, source, state.draft.items.map(item => item.value));
  async function provideInput(value: string) {
    const current = session.getSnapshot();
    const restart = current.execution.result?.error?.code === 'input_exhausted';
    session.editInputs([...current.draft.items, {id:session.nextInputID(), value}]);
    await session.saveInputs();
    if (restart && session.canExecute()) void session.execute();
  }
  return <div className="room-workspace-execution">
    <div className="room-execution-caption">{tools}<span role="status">{state.status ?
      `${state.status.state === 'cancelling' ? 'Cancelando…' : state.status.state === 'running' ? 'Executando…' : 'Última execução'} · ${state.status.participantName}` : 'Execução da sala'}</span></div>
    {changes.source && <p className="execution-stale" role="status">O código mudou após esta execução. Consulte o snapshot abaixo.</p>}
    {changes.inputs && <p className="execution-stale">As entradas foram alteradas após esta execução.</p>}
    <ExecutionPanel shared state={state.execution} inputs={state.draft.items} onInputs={session.editInputs}
      nextID={session.nextInputID} tab={tab} setTab={setTab} locate={locate} close={close}
      cancel={() => void session.cancel()} positionsAvailable={!changes.source} provideInput={value => void provideInput(value)}
      controls={<div className="shared-input-controls">
        <span>{state.draft.conflict ? 'Outra pessoa alterou as entradas. Seu rascunho foi preservado.' : state.draft.dirty ? 'Alterações ainda não compartilhadas' : 'Entradas compartilhadas'}</span>
        <button disabled={state.busy || !state.draft.dirty || state.closed} onClick={() => void session.saveInputs()}>Compartilhar entradas</button>
        {state.draft.conflict && <button onClick={() => void session.reloadInputs()}>Descartar rascunho e recarregar entradas</button>}
      </div>}
      participants={<ul className="room-result-participants">{state.room?.participants.map(item => <li key={item.participantId}>{item.name}{item.participantId === state.membership?.participantId ? ' · Você' : ''}{item.connected ? '' : ' · desconectado'}</li>)}</ul>}
    />
  </div>;
}
