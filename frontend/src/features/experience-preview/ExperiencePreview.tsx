import { lazy, Suspense, useEffect, useId, useLayoutEffect, useRef, useState, type CSSProperties } from 'react';
import type { EditorView } from '@codemirror/view';
import { usePlatformTitle, workspaceSectionLabels } from '../../app/titles';
import { Icon as WorkspaceIcon } from '../../components/ui/Icon';
import { DeferredPanel } from '../../components/ui/DeferredPanel';
import { CodeEditor, type CodeLocation } from '../editor/CodeEditor';
import { useExecution } from '../execution/useExecution';
import { isWaitingForInput, resultLabel, stages } from '../execution/results';
import { ExecutionConsole, type ExecutionDestination } from '../execution/ExecutionConsole';
import { ExecutionStepsPanel } from '../execution/ExecutionStepsPanel';
import { useWalkthroughSelection } from '../challenges/walkthrough/useWalkthroughSelection';
import { LocalProfile } from '../profile/LocalProfile';
import { useAccount } from '../access/AccountProvider';
import { BoardPanel } from '../board/BoardPanel';
import { createExecutionPayload, inputValues, type ProgramInput } from '../../execution';
import { ChallengePreview } from './ChallengePreview';
import { useChallenges } from '../challenges/useChallenges';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import type { Challenge, TestCase } from '../challenges/api';
import { useEvaluation } from '../challenges/useEvaluation';
import { ResultPreview, TestsPreview, type ResultTab } from './ResultPreview';
import { useRoom } from '../rooms/useRoom';
import { RoomEntry } from '../rooms/RoomEntry';
import type { ExecutionTab } from '../execution/ExecutionPanel';
import { useRevealActiveExecutionTab } from '../execution/useRevealActiveExecutionTab';
import { snapshotChanges } from '../execution/snapshot';
import '../../styles/workspace-resources.css';
import '../rooms/rooms.css';
import { PreviewIcon as Icon } from './PreviewIcon';
import { initialSource, type Mode } from './model';
import './experience.css';
import '../../styles/miasma-workspace.css';
import { useWorkspaceLayout, type LayoutPreset, type RailMotion } from '../workspace-layout/useWorkspaceLayout';
import { LayoutMenu, layoutsByContext } from '../workspace-layout/LayoutMenu';
import { Divider } from '../workspace-layout/Divider';
import { DockHandle, DockPreview, usePanelDrag } from '../workspace-layout/DockControls';
import { defaultLayout, MAX_RAIL_WIDTH, MIN_RAIL_WIDTH, panelSide, type DockEdge, type PanelId } from '../workspace-layout/model';
import { useLayoutPreference } from '../workspace-layout/useLayoutPreference';
import type { LayoutPreference } from '../workspace-layout/preferences';
import { panelIds } from '../workspace-layout/motion';
import '../workspace-layout/workspace-layout.css';

const ChallengeCatalog = lazy(async () => ({ default: (await import('./ChallengeCatalog')).ChallengeCatalog }));
const ChallengeStepPanel = lazy(async () => ({ default: (await import('../challenges/walkthrough/ChallengeStepPanel')).ChallengeStepPanel }));
const RoomHeader = lazy(async () => ({ default: (await import('../rooms/RoomControls')).RoomHeader }));
const RoomNotice = lazy(async () => ({ default: (await import('../rooms/RoomControls')).RoomNotice }));
const RoomVoice = lazy(async () => ({ default: (await import('../rooms/RoomVoice')).RoomVoice }));
const RoomWorkspaceExecution = lazy(async () => ({ default: (await import('../rooms/RoomWorkspaceExecution')).RoomWorkspaceExecution }));
const RoomAttachments = lazy(async () => ({ default: (await import('../rooms/RoomAttachments')).RoomAttachments }));
const RoomHistoryDialog = lazy(async () => ({ default: (await import('../rooms/RoomHistoryDialog')).RoomHistoryDialog }));
const RoomChat = lazy(async () => ({ default: (await import('../chat/RoomChat')).RoomChat }));

const workspaceNavigation = [
  { id: 'free', icon: 'code' },
  { id: 'challenge', icon: 'challenge' },
  { id: 'room', icon: 'people' },
] as const;

export default function ExperiencePreview() {
  const account = useAccount()?.session?.user;
  const [mode, setMode] = useState<Mode>('free');
  const [contextOpen, setContextOpen] = useState(false), [list, setList] = useState(false);
  usePlatformTitle(workspaceSectionLabels[list ? 'challenge' : mode]);
  const [challengePosition, setChallengePosition] = useState<number | null>(null);
  const requestedChallenge = useRef<{id:string;position:number} | null>(null), activeChallenge = useRef<Challenge | null>(null);
  const [source, setSource] = useState(initialSource), [inputs, setInputs] = useState<ProgramInput[]>([]);
  const [customTests, setCustomTests] = useState<TestCase[]>([]);
  const { state: run, session: execution } = useExecution();
  const evaluation = useEvaluation();
  const [tab, setTab] = useState<ResultTab>('Console'), [consoleOpen, setConsoleOpen] = useState(false);
  const [traceTarget, setTraceTarget] = useState<{ outputLine?: number; caseNumber?: number }>();
  const consoleID = useId();
  const contextID = useId();
  const [diagnosticsOpen, setDiagnosticsOpen] = useState(false);
  const [boardOpen, setBoardOpen] = useState(false), [chatOpen, setChatOpen] = useState(false);
  const room = useRoom();
  const [entry, setEntry] = useState<'create' | 'join' | null>(null);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [endConfirm, setEndConfirm] = useState(false);
  const [expandedVoiceParticipant, setExpandedVoiceParticipant] = useState<string | null>(null);
  const [profilePhoto, setProfilePhoto] = useState<string | null>(null);
  const [roomSource, setRoomSource] = useState('');
  const [sharedTab, setSharedTab] = useState<ExecutionTab>('Console');
  const liveRoom = mode === 'room' && !!room.state.membership;
  const tabList = useRevealActiveExecutionTab(liveRoom ? null : tab);
  const roomTools = liveRoom && !room.state.closed;
  const voiceExpanded = roomTools && expandedVoiceParticipant === room.state.membership?.participantId;
  const connected = liveRoom && room.state.connection === 'Conectado';
  const roomRunning = liveRoom && (room.state.status?.state === 'running' || room.state.status?.state === 'cancelling');
  const changes = snapshotChanges(run.snapshot, source, mode === 'challenge' ? undefined : inputValues(inputs));
  const needsInput = isWaitingForInput(run);
  const waiting = needsInput && !changes.source && !changes.inputs;
  const previousRoomRun = useRef<string | null>(null);
  const [preferredRailWidth, setRailWidth] = useState(MIN_RAIL_WIDTH);
  const [railAnimated, setRailAnimated] = useState(false);
  const [railMotion, setRailMotion] = useState<RailMotion | null>(null);
  const railElement = useRef<HTMLElement>(null);
  const [testsOpen, setTestsOpen] = useState(false);
  const modeLayout = layoutsByContext[mode];
  const unavailable: PanelId[] = mode === 'room' && !roomTools ? ['board', 'chat'] : [];
  const availablePanels = modeLayout.panels.filter(panel => !unavailable.includes(panel));
  const openPanels = { context: contextOpen, editor: true, console: consoleOpen, tests: testsOpen,
    diagnostics: diagnosticsOpen, board: boardOpen, chat: chatOpen };
  const hiddenPanels = panelIds.filter(panel => !openPanels[panel] || !modeLayout.panels.includes(panel));
  const layout = useWorkspaceLayout(hiddenPanels, railMotion, unavailable);
  const contextVisible = layout.visible('context');
  const consoleVisible = layout.visible('console');
  const contextSide = panelSide(layout.geometry.panels.context, layout.geometry.panels.editor);
  const lastContextSide = useRef<DockEdge>('left');
  useLayoutEffect(() => {
    if (contextSide) lastContextSide.current = contextSide;
  }, [contextSide]);
  const contextName = mode === 'room' ? 'informações da sala' : 'enunciado';
  const maxRailWidth = Math.max(MIN_RAIL_WIDTH, Math.min(MAX_RAIL_WIDTH, layout.viewportWidth - 96));
  const railWidth = Math.min(preferredRailWidth, maxRailWidth);
  const collapsed = railWidth < 120;
  const panelDrag = usePanelDrag(layout, dock);
  const layoutStorage = useLayoutPreference(account?.id, mode, {
    version: 1, preset: layout.preset, tree: layout.tree, hiddenPanels, railWidth,
  }, applySavedLayout);
  const expanded = layout.consoleExpanded;
  const [location, setLocation] = useState<CodeLocation | null>(null);
  const editor = useRef<EditorView | null>(null), inputID = useRef(1);
  const executeButton = useRef<HTMLButtonElement>(null);
  const contextToggle = useRef<HTMLButtonElement>(null);
  const challenges = useChallenges(applyChallenge);
  const challenge = mode === 'challenge' ? challenges.state.selected : null;
  const outcomes = evaluation.state.outcomes;
  const traceableCaseIndex = outcomes.findIndex(item => item.started);
  const walkthrough = useWalkthroughSelection(challenge, Boolean(run.result?.events.length) || traceableCaseIndex >= 0);
  const stepsVisible = consoleVisible && tab === 'Passo a passo';
  const hasWalkthrough = challenge?.visualization !== undefined && Boolean(challenge.testCases[walkthrough.index]);
  const tests = challenge ? [...challenge.testCases, ...customTests] : [];
  const isBusy = liveRoom ? roomRunning : run.phase === 'running' || evaluation.state.phase === 'running';
  const runAction = isBusy ? 'Cancelar' : 'Executar';
  const executeTitle = mode === 'room' && !connected ? 'Crie ou entre na sala para começar'
    : challenge ? 'Executar os casos do desafio' : 'Executar código';
  const canClearOutput = mode !== 'room' && !isBusy && (run.phase !== 'idle' || evaluation.state.phase !== 'idle');
  const result = liveRoom ? room.state.execution.result : run.result;
  const stale = liveRoom ? room.state.execution.snapshot?.source !== roomSource : changes.source;
  const diagnostics = result && !stale ? stages.map(([key, label]) => ({label, issues: result[key]})) : [];
  const diagnosticCount = diagnostics.reduce((total, group) => total + group.issues.length, 0);
  const phase = waiting ? 'waiting' : run.phase === 'local_cancelled' ? 'cancelled'
    : run.phase === 'finished' && !run.result?.succeeded ? 'error' : run.phase;
  const phaseLabel = waiting ? 'Aguardando entrada' : run.result ? resultLabel(run.result)
    : run.phase === 'running' ? 'Executando' : run.phase === 'local_cancelled' ? 'Consulta cancelada' : 'Execução interrompida';
  const tabs: ResultTab[] = ['Console', 'Passo a passo'];
  if (challenge) tabs.push('Testes', 'Resultado');
  const tabID = (item: ResultTab) => `${consoleID}-tab-${tabs.indexOf(item)}`;
  function navigateExecution(destination: ExecutionDestination) {
    if (destination === 'Diagnósticos') {
      setDiagnosticsOpen(true); setContextOpen(false);
      return;
    }
    if (destination === 'Passo a passo') walkthrough.selectMode('execution');
    setTab(destination);
    document.getElementById(tabID(destination))?.focus();
  }
  function togglePanel(panel: PanelId) {
    if (!availablePanels.includes(panel)) return;
    const open = !layout.visible(panel);
    layout.customize();
    if (panel === 'context') setContextOpen(open);
    if (panel === 'console') setConsoleOpen(open);
    if (panel === 'tests') setTestsOpen(open);
    if (panel === 'diagnostics') setDiagnosticsOpen(open);
    if (panel === 'board') setBoardOpen(open);
    if (panel === 'chat') setChatOpen(open);
  }
  function applyVisibility(hidden: PanelId[]) {
    const shown = (panel: PanelId) => modeLayout.panels.includes(panel) && !hidden.includes(panel);
    setContextOpen(shown('context'));
    setConsoleOpen(shown('console'));
    setTestsOpen(shown('tests'));
    setDiagnosticsOpen(shown('diagnostics'));
    setBoardOpen(shown('board'));
    setChatOpen(shown('chat'));
  }
  function applySavedLayout(saved: LayoutPreference | null) {
    const previousHidden: PanelId[] = saved?.hiddenPanels ?? ['console', 'tests', 'diagnostics', 'board', 'chat'];
    const hidden = panelIds.filter(panel => previousHidden.includes(panel) || !modeLayout.panels.includes(panel));
    const preset = saved && !modeLayout.presets.includes(saved.preset) ? 'custom' : saved?.preset ?? 'default';
    layout.restore(preset, saved?.tree ?? defaultLayout(), hidden);
    applyVisibility(hidden);
    const width = Math.min(saved?.railWidth ?? MIN_RAIL_WIDTH, MAX_RAIL_WIDTH);
    setRailMotion(null); setRailAnimated(false); setRailWidth(width);
  }
  function chooseLayout(preset: LayoutPreset) {
    if (!modeLayout.presets.includes(preset)) return;
    const customHidden = layout.choose(preset);
    if (customHidden) { applyVisibility(customHidden); return; }
    if (preset === 'focus') return;
    setContextOpen(preset !== 'tests' && (mode !== 'free' || preset !== 'default') &&
      (preset !== 'default' || !layout.narrow));
    setConsoleOpen(preset === 'tests' || preset === 'room');
    setTestsOpen(preset === 'tests' || preset === 'challenge');
    setDiagnosticsOpen(false);
    setBoardOpen(false);
    setChatOpen(preset === 'room');
  }
  function restoreLayout() {
    chooseLayout('default');
    changeRailWidth(MIN_RAIL_WIDTH);
  }
  function dockHandle(panel: PanelId) { return <DockHandle panel={panel} drag={panelDrag}/>; }
  function changeRailWidth(width: number) {
    const canvas = layout.root.current!, rail = railElement.current!;
    setRailMotion({ canvasWidth: canvas.clientWidth, startWidth: rail.getBoundingClientRect().width,
      targetWidth: width, footer: parseFloat(canvas.style.getPropertyValue('--dock-footer')),
      viewportWidth: window.innerWidth });
    setRailAnimated(true);
    setRailWidth(width);
  }
  function toggleRail() {
    changeRailWidth(collapsed ? Math.min(208, maxRailWidth) : MIN_RAIL_WIDTH);
  }
  useEffect(() => {
    if (collapsed) return;
    const outside = (event: PointerEvent) => {
      if (window.innerWidth <= 700 && !railElement.current?.contains(event.target as Node)) changeRailWidth(MIN_RAIL_WIDTH);
    };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [collapsed]);
  useEffect(() => {
    if (room.state.membership) { setEntry(null); setRoomSource(room.session.doc?.getText('source').toString() ?? ''); }
    else previousRoomRun.current = null;
  }, [room.state.membership?.participantId, room.state.generation]);
  useEffect(() => {
    setHistoryOpen(false);
    setEndConfirm(false);
  }, [room.state.membership?.participantId]);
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
    setConsoleOpen(true); setSharedTab('Console');
  }, [liveRoom, room.state.status?.id]);
  useEffect(() => {
    const escape = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing || document.querySelector('dialog[open]')) return;
      if (voiceExpanded) { setExpandedVoiceParticipant(null); return; }
      if (!collapsed && window.innerWidth <= 700) { changeRailWidth(MIN_RAIL_WIDTH); railElement.current?.querySelector<HTMLButtonElement>('.rail-toggle')?.focus(); }
      else if (diagnosticsOpen) { setDiagnosticsOpen(false); editor.current?.focus(); }
      else if (roomTools && chatOpen) { setChatOpen(false); editor.current?.focus(); }
      else if (roomTools && boardOpen) { setBoardOpen(false); editor.current?.focus(); }
      else if (consoleOpen) { setConsoleOpen(false); executeButton.current?.focus(); }
      else if (contextOpen && matchMedia('(max-width: 1000px)').matches) { setContextOpen(false); }
    };
    document.addEventListener('keydown', escape);
    return () => document.removeEventListener('keydown', escape);
  }, [diagnosticsOpen, chatOpen, boardOpen, consoleOpen, contextOpen, collapsed, roomTools, voiceExpanded]);
  function showBoard(open: boolean) { if (open && !roomTools) return; layout.customize(); setBoardOpen(open); if (!open) editor.current?.focus(); }
  function showChat(open: boolean) { if (open && !roomTools) return; layout.customize(); setChatOpen(open); if (!open) editor.current?.focus(); }
  function reset() { execution.invalidate(); evaluation.clear(); setTraceTarget(undefined); setDiagnosticsOpen(false); setLocation(null); }
  function changeMode(value: Mode) {
    panelDrag.cancel();
    challenges.selection.cancel();
    requestedChallenge.current = null;
    layout.customize();
    if (value !== mode) {
      setExpandedVoiceParticipant(null);
      layout.expandConsole(false);
    }
    setMode(value);
    setBoardOpen(false);
    setChatOpen(false);
    setTestsOpen(false);
    setTab('Console');
    setContextOpen(value !== 'free');
    setConsoleOpen(false);
    setList(false);
    reset();
  }
  function start(kind: 'run' | 'case' | 'submit' = 'run', caseInputs: string[] = []) {
    if (isBusy || (mode === 'room' && !liveRoom)) return;
    if (kind === 'submit' && challenge?.status !== 'active') return;
    const evaluating = challenge !== null && kind !== 'case';
    if (challenge) walkthrough.selectMode();
    setTraceTarget(undefined);
    layout.customize();
    setDiagnosticsOpen(false); setLocation(null); setConsoleOpen(true);
    setTab(evaluating ? 'Resultado' : 'Console');
    if (challenge ? layout.narrow : matchMedia('(max-width: 1000px)').matches) setContextOpen(false);
    if (liveRoom) { setSharedTab('Console'); void room.session.execute(); return; }
    if (evaluating) {
      execution.invalidate();
      void evaluation.evaluate(challenge.id, source, customTests, kind === 'submit');
    } else if (kind === 'case') {
      void execution.run({ source, inputs: caseInputs });
    } else {
      evaluation.clear();
      void execution.run(createExecutionPayload(source, inputs));
    }
  }
  function traceCase(values: string[], outputLine?: number, caseNumber?: number) {
    if (mode === 'room' || isBusy) return;
    layout.customize();
    setDiagnosticsOpen(false); setLocation(null);
    walkthrough.selectMode('execution');
    setTraceTarget({ outputLine, caseNumber });
    setConsoleOpen(true); setTab('Passo a passo');
    if (layout.narrow) setContextOpen(false);
    void execution.run({ source, inputs: values });
  }
  useEffect(() => {
    if (!challenge || !stepsVisible || walkthrough.mode !== 'execution' || isBusy || run.phase !== 'idle') return;
    const index = traceableCaseIndex;
    if (index < 0) return;
    const item = outcomes[index];
    traceCase(item.inputs, item.firstDifference?.line, index + 1);
  }, [challenge, stepsVisible, walkthrough.mode, isBusy, run.phase, outcomes, traceableCaseIndex]);

  function cancel() {
    if (liveRoom) void room.session.cancel();
    else if (evaluation.state.phase === 'running') evaluation.cancel();
    else execution.cancel();
  }
  function provideInput(value: string) {
    if (!waiting || isBusy || !run.snapshot) return false;
    if (!challenge) setInputs([...inputs, { id: inputID.current++, value }]);
    setTab('Console');
    void execution.run({ source: run.snapshot.source, inputs: [...run.snapshot.inputs, value] });
    return true;
  }
  function editInputs(items: ProgramInput[]) {
    setInputs(items);
    if (run.phase === 'running') execution.invalidate();
  }
  function addTest(item: TestCase) {
    if (!challenge) return;
    setCustomTests(items => items.length < 20 ? [...items, item] : items);
    evaluation.clear();
  }
  function editTest(previous: TestCase, next: TestCase) {
    setCustomTests(items => items.map(item => item === previous ? next : item));
    evaluation.clear();
  }
  function removeTest(index: number) {
    if (challenge && index >= challenge.testCases.length)
      setCustomTests(items => items.filter((_, position) => position !== index - challenge.testCases.length));
    evaluation.clear();
  }
  function locate(line: number, column = 1) { if (stale || (liveRoom && room.state.execution.snapshot?.source !== room.session.doc?.getText('source').toString())) return; showBoard(false); setDiagnosticsOpen(false); setLocation({ line, column, key: Date.now() }); if (matchMedia('(max-width: 700px)').matches) setConsoleOpen(false); }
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
  function dock(panel: PanelId, target: PanelId, edge: DockEdge) {
    if (!availablePanels.includes(panel) || !availablePanels.includes(target)) return;
    layout.dock(panel, target, edge);
    for (const id of [panel, target]) {
      if (id === 'context') setContextOpen(true);
      if (id === 'console') setConsoleOpen(true);
      if (id === 'tests') setTestsOpen(true);
      if (id === 'diagnostics') setDiagnosticsOpen(true);
      if (id === 'board') setBoardOpen(true);
      if (id === 'chat') setChatOpen(true);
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
  const collapseContextLabel = `Recolher ${contextName}`;
  const contextCloseButton = <button type="button" className="icon-button context-collapse"
    data-side={contextSide ?? lastContextSide.current} aria-label={collapseContextLabel} title={collapseContextLabel}
    onClick={() => {
      if (mode === 'room') togglePanel('context');
      else setContextOpen(false);
      contextToggle.current?.focus({ preventScroll: true });
    }}>
    <Icon name="chevron"/>
  </button>;
  const steps = <ExecutionStepsPanel state={run} editor={editor} sourceChanged={stale}
    active={stepsVisible && walkthrough.mode === 'execution'} locate={stale ? undefined : locate}
    targetOutputLine={traceTarget?.outputLine} caseNumber={traceTarget?.caseNumber}/>;

  return <div className={`learn-app workspace-app workspace-personalizable ${collapsed ? 'rail-collapsed' : ''}`} data-resizing={layout.resizing} data-docking={!!panelDrag.panel} data-rail-animated={railAnimated} style={{ '--workspace-rail-width': `${railWidth}px` } as CSSProperties}>
    <a className="learn-skip" href="#learning-editor">Ir para o editor</a>
    <aside ref={railElement} className="learn-rail" aria-label="Navegação principal">
      <div className="learn-rail-content">
      <a href="/" className="learn-brand" aria-label="Caminho, página inicial"><span className="brand-mark">.cam</span></a>
      <button className="rail-toggle" onClick={toggleRail} aria-label={collapsed ? 'Expandir navegação' : 'Recolher navegação'} aria-expanded={!collapsed} title={collapsed ? 'Expandir navegação' : 'Recolher navegação'}><Icon name="sidebar"/><span>Recolher</span></button>
      <nav>{workspaceNavigation.map(item => {
        const label = workspaceSectionLabels[item.id];
        return <button key={item.id} title={label} aria-label={label} aria-current={mode === item.id ? 'page' : undefined}
          onClick={() => item.id === 'challenge' ? openCatalog() : changeMode(item.id)}>
          <Icon name={item.icon}/><span>{label}</span>
        </button>;
      })}
      </nav>
      </div>
      <div className="rail-bottom-controls">
        <a className="rail-home" href="/" aria-label="Home, página inicial" title="Home"><Icon name="home"/><span>Home</span></a>
        <LayoutMenu context={mode} icon={<Icon name="layout"/>} selected={layout.preset} choose={chooseLayout} reset={restoreLayout} shown={layout.visible} toggle={togglePanel} dock={dock} storage={layoutStorage} available={availablePanels}/>
        <div className="rail-profile"><LocalProfile expanded={!collapsed} onPhotoChange={setProfilePhoto}/></div>
      </div>
    <Divider label="Largura da navegação" axis="horizontal" value={railWidth} min={MIN_RAIL_WIDTH} max={maxRailWidth}
      style={{ right: -3, top: 0, bottom: 0, width: 6 }} onResizing={layout.setResizing} onChange={width => {
        setRailMotion(null); setRailAnimated(false); setRailWidth(width);
      }}/>
    </aside>
    <main className="learn-main">
      <div ref={layout.root} style={layout.style} data-layout={layout.preset} data-layout-ready={layout.ready} data-focus={layout.focus} className={`learn-layout ${contextOpen ? 'context-is-open' : ''}`}>
        {mode === 'challenge' && <ChallengePreview id={contextID} open={contextVisible} tools={dockHandle('context')}
          closeButton={contextCloseButton} openList={openCatalog} challenge={challenges.state.selected} position={challengePosition}
          exampleIndex={walkthrough.index} onExampleChange={walkthrough.selectExample}/>}
        {mode === 'room' && <aside id={contextID} className={`learn-context room-context glass ${contextVisible ? 'is-open' : ''}`}
          aria-label="Sala" aria-hidden={!contextVisible} inert={!contextVisible}>
          <header className="context-heading">{dockHandle('context')}<span><Icon name="people"/> Sala</span>
            {contextCloseButton}
          </header>
          <div className="context-scroll room-context-content">
            <div className="room-live-context">
              {room.state.membership ? <Suspense fallback={null}>
                <RoomHeader session={room.session} onLocate={locateParticipant} onHistory={() => setHistoryOpen(true)}
                  onEnd={account && room.state.room?.ownerUserId === account.id ? () => setEndConfirm(true) : undefined}/>
                <RoomNotice session={room.session}/>
              </Suspense> : <>
                <h2>Criar ou entrar</h2><p className="quiet-note">Compartilhe o código e programe junto.</p>
                <div className="room-entry-actions">
                  <button className="primary-button" onClick={() => setEntry('create')}>Criar sala<Icon name="arrow"/></button>
                  <button className="secondary-button" onClick={() => setEntry('join')}>Entrar com um código</button>
                </div>
              </>}
            </div>
            {roomTools && room.state.membership && <div className="room-context-footer">
              <Suspense fallback={null}>
                <RoomAttachments key={`attachments-${room.state.membership.participantId}`} membership={room.state.membership}
                  room={room.state.room}/>
              </Suspense>
              <Suspense fallback={null}>
                <RoomVoice key={room.state.membership.participantId} membership={room.state.membership}
                  roomParticipants={room.state.room?.participants}
                  photo={profilePhoto} connected={connected} editorLayer={layout.root} expanded={voiceExpanded}
                  onExpandedChange={open => setExpandedVoiceParticipant(open ? room.state.membership!.participantId : null)}/>
              </Suspense>
            </div>}
          </div>
        </aside>}
        <section className={`learning-stage ${expanded && consoleOpen ? 'console-expanded' : ''}`} aria-label="Ambiente de aprendizagem">
          <header className="learn-editor-bar" inert={voiceExpanded}>
            <div className="file-identity">
              {dockHandle('editor')}
              {mode !== 'free' && <button ref={contextToggle} type="button" className="icon-button context-toggle"
                title={`${contextVisible ? 'Recolher' : 'Abrir'} ${contextName}`} aria-label={`Alternar ${contextName}`}
                aria-controls={contextID} aria-expanded={contextVisible} onClick={() => togglePanel('context')}>
                <Icon name={mode === 'room' ? 'people' : 'book'}/>
              </button>}
              <button className="file-tab file-tab-source is-active" aria-label="main.cam" title="main.cam" onClick={() => showBoard(false)}><Icon name="code"/><span>main.cam</span></button>
              {roomTools && <button className={`file-tab file-tab-board ${layout.visible('board') ? 'is-active' : ''}`} aria-label="Lousa" title="Lousa" aria-expanded={layout.visible('board')} onClick={() => showBoard(!layout.visible('board'))}><Icon name="board"/><span>Lousa</span></button>}
            </div>
            <div className="learn-execute-actions">
            {diagnosticCount > 0 && <button className="diagnostic-trigger icon-button" aria-label="Abrir diagnóstico de execução" title="Abrir diagnósticos da execução" onClick={() => { if(liveRoom){setSharedTab('Diagnósticos');setConsoleOpen(true);}else{setDiagnosticsOpen(true);setContextOpen(false);} }}><Icon name="alert"/><span>{diagnosticCount}</span></button>}
            {roomTools && <button type="button" className="icon-button room-chat-toggle" aria-label="Abrir chat"
              title="Chat da sala" aria-expanded={layout.visible('chat')} onClick={() => showChat(!layout.visible('chat'))}>
              <WorkspaceIcon name="chat"/>
            </button>}
            <button type="button" className="run-button" ref={executeButton}
              aria-label={runAction} title={isBusy ? 'Cancelar execução' : executeTitle} data-running={isBusy}
              disabled={!isBusy && mode === 'room' && (!liveRoom || !room.session.canExecute())}
              onClick={isBusy ? cancel : () => start()}>
              <span className="run-button-icon"><Icon name={isBusy ? 'stop' : 'play'}/></span>
              <span className="run-button-label">{runAction}</span>
            </button>
          </div></header>
          <div className="learn-editor-body" inert={voiceExpanded}><div id="learning-editor" className="learn-code-area"><CodeEditor key={liveRoom ? `room-${room.state.membership!.participantId}-${room.state.generation}` : 'individual'} initialSource={source} emptyHint="# Bem-vindo! <3" onChange={editCode} location={location} viewRef={editor} collaboration={liveRoom ? room.session.editorBinding : undefined} readOnly={liveRoom && (room.state.blocked || room.state.closed)}/></div>{!liveRoom && run.phase!=='idle'&&<div className="editor-bottomline"><span><span className={`state-dot phase-${phase}`}/>{phaseLabel}</span></div>}</div>
          <section className={`bottom-console glass ${layout.visible('console') ? 'is-open' : ''}`} aria-label="Painel de execução" aria-hidden={!layout.visible('console')} inert={!layout.visible('console')}>
            {liveRoom ? <Suspense fallback={consoleVisible ? <p className="execution-muted" role="status">Carregando console…</p> : null}>
              <RoomWorkspaceExecution session={room.session} source={roomSource} tab={sharedTab} setTab={setSharedTab}
                visible={consoleVisible} editor={editor} tools={dockHandle('console')} close={() => setConsoleOpen(false)} locate={locate}/>
            </Suspense> : <>
            <header className="console-header">{dockHandle('console')}
              <div ref={tabList} className="bottom-tabs" role="tablist" aria-label="Resultados da execução">
                {tabs.map((item, i) => <button role="tab" key={item} id={tabID(item)} aria-controls={`${consoleID}-panel`}
                  aria-selected={item === tab} tabIndex={item === tab ? 0 : -1} onKeyDown={event => {
                    const offset = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
                    const target = event.key === 'Home' ? 0 : event.key === 'End' ? tabs.length - 1
                      : offset ? (i + offset + tabs.length) % tabs.length : -1;
                    if (target < 0) return;
                    event.preventDefault(); setTab(tabs[target]); document.getElementById(tabID(tabs[target]))?.focus();
                  }} data-tab={item} onClick={() => setTab(item)}>
                  {item === 'Console' && <Icon name="terminal"/>}{item}
                  {item === 'Resultado' && outcomes.length > 0 && <span className="tab-count">{evaluation.state.passed}/{evaluation.state.total}</span>}
                </button>)}
              </div>
              <div className="console-window-actions">
                {canClearOutput && <button type="button" className="icon-button" aria-label="Limpar saída" title="Limpar saída"
                  onClick={() => { reset(); document.getElementById(tabID(tab))?.focus(); }}>
                  <Icon name="trash"/>
                </button>}
                <button type="button" className="icon-button" aria-label={expanded ? 'Reduzir console' : 'Expandir console'}
                  onClick={() => layout.expandConsole(!expanded)}><Icon name={expanded ? 'collapse' : 'expand'}/></button>
                <button type="button" className="icon-button" aria-label="Recolher console" onClick={() => {
                  setConsoleOpen(false);
                  executeButton.current?.focus();
                }}><Icon name="close"/></button>
              </div>
            </header>
            <div className="bottom-content" id={`${consoleID}-panel`} role="tabpanel" aria-labelledby={tabID(tab)} tabIndex={0}>
              {tab === 'Console' && <ExecutionConsole state={run} navigate={navigateExecution}
                inputs={inputs} onInputs={challenge ? undefined : editInputs} nextID={() => inputID.current++}
                waiting={needsInput} continuation={waiting && run.snapshot ? {
                  snapshot: run.snapshot, submit: provideInput, disabled: isBusy,
                } : undefined}
                sourceChanged={changes.source} inputsChanged={changes.inputs}
                />}
              {hasWalkthrough ? <DeferredPanel visible={stepsVisible} fallback={<p className="execution-muted" role="status">Carregando passos…</p>}>
                <ChallengeStepPanel challenge={challenge} selection={walkthrough} active={stepsVisible}>
                  {steps}
                </ChallengeStepPanel>
              </DeferredPanel> : steps}
              {challenge && tab === 'Testes' && <TestsPreview key={challenge.id} tests={tests} onAdd={addTest} onEdit={editTest}
                onRemove={removeTest} removableFrom={challenge?.testCases.length ?? 0}
                canAdd={customTests.length < 20}
                onRun={test => start('case', test.inputs)} runDisabled={isBusy}/>}
              {challenge && tab === 'Resultado' && <ResultPreview evaluation={evaluation.state} onTrace={traceCase} traceBusy={isBusy}/>}
            </div>
            {run.snapshot && tab !== 'Console' && (changes.source || changes.inputs) && <footer className="console-footer">
              {tab !== 'Passo a passo' && changes.source && <span className="execution-stale">O código mudou após esta execução.</span>}
              {changes.inputs && <span className="execution-stale">As entradas foram alteradas após esta execução.</span>}
            </footer>}</>}
          </section>
          <footer className="learn-stage-footer" inert={voiceExpanded}>
            <button className="text-button" aria-expanded={layout.visible('console')} onClick={() => togglePanel('console')}>
              <Icon name="terminal"/>{layout.visible('console') ? 'Recolher console' : 'Abrir console'}<span className={`state-dot phase-${phase}`}/>
            </button>
            {challenge && <div>
              <button className="text-button submit-action" disabled={isBusy || challenge.status !== 'active'} onClick={() => start('submit')}>Enviar solução <Icon name="arrow"/></button>
            </div>}
            {liveRoom && !connected && <span className="quiet-note">Sala desconectada</span>}
          </footer>
        </section>
        {roomTools && room.state.membership && <>
          <section className="workspace-board" aria-label="Painel da lousa" hidden={!layout.visible('board')} inert={!layout.visible('board')}>
            <BoardPanel key={room.state.membership.participantId}
              membership={room.state.membership} connected={connected} provider={room.session.provider ?? undefined}
              hidden={!layout.visible('board')} tools={dockHandle('board')}/>
          </section>
          <div className="preview-chat workspace-chat" hidden={!layout.visible('chat')} inert={!layout.visible('chat')}>
            <Suspense fallback={null}>
              <RoomChat key={room.state.membership.participantId} membership={room.state.membership} hidden={!layout.visible('chat')}
                offline={!connected} online={room.state.room?.participants.filter(item => item.connected).length}
                tools={dockHandle('chat')} close={() => showChat(false)}/>
            </Suspense>
          </div>
        </>}
        {challenge && <section className="workspace-tests glass" aria-label="Painel de testes" hidden={!layout.visible('tests')}>
          <header className="context-heading">{dockHandle('tests')}<span>Testes</span><button className="icon-button" aria-label="Recolher testes" onClick={() => setTestsOpen(false)}><Icon name="close"/></button></header>
          <div className="context-scroll"><TestsPreview key={challenge.id} tests={tests} onAdd={addTest} onEdit={editTest}
            onRemove={removeTest} removableFrom={challenge?.testCases.length ?? 0}
            canAdd={customTests.length < 20}
            onRun={test => start('case', test.inputs)} runDisabled={isBusy}/></div>
        </section>}
        <aside className="learn-diagnostics glass" aria-label="Diagnósticos" hidden={!layout.visible('diagnostics')}>
          <header className="context-heading">{dockHandle('diagnostics')}<span><Icon name="alert"/>Diagnósticos</span><button className="icon-button" aria-label="Fechar diagnósticos" onClick={() => { setDiagnosticsOpen(false); editor.current?.focus(); }}><Icon name="close"/></button></header><div className="context-scroll">{diagnosticCount === 0 && <p className="quiet-note">{result && stale ? 'O código mudou. Execute novamente para atualizar os diagnósticos.' : 'Nenhum diagnóstico nesta execução.'}</p>}
            {diagnostics.map(group => group.issues.length > 0 && <section key={group.label} aria-label={group.label}>
              <h3 className="eyebrow">{group.label}</h3>
              {group.issues.map((item, index) => <article key={index}><p>{item.message}</p>
                {item.line > 0 && <button className="text-button" onClick={() => locate(item.line, item.column)}>Linha {item.line}, coluna {item.column}<Icon name="arrow"/></button>}
              </article>)}
            </section>)}</div>
        </aside>
        {layout.geometry.dividers.map(divider => <Divider key={divider.id} dividerId={divider.id} label={`Divisória ${divider.id}`} axis={divider.axis}
          value={divider.ratio * divider.available} min={divider.min} max={divider.max}
          style={{ left:divider.rect.x, top:divider.rect.y, width:divider.rect.width, height:divider.rect.height }} onResizing={layout.setResizing}
          onChange={value => layout.resize(divider.id, value / divider.available)}/>)}
        {panelDrag.preview && <DockPreview preview={panelDrag.preview}/>}
      </div>
    </main>
    {entry && !room.state.membership && <RoomEntry session={room.session} initialCreate={entry === 'create'}
      close={() => {room.session.cancelEntry();setEntry(null);}}/>}
    {liveRoom && historyOpen && room.state.membership && <Suspense fallback={null}>
      <RoomHistoryDialog key={room.state.membership.participantId}
        target={{roomId:room.state.membership.roomId, token:room.state.membership.resumeToken, title:room.state.room?.title}}
        close={() => setHistoryOpen(false)}/>
    </Suspense>}
    {endConfirm && account && <ChallengeDialog title="Encerrar sala" close={() => setEndConfirm(false)}>
      <div className="workspace-resources">
        <p>A sala será encerrada para todos. O histórico será descartado quando a última pessoa sair.</p>
        {room.state.message && <p role="alert">{room.state.message}</p>}
        <div className="resource-actions">
          <button onClick={() => setEndConfirm(false)}>Cancelar</button>
          <button className="primary-button" disabled={room.state.busy} onClick={() => {
            void room.session.end().then(done => { if (done) setEndConfirm(false); });
          }}>Encerrar sala</button>
        </div>
      </div>
    </ChallengeDialog>}
    {list && <Suspense fallback={null}>
      <ChallengeCatalog selectedId={challenges.state.selected?.id ?? null} choose={selectChallenge} close={closeCatalog}
        loading={challenges.state.loading} error={challenges.state.error}/>
    </Suspense>}
  </div>;
}
