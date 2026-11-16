import './board.css';
import {useEffect,useId,useLayoutEffect,useRef,useState,type CSSProperties,type PointerEvent,type ReactNode} from 'react';
import {Icon} from '../../components/ui/Icon';
import {boardColors,defaultBoardColor,eraseShape,geometries,hitShape,isGeometry,moveShape,recolorShape,type Geometry,type Point,type Shape,type Tool} from './model';
import {BoardShape} from './BoardShape';
import {BoardAttachments} from './BoardAttachments';
const tools = [{id:'pointer',name:'Selecionar'},{id:'pencil',name:'Lápis'},{id:'text',name:'Texto'},{id:'rectangle',name:'Retângulo'},{id:'arrow',name:'Seta'},{id:'eraser',name:'Borracha'}] as const;
export function LocalBoard({hidden=false,close,media=false,upload:controlledUpload,setUpload,tools:layoutTools}:{hidden?:boolean;close:()=>void;media?:boolean;upload?:boolean;setUpload?:(value:boolean)=>void;tools?:ReactNode}){
 const [localUpload,setLocalUpload]=useState(false),[shapeMenu,setShapeMenu]=useState(false),[geometry,setGeometry]=useState<Geometry>('rectangle'),[attachmentCount,setAttachmentCount]=useState(0),[clearAttachments,setClearAttachments]=useState(0);
 const upload=controlledUpload??localUpload;
 function changeUpload(value:boolean){if(setUpload)setUpload(value);else setLocalUpload(value);}
 const [tool,setTool]=useState<Tool>('pencil'),[zoom,setZoom]=useState(1),[shapes,setShapes]=useState<Shape[]>([]),[selected,setSelected]=useState<number|null>(null);
 const [text,setText]=useState(''),[textAt,setTextAt]=useState<Point|null>(null);
 const [color,setColor]=useState<string>(defaultBoardColor),[colorMenu,setColorMenu]=useState(false),[eraserPoint,setEraserPoint]=useState<Point|null>(null);
 const canvas=useRef<SVGSVGElement>(null),viewport=useRef<HTMLDivElement>(null),shapeTrigger=useRef<HTMLButtonElement>(null),attachmentTrigger=useRef<HTMLButtonElement>(null),colorTrigger=useRef<HTMLButtonElement>(null);
 const erasing=useRef<Point|null>(null);
 useEffect(()=>{if(hidden){changeUpload(false);setShapeMenu(false);setColorMenu(false);erasing.current=null;setEraserPoint(null);}},[hidden]);
 function closeAttachments(){changeUpload(false);attachmentTrigger.current?.focus();}
 function chooseTool(value:Tool){setTool(value);drag.current=null;erasing.current=null;setTextAt(null);setShapeMenu(false);setColorMenu(false);if(value!=='pointer')setSelected(null);if(isGeometry(value))setGeometry(value);}
 function chooseColor(value:string){setColor(value);if(selected!==null)setShapes(previous=>previous.map(shape=>shape.id===selected?recolorShape(shape,value):shape));setColorMenu(false);colorTrigger.current?.focus();}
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
 function closeText(){setTextAt(null);canvas.current?.focus();}
 const next=useRef(1),drag=useRef<{start:Point;shape:Shape}|null>(null),toolbar=useRef<HTMLDivElement>(null),marker=useId().replaceAll(':','');
 function point(e:PointerEvent<SVGSVGElement>):Point{const matrix=e.currentTarget.getScreenCTM();const p=new DOMPoint(e.clientX,e.clientY).matrixTransform(matrix?.inverse());return {x:p.x,y:p.y};}
 function down(e:PointerEvent<SVGSVGElement>){
  if(e.button!==0)return;e.currentTarget.focus();const p=point(e);const hit=[...shapes].reverse().find(shape=>hitShape(shape,p));
  if(tool==='text'){setTextAt(p);setText('');return;}
  if(tool==='eraser'){setShapes(previous=>previous.map(shape=>eraseShape(shape,p,p)));setSelected(null);erasing.current=p;setEraserPoint(p);e.currentTarget.setPointerCapture(e.pointerId);return;}
  if(tool==='pointer'){setSelected(hit?.id??null);if(hit)setColor(hit.color??defaultBoardColor);drag.current=hit?{start:p,shape:hit}:null;}
  else{const shape:Shape={id:next.current++,tool,points:[p,p],color};setShapes(s=>[...s,shape]);setSelected(null);drag.current={start:p,shape};}
  e.currentTarget.setPointerCapture(e.pointerId);
 }
 function move(e:PointerEvent<SVGSVGElement>){const p=point(e);if(tool==='eraser')setEraserPoint(p);if(erasing.current){const from=erasing.current;setShapes(previous=>previous.map(shape=>eraseShape(shape,from,p)));erasing.current=p;return;}const current=drag.current;if(!current)return;
  setShapes(s=>s.map(shape=>shape.id!==current.shape.id?shape:tool==='pointer'?moveShape(current.shape,p.x-current.start.x,p.y-current.start.y):{...shape,points:tool==='pencil'?[...shape.points,p]:[current.start,p]}));
 }
 return <section className="local-board ws-secondary" style={{'--board-toolbar-bottom':`${toolbarBottom}px`} as CSSProperties} hidden={hidden} aria-label="Lousa" onPointerDown={event=>{if(!(event.target as Element).closest('.board-tools,.board-upload,.board-shape-menu,.board-color-menu')){if(upload)changeUpload(false);setShapeMenu(false);setColorMenu(false);}}} onKeyDown={event=>{if(event.key==='Escape'&&(upload||shapeMenu||colorMenu)){event.preventDefault();event.stopPropagation();if(upload)closeAttachments();if(colorMenu){setColorMenu(false);colorTrigger.current?.focus();}if(shapeMenu){setShapeMenu(false);shapeTrigger.current?.focus();}}}}>
  <div className="board-tools" ref={toolbar} role="toolbar" aria-label="Ferramentas da lousa" onKeyDown={e=>{if(!['ArrowLeft','ArrowRight','Home','End'].includes(e.key))return;const buttons=Array.from(toolbar.current!.querySelectorAll<HTMLButtonElement>('[data-tool]'));const i=buttons.indexOf(document.activeElement as HTMLButtonElement);if(i<0)return;e.preventDefault();const index=e.key==='Home'?0:e.key==='End'?buttons.length-1:(i+(e.key==='ArrowRight'?1:-1)+buttons.length)%buttons.length;chooseTool(buttons[index].dataset.tool as Tool);buttons[index].focus();}}>
   {layoutTools}
   {tools.map(t=>t.id==='rectangle'?<div className="board-geometry-control" key={t.id}>
    <button data-tool={geometry} title={geometries.find(value=>value.id===geometry)!.name} aria-label={geometries.find(value=>value.id===geometry)!.name} aria-pressed={isGeometry(tool)} tabIndex={isGeometry(tool)?0:-1} onClick={()=>chooseTool(geometry)}><Icon name={geometry}/></button>
    <button ref={shapeTrigger} className="board-shapes-trigger" aria-label="Mais formas" aria-expanded={shapeMenu} aria-controls={`${marker}-shapes`} onClick={()=>{setShapeMenu(!shapeMenu);setColorMenu(false);changeUpload(false);}}><Icon name="chevron"/></button>
   </div>:<button data-tool={t.id} key={t.id} title={t.name} aria-label={t.name} aria-pressed={tool===t.id} tabIndex={tool===t.id?0:-1} onClick={()=>chooseTool(t.id)}><Icon name={t.id}/></button>)}
   <button ref={colorTrigger} className="board-color-trigger" aria-label="Cor do desenho" title="Cor do desenho" aria-expanded={colorMenu} aria-controls={`${marker}-colors`} onClick={()=>{setColorMenu(!colorMenu);setShapeMenu(false);changeUpload(false);}}><span style={{background:color}} aria-hidden="true"/></button>
   <button ref={attachmentTrigger} className="board-attachment" aria-label="Adicionar à lousa" aria-expanded={upload} onClick={()=>{changeUpload(!upload);setShapeMenu(false);setColorMenu(false);}}><Icon name="attachment"/></button>
  </div>
  {shapeMenu&&<div className="board-shape-menu" style={{top:toolbarBottom}} id={`${marker}-shapes`} role="group" aria-label="Formas geométricas" onKeyDown={event=>{if(!['ArrowLeft','ArrowRight','ArrowUp','ArrowDown','Home','End'].includes(event.key))return;const buttons=Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button'));const index=buttons.indexOf(document.activeElement as HTMLButtonElement);event.preventDefault();buttons[event.key==='Home'?0:event.key==='End'?buttons.length-1:(index+(['ArrowRight','ArrowDown'].includes(event.key)?1:-1)+buttons.length)%buttons.length].focus();}}>
   {geometries.map((shape,index)=><button key={shape.id} autoFocus={index===0} aria-label={shape.name} aria-pressed={tool===shape.id} onClick={()=>{chooseTool(shape.id);canvas.current?.focus();}}><Icon name={shape.id}/><span>{shape.name}</span></button>)}
  </div>}
  {colorMenu&&<div className="board-color-menu" style={{top:toolbarBottom}} id={`${marker}-colors`} role="group" aria-label="Cores do desenho" onKeyDown={event=>{if(!['ArrowLeft','ArrowRight','ArrowUp','ArrowDown','Home','End'].includes(event.key))return;const buttons=Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>('button'));const index=buttons.indexOf(document.activeElement as HTMLButtonElement);event.preventDefault();buttons[event.key==='Home'?0:event.key==='End'?buttons.length-1:(index+(['ArrowRight','ArrowDown'].includes(event.key)?1:-1)+buttons.length)%buttons.length].focus();}}>
   {boardColors.map(item=><button key={item.value} autoFocus={color===item.value} aria-label={`Cor ${item.name}`} aria-pressed={color===item.value} onClick={()=>chooseColor(item.value)}><span style={{background:item.value}} aria-hidden="true"/>{item.name}</button>)}
  </div>}
  {textAt&&<form className="board-text-form" onSubmit={e=>{e.preventDefault();if(text){setShapes(s=>[...s,{id:next.current++,tool:'text',points:[textAt],text,color}]);closeText();}}} onKeyDown={e=>{if(e.key==='Escape'){e.stopPropagation();closeText();}}}><label>Texto da lousa<input autoFocus value={text} onChange={e=>setText(e.target.value)}/></label><button disabled={!text}>Inserir texto</button><button type="button" onClick={closeText}>Cancelar</button></form>}
  <div className="board-viewport" ref={viewport}><svg ref={canvas} className="board-canvas" viewBox={`0 0 ${size.width/visibleScale} ${size.height/visibleScale}`} preserveAspectRatio="xMinYMin meet" style={{width:`${extent*100}%`,height:`${extent*100}%`}} tabIndex={0} aria-label="Área de desenho" onPointerDown={down} onPointerMove={move} onPointerUp={()=>{drag.current=null;erasing.current=null;}} onPointerCancel={()=>{drag.current=null;erasing.current=null;setEraserPoint(null);}} onLostPointerCapture={()=>{drag.current=null;erasing.current=null;}} onPointerLeave={()=>setEraserPoint(null)} onKeyDown={e=>{if(selected===null)return;if(['Delete','Backspace'].includes(e.key)){e.preventDefault();setShapes(s=>s.filter(shape=>shape.id!==selected));setSelected(null);}else if(['ArrowLeft','ArrowRight','ArrowUp','ArrowDown'].includes(e.key)){e.preventDefault();const delta=e.shiftKey?10:1;setShapes(s=>s.map(shape=>shape.id===selected?moveShape(shape,e.key==='ArrowLeft'?-delta:e.key==='ArrowRight'?delta:0,e.key==='ArrowUp'?-delta:e.key==='ArrowDown'?delta:0):shape));}}}>
   {shapes.map(shape=><BoardShape key={shape.id} shape={shape} prefix={marker} selected={selected===shape.id}/>)}
   {tool==='eraser'&&eraserPoint&&<circle className="board-eraser-cursor" cx={eraserPoint.x} cy={eraserPoint.y} r={10} style={{fill:'#c2c2b00a',stroke:'#c2c2b0',strokeWidth:1,pointerEvents:'none'}}/>}
  </svg>{shapes.length===0&&attachmentCount===0&&<p className="board-empty">A lousa está vazia</p>}</div>
  <div className="board-view-controls" aria-label="Visualização da lousa"><button title="Limpar lousa" aria-label="Limpar lousa" onClick={()=>{setShapes([]);setSelected(null);setTextAt(null);setClearAttachments(value=>value+1);changeUpload(false);setShapeMenu(false);setColorMenu(false);}}>Limpar</button><button onClick={()=>setZoom(z=>Math.max(.5,z-.25))} disabled={zoom===.5} aria-label="Diminuir zoom">−</button><output aria-label="Zoom">{Math.round(zoom*100)}%</output><button onClick={()=>setZoom(z=>Math.min(2,z+.25))} disabled={zoom===2} aria-label="Aumentar zoom">+</button></div>
  <BoardAttachments clearSignal={clearAttachments} top={toolbarBottom} open={upload} close={closeAttachments} onCount={setAttachmentCount}/>{media&&attachmentCount===0&&<p className="ws-help">Nenhum arquivo foi carregado.</p>}
 </section>;
}
