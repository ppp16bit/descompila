import './board.css';
import {useEffect,useId,useLayoutEffect,useMemo,useRef,useState,useSyncExternalStore,type CSSProperties,type PointerEvent,type ReactNode} from 'react';
import type {WebsocketProvider} from 'y-websocket';
import {Icon} from '../../components/ui/Icon';
import {boardColors,defaultBoardColor,geometries,hitShape,isGeometry,moveShape,recolorShape,type Geometry,type Point,type Shape,type Tool} from './model';
import {BoardShape} from './BoardShape';
import {BoardAttachments} from './BoardAttachments';
import {useRoomBoard} from './useRoomBoard';
import {BoardCursors} from './BoardCursors';
import {BoardStream} from './BoardStream';
import {applyBoardDraft,isBoardTrail,type BoardDraft} from './boardDraft';
import type {Membership} from '../../room-client';
const arrowTool = { id: 'arrow', name: 'Seta' } as const;
const tools = [{id:'pointer',name:'Selecionar'},{id:'pencil',name:'Lápis'},{id:'text',name:'Texto'},{id:'rectangle',name:'Retângulo'},arrowTool,{id:'eraser',name:'Borracha'}] as const;
const shapeOptions = [...geometries, arrowTool];
type Gesture = { pointerId: number; before: Shape[]; draft: BoardDraft };

export function LocalBoard({hidden=false,media=false,upload:controlledUpload,setUpload,tools:layoutTools,membership,connected=false,provider,hideAttachments=false}:{
 hidden?:boolean;media?:boolean;upload?:boolean;setUpload?:(value:boolean)=>void;tools?:ReactNode;
 membership?:Membership;connected?:boolean;provider?:WebsocketProvider;
 hideAttachments?:boolean;
}){
 const shared = useRoomBoard(membership, connected && !hidden);
 const stream = useMemo(() => new BoardStream(), []);
 const notify = shared?.notify;
 const live = Boolean(shared?.realtime && provider && connected && !hidden);
 useEffect(() => {
   if (live && provider && notify) return stream.watch(provider, notify);
 }, [live, notify, provider, stream]);
 const remoteDrafts = useSyncExternalStore(stream.subscribeDrafts, stream.getDrafts, stream.getDrafts);
 const [localUpload,setLocalUpload]=useState(false),[shapeMenu,setShapeMenu]=useState(false),[geometry,setGeometry]=useState<Geometry>('rectangle'),[attachmentCount,setAttachmentCount]=useState(0),[clearAttachments,setClearAttachments]=useState(0);
 const upload=controlledUpload??localUpload;
 function changeUpload(value:boolean){if(setUpload)setUpload(value);else setLocalUpload(value);}
 const [tool,setTool]=useState<Tool>('pencil'),[zoom,setZoom]=useState(1),[localShapes,setLocalShapes]=useState<Shape[]>([]),[selected,setSelected]=useState<number|null>(null);
 const [preview,setPreview]=useState<BoardDraft|null>(null);
 const stored = shared?.shapes ?? localShapes;
 const revision = shared?.revision ?? 0;
 const shapes = useMemo(() => {
   let result = stored;
   const drafts = remoteDrafts.filter(draft => draft.settled === undefined || draft.settled > revision);
   if (preview) drafts.push(preview);
   // Moves and erasures operate on accepted shapes. Other in-progress strokes
   // may be drawn at the same time without being affected by them.
   const drawing: BoardDraft[] = [];
   const moves = new Map<number, BoardDraft>();
   for (const draft of drafts) {
     if (draft.tool === 'eraser') result = applyBoardDraft(result, draft);
     else if (draft.tool === 'pointer') moves.set(draft.target!, draft);
     else drawing.push(draft);
   }
   for (const draft of moves.values()) result = applyBoardDraft(result, draft);
   for (const draft of drawing) result = applyBoardDraft(result, draft);
   return result;
 }, [stored, revision, remoteDrafts, preview]);
 const editable = !shared || shared.editable;
 const gesture = useRef<Gesture|null>(null);
 const gestureFrame = useRef<number | null>(null);
 const [text,setText]=useState(''),[textAt,setTextAt]=useState<Point|null>(null);
 const [color,setColor]=useState<string>(defaultBoardColor),[colorMenu,setColorMenu]=useState(false),[eraserPoint,setEraserPoint]=useState<Point|null>(null);
 const canvas=useRef<SVGSVGElement>(null),viewport=useRef<HTMLDivElement>(null),shapeTrigger=useRef<HTMLButtonElement>(null),attachmentTrigger=useRef<HTMLButtonElement>(null),colorTrigger=useRef<HTMLButtonElement>(null);
 useEffect(()=>{
   if (hidden) {
     changeUpload(false); setShapeMenu(false); setColorMenu(false); cancelGesture();
   }
 },[hidden]);
 useEffect(() => {
   if (membership && !connected) cancelGesture();
 }, [connected, membership]);
 useEffect(() => () => {
   if (gestureFrame.current !== null) cancelAnimationFrame(gestureFrame.current);
 }, []);
 function closeAttachments(){changeUpload(false);attachmentTrigger.current?.focus();}
 function applyShapes(after: Shape[], before = stored) {
   if (shared) return shared.commit(before, after);
   setLocalShapes(after);
 }
 function chooseTool(value:Tool){setTool(value);cancelGesture();setTextAt(null);setShapeMenu(false);setColorMenu(false);if(value!=='pointer')setSelected(null);if(isGeometry(value))setGeometry(value);}
 function toolButton(item: { id: Tool; name: string }, className?: string) {
   const active = tool === item.id;
   return <button key={item.id} className={className} data-tool={item.id} title={item.name} aria-label={item.name}
     aria-pressed={active} tabIndex={active ? 0 : -1} onClick={() => chooseTool(item.id)}><Icon name={item.id}/></button>;
 }
 function chooseColor(value:string){
   setColor(value);
   if (editable && selected !== null) applyShapes(stored.map(shape => shape.id === selected ? recolorShape(shape, value) : shape));
   setColorMenu(false);
   colorTrigger.current?.focus();
 }
 const [size,setSize]=useState({width:1000,height:600}),[toolbarBottom,setToolbarBottom]=useState(72);
 useLayoutEffect(()=>{
  const element=viewport.current!;
  function measure(){
   const width=element.clientWidth,height=element.clientHeight;
   if(toolbar.current)setToolbarBottom(toolbar.current.offsetTop+toolbar.current.offsetHeight+8);
   // Hidden panels keep their geometry; resizing never changes stored drawings.
   if(width&&height)setSize(previous=>previous.width===width&&previous.height===height?previous:{width,height});
  }
  measure();const observer=new ResizeObserver(measure);observer.observe(element);if(toolbar.current)observer.observe(toolbar.current);
  return ()=>observer.disconnect();
 },[]);
 // Zooming out expands the coordinate space, not an undrawable margin around it.
 const extent=Math.max(1,zoom),visibleScale=Math.min(1,zoom);
 const viewWidth = (membership ? 1200 : size.width) / visibleScale;
 const viewHeight = (membership ? 800 : size.height) / visibleScale;
 const surfaceSize = { width: `${extent * 100}%`, height: `${extent * 100}%` };
 function closeText(){setTextAt(null);canvas.current?.focus();}
 const next=useRef(1),toolbar=useRef<HTMLDivElement>(null),marker=useId().replaceAll(':','');
 function nextDrawingID() {
   if (!membership) return next.current++;
   const random = crypto.getRandomValues(new Uint32Array(2));
   return random[0] * 2 ** 21 + (random[1] >>> 11) || 1;
 }
 function point(e: {clientX:number;clientY:number}, inverse?: DOMMatrix): Point {
   const p=new DOMPoint(e.clientX,e.clientY).matrixTransform(inverse);
   return membership ? {x: Math.round(p.x * 100) / 100, y: Math.round(p.y * 100) / 100} : {x:p.x,y:p.y};
 }
 function schedulePreview() {
   if (gestureFrame.current !== null) return;
   gestureFrame.current = requestAnimationFrame(() => {
     gestureFrame.current = null;
     const current = gesture.current;
     if (!current) return;
     const draft = { ...current.draft, points: current.draft.points.slice() };
     setPreview(draft);
     stream.draft(draft);
   });
 }
 function addPoint(draft: BoardDraft, next: Point, final = false) {
   if (!isBoardTrail(draft.tool)) {
     draft.points[1] = next;
     return;
   }
   const last = draft.points.at(-1)!;
   const dx = last.x - next.x, dy = last.y - next.y;
   if (dx * dx + dy * dy <= (final ? 0 : .36)) return;
   // Keep a long stroke editable within the existing board point limit.
   if (draft.points.length === 4096) {
     draft.points = draft.points.filter((_, i) => i % 2 === 0 || i === 4095);
   }
   draft.points.push(next);
 }
 function down(e:PointerEvent<SVGSVGElement>){
   if (e.button !== 0 || gesture.current) return;
   const p = point(e, e.currentTarget.getScreenCTM()?.inverse());
   if (e.isPrimary) stream.cursor(p);
   if (!editable) return;
   e.currentTarget.focus();
   if (tool === 'text') {
     setTextAt(p); setText('');
     return;
   }
   let target: number | undefined;
   if (tool === 'pointer') {
     const hit = [...stored].reverse().find(shape => hitShape(shape, p));
     setSelected(hit?.id ?? null);
     if (!hit) return;
     setColor(hit.color ?? defaultBoardColor);
     target = hit.id;
   } else {
     setSelected(null);
     if (tool === 'eraser') setEraserPoint(p);
   }
   gesture.current = {
     pointerId: e.pointerId, before: stored,
     draft: { id: nextDrawingID(), tool, base: revision, target, color, points: isBoardTrail(tool) ? [p] : [p, p] },
   };
   schedulePreview();
   e.currentTarget.setPointerCapture(e.pointerId);
 }
 function move(e:PointerEvent<SVGSVGElement>){
   const current = gesture.current;
   if (!live && !current && tool !== 'eraser') return;
   const inverse = e.currentTarget.getScreenCTM()?.inverse();
   const p = point(e, inverse);
   if (live && e.isPrimary) {
     const bounds = current && viewport.current!.getBoundingClientRect();
     const inside = !bounds || (e.clientX >= bounds.left && e.clientX <= bounds.right && e.clientY >= bounds.top && e.clientY <= bounds.bottom);
     stream.cursor(inside ? p : null);
   }
   if (!editable) return;
   if (tool === 'eraser') setEraserPoint(p);
   if (!current || current.pointerId !== e.pointerId) return;
   if (isBoardTrail(current.draft.tool)) {
     for (const sample of e.nativeEvent.getCoalescedEvents?.() ?? []) addPoint(current.draft, point(sample, inverse));
   }
   addPoint(current.draft, p);
   schedulePreview();
 }
 function resetGesture() {
   gesture.current = null;
   if (gestureFrame.current !== null) cancelAnimationFrame(gestureFrame.current);
   gestureFrame.current = null;
   setPreview(null);
   setEraserPoint(null);
 }
 function cancelGesture() {
   if (!gesture.current) return;
   resetGesture();
   stream.draft(null);
   stream.flush();
 }
 function finishGesture(e: PointerEvent<SVGSVGElement>) {
   const current = gesture.current;
   if (current?.pointerId === e.pointerId) {
     if (editable) {
       const { before, draft } = current;
       addPoint(draft, point(e, e.currentTarget.getScreenCTM()?.inverse()), true);
       resetGesture();
       stream.draft(draft);
       stream.flush();
       const saved = applyShapes(applyBoardDraft(before, draft), before);
       if (shared) void Promise.resolve(saved).then(revision => stream.complete(draft.id, revision));
     } else cancelGesture();
   }
   if (e.isPrimary && e.pointerType === 'touch') stream.cursor(null);
 }
 function clearBoard() {
   if (!editable) return;
   cancelGesture();
   if (shared) shared.clear();
   else setLocalShapes([]);
   setSelected(null); setTextAt(null);
   if (!hideAttachments) setClearAttachments(value => value + 1);
   changeUpload(false); setShapeMenu(false); setColorMenu(false);
 }
 return <section className="local-board ws-secondary" style={{'--board-toolbar-bottom':`${toolbarBottom}px`} as CSSProperties} hidden={hidden} aria-label="Lousa" onPointerDown={event=>{if(!(event.target as Element).closest('.board-tools,.board-upload,.board-shape-menu,.board-color-menu')){if(upload)changeUpload(false);setShapeMenu(false);setColorMenu(false);}}} onKeyDown={event=>{if(event.key==='Escape'&&(upload||shapeMenu||colorMenu)){event.preventDefault();event.stopPropagation();if(upload)closeAttachments();if(colorMenu){setColorMenu(false);colorTrigger.current?.focus();}if(shapeMenu){setShapeMenu(false);shapeTrigger.current?.focus();}}}}>
  <div className="board-tools" ref={toolbar} role="toolbar" aria-label="Ferramentas da lousa" onKeyDown={e=>{if(!['ArrowLeft','ArrowRight','Home','End'].includes(e.key))return;const buttons=Array.from(e.currentTarget.querySelectorAll<HTMLButtonElement>('[data-tool]')).filter(button=>button.getClientRects().length);const i=buttons.indexOf(document.activeElement as HTMLButtonElement);if(i<0)return;e.preventDefault();const index=e.key==='Home'?0:e.key==='End'?buttons.length-1:(i+(e.key==='ArrowRight'?1:-1)+buttons.length)%buttons.length;chooseTool(buttons[index].dataset.tool as Tool);buttons[index].focus();}}>
   {layoutTools}
   {tools.map(t=>t.id==='rectangle'?<div className="board-geometry-control" key={t.id}>
    {toolButton(geometries.find(item=>item.id===geometry)!, 'board-geometry-shortcut')}
    {tool==='arrow'&&toolButton(arrowTool, 'board-compact-arrow')}
    <button ref={shapeTrigger} className="board-shapes-trigger" aria-label="Mais formas" aria-expanded={shapeMenu} aria-controls={`${marker}-shapes`} onClick={()=>{setShapeMenu(!shapeMenu);setColorMenu(false);changeUpload(false);}}><Icon name="chevron"/></button>
   </div>:toolButton(t, t.id==='arrow'?'board-direct-arrow':undefined))}
   <button ref={colorTrigger} className="board-color-trigger" aria-label="Cor do desenho" title="Cor do desenho" aria-expanded={colorMenu} aria-controls={`${marker}-colors`} onClick={()=>{setColorMenu(!colorMenu);setShapeMenu(false);changeUpload(false);}}><span style={{background:color}} aria-hidden="true"/></button>
   {!hideAttachments && <button ref={attachmentTrigger} className="board-attachment" aria-label="Adicionar à lousa" aria-expanded={upload} onClick={()=>{changeUpload(!upload);setShapeMenu(false);setColorMenu(false);}}><Icon name="attachment"/></button>}
  </div>
  {shapeMenu&&<div className="board-shape-menu" style={{top:toolbarBottom}} id={`${marker}-shapes`} role="group" aria-label="Formas geométricas" onKeyDown={event=>{if(!['ArrowLeft','ArrowRight','ArrowUp','ArrowDown','Home','End'].includes(event.key))return;const buttons=Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button')).filter(button=>button.getClientRects().length);const index=buttons.indexOf(document.activeElement as HTMLButtonElement);event.preventDefault();buttons[event.key==='Home'?0:event.key==='End'?buttons.length-1:(index+(['ArrowRight','ArrowDown'].includes(event.key)?1:-1)+buttons.length)%buttons.length].focus();}}>
   {shapeOptions.map((shape,index)=><button key={shape.id} className={shape.id==='arrow'?'board-arrow-option':undefined} autoFocus={index===0} aria-label={shape.name} aria-pressed={tool===shape.id} onClick={()=>{chooseTool(shape.id);canvas.current?.focus();}}><Icon name={shape.id}/><span>{shape.name}</span></button>)}
  </div>}
  {colorMenu&&<div className="board-color-menu" style={{top:toolbarBottom}} id={`${marker}-colors`} role="group" aria-label="Cores do desenho" onKeyDown={event=>{if(!['ArrowLeft','ArrowRight','ArrowUp','ArrowDown','Home','End'].includes(event.key))return;const buttons=Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button'));const index=buttons.indexOf(document.activeElement as HTMLButtonElement);event.preventDefault();buttons[event.key==='Home'?0:event.key==='End'?buttons.length-1:(index+(['ArrowRight','ArrowDown'].includes(event.key)?1:-1)+buttons.length)%buttons.length].focus();}}>
   {boardColors.map(item=><button key={item.value} autoFocus={color===item.value} aria-label={`Cor ${item.name}`} aria-pressed={color===item.value} onClick={()=>chooseColor(item.value)}><span style={{background:item.value}} aria-hidden="true"/>{item.name}</button>)}
  </div>}
  {shared?.message && <p className="board-attachment-notice ws-help" style={{top:toolbarBottom}} role="status">{shared.message}</p>}
  {textAt&&<form className="board-text-form" onSubmit={e=>{e.preventDefault();if(text&&editable){applyShapes([...stored,{id:nextDrawingID(),tool:'text',points:[textAt],text,color}]);closeText();}}} onKeyDown={e=>{if(e.key==='Escape'){e.stopPropagation();closeText();}}}><label>Texto da lousa<input autoFocus value={text} onChange={e=>setText(e.target.value)}/></label><button disabled={!text||!editable}>Inserir texto</button><button type="button" onClick={closeText}>Cancelar</button></form>}
  <div className="board-viewport" ref={viewport}><svg ref={canvas} className="board-canvas" viewBox={`0 0 ${viewWidth} ${viewHeight}`} preserveAspectRatio={membership?'none':'xMinYMin meet'} style={surfaceSize} tabIndex={0} aria-label="Área de desenho" aria-disabled={!editable} onPointerDown={down} onPointerMove={move} onPointerUp={finishGesture} onPointerCancel={()=>{cancelGesture();stream.cursor(null);}} onLostPointerCapture={cancelGesture} onPointerLeave={()=>{setEraserPoint(null);stream.cursor(null);}} onKeyDown={e=>{
    if (e.key === 'Escape' && gesture.current) {
      e.preventDefault(); e.stopPropagation(); cancelGesture(); return;
    }
    if (selected === null || !editable) return;
    if (['Delete','Backspace'].includes(e.key)) {
      e.preventDefault();
      applyShapes(stored.filter(shape => shape.id !== selected));
      setSelected(null);
    } else if (['ArrowLeft','ArrowRight','ArrowUp','ArrowDown'].includes(e.key)) {
      e.preventDefault();
      const delta=e.shiftKey?10:1;
      const dx = e.key === 'ArrowLeft' ? -delta : e.key === 'ArrowRight' ? delta : 0;
      const dy = e.key === 'ArrowUp' ? -delta : e.key === 'ArrowDown' ? delta : 0;
      applyShapes(stored.map(shape => shape.id === selected ? moveShape(shape, dx, dy) : shape));
    }
  }}>
   {shapes.map(shape=><BoardShape key={shape.id} shape={shape} prefix={marker} selected={selected===shape.id}/>)}
   {tool==='eraser'&&eraserPoint&&<circle className="board-eraser-cursor" cx={eraserPoint.x} cy={eraserPoint.y} r={10} style={{fill:'#c2c2b00a',stroke:'#c2c2b0',strokeWidth:1,pointerEvents:'none'}}/>}
  </svg>{shapes.length===0&&attachmentCount===0&&<p className="board-empty">A lousa está vazia</p>}
  {live && <BoardCursors stream={stream} viewWidth={viewWidth} viewHeight={viewHeight} width={size.width * extent} height={size.height * extent} size={surfaceSize}/>}</div>
  <div className="board-view-controls" aria-label="Visualização da lousa"><button title="Limpar lousa" aria-label="Limpar lousa" disabled={!editable} onClick={clearBoard}>Limpar</button><button onClick={()=>setZoom(z=>Math.max(.5,z-.25))} disabled={zoom===.5} aria-label="Diminuir zoom">−</button><output aria-label="Zoom">{Math.round(zoom*100)}%</output><button onClick={()=>setZoom(z=>Math.min(2,z+.25))} disabled={zoom===2} aria-label="Aumentar zoom">+</button></div>
  {!hideAttachments && <BoardAttachments clearSignal={clearAttachments} top={toolbarBottom} open={upload} close={closeAttachments} onCount={setAttachmentCount}/>}{media&&attachmentCount===0&&<p className="ws-help">Nenhum arquivo foi carregado.</p>}
 </section>;
}
