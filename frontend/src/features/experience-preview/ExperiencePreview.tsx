import { useEffect, useReducer, useRef, useState, type CSSProperties } from 'react';
import type { EditorView } from '@codemirror/view';
import { CodeEditor, type CodeLocation } from '../editor/CodeEditor';
import { InputsEditor } from '../execution/InputsEditor';
import { LocalProfile } from '../profile/LocalProfile';
import { LocalBoard } from '../board/LocalBoard';
import { LocalChat } from '../chat/LocalChat';
import type { ProgramInput } from '../../execution';
import { ConsolePreview } from './ConsolePreview';
import { ChallengePreview } from './ChallengePreview';
import { ChallengeCatalog } from './ChallengeCatalog';
import { useChallenges } from '../challenges/useChallenges';
import type { Challenge } from '../challenges/api';
import { ResultPreview, type ResultTab } from './ResultPreview';
import { useRoom } from '../rooms/useRoom';
import { RoomEntry, RoomHeader, RoomNotice } from '../rooms/RoomControls';
import { RoomWorkspaceExecution } from '../rooms/RoomWorkspaceExecution';
import type { ExecutionTab } from '../execution/ExecutionPanel';
import { stages } from '../execution/results';
import { snapshotChanges } from '../execution/snapshot';
import '../rooms/rooms.css';
import { PreviewIcon as Icon } from './PreviewIcon';
import { busy, initialCases, initialSource, phaseLabel, idleSimulation, simulationReducer, type Mode, type Scenario } from './model';
import './experience.css';
import '../../styles/miasma-workspace.css';
import { useWorkspaceLayout, type LayoutPreset, type RailMotion } from '../workspace-layout/useWorkspaceLayout';
import { LayoutMenu } from '../workspace-layout/LayoutMenu';
import { Divider } from '../workspace-layout/Divider';
import { DockHandle, DockTargets } from '../workspace-layout/DockControls';
import type { PanelId } from '../workspace-layout/model';
import { panelIds } from '../workspace-layout/motion';
import '../workspace-layout/workspace-layout.css';

// Individual execution retains its visual preview; live rooms use the shared API and CRDT client.
export default function ExperiencePreview() {
  const [collapsed, setCollapsed] = useState(true), [mode, setMode] = useState<Mode>('free');
  const [contextOpen, setContextOpen] = useState(false), [list, setList] = useState(false);
  const [challengePosition, setChallengePosition] = useState<number | null>(null);
  const requestedChallenge = useRef<{id:string;position:number} | null>(null), activeChallenge = useRef<Challenge | null>(null);
  const [source, setSource] = useState(initialSource), [inputs, setInputs] = useState<ProgramInput[]>([]);
  const [tests, setTests] = useState(initialCases), [scenario, setScenario] = useState<Scenario>('success');
  const [run, dispatch] = useReducer(simulationReducer, undefined, () => idleSimulation());
  const [tab, setTab] = useState<ResultTab>('Console'), [consoleOpen, setConsoleOpen] = useState(false);
  const [diagnosticsOpen, setDiagnosticsOpen] = useState(false), [submitted, setSubmitted] = useState(false);
  const [menu, setMenu] = useState(false), [boardOpen, setBoardOpen] = useState(false), [chatOpen, setChatOpen] = useState(false);
  const room = useRoom();
  const [entry, setEntry] = useState<'create' | 'join' | null>(null);
  const [roomSource, setRoomSource] = useState('');
  const [sharedTab, setSharedTab] = useState<ExecutionTab>('Saída');
  const liveRoom = mode === 'room' && !!room.state.membership;
  const connected = liveRoom && room.state.connection === 'Conectado';
  const roomRunning = liveRoom && (room.state.status?.state === 'running' || room.state.status?.state === 'cancelling');
  const mockChanges = snapshotChanges(run.snapshot, source, inputs.map(item => item.value));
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
  const expanded = layout.consoleExpanded;
  const [location, setLocation] = useState<CodeLocation | null>(null);
  const editor = useRef<EditorView | null>(null), inputID = useRef(1), menuBox = useRef<HTMLDivElement>(null);
  const executeButton = useRef<HTMLButtonElement>(null);
  const challenges = useChallenges(applyChallenge);
  const isBusy = liveRoom ? roomRunning : busy(run.phase);
  const diagnosticCount = liveRoom ? room.state.execution.result ? stages.reduce((total, [stage]) => total + room.state.execution.result![stage].length, 0) : 0 : mockChanges.source ? 0 : run.diagnostics.length;
  const tabs: ResultTab[] = mode === 'challenge' ? ['Console', 'Testes', 'Resultado', 'Passo a passo'] : ['Console', 'Entradas', 'Passo a passo'];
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
  function chooseLayout(preset: LayoutPreset) {
    const customHidden = layout.choose(preset);
    if (customHidden) {
      setContextOpen(!customHidden.includes('context'));
      setConsoleOpen(!customHidden.includes('console'));
      setTestsOpen(!customHidden.includes('tests'));
      setDiagnosticsOpen(!customHidden.includes('diagnostics'));
      setBoardOpen(!customHidden.includes('board'));
      setChatOpen(!customHidden.includes('chat') && mode === 'room');
      return;
    }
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
  // A cancellable visual beat, never a program execution. Edits, modes and unmount invalidate it.
  useEffect(() => {
    if (!['running', 'sent'].includes(run.phase)) return;
    const timer = window.setTimeout(() => dispatch({ type: 'advance', id: run.id, tests }), 650);
    return () => window.clearTimeout(timer);
  }, [run.phase, run.id, tests]);
  useEffect(() => { if (run.phase === 'error') { setDiagnosticsOpen(true); setContextOpen(false); } }, [run.phase]);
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
  function reset() { dispatch({ type: 'reset' }); setSubmitted(false); setDiagnosticsOpen(false); setLocation(null); }
  function changeMode(value: Mode) { challenges.selection.cancel(); requestedChallenge.current=null; layout.customize(); setMode(value); setBoardOpen(false); setChatOpen(false); setContextOpen(value !== 'free'); setConsoleOpen(false); setList(false); setMenu(false); reset(); }
  function start(kind: 'example' | 'test' | 'submit' = 'example') {
    if (isBusy || (mode === 'room' && !liveRoom)) return;
    layout.customize();
    setMenu(false); setDiagnosticsOpen(false); setLocation(null); setConsoleOpen(true); setSubmitted(kind === 'submit');
    setTab(kind === 'example' || mode !== 'challenge' ? 'Console' : 'Resultado');
    if (matchMedia('(max-width: 1000px)').matches) setContextOpen(false);
    if (liveRoom) { setSharedTab('Saída'); void room.session.execute(); }
    else dispatch({ type: 'start', mode, scenario, source, inputs: inputs.map(item => item.value), multipleReads: true });
  }
  function locate(line: number, column = 1) { if(liveRoom ? room.state.execution.snapshot?.source !== roomSource : mockChanges.source)return; showBoard(false); setDiagnosticsOpen(false); setLocation({ line, column, key: Date.now() }); if (matchMedia('(max-width: 700px)').matches) setConsoleOpen(false); }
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
    if (busy(run.phase)) reset();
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
      setTests(challenge.testCases.map((item,index)=>({id:index+1,inputs:[...item.inputs],expected:item.expectedOutput})));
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
      <nav>{([{ id: 'free', label: 'Espaço livre', icon: 'code' }, { id: 'challenge', label: 'Desafios', icon: 'challenge' }, { id: 'room', label: 'Sala ao vivo', icon: 'people' }] as const).map(item => <button key={item.id} title={item.label} aria-label={item.label} aria-current={mode === item.id ? 'page' : undefined} onClick={() => item.id === 'challenge' ? openCatalog() : changeMode(item.id)}><Icon name={item.icon}/><span>{item.label}</span></button>)}</nav>
      </div>
      <div className="rail-bottom-controls">
        <a className="rail-home" href="/" aria-label="Home, página inicial" title="Home"><Icon name="home"/><span>Home</span></a>
        <LayoutMenu placement="rail" icon={<Icon name="layout"/>} selected={layout.preset} choose={chooseLayout} reset={restoreLayout} shown={layout.visible} toggle={togglePanel} dock={dock} available={panelIds.filter(id => mode === 'room' || id !== 'chat')}/>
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
        {mode === 'room' && <aside className={`learn-context glass ${layout.visible('context') ? 'is-open' : ''}`} aria-label="Sala ao vivo" inert={!layout.visible('context')}><header className="context-heading">{dockHandle('context')}<span><Icon name="people"/> Sala ao vivo</span><button className="icon-button" onClick={() => setContextOpen(false)} aria-label="Recolher sala"><Icon name="sidebar"/></button></header><div className="context-scroll"><div className="room-live-context">{room.state.membership ? <><RoomHeader session={room.session} onLocate={locateParticipant}/><RoomNotice session={room.session}/><button className="secondary-button" onClick={() => {setConsoleOpen(true);setSharedTab('Entradas');}}>Entradas e execução</button></> : <><h2>Criar ou entrar</h2><p className="quiet-note">Compartilhe o código e programe junto.</p><div className="room-entry-actions"><button className="primary-button" onClick={() => setEntry('create')}>Criar sala<Icon name="arrow"/></button><button className="secondary-button" onClick={() => setEntry('join')}>Entrar com um código</button></div></>}</div></div></aside>}
        <section className={`learning-stage ${expanded && consoleOpen ? 'console-expanded' : ''}`} aria-label="Ambiente de aprendizagem">
          <header className="learn-editor-bar"><div className="file-identity">{dockHandle('editor')}{mode !== 'free' && <button className="icon-button" title="Abrir enunciado ou sala" aria-label="Alternar painel lateral" aria-expanded={layout.visible('context')} onClick={() => togglePanel('context')}><Icon name="sidebar"/></button>}<button className="file-tab is-active" onClick={() => showBoard(false)}><Icon name="code"/>main.cam</button>{(mode === 'room' || boardOpen) && <button className={`file-tab ${layout.visible('board') ? 'is-active' : ''}`} aria-expanded={layout.visible('board')} onClick={() => showBoard(!layout.visible('board'))}>Lousa</button>}</div><div className="learn-execute-actions">
            {diagnosticCount > 0 && <button className="diagnostic-trigger icon-button" aria-label="Abrir diagnóstico de execução" title="Abrir diagnósticos da execução" onClick={() => { if(liveRoom){setSharedTab('Diagnósticos');setConsoleOpen(true);}else{setDiagnosticsOpen(true);setContextOpen(false);} }}><Icon name="alert"/><span>{diagnosticCount}</span></button>}
            {mode === 'room' && <button className="icon-button" aria-label="Abrir chat" title="Chat da sala" aria-expanded={layout.visible('chat')} onClick={() => showChat(!layout.visible('chat'))}><Icon name="chat"/></button>}
            {isBusy ? <button className="primary-button run-button" onClick={() => liveRoom ? void room.session.cancel() : dispatch({ type: 'cancel' })}><Icon name="stop"/>Cancelar</button> : <button className="primary-button run-button" ref={executeButton} disabled={mode === 'room' && (!liveRoom || !room.session.canExecute())} title={mode === 'room' && !connected ? 'Crie ou entre na sala para começar' : 'Executar código'} onClick={() => start()}><Icon name="play"/>Executar</button>}
            <div className="run-menu" ref={menuBox}><button className="icon-button" aria-label="Mais ações" aria-expanded={menu} onClick={() => setMenu(v => !v)}><Icon name="dots"/></button>{menu && <div className="actions-popover glass"><span className="eyebrow">Ações da execução</span>{mode === 'room' ? <><button onClick={() => {setConsoleOpen(true);setSharedTab('Entradas');setMenu(false);}}>Entradas compartilhadas</button><button onClick={() => {setConsoleOpen(true);setSharedTab('Saída');setMenu(false);}}>Ver resultado</button></> : <><button disabled={isBusy} onClick={() => start('example')}><Icon name="play"/>Executar exemplo</button><button disabled={isBusy} onClick={() => start('test')}><Icon name="check"/>Testar solução</button><button onClick={() => { reset(); setMenu(false); }}>Limpar saída</button><button disabled={isBusy} onClick={() => start()}><Icon name="reset"/>Reiniciar execução</button><label>Cenário de execução<select value={scenario} onChange={e => setScenario(e.target.value as Scenario)}><option value="success">Todos os casos aprovados</option><option value="wrong_output">Uma saída diferente</option><option value="error">Erro de execução</option></select></label></>}</div>}</div>
          </div></header>
          <div className="learn-editor-body"><div id="learning-editor" className="learn-code-area"><div className="editor-note"><span className="editor-language">Caminho</span><span>Um lugar para transformar ideias em código.</span></div><CodeEditor key={liveRoom ? `room-${room.state.membership!.participantId}-${room.state.generation}` : 'individual'} initialSource={source} emptyHint="# Bem-vindo! <3" onChange={editCode} location={location} viewRef={editor} collaboration={liveRoom && room.session.doc && room.session.provider ? {doc:room.session.doc,provider:room.session.provider} : undefined} readOnly={liveRoom && (room.state.blocked || room.state.closed)}/></div>{!liveRoom && run.phase!=='idle'&&<div className="editor-bottomline"><span><span className={`state-dot phase-${run.phase}`}/>{phaseLabel[run.phase]}</span></div>}</div>
          <section className={`bottom-console glass ${layout.visible('console') ? 'is-open' : ''}`} aria-label="Painel de execução" aria-hidden={!layout.visible('console')} inert={!layout.visible('console')}>
            {liveRoom ? <RoomWorkspaceExecution session={room.session} source={roomSource} tab={sharedTab} setTab={setSharedTab} tools={dockHandle('console')} close={() => setConsoleOpen(false)} locate={locate}/> : <>
            <header className="console-header">{dockHandle('console')}<div className="bottom-tabs" role="tablist" aria-label="Resultados da execução">{tabs.map(item => <button role="tab" key={item} aria-selected={item === tab} tabIndex={item === tab ? 0 : -1} onKeyDown={e => { if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return; e.preventDefault(); const next = tabs[(tabs.indexOf(item) + (e.key === 'ArrowRight' ? 1 : tabs.length - 1)) % tabs.length]; setTab(next); e.currentTarget.parentElement?.querySelector<HTMLButtonElement>(`[data-tab="${next}"]`)?.focus(); }} data-tab={item} onClick={() => setTab(item)}>{item === 'Console' && <Icon name="terminal"/>}{item}{item === 'Resultado' && run.cases.length > 0 && <span className="tab-count">{run.cases.filter(c => c.status === 'passed').length}/{run.cases.length}</span>}</button>)}</div><div className="console-window-actions"><button className="icon-button" aria-label={expanded ? 'Reduzir console' : 'Expandir console'} onClick={() => {
              layout.expandConsole(!expanded);
              if (!expanded) { setContextOpen(false); setTestsOpen(false); setDiagnosticsOpen(false); setBoardOpen(false); setChatOpen(false); }
            }}><Icon name={expanded ? 'collapse' : 'expand'}/></button><button className="icon-button" aria-label="Recolher console" onClick={() => { setConsoleOpen(false); executeButton.current?.focus(); }}><Icon name="close"/></button></div></header>
            <div className="bottom-content" role="tabpanel" aria-label={tab}>{tab === 'Console' ? <ConsolePreview run={run} dispatch={dispatch}/> : tab === 'Entradas' ? <InputsEditor inputs={inputs} nextID={() => inputID.current++} onChange={items => { setInputs(items); setLocation(null); if (busy(run.phase)) reset(); }}/> : <ResultPreview key={`${run.id}-${tab}`} run={run} tab={tab} tests={tests} onTests={items => { setTests(items); reset(); }} onLocate={locate} submitted={submitted}/>}</div>
            <footer className="console-footer">{mockChanges.source && <span className="execution-stale">O código mudou após esta execução.</span>}{mockChanges.inputs && <span className="execution-stale">As entradas foram alteradas após esta execução.</span>}{run.snapshot && <details><summary>Ver código executado</summary><pre>{run.snapshot.source}</pre></details>}</footer></>}
          </section>
          <footer className="learn-stage-footer"><button className="text-button" aria-expanded={layout.visible('console')} onClick={() => togglePanel('console')}><Icon name="terminal"/>{layout.visible('console') ? 'Recolher console' : 'Abrir console'}<span className={`state-dot phase-${run.phase}`}/></button>{mode === 'challenge' ? <div><button className="text-button" disabled={isBusy} onClick={() => start('example')}>Executar exemplo</button><button className="secondary-button" disabled={isBusy} onClick={() => start('test')}>Testar solução <Icon name="check"/></button><button className="text-button submit-action" disabled={isBusy} onClick={() => start('submit')}>Enviar solução <Icon name="arrow"/></button></div> : mode === 'room' && <span className="quiet-note">{connected ? 'Sala conectada' : 'Sala desconectada'}</span>}</footer>
        </section>
        <section className="workspace-board" aria-label="Painel da lousa" hidden={!layout.visible('board')} inert={!layout.visible('board')}>
          <LocalBoard hidden={!layout.visible('board')} tools={dockHandle('board')} close={() => showBoard(false)}/>
        </section>
        <div className="preview-chat workspace-chat" hidden={!layout.visible('chat')} inert={!layout.visible('chat')}>
          <LocalChat hidden={!layout.visible('chat')} offline={!connected} name={room.state.membership?.name ?? "Você"} online={room.state.room?.participants.filter(item => item.connected).length} tools={dockHandle('chat')} close={() => showChat(false)}/>
        </div>
        <section className="workspace-tests glass" aria-label="Painel de testes" hidden={!layout.visible('tests')}>
          <header className="context-heading">{dockHandle('tests')}<span>Testes</span><button className="icon-button" aria-label="Recolher testes" onClick={() => setTestsOpen(false)}><Icon name="close"/></button></header>
          <div className="context-scroll"><ResultPreview run={run} tab="Testes" tests={tests} onTests={items => {setTests(items);reset();}} onLocate={locate} submitted={submitted}/></div>
        </section>
        <aside className="learn-diagnostics glass" aria-label="Diagnósticos" hidden={!layout.visible('diagnostics')}>
          <header className="context-heading">{dockHandle('diagnostics')}<span><Icon name="alert"/>Diagnósticos</span><button className="icon-button" aria-label="Fechar diagnósticos" onClick={() => { setDiagnosticsOpen(false); editor.current?.focus(); }}><Icon name="close"/></button></header><div className="context-scroll">{run.diagnostics.length === 0 && <p className="quiet-note">Nenhum diagnóstico nesta execução.</p>}{run.diagnostics.map((item, i) => <article key={i}><span className="eyebrow">{item.stage}</span><h2>Vamos olhar essa entrada?</h2><p>{item.message}</p><button className="text-button" onClick={() => locate(item.line, item.column)}>Linha {item.line}, coluna {item.column}<Icon name="arrow"/></button></article>)}</div>
        </aside>
        {layout.geometry.dividers.map(divider => <Divider key={divider.id} dividerId={divider.id} label={`Divisória ${divider.id}`} axis={divider.axis} value={divider.ratio}
          style={{ left:divider.rect.x, top:divider.rect.y, width:divider.rect.width, height:divider.rect.height }} onResizing={layout.setResizing}
          onChange={(delta, start) => layout.resize(divider.id, start + delta / Math.max(1, (divider.axis === 'horizontal' ? divider.bounds.width : divider.bounds.height) - 6))}/>)}
        {layout.dragging && <div className="workspace-drop-layer">{Object.entries(layout.geometry.panels).map(([id, rect]) => id !== layout.dragging && <div key={id} style={{position:'absolute',left:rect!.x,top:rect!.y,width:rect!.width,height:rect!.height}}><DockTargets target={id as PanelId} onDock={(target, edge) => dock(layout.dragging!, target, edge)}/></div>)}</div>}
      </div>
    </main>
    {entry && !room.state.membership && <RoomEntry session={room.session} initialCreate={entry === 'create'} close={() => {room.session.cancelEntry();setEntry(null);}}/>}
    {list && <ChallengeCatalog selectedId={challenges.state.selected?.id ?? null} choose={selectChallenge} close={closeCatalog} loading={challenges.state.loading} error={challenges.state.error}/>}
  </div>;
}
