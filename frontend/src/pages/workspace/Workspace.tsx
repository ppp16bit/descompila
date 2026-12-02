import { useEffect, useRef, useState, type CSSProperties } from 'react';
import type { EditorView } from '@codemirror/view';
import { useRoom } from '../../features/rooms/useRoom';
import { RoomEntry, RoomHeader, RoomNotice } from '../../features/rooms/RoomControls';
import '../../features/rooms/rooms.css';
import type {LocalProfileValue} from '../../features/profile/LocalProfile';
import {RoomChat} from '../../features/chat/RoomChat';
import {Icon} from '../../components/ui/Icon';
import { Sidebar } from '../../components/layout/Sidebar';
import { CodeEditor, type CodeLocation } from '../../features/editor/CodeEditor';
import { ExecutionPanel, type ExecutionTab } from '../../features/execution/ExecutionPanel';
import { snapshotChanges } from '../../features/execution/snapshot';
import { useExecution } from '../../features/execution/useExecution';
import {panelForIncomingExecution,type WorkspacePanel} from './panels';
import { hasDiagnostics, isWaitingForInput, resultLabel } from '../../features/execution/results';
import { inputValues, type ProgramInput } from '../../execution';
import { useChallenges } from '../../features/challenges/useChallenges';
import { useEvaluation } from '../../features/challenges/useEvaluation';
import type { TestCase } from '../../features/challenges/api';
import { ChallengeList } from '../../features/challenges/ChallengeList';
import { ChallengeStatement } from '../../features/challenges/ChallengeStatement';
import { ChallengeWorkbench } from '../../features/challenges/ChallengeWorkbench';
import { RoomVisual, RoomDialog, useRoomVisual } from '../../features/room-visual/RoomVisual';
import '../../features/room-visual/room-visual.css';
import '../../styles/tokens.css';
import './workspace.css';
import '../../features/challenges/challenges.css';
import '../../styles/reference.css';
import '../../styles/miasma-workspace.css';

export const initialSource = '# <3';
export default function Workspace() {
  const visual = useRoomVisual();
  const room = useRoom();
  const [profile,setProfile]=useState<LocalProfileValue>({name:'',role:'aluno'});
  const [section, setSection] = useState<'free' | 'challenge' | 'room'>('free');
  const challengeMode = section === 'challenge';
  const live = section === 'room' && !!room.state.membership;
  const roomTools = live && !room.state.closed;
  const [entryOpen,setEntryOpen]=useState(false);
  const [source, setSource] = useState(initialSource);
  const [roomCode,setRoomCode]=useState('');
  const [inputs, setInputs] = useState<ProgramInput[]>([]);
  const [traceOutputLine, setTraceOutputLine] = useState<number | undefined>();
  const inputID = useRef(1);
  const initializedRooms=useRef(new Set<string>());
  const [collapsed, setCollapsed] = useState(true);
  const [panel,setPanel]=useState<WorkspacePanel>('none');
  const [boardChat, setBoardChat] = useState(false);
  const boardOpen = roomTools && panel === 'board';
  const chatOpen = roomTools && (panel === 'chat' || (boardOpen && boardChat));
  useEffect(() => {
    if (!roomTools && (panel === 'board' || panel === 'chat')) {
      setPanel('none');
      setBoardChat(false);
    }
  }, [roomTools, panel]);
  useEffect(() => {
    if (chatOpen) document.querySelector<HTMLTextAreaElement>('.room-chat textarea')?.focus();
  }, [chatOpen]);
  const autoResultTab=useRef(false);
  const activePanel=useRef(panel);activePanel.current=panel;
  const panelOpen=panel==='execution';
  function returnToEditor(){autoResultTab.current=false;setBoardChat(false);setPanel('none');requestAnimationFrame(()=>{if(activePanel.current==='none')viewRef.current?.focus();});}
  function setPanelOpen(value:boolean|((open:boolean)=>boolean)){autoResultTab.current=false;const open=typeof value==='function'?value(panelOpen):value;if(open)setPanel('execution');else returnToEditor();}
  function toggleBoard() {
    if (!roomTools) return;
    autoResultTab.current = false;
    if (panel === 'board') {
      returnToEditor();
      return;
    }
    setBoardChat(panel === 'chat');
    setPanel('board');
  }
  function toggleChat() {
    if (!roomTools) return;
    autoResultTab.current = false;
    if (panel === 'board') {
      setBoardChat(value => !value);
      return;
    }
    if (panel === 'chat') returnToEditor();
    else setPanel('chat');
  }
  const [panelWidth, setPanelWidth] = useState(372);
  const [tab, setTab] = useState<ExecutionTab>('Console');
  const [location, setLocation] = useState<CodeLocation | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const area = useRef<HTMLDivElement>(null);
  const { state: individualState, session } = useExecution();
  const evaluation = useEvaluation();
  const [customTests, setCustomTests] = useState<TestCase[]>([]);
  const state = live ? room.state.execution : individualState;
  const activeInputs = live ? room.state.draft.items : inputs;
  const changes = snapshotChanges(state.snapshot, live ? roomCode : source, challengeMode ? undefined : inputValues(activeInputs));
  const waiting = isWaitingForInput(state) && !changes.source && !changes.inputs;
  const evaluating = challengeMode && evaluation.state.phase === 'running';
  const running = state.phase === 'running' || evaluating;
  function cancel() {
    if (live) void room.session.cancel();
    else if (evaluating) evaluation.cancel();
    else session.cancel();
  }
  useEffect(()=>{session.invalidate();setLocation(null);setStatementOpen(false);if(live){setProfile({name:room.state.membership!.name,role:room.state.role});setEntryOpen(false);setPanelOpen(false);}},[room.state.membership?.participantId]);
  useEffect(()=>{if(live && room.state.status)setPanel(panelForIncomingExecution);},[live, room.state.status?.id]);
  const [listOpen, setListOpen] = useState(false);
  const [statementOpen, setStatementOpen] = useState(false);
  const { state: challenges, selection } = useChallenges(() => {
    setSection('challenge');
    session.invalidate(); setLocation(null); setInputs([]);
    setStatementOpen(true); setListOpen(false); setPanelOpen(true); setTab('Casos de teste');
  });
  const challenge = challengeMode ? challenges.selected : null;
  useEffect(() => {
    evaluation.clear();
    setCustomTests([]);
  }, [challenge?.id]);
  useEffect(()=>{
    function escape(e:KeyboardEvent){if(e.key!=='Escape'||e.defaultPrevented||e.isComposing||document.querySelector('dialog[open]'))return;if(panel!=='none'){e.preventDefault();returnToEditor();}}
    document.addEventListener('keydown',escape);return()=>document.removeEventListener('keydown',escape);
  },[panel]);
  useEffect(()=>{document.querySelectorAll<HTMLDetailsElement>('.room-options[open],.room-participants[open]').forEach(menu=>{menu.open=false;});if(panel==='none')return;const target=panel==='board'?'.local-board [data-tool][aria-pressed=true]':panel==='chat'?'.room-chat textarea':'#execution-panel [role=tab][aria-selected=true]';document.querySelector<HTMLElement>(target)?.focus();},[panel]);
  useEffect(()=>{setRoomCode(room.session.doc?.getText('source').toString()??'');},[room.state.membership?.participantId,room.state.generation]);
  useEffect(()=>{const membership=room.state.membership;if(!membership||!room.state.creator||room.state.connection!=='Conectado'||initializedRooms.current.has(membership.roomId))return;initializedRooms.current.add(membership.roomId);const text=room.session.doc?.getText('source');if(text&&text.length===0)text.insert(0,initialSource);},[room.state.membership?.participantId,room.state.connection]);
  function openList() { selection.cancel(); setListOpen(true); }
  function closeList() { selection.cancel(); setListOpen(false); }
  function openRoom() {
    setSection('room');
    setStatementOpen(false);
    if (!live) {
      returnToEditor();
      if (!room.state.membership) setEntryOpen(true);
      return;
    }
    const menu = document.querySelector<HTMLDetailsElement>('.room-options');
    if (menu) { menu.open = true; menu.querySelector('summary')?.focus(); }
  }
  useEffect(() => {
    if (state.result && panel === 'execution' && autoResultTab.current) {
      setTab(!isWaitingForInput(state) && hasDiagnostics(state.result) ? 'Diagnósticos' : 'Console');
      autoResultTab.current = false;
    }
  }, [state.result]);
  const resize = (value: number) => setPanelWidth(Math.max(280, Math.min(560, (area.current?.clientWidth ?? 900) - 400, value)));
  function locateParticipant(position:number) {
    const view=viewRef.current;
    if(!view || position<0 || position>view.state.doc.length)return;
    const line=view.state.doc.lineAt(position);
    returnToEditor();
    setLocation({line:line.number,column:position-line.from+1,key:Date.now()});
  }
  function invalidate() { session.invalidate(); evaluation.clear(); setLocation(null); }
  function changeCustomTests(tests: TestCase[]) {
    evaluation.clear();
    setCustomTests(tests);
  }
  function evaluateChallenge(submitting: boolean) {
    if (!challenge || running || (submitting && challenge.status !== 'active')) return;
    session.invalidate();
    setLocation(null);
    setTraceOutputLine(undefined);
    setPanelOpen(true);
    setTab('Resultado');
    void evaluation.evaluate(challenge.id, source, customTests, submitting);
  }
  function execute() {
    if (challenge) { evaluateChallenge(false); return; }
    setTraceOutputLine(undefined);
    setPanelOpen(true);
    setTab('Console');
    autoResultTab.current = true;
    if (live) void room.session.execute();
    else void session.run({ source, inputs: inputValues(inputs) });
  }
  function runExample(values: string[], destination: 'Console' | 'Passo a passo' = 'Console', outputLine?: number) {
    if (running) return;
    setTraceOutputLine(destination === 'Passo a passo' ? outputLine : undefined);
    setPanelOpen(true);
    setTab(destination);
    void session.run({ source, inputs: values });
  }
  async function provideInput(value: string) {
    if (!waiting || !state.snapshot) return false;
    if (live) {
      const runID = room.state.status?.id;
      if (!runID || !await room.session.provideInput(value, runID)) return false;
    } else {
      if (!challenge) setInputs([...inputs, { id: inputID.current++, value }]);
      void session.run({ source: state.snapshot.source, inputs: [...state.snapshot.inputs, value] });
    }
    setTab('Console');
    return true;
  }
  const sharedControls = live && <div className="shared-input-controls"><span>{room.state.draft.conflict ? 'Entradas alteradas por outra pessoa. Seu rascunho foi preservado.' : room.state.draft.dirty ? 'Entradas não compartilhadas' : 'Entradas compartilhadas'}</span><button disabled={room.state.busy || !room.state.draft.dirty || room.state.closed} onClick={()=>void room.session.saveInputs()}>Compartilhar entradas</button>{room.state.draft.conflict && <button onClick={()=>void room.session.reloadInputs()}>Descartar rascunho e recarregar entradas</button>}{room.state.status && <span className="shared-run-status" role="status">{room.state.status.state==='cancelling'?'Cancelando…':room.state.status.state==='running'?'Executando…':state.result ? resultLabel(state.result) : 'Finalizando…'} · {room.state.status.participantName}</span>}</div>;
  return <div className="workspace-app">
    <Sidebar collapsed={collapsed} onToggle={() => setCollapsed(value => !value)} onChallenges={openList} onEditor={() => {setSection('free');setTab('Console');setStatementOpen(false);returnToEditor();}} challengeActive={challengeMode || listOpen} onRoom={openRoom} roomActive={section === 'room' || visual.room} />
    <main className="ws-main">
      <header className="ws-heading" hidden><div><h1>Editor</h1><span>Seu espaço para experimentar Caminho</span></div><span className="ws-local">Execução individual</span></header>
      <div className="ws-body" data-panel-open={panelOpen} style={{ '--panel-width': `${panelWidth}px` } as CSSProperties}>
        {statementOpen && challenges.selected && <ChallengeStatement challenge={challenges.selected} close={() => setStatementOpen(false)} openList={openList} />}
        <div className="ws-editing-area" ref={area}>
        <section className="ws-editor-pane" aria-label="Editor de código">
          <div className="ws-editor-toolbar"><div className="ws-file-tabs"><button className="ws-file-tab" onClick={returnToEditor} aria-label="Voltar ao editor" aria-pressed={!boardOpen}>main.cam</button>{roomTools && <button onClick={toggleBoard} aria-pressed={boardOpen}>Lousa</button>}</div><div className="ws-run-actions">
            {section !== 'room' && challenges.selected && !statementOpen && <button onClick={() => {setSection('challenge');setTab('Casos de teste');setStatementOpen(true);}}>Enunciado</button>}
            {live && <RoomHeader session={room.session} profile={profile} onLocate={locateParticipant} />}
            {!live && visual.room && (visual.readonly || visual.offline) && <span className="ws-preview-label">{visual.readonly ? 'Somente leitura' : 'Reconectando…'}</span>}
            {roomTools && <button aria-label="Abrir chat" aria-expanded={chatOpen} onClick={toggleChat}><Icon name="chat"/></button>}
            {running && <button onClick={cancel}>{live ? 'Cancelar execução' : evaluating ? 'Cancelar testes' : 'Cancelar requisição'}</button>}
            <button aria-label="Abrir diagnósticos" title="Diagnósticos" onClick={()=>{autoResultTab.current=false;setPanel('execution');setTab('Diagnósticos');}}>!</button>
            <div className="ws-split-button"><button onClick={execute} title={live && !room.session.canExecute() ? 'Conecte-se, compartilhe as entradas e aguarde a execução atual.' : challenge ? 'Executar os casos do desafio' : 'Executar código'} disabled={live ? !room.session.canExecute() : running}><span aria-hidden="true">▶</span> {running ? 'Executando…' : 'Executar'}</button><button aria-label={panelOpen ? 'Recolher painel de execução' : 'Abrir painel de execução'} aria-expanded={panelOpen} aria-controls="execution-panel" onClick={() => setPanelOpen(value => !value)}>⌄</button></div>
          </div></div>
          {live && <RoomNotice session={room.session} />}{!live && visual.offline && <div className="room-connection" role="status">Conexão perdida. Tentando reconectar… <button disabled>Tentar novamente</button></div>}
          <div className="ws-code-container" hidden={boardOpen}><CodeEditor key={live ? `room-${room.state.generation}` : 'individual'} collaboration={live && room.session.doc && room.session.provider ? {doc:room.session.doc,provider:room.session.provider} : undefined} readOnly={live && (room.state.blocked || room.state.closed)} initialSource={source} viewRef={viewRef} onChange={value => { if(!live){invalidate(); setSource(value);} else {setRoomCode(value);setLocation(null);} }} location={location} /></div>
          {roomTools && <RoomVisual.Board key={room.state.membership?.participantId}
            membership={room.state.membership ?? undefined} connected={room.state.connection === 'Conectado'}
            provider={room.session.provider ?? undefined}
            hidden={!boardOpen} media={visual.media} upload={visual.upload} setUpload={visual.setUpload} />}
          <footer className="ws-editor-status"><span>{state.phase === 'running' ? 'Executando…' : state.result ? resultLabel(state.result) : state.phase === 'local_cancelled' ? 'Requisição cancelada neste navegador' : 'Pronto para executar'}</span><span>4 espaços · UTF-8</span></footer>
        </section>
        {panelOpen && <div className="ws-resizer" role="separator" aria-label="Largura do painel de execução" aria-orientation="vertical" aria-valuemin={280} aria-valuemax={560} aria-valuenow={panelWidth} tabIndex={0}
          onKeyDown={e => { if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') { e.preventDefault(); resize(panelWidth + (e.key === 'ArrowLeft' ? 20 : -20)); } }}
          onPointerDown={e => { e.currentTarget.setPointerCapture(e.pointerId); }} onPointerMove={e => { if (e.currentTarget.hasPointerCapture(e.pointerId)) resize(area.current!.getBoundingClientRect().right - e.clientX); }} />}
        <aside className="ws-execution-pane" id="execution-panel" hidden={!panelOpen} aria-label="Painel de execução">
          {live && changes.source && <p className="ws-notice" role="status">O código mudou após esta execução. Abra Console para conferir o código usado.</p>}
          <ExecutionPanel
            traceOutputLine={!live && challengeMode ? traceOutputLine : undefined}
            challengeContent={challenge && <ChallengeWorkbench key={challenge.id} challenge={challenge} custom={customTests}
              setCustom={changeCustomTests} evaluation={evaluation.state} submit={() => evaluateChallenge(true)}
              tab={tab} runExample={runExample} executionBusy={individualState.phase === 'running'}/>}
            continuation={waiting && state.snapshot && (!live || room.state.status?.id) ? {
              snapshot: state.snapshot, submit: provideInput, disabled: live && !room.session.canExecute(),
            } : undefined}
            controls={sharedControls} positionsAvailable={!changes.source} shared={live}
            state={live && tab === 'Console' && room.state.message ? { ...state, message: room.state.message } : state}
            inputs={activeInputs} onInputs={challenge ? undefined : items => { if(live)room.session.editInputs(items);else{invalidate(); setInputs(items);} }} nextID={live ? room.session.nextInputID : () => inputID.current++} tab={tab} setTab={value=>{autoResultTab.current=false;setTab(value);}} cancel={cancel} close={() => setPanelOpen(false)} locate={(line, column) => { if(live && state.snapshot?.source!==room.session.doc?.getText('source').toString())return; if(panel==='board')setPanel('none');setLocation({ line, column, key: Date.now() }); if (matchMedia('(max-width: 900px)').matches) setPanelOpen(false); }}
            sourceChanged={changes.source} inputsChanged={changes.inputs}/>
        </aside>
        </div>
        {roomTools && <RoomChat key={room.state.membership?.participantId} membership={room.state.membership} online={room.state.room?.participants.filter(p=>p.connected).length} hidden={!chatOpen} offline={room.state.connection!=='Conectado'} close={()=>{if(boardOpen)setBoardChat(false);else returnToEditor();}}/>}
      </div>
      <button className="ws-mobile-switch" onClick={() => setPanelOpen(value => !value)}>{panelOpen ? 'Voltar ao código' : 'Entradas e resultado'}</button>
    </main>
    {entryOpen && !live && <RoomEntry profile={profile} session={room.session} close={()=>{room.session.cancelEntry();setEntryOpen(false);}} />}
    <RoomDialog visual={visual} />
    {listOpen && <ChallengeList close={closeList} select={id => void selection.select(id)} loading={challenges.loading} error={challenges.error} />}

  </div>;
}
