import { useState } from 'react';
import { ResourcePager } from '../../components/ui/ResourcePager';
import { useResource } from '../../lib/api/useResource';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import { readMessages } from '../chat/roomMessages';
import { resultLabel, stages } from '../execution/results';
import { executionHistory, historicalExecution, ownedRooms, type RoomTarget } from './history';
import '../../styles/workspace-resources.css';

const roomStates = { open: 'Aberta', closed: 'Encerrada', expired: 'Expirada', interrupted: 'Interrompida' };
const executionStates = { finished: 'Finalizada', running: 'Em andamento', cancelling: 'Cancelando', interrupted: 'Interrompida' };

function date(value: string) {
  return new Date(value).toLocaleString('pt-BR', { dateStyle: 'short', timeStyle: 'short' });
}

function ExecutionDetails({ target, selected, back }: { target: RoomTarget; selected: string; back: () => void }) {
  const resource = useResource(selected, signal => historicalExecution(target, selected, signal));
  const value = resource.value;
  const result = value?.result;
  return <div className="resource-snapshot">
    <button onClick={back}>Voltar às execuções</button>
    {resource.loading && <p role="status">Carregando execução…</p>}
    {resource.error && <p role="alert">{resource.error} <button onClick={resource.retry}>Tentar novamente</button></p>}
    {value && <>
      <h3>{value.status.participantName} · {date(value.status.createdAt)}</h3>
      <p>{result ? resultLabel(result) : executionStates[value.status.state]}</p>
      <details><summary>Código executado</summary><pre>{value.snapshot.source}</pre></details>
      <details><summary>Entradas usadas</summary>
        {value.snapshot.inputs.length ? <ol>{value.snapshot.inputs.map((input, index) => <li key={index}><pre>{input || '(entrada vazia)'}</pre></li>)}</ol> : <p>Sem entradas.</p>}
      </details>
      {result && <>
        <h3>Saída</h3><pre>{result.output || '(saída vazia)'}</pre>
        {stages.map(([key, label]) => result[key].length > 0 && <section key={key}>
          <h3>{label}</h3>
          {result[key].map((item, index) => <p key={index}>Linha {item.line}, coluna {item.column} · {item.message}</p>)}
        </section>)}
      </>}
    </>}
  </div>;
}

function History({ target }: { target: RoomTarget }) {
  const [tab, setTab] = useState<'Execuções' | 'Mensagens'>('Execuções');
  const [offset, setOffset] = useState(0);
  const [cursors, setCursors] = useState([0]);
  const [selected, setSelected] = useState<string | null>(null);
  const cursor = cursors.at(-1)!;
  const executions = useResource(tab === 'Execuções' && !selected ? target.roomId + ':' + offset : null,
    signal => executionHistory(target, offset, signal));
  const messages = useResource(tab === 'Mensagens' ? target.roomId + ':' + cursor : null,
    signal => readMessages(target.roomId, target.token, cursor, 0, signal));
  const resource = tab === 'Execuções' ? executions : messages;
  return <>
    {target.title && <h3>{target.title}</h3>}
    <div className="resource-tabs" aria-label="Histórico da sala">
      {(['Execuções', 'Mensagens'] as const).map(value => <button key={value} onClick={() => setTab(value)} aria-pressed={tab === value}>{value}</button>)}
    </div>
    {tab === 'Execuções' && selected ? <ExecutionDetails target={target} selected={selected} back={() => setSelected(null)}/> : <div className="resource-items">
      {resource.loading && <p role="status">Carregando histórico…</p>}
      {resource.error && <p role="alert">{resource.error} <button onClick={resource.retry}>Tentar novamente</button></p>}
      {executions.value && <>
        {executions.value.items.length ? <ul>{executions.value.items.map(run => <li key={run.id}>
          <button onClick={() => setSelected(run.id)}>{run.participantName} · {date(run.createdAt)}</button><span>{executionStates[run.state]}</span>
        </li>)}</ul> : <p>Nenhuma execução nesta página.</p>}
        <ResourcePager offset={offset} count={executions.value.items.length} change={setOffset}/>
      </>}
      {messages.value && <>
        {messages.value.items.length ? <ol className="chat-messages">{messages.value.items.map(item => <li key={item.id}>
          <div className="chat-message-meta"><strong>{item.participantName}</strong><time dateTime={item.createdAt}>{date(item.createdAt)}</time></div>
          <p>{item.text}</p>
        </li>)}</ol> : <p>Nenhuma mensagem.</p>}
        {(cursors.length > 1 || messages.value.hasMore) && <div className="resource-pager" aria-label="Paginação">
          <button disabled={cursors.length === 1} onClick={() => setCursors(cursors.slice(0, -1))}>Anterior</button>
          <button disabled={!messages.value.hasMore} onClick={() => setCursors([...cursors, messages.value!.nextAfter])}>Próxima</button>
        </div>}
      </>}
    </div>}
  </>;
}

export function RoomHistoryDialog({ initial, close }: { initial?: RoomTarget; close: () => void }) {
  const [target, setTarget] = useState<RoomTarget | undefined>(initial);
  const [offset, setOffset] = useState(0);
  const rooms = useResource(!target ? String(offset) : null, signal => ownedRooms(offset, signal));
  return <ChallengeDialog title={initial ? 'Histórico da sala' : 'Minhas salas'} close={close} wide>
    <div className="workspace-resources">
      {target ? <>
        {!initial && <button onClick={() => setTarget(undefined)}>Voltar às salas</button>}
        <History key={target.roomId} target={target}/>
      </> : <div className="resource-items">
        {rooms.loading && <p role="status">Carregando salas…</p>}
        {rooms.error && <p role="alert">{rooms.error} <button onClick={rooms.retry}>Tentar novamente</button></p>}
        {rooms.value && <>
          {rooms.value.items.length ? <ul>{rooms.value.items.map(room => <li key={room.roomId}>
            <button onClick={() => setTarget(room)}>{room.title || 'Sala de ' + date(room.createdAt)}</button>
            <span>{roomStates[room.state]}</span>
          </li>)}</ul> : <p>Nenhuma sala nesta página.</p>}
          <ResourcePager offset={offset} count={rooms.value.items.length} change={setOffset}/>
        </>}
      </div>}
    </div>
  </ChallengeDialog>;
}
