import type { ReactNode, RefObject } from 'react';
import type { EditorView } from '@codemirror/view';
import { ExecutionPanel, type ExecutionTab } from '../execution/ExecutionPanel';
import { isWaitingForInput } from '../execution/results';
import { snapshotChanges } from '../execution/snapshot';
import type { RoomSession } from './session';
import './room-workspace.css';

export function RoomWorkspaceExecution({ session, source, tab, setTab, locate, close, tools, visible, editor }: {
  session: RoomSession; source: string; tab: ExecutionTab; setTab: (tab: ExecutionTab) => void;
  visible?: boolean; editor?: RefObject<EditorView | null>;
  locate: (line: number, column: number) => void; close: () => void; tools?: ReactNode;
}) {
  const state = session.getSnapshot();
  const execution = state.execution;
  const changes = snapshotChanges(execution.snapshot, source, state.draft.items.map(item => item.value));
  const waitingFor = isWaitingForInput(execution) ? state.status?.id : undefined;
  const continuation = waitingFor && execution.snapshot && !changes.source && !changes.inputs ? {
    snapshot: execution.snapshot, submit: (value: string) => session.provideInput(value, waitingFor),
    disabled: !session.canExecute(),
  } : undefined;
  return <div className="room-workspace-execution">
    <div className="room-execution-caption">{tools}<span role="status">{state.status ?
      `${state.status.state === 'cancelling' ? 'Cancelando…' : state.status.state === 'running' ? 'Executando…' : 'Última execução'} · ${state.status.participantName}` : 'Execução da sala'}</span></div>
    {tab !== 'Console' && tab !== 'Passo a passo' && changes.source && <p className="execution-stale" role="status">O código mudou após esta execução. Abra Console para conferir o código usado.</p>}
    {tab !== 'Console' && changes.inputs && <p className="execution-stale">As entradas foram alteradas após esta execução.</p>}
    <ExecutionPanel state={tab === 'Console' && state.message ? { ...execution, message: state.message } : execution}
      inputs={state.draft.items} onInputs={session.editInputs}
      nextID={session.nextInputID} tab={tab} setTab={setTab} locate={locate} close={close}
      cancel={() => void session.cancel()} positionsAvailable={!changes.source} continuation={continuation}
      visible={visible} traceEditor={editor} sourceChanged={changes.source} inputsChanged={changes.inputs}
      controls={<div className="shared-input-controls">
        <span>{state.draft.conflict ? 'Outra pessoa alterou as entradas. Seu rascunho foi preservado.' : state.draft.dirty ? 'Alterações ainda não compartilhadas' : 'Entradas compartilhadas'}</span>
        <button disabled={state.busy || !state.draft.dirty || state.closed} onClick={() => void session.saveInputs()}>Compartilhar entradas</button>
        {state.draft.conflict && <button onClick={() => void session.reloadInputs()}>Descartar rascunho e recarregar entradas</button>}
      </div>}
    />
  </div>;
}
