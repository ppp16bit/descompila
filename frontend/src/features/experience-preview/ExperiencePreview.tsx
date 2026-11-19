import { useEffect, useRef, useState, type CSSProperties } from 'react';
import type { EditorView } from '@codemirror/view';
import { CodeEditor, type CodeLocation } from '../editor/CodeEditor';
import { InputsEditor } from '../execution/InputsEditor';
import { useExecution } from '../execution/useExecution';
import { resultLabel, stages } from '../execution/results';
import { LocalProfile } from '../profile/LocalProfile';
import { useAccount } from '../access/AccountProvider';
import { LocalBoard } from '../board/LocalBoard';
import { RoomChat } from '../chat/RoomChat';
import { createExecutionPayload, inputValues, type ProgramInput } from '../../execution';
import { ConsolePreview } from './ConsolePreview';
import { ChallengePreview } from './ChallengePreview';
import { ChallengeCatalog } from './ChallengeCatalog';
import { useChallenges } from '../challenges/useChallenges';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import type { Challenge, TestCase } from '../challenges/api';
import { useEvaluation } from '../challenges/useEvaluation';
import { ResultPreview, TestsPreview, type ResultTab } from './ResultPreview';
import { ExecutionSteps } from './ExecutionSteps';
import { useRoom } from '../rooms/useRoom';
import { RoomEntry, RoomHeader, RoomNotice } from '../rooms/RoomControls';
import { RoomHistoryDialog } from '../rooms/RoomHistoryDialog';
import { RoomWorkspaceExecution } from '../rooms/RoomWorkspaceExecution';
import type { ExecutionTab } from '../execution/ExecutionPanel';
import { snapshotChanges } from '../execution/snapshot';
import '../rooms/rooms.css';
import { PreviewIcon as Icon } from './PreviewIcon';
import { initialSource, type Mode } from './model';
import './experience.css';
import '../../styles/miasma-workspace.css';
import { useWorkspaceLayout, type LayoutPreset, type RailMotion } from '../workspace-layout/useWorkspaceLayout';
import { LayoutMenu } from '../workspace-layout/LayoutMenu';
import { Divider } from '../workspace-layout/Divider';
import { DockHandle, DockTargets } from '../workspace-layout/DockControls';
import { defaultLayout, type PanelId } from '../workspace-layout/model';
import { useLayoutPreference } from '../workspace-layout/useLayoutPreference';
import type { LayoutPreference } from '../workspace-layout/preferences';
import { panelIds } from '../workspace-layout/motion';
import '../workspace-layout/workspace-layout.css';

export default function ExperiencePreview() {
  const account = useAccount()?.session?.user;
  const [collapsed, setCollapsed] = useState(true), [mode, setMode] = useState<Mode>('free');
  const [contextOpen, setContextOpen] = useState(false), [list, setList] = useState(false);
  const [challengePosition, setChallengePosition] = useState<number | null>(null);
  const requestedChallenge = useRef<{id:string;position:number} | null>(null), activeChallenge = useRef<Challenge | null>(null);
  const [source, setSource] = useState(initialSource), [inputs, setInputs] = useState<ProgramInput[]>([]);
  const [customTests, setCustomTests] = useState<TestCase[]>([]);
  const { state: run, session: execution } = useExecution();
  const evaluation = useEvaluation();
  const [tab, setTab] = useState<ResultTab>('Console'), [consoleOpen, setConsoleOpen] = useState(false);
  const [diagnosticsOpen, setDiagnosticsOpen] = useState(false);
  const [menu, setMenu] = useState(false), [boardOpen, setBoardOpen] = useState(false), [chatOpen, setChatOpen] = useState(false);
  const room = useRoom();
  const [entry, setEntry] = useState<'create' | 'join' | null>(null);
  const [history, setHistory] = useState<'live' | 'owned' | null>(null);
  const [endConfirm, setEndConfirm] = useState(false);
  const [roomSource, setRoomSource] = useState('');
  const [sharedTab, setSharedTab] = useState<ExecutionTab>('Saída');
  const liveRoom = mode === 'room' && !!room.state.membership;
  const connected = liveRoom && room.state.connection === 'Conectado';
  const roomRunning = liveRoom && (room.state.status?.state === 'running' || room.state.status?.state === 'cancelling');
  const changes = snapshotChanges(run.snapshot, source, inputValues(inputs));
  const waiting = run.result?.error?.code === 'input_exhausted' && !changes.source && !changes.inputs;
  const previousRoomRun = useRef<string | null>(null);
  const [railWidth, setRailWidth] = useState(56);
  const [railAnimated, setRailAnimated] = useState(false);
  const [railMotion, setRailMotion] = useState<RailMotion | null>(null);
  const railElement = useRef<HTMLElement>(null);
  const [testsOpen, setTestsOpen] = useState(false);
  const hiddenPanels: PanelId[] = [];
  if (!contextOpen) hiddenPanels.push('context');
  if (!consoleOpen) hiddenPanels.push('console');
  if (!testsOpen) hiddenPanels.push('tests');
  if (!diagnosticsOpen) hiddenPanels.push('diagnostics');
  if (!boardOpen) hiddenPanels.push('board');
  if (!chatOpen || mode !== 'room') hiddenPanels.push('chat');
  const layout = useWorkspaceLayout(hiddenPanels, railMotion);
  const layoutStorage = useLayoutPreference(account?.id, mode, {
    version: 1, preset: layout.preset, tree: layout.tree, hiddenPanels, railWidth,
  }, applySavedLayout);
  const expanded = layout.consoleExpanded;
  const [location, setLocation] = useState<CodeLocation | null>(null);
  const editor = useRef<EditorView | null>(null), inputID = useRef(1), menuBox = useRef<HTMLDivElement>(null);
  const executeButton = useRef<HTMLButtonElement>(null);
  const challenges = useChallenges(applyChallenge);
  const challenge = mode === 'challenge' ? challenges.state.selected : null;
  const tests = challenge ? [...challenge.testCases, ...customTests] : [];
  const isBusy = liveRoom ? roomRunning : run.phase === 'running' || evaluation.state.phase === 'running';
  const result = liveRoom ? room.state.execution.result : run.result;
  const stale = liveRoom ? room.state.execution.snapshot?.source !== roomSource : changes.source;
  const diagnostics = result && !stale ? stages.map(([key, label]) => ({label, issues: result[key]})) : [];
  const diagnosticCount = diagnostics.reduce((total, group) => total + group.issues.length, 0);
  const outcomes = evaluation.state.outcomes;
  const phase = waiting ? 'waiting' : run.phase === 'local_cancelled' ? 'cancelled'
    : run.phase === 'finished' && !run.result?.succeeded ? 'error' : run.phase;
  const phaseLabel = waiting ? 'Aguardando entrada' : run.result ? resultLabel(run.result)
    : run.phase === 'running' ? 'Executando' : run.phase === 'local_cancelled' ? 'Consulta cancelada' : 'Execução interrompida';
  const tabs: ResultTab[] = mode === 'challenge' ? ['Console', 'Entradas', 'Testes', 'Resultado', 'Passo a passo'] : ['Console', 'Entradas', 'Passo a passo'];
  function togglePanel(panel: PanelId) {
    const open = !layout.visible(panel);
    layout.customize();
    if (panel === 'context') setContextOpen(open);
    if (panel === 'console') setConsoleOpen(open);
    if (panel === 'tests') setTestsOpen(open);
    if (panel === 'diagnostics') { if (liveRoom) { setSharedTab('Diagnósticos'); setConsoleOpen(true); } else setDiagnosticsOpen(open); }
    if (panel === 'board') setBoardOpen(open);
    if (panel === 'chat' && mode === 'room') setChatOpen(open);
  }
  function applyVisibility(hidden: PanelId[]) {
    setContextOpen(!hidden.includes('context'));
    setConsoleOpen(!hidden.includes('console'));
    setTestsOpen(!hidden.includes('tests'));
    setDiagnosticsOpen(!hidden.includes('diagnostics'));
    setBoardOpen(!hidden.includes('board'));
    setChatOpen(!hidden.includes('chat') && mode === 'room');
  }
  function applySavedLayout(saved: LayoutPreference | null) {
    const hidden: PanelId[] = saved?.hiddenPanels ?? ['console', 'tests', 'diagnostics', 'board', 'chat'];
    if (!saved && mode === 'free') hidden.push('context');
    layout.restore(saved?.preset ?? 'default', saved?.tree ?? defaultLayout(), hidden);
    applyVisibility(hidden);
    const roomForEditor = window.innerWidth <= 700 ? 48 : 200;
    const width = Math.max(56, Math.min(saved?.railWidth ?? 56, window.innerWidth - roomForEditor));
    setRailMotion(null); setRailAnimated(false); setRailWidth(width); setCollapsed(width < 120);
  }
  function chooseLayout(preset: LayoutPreset) {
    const customHidden = layout.choose(preset);
    if (customHidden) { applyVisibility(customHidden); return; }
    if (preset === 'focus') return;
    setContextOpen(preset !== 'tests' && (mode !== 'free' || preset !== 'default') &&
      (preset !== 'default' || !matchMedia('(max-width: 1000px)').matches));
    setConsoleOpen(preset === 'tests' || preset === 'room');
    setTestsOpen(preset === 'tests' || preset === 'challenge');
    setDiagnosticsOpen(false);
    setBoardOpen(false);
    setChatOpen(preset === 'room' && mode === 'room');
  }
  function restoreLayout() {
    chooseLayout('default');
    changeRailWidth(56);
  }
  function dockHandle(panel: PanelId) { return <DockHandle panel={panel} onDrag={layout.setDragging}/>; }
  function changeRailWidth(width: number) {
    const canvas = layout.root.current!, rail = railElement.current!;
    setRailMotion({ canvasWidth: canvas.clientWidth, startWidth: rail.getBoundingClientRect().width,
      targetWidth: width, header: parseFloat(canvas.style.getPropertyValue('--dock-header')),
      footer: parseFloat(canvas.style.getPropertyValue('--dock-footer')), viewportWidth: window.innerWidth });
    setRailAnimated(true);
    setCollapsed(width < 120);
    setRailWidth(width);
  }
  function toggleRail() {
    const reserved = window.innerWidth <= 700 ? 48 : 200;
    changeRailWidth(collapsed ? Math.min(208, Math.max(120, window.innerWidth - reserved)) : 56);
  }
  useEffect(() => {
    if (collapsed) return;
    const outside = (event: PointerEvent) => {
      if (window.innerWidth <= 700 && !railElement.current?.contains(event.target as Node)) changeRailWidth(56);
    };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [collapsed]);
  useEffect(() => {
    if (room.state.membership) { setEntry(null); setRoomSource(room.session.doc?.getText('source').toString() ?? ''); }
    else previousRoomRun.current = null;
  }, [room.state.membership?.participantId, room.state.generation]);
  useEffect(() => {
    const text = room.session.doc?.getText('source');
    if (!text) return;
    const receive = () => setRoomSource(text.toString());
    receive(); text.observe(receive);
    return () => text.unobserve(receive);
  }, [room.state.membership?.participantId, room.state.generation]);
  useEffect(() => {
    const id = room.state.status?.id;
    if (!liveRoom || !id || previousRoomRun.current === id) return;
    previousRoomRun.current = id;
    setConsoleOpen(true); setSharedTab('Saída');
  }, [liveRoom, room.state.status?.id]);
  useEffect(() => {
    if (!menu) return;
    const outside = (e: PointerEvent) => { if (!menuBox.current?.contains(e.target as Node)) setMenu(false); };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [menu]);
  useEffect(() => {
    const escape = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing || document.querySelector('dialog[open]')) return;
      if (menu) { setMenu(false); menuBox.current?.querySelector('button')?.focus(); }
      else if (!collapsed && window.innerWidth <= 700) { changeRailWidth(56); railElement.current?.querySelector<HTMLButtonElement>('.rail-toggle')?.focus(); }
      else if (diagnosticsOpen) { setDiagnosticsOpen(false); editor.current?.focus(); }
      else if (chatOpen) { setChatOpen(false); editor.current?.focus(); }
      else if (boardOpen) { setBoardOpen(false); editor.current?.focus(); }
      else if (consoleOpen) { setConsoleOpen(false); executeButton.current?.focus(); }
      else if (contextOpen && matchMedia('(max-width: 1000px)').matches) { setContextOpen(false); }
    };
    document.addEventListener('keydown', escape);
    return () => document.removeEventListener('keydown', escape);
  }, [menu, diagnosticsOpen, chatOpen, boardOpen, consoleOpen, contextOpen, collapsed]);
  function showBoard(open: boolean) { layout.customize(); setBoardOpen(open); if (!open) editor.current?.focus(); }
  function showChat(open: boolean) { layout.customize(); setChatOpen(open); if (!open) editor.current?.focus(); }
  function reset() { execution.invalidate(); evaluation.clear(); setDiagnosticsOpen(false); setLocation(null); }
  function changeMode(value: Mode) { challenges.selection.cancel(); requestedChallenge.current=null; layout.customize(); setMode(value); setBoardOpen(false); setChatOpen(false); setContextOpen(value !== 'free'); setConsoleOpen(false); setList(false); setMenu(false); reset(); }
  function start(kind: 'run' | 'example' | 'test' | 'submit' = 'run') {
    if (isBusy || (mode === 'room' && !liveRoom)) return;
    const evaluating = kind === 'test' || kind === 'submit';
    if ((evaluating || kind === 'example') && !challenge) return;
    if (kind === 'submit' && challenge?.status !== 'active') return;
    layout.customize();
    setMenu(false); setDiagnosticsOpen(false); setLocation(null); setConsoleOpen(true);
    setTab(evaluating ? 'Resultado' : 'Console');
    if (matchMedia('(max-width: 1000px)').matches) setContextOpen(false);
    if (liveRoom) { setSharedTab('Saída'); void room.session.execute(); return; }
    if (evaluating && challenge) {
      execution.invalidate();
      void evaluation.evaluate(challenge.id, source, tests, kind === 'submit');
    } else {
      evaluation.clear();
      const next = kind === 'example' && challenge
        ? (challenge.testCases[0]?.inputs ?? []).map(value => ({ id: inputID.current++, value })) : inputs;
      if (next !== inputs) setInputs(next);
      void execution.run(createExecutionPayload(source, next));
    }
  }
  function cancel() {
    if (liveRoom) void room.session.cancel();
    else if (evaluation.state.phase === 'running') evaluation.cancel();
    else execution.cancel();
  }
  function provideInput(value: string) {
    if (!waiting) return;
    const next = [...inputs, { id: inputID.current++, value }];
    setInputs(next);
    void execution.run(createExecutionPayload(source, next));
  }
  function editInputs(items: ProgramInput[]) {
    setInputs(items);
    if (run.phase === 'running') execution.invalidate();
  }
  function addTest(item: TestCase) {
    setCustomTests(items => [...items, item]);
    evaluation.clear();
  }
  function locate(line: number, column = 1) { if (stale) return; showBoard(false); setDiagnosticsOpen(false); setLocation({ line, column, key: Date.now() }); if (matchMedia('(max-width: 700px)').matches) setConsoleOpen(false); }
  function locateParticipant(position: number) {
    const view = editor.current;
    if (!view) return;
    const safe = Math.min(Math.max(0, position), view.state.doc.length);
    const line = view.state.doc.lineAt(safe);
    showBoard(false);
    if (matchMedia('(max-width: 700px)').matches) setContextOpen(false);
    setLocation({line:line.number, column:safe-line.from+1, key:Date.now()});
  }
  function editCode(value: string) {
    setLocation(null);
    if (liveRoom) { setRoomSource(value); return; }
    setSource(value);
    if (run.phase === 'running') execution.invalidate();
    evaluation.clear();
  }
  function dock(panel: PanelId, target: PanelId, edge: 'left' | 'right' | 'top' | 'bottom') {
    layout.dock(panel, target, edge);
    for (const id of [panel, target]) {
      if (id === 'context') setContextOpen(true);
      if (id === 'console') setConsoleOpen(true);
      if (id === 'tests') setTestsOpen(true);
      if (id === 'diagnostics') setDiagnosticsOpen(true);
      if (id === 'board') setBoardOpen(true);
      if (id === 'chat' && mode === 'room') setChatOpen(true);
    }
  }
  function openCatalog() { challenges.selection.cancel(); setList(true); }
  function closeCatalog() { challenges.selection.cancel(); requestedChallenge.current=null; setList(false); }
  function selectChallenge(id: string, position: number) {
    requestedChallenge.current={id,position};
    void challenges.selection.select(id);
  }
  function applyChallenge(challenge: Challenge) {
    const position=requestedChallenge.current?.id===challenge.id ? requestedChallenge.current.position : null;
    const previous=activeChallenge.current;
    const unchanged=previous && (['id','title','description','initialSource','updatedAt'] as const).every(key=>previous[key]===challenge[key]) && JSON.stringify(previous.testCases)===JSON.stringify(challenge.testCases);
    if (mode !== 'challenge') changeMode('challenge');
    if (!unchanged || mode !== 'challenge') {
      if (mode === 'challenge') reset();
      setConsoleOpen(false);
      setCustomTests([]);
    }
    activeChallenge.current=challenge;
    layout.customize(); setChallengePosition(position); setList(false); setContextOpen(true);
    // Selecting a statement never replaces the student's code.
  }
  return <div className={`learn-app workspace-app workspace-personalizable ${collapsed ? 'rail-collapsed' : ''}`} data-resizing={layout.resizing} data-rail-animated={railAnimated} style={{ '--workspace-rail-width': `${railWidth}px` } as CSSProperties}>
    <a className="learn-skip" href="#learning-editor">Ir para o editor</a>
    <aside ref={railElement} className="learn-rail" aria-label="Navegação principal">
      <div className="learn-rail-content">
      <a href="/" className="learn-brand" aria-label="Caminho, página inicial"><span className="brand-mark">.cam</span></a>
      <button className="rail-toggle" onClick={toggleRail} aria-label={collapsed ? 'Expandir navegação' : 'Recolher navegação'} aria-expanded={!collapsed} title={collapsed ? 'Expandir navegação' : 'Recolher navegação'}><Icon name="sidebar"/><span>Recolher</span></button>
      <nav>{([{ id: 'free', label: 'Espaço livre', icon: 'code' }, { id: 'challenge', label: 'Desafios', icon: 'challenge' }, { id: 'room', label: 'Sala ao vivo', icon: 'people' }] as const).map(item => <button key={item.id} title={item.label} aria-label={item.label} aria-current={mode === item.id ? 'page' : undefined} onClick={() => item.id === 'challenge' ? openCatalog() : changeMode(item.id)}><Icon name={item.icon}/><span>{item.label}</span></button>)}
      </nav>
      </div>
      <div className="rail-bottom-controls">
        <a className="rail-home" href="/" aria-label="Home, página inicial" title="Home"><Icon name="home"/><span>Home</span></a>
        <LayoutMenu placement="rail" icon={<Icon name="layout"/>} selected={layout.preset} choose={chooseLayout} reset={restoreLayout} shown={layout.visible} toggle={togglePanel} dock={dock} storage={layoutStorage} available={panelIds.filter(id => mode === 'room' || id !== 'chat')}/>
        <div className="rail-profile"><LocalProfile expanded={!collapsed}/></div>
      </div>
    <Divider label="Largura da navegação" axis="horizontal" value={railWidth / 320} style={{ right: -3, top: 0, bottom: 0, width: 6 }} onResizing={layout.setResizing} onChange={(delta, start) => {
      const reserved = window.innerWidth <= 700 ? 48 : 200;
      const width = Math.max(56, Math.min(320, window.innerWidth - reserved, start * 320 + delta));
      setRailMotion(null); setRailAnimated(false); setRailWidth(width); setCollapsed(width < 120);
    }}/>
    </aside>
    <main className="learn-main">
      <div ref={layout.root} style={layout.style} data-layout={layout.preset} data-layout-ready={layout.ready} data-focus={layout.focus} data-compact-editor={layout.compactEditor} className={`learn-layout ${contextOpen ? 'context-is-open' : ''}`}>
        {mode !== 'room' && <ChallengePreview open={layout.visible('context')} tools={dockHandle('context')} close={() => setContextOpen(false)} openList={openCatalog} challenge={challenges.state.selected} position={challengePosition}/>}
        {mode === 'room' && <aside className={`learn-context glass ${layout.visible('context') ? 'is-open' : ''}`} aria-label="Sala ao vivo" inert={!layout.visible('context')}>
          <header className="context-heading">{dockHandle('context')}<span><Icon name="people"/> Sala ao vivo</span>
            <button className="icon-button" onClick={() => setContextOpen(false)} aria-label="Recolher sala"><Icon name="sidebar"/></button>
          </header>
          <div className="context-scroll"><div className="room-live-context">{room.state.membership ? <>
            <RoomHeader session={room.session} onLocate={locateParticipant} onHistory={() => setHistory('live')}
              onEnd={account && room.state.room?.ownerUserId === account.id ? () => setEndConfirm(true) : undefined}/>
            <RoomNotice session={room.session}/>
            <button className="secondary-button" onClick={() => {setConsoleOpen(true);setSharedTab('Entradas');}}>Entradas e execução</button>
          </> : <>
            <h2>Criar ou entrar</h2><p className="quiet-note">Compartilhe o código e programe junto.</p>
            <div className="room-entry-actions">
              <button className="primary-button" onClick={() => setEntry('create')}>Criar sala<Icon name="arrow"/></button>
              <button className="secondary-button" onClick={() => setEntry('join')}>Entrar com um código</button>
              {account && <button className="secondary-button" onClick={() => setHistory('owned')}>Minhas salas</button>}
            </div>
          </>}</div></div>
        </aside>}
        <section className={`learning-stage ${expanded && consoleOpen ? 'console-expanded' : ''}`} aria-label="Ambiente de aprendizagem">
          <header className="learn-editor-bar"><div className="file-identity">{dockHandle('editor')}{mode !== 'free' && <button className="icon-button" title="Abrir enunciado ou sala" aria-label="Alternar painel lateral" aria-expanded={layout.visible('context')} onClick={() => togglePanel('context')}><Icon name="sidebar"/></button>}<button className="file-tab is-active" onClick={() => showBoard(false)}><Icon name="code"/>main.cam</button>{(mode === 'room' || boardOpen) && <button className={`file-tab ${layout.visible('board') ? 'is-active' : ''}`} aria-expanded={layout.visible('board')} onClick={() => showBoard(!layout.visible('board'))}>Lousa</button>}</div><div className="learn-execute-actions">
            {diagnosticCount > 0 && <button className="diagnostic-trigger icon-button" aria-label="Abrir diagnóstico de execução" title="Abrir diagnósticos da execução" onClick={() => { if(liveRoom){setSharedTab('Diagnósticos');setConsoleOpen(true);}else{setDiagnosticsOpen(true);setContextOpen(false);} }}><Icon name="alert"/><span>{diagnosticCount}</span></button>}
            {mode === 'room' && <button className="icon-button" aria-label="Abrir chat" title="Chat da sala" aria-expanded={layout.visible('chat')} onClick={() => showChat(!layout.visible('chat'))}><Icon name="chat"/></button>}
            {isBusy ? <button className="primary-button run-button" onClick={cancel}><Icon name="stop"/>Cancelar</button> : <button className="primary-button run-button" ref={executeButton} disabled={mode === 'room' && (!liveRoom || !room.session.canExecute())} title={mode === 'room' && !connected ? 'Crie ou entre na sala para começar' : 'Executar código'} onClick={() => start()}><Icon name="play"/>Executar</button>}
            <div className="run-menu" ref={menuBox}><button className="icon-button" aria-label="Mais ações" aria-expanded={menu} onClick={() => setMenu(v => !v)}><Icon name="dots"/></button>{menu && <div className="actions-popover glass"><span className="eyebrow">Ações da execução</span>{mode === 'room' ? <>
                <button onClick={() => {setConsoleOpen(true);setSharedTab('Entradas');setMenu(false);}}>Entradas compartilhadas</button>
                <button onClick={() => {setConsoleOpen(true);setSharedTab('Saída');setMenu(false);}}>Ver resultado</button>
              </> : <>
                <button onClick={() => {setConsoleOpen(true);setTab('Entradas');setMenu(false);}}>Entradas</button>
                {challenge && <>
                  <button disabled={isBusy} onClick={() => start('example')}><Icon name="play"/>Executar exemplo</button>
                  <button disabled={isBusy} onClick={() => start('test')}><Icon name="check"/>Testar solução</button>
                  <button disabled={isBusy || challenge.status !== 'active'} onClick={() => start('submit')}>Enviar solução</button>
                </>}
                {diagnosticCount > 0 && <button onClick={() => {setDiagnosticsOpen(true);setMenu(false);}}>Diagnósticos</button>}
                <button onClick={() => {reset();setMenu(false);}}>Limpar saída</button>
                <button disabled={isBusy} onClick={() => start()}><Icon name="reset"/>Reiniciar execução</button>
              </>}</div>}</div>
          </div></header>
          <div className="learn-editor-body"><div id="learning-editor" className="learn-code-area"><div className="editor-note"><span className="editor-language">Caminho</span><span>Um lugar para transformar ideias em código.</span></div><CodeEditor key={liveRoom ? `room-${room.state.membership!.participantId}-${room.state.generation}` : 'individual'} initialSource={source} emptyHint="# Bem-vindo! <3" onChange={editCode} location={location} viewRef={editor} collaboration={liveRoom && room.session.doc && room.session.provider ? {doc:room.session.doc,provider:room.session.provider} : undefined} readOnly={liveRoom && (room.state.blocked || room.state.closed)}/></div>{!liveRoom && run.phase!=='idle'&&<div className="editor-bottomline"><span><span className={`state-dot phase-${phase}`}/>{phaseLabel}</span></div>}</div>
          <section className={`bottom-console glass ${layout.visible('console') ? 'is-open' : ''}`} aria-label="Painel de execução" aria-hidden={!layout.visible('console')} inert={!layout.visible('console')}>
            {liveRoom ? <RoomWorkspaceExecution session={room.session} source={roomSource} tab={sharedTab} setTab={setSharedTab} tools={dockHandle('console')} close={() => setConsoleOpen(false)} locate={locate}/> : <>
            <header className="console-header">{dockHandle('console')}<div className="bottom-tabs" role="tablist" aria-label="Resultados da execução">{tabs.map(item => <button role="tab" key={item} aria-selected={item === tab} tabIndex={item === tab ? 0 : -1} onKeyDown={e => { if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return; e.preventDefault(); const next = tabs[(tabs.indexOf(item) + (e.key === 'ArrowRight' ? 1 : tabs.length - 1)) % tabs.length]; setTab(next); e.currentTarget.parentElement?.querySelector<HTMLButtonElement>(`[data-tab="${next}"]`)?.focus(); }} data-tab={item} onClick={() => setTab(item)}>{item === 'Console' && <Icon name="terminal"/>}{item}{item === 'Resultado' && outcomes.length > 0 && <span className="tab-count">{outcomes.filter(item => item.status === 'passed').length}/{evaluation.state.total}</span>}</button>)}</div><div className="console-window-actions"><button className="icon-button" aria-label={expanded ? 'Reduzir console' : 'Expandir console'} onClick={() => {
              layout.expandConsole(!expanded);
              if (!expanded) { setContextOpen(false); setTestsOpen(false); setDiagnosticsOpen(false); setBoardOpen(false); setChatOpen(false); }
            }}><Icon name={expanded ? 'collapse' : 'expand'}/></button><button className="icon-button" aria-label="Recolher console" onClick={() => { setConsoleOpen(false); executeButton.current?.focus(); }}><Icon name="close"/></button></div></header>
            <div className="bottom-content" role="tabpanel" aria-label={tab}>{tab === 'Console' && <ConsolePreview run={run} provideInput={waiting ? provideInput : undefined}/>}
              {tab === 'Entradas' && <InputsEditor inputs={inputs} nextID={() => inputID.current++} onChange={editInputs}/>}
              {tab === 'Passo a passo' && <ExecutionSteps events={run.result?.events ?? []} locate={stale ? undefined : locate}/>}
              {tab === 'Testes' && <TestsPreview key={challenge?.id} tests={tests} onAdd={challenge ? addTest : undefined}/>}
              {tab === 'Resultado' && <ResultPreview evaluation={evaluation.state}/>}
            </div>
            <footer className="console-footer">{changes.source && <span className="execution-stale">O código mudou após esta execução.</span>}{changes.inputs && <span className="execution-stale">As entradas foram alteradas após esta execução.</span>}{run.snapshot && <details><summary>Ver código executado</summary><pre>{run.snapshot.source}</pre></details>}</footer></>}
          </section>
          <footer className="learn-stage-footer"><button className="text-button" aria-expanded={layout.visible('console')} onClick={() => togglePanel('console')}><Icon name="terminal"/>{layout.visible('console') ? 'Recolher console' : 'Abrir console'}<span className={`state-dot phase-${phase}`}/></button>{challenge ? <div><button className="text-button" disabled={isBusy} onClick={() => start('example')}>Executar exemplo</button><button className="secondary-button" disabled={isBusy} onClick={() => start('test')}>Testar solução <Icon name="check"/></button><button className="text-button submit-action" disabled={isBusy || challenge.status !== 'active'} onClick={() => start('submit')}>Enviar solução <Icon name="arrow"/></button></div> : mode === 'room' && <span className="quiet-note">{connected ? 'Sala conectada' : 'Sala desconectada'}</span>}</footer>
        </section>
        <section className="workspace-board" aria-label="Painel da lousa" hidden={!layout.visible('board')} inert={!layout.visible('board')}>
          <LocalBoard hidden={!layout.visible('board')} tools={dockHandle('board')} close={() => showBoard(false)}/>
        </section>
        <div className="preview-chat workspace-chat" hidden={!layout.visible('chat')} inert={!layout.visible('chat')}>
          <RoomChat key={room.state.membership?.participantId} membership={room.state.membership} hidden={!layout.visible('chat')} offline={!connected} online={room.state.room?.participants.filter(item => item.connected).length} tools={dockHandle('chat')} close={() => showChat(false)}/>
        </div>
        <section className="workspace-tests glass" aria-label="Painel de testes" hidden={!layout.visible('tests')}>
          <header className="context-heading">{dockHandle('tests')}<span>Testes</span><button className="icon-button" aria-label="Recolher testes" onClick={() => setTestsOpen(false)}><Icon name="close"/></button></header>
          <div className="context-scroll"><TestsPreview key={challenge?.id} tests={tests} onAdd={challenge ? addTest : undefined}/></div>
        </section>
        <aside className="learn-diagnostics glass" aria-label="Diagnósticos" hidden={!layout.visible('diagnostics')}>
          <header className="context-heading">{dockHandle('diagnostics')}<span><Icon name="alert"/>Diagnósticos</span><button className="icon-button" aria-label="Fechar diagnósticos" onClick={() => { setDiagnosticsOpen(false); editor.current?.focus(); }}><Icon name="close"/></button></header><div className="context-scroll">{diagnosticCount === 0 && <p className="quiet-note">{result && stale ? 'O código mudou. Execute novamente para atualizar os diagnósticos.' : 'Nenhum diagnóstico nesta execução.'}</p>}
            {diagnostics.map(group => group.issues.length > 0 && <section key={group.label} aria-label={group.label}>
              <h3 className="eyebrow">{group.label}</h3>
              {group.issues.map((item, index) => <article key={index}><p>{item.message}</p>
                {item.line > 0 && <button className="text-button" onClick={() => locate(item.line, item.column)}>Linha {item.line}, coluna {item.column}<Icon name="arrow"/></button>}
              </article>)}
            </section>)}</div>
        </aside>
        {layout.geometry.dividers.map(divider => <Divider key={divider.id} dividerId={divider.id} label={`Divisória ${divider.id}`} axis={divider.axis} value={divider.ratio}
          style={{ left:divider.rect.x, top:divider.rect.y, width:divider.rect.width, height:divider.rect.height }} onResizing={layout.setResizing}
          onChange={(delta, start) => layout.resize(divider.id, start + delta / Math.max(1, (divider.axis === 'horizontal' ? divider.bounds.width : divider.bounds.height) - 6))}/>)}
        {layout.dragging && <div className="workspace-drop-layer">{Object.entries(layout.geometry.panels).map(([id, rect]) => id !== layout.dragging && <div key={id} style={{position:'absolute',left:rect!.x,top:rect!.y,width:rect!.width,height:rect!.height}}><DockTargets target={id as PanelId} onDock={(target, edge) => dock(layout.dragging!, target, edge)}/></div>)}</div>}
      </div>
    </main>
    {entry && !room.state.membership && <RoomEntry session={room.session} initialCreate={entry === 'create'}
      close={() => {room.session.cancelEntry();setEntry(null);}}/>}
    {history === 'owned' && account && <RoomHistoryDialog key={account.id} close={() => setHistory(null)}/>}
    {history === 'live' && room.state.membership && <RoomHistoryDialog key={room.state.membership.participantId}
      initial={{roomId:room.state.membership.roomId, token:room.state.membership.resumeToken, title:room.state.room?.title}}
      close={() => setHistory(null)}/>}
    {endConfirm && account && <ChallengeDialog title="Encerrar sala" close={() => setEndConfirm(false)}>
      <div className="workspace-resources">
        <p>A sala será encerrada para todos. O histórico continuará disponível.</p>
        {room.state.message && <p role="alert">{room.state.message}</p>}
        <div className="resource-actions">
          <button onClick={() => setEndConfirm(false)}>Cancelar</button>
          <button className="primary-button" disabled={room.state.busy} onClick={() => {
            void room.session.end().then(done => { if (done) setEndConfirm(false); });
          }}>Encerrar sala</button>
        </div>
      </div>
    </ChallengeDialog>}
    {list && <ChallengeCatalog selectedId={challenges.state.selected?.id ?? null} choose={selectChallenge} close={closeCatalog} loading={challenges.state.loading} error={challenges.state.error}/>}
  </div>;
}
