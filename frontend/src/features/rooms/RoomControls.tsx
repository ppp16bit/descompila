import { useEffect, useRef, useState } from 'react';
import { roleLabel, type RoomSession } from './session';
import { Icon } from '../../components/ui/Icon';
import { participantCursor } from './cursor';

export function RoomHeader({session,onLocate,onHistory,onEnd}:{
 session:RoomSession;onLocate?:(position:number)=>void;onHistory?:()=>void;onEnd?:()=>void;
}) {
 const s=session.getSnapshot(),m=s.membership!,role=s.role;
 const root=useRef<HTMLDivElement>(null),options=useRef<HTMLDetailsElement>(null);
 const [copyMessage,setCopyMessage]=useState(''),[,presenceChanged]=useState(0);
 const copyVersion=useRef(0),copyTimer=useRef<ReturnType<typeof setTimeout>|null>(null);
 useEffect(()=>{
  const awareness=session.provider?.awareness;
  const changed=()=>presenceChanged(value=>value+1);
  awareness?.on('change',changed);
  return ()=>{awareness?.off('change',changed);};
 },[session,s.generation]);
 useEffect(()=>{setCopyMessage('');copyVersion.current++;return ()=>{copyVersion.current++;if(copyTimer.current)clearTimeout(copyTimer.current);};},[m.accessCode]);
 useEffect(()=>{
  function close(event:PointerEvent){if(options.current&&!root.current?.contains(event.target as Node))options.current.open=false;}
  document.addEventListener('pointerdown',close);
  return ()=>document.removeEventListener('pointerdown',close);
 },[]);
 useEffect(()=>{
  // Docked contexts can be short; keep menus outside their scroll clipping area.
  const header=root.current,menu=options.current;
  const panel=menu?.querySelector<HTMLElement>('.room-popover'),trigger=menu?.querySelector('summary');
  if(!header?.closest('.room-live-context')||!menu||!panel||!trigger)return;
  const positionMenu=()=>{
   if(!menu.open)return;
   const bounds=trigger.getBoundingClientRect();
   const leftEdge=Math.max(12,(header.closest('main')?.getBoundingClientRect().left??0)+12);
   const width=Math.min(300,window.innerWidth-leftEdge-12);
   const below=Math.max(0,window.innerHeight-bounds.bottom-18),above=Math.max(0,bounds.top-18);
   const maxHeight=Math.min(window.innerHeight*.6,Math.max(above,below));
   Object.assign(panel.style,{position:'fixed',width:`${width}px`,maxWidth:'none',maxHeight:`${maxHeight}px`,right:'auto',margin:'0',left:`${Math.max(leftEdge,Math.min(bounds.left,window.innerWidth-width-12))}px`});
   const height=panel.getBoundingClientRect().height;
   const top=below>=height?bounds.bottom+6:bounds.top-height-6;
   panel.style.top=`${Math.max(12,Math.min(top,window.innerHeight-height-12))}px`;
  };
  menu.addEventListener('toggle',positionMenu);
  window.addEventListener('resize',positionMenu);window.addEventListener('scroll',positionMenu,true);
  const observer=new ResizeObserver(positionMenu);observer.observe(header);observer.observe(panel);
  return ()=>{menu.removeEventListener('toggle',positionMenu);window.removeEventListener('resize',positionMenu);window.removeEventListener('scroll',positionMenu,true);observer.disconnect();};
 },[]);
 function closeMenu(restoreFocus=false){
  const menu=options.current;
  if(!menu?.open)return;
  menu.open=false;
  if(restoreFocus)menu.querySelector('summary')?.focus();
 }
 async function copyCode(){
  const version=++copyVersion.current;if(copyTimer.current)clearTimeout(copyTimer.current);
  try{await navigator.clipboard.writeText(m.accessCode);if(version===copyVersion.current){setCopyMessage('Código copiado');copyTimer.current=setTimeout(()=>setCopyMessage(''),3000);}}
  catch{if(version===copyVersion.current)setCopyMessage('Não foi possível copiar. Selecione o código.');}
 }
 const currentParticipants=(s.room?.participants??[]).slice().sort((a,b)=>Number(!!b.isCreator)-Number(!!a.isCreator));
 const participantsLabel=<><Icon name="people"/><span>Participantes</span><span className="room-participant-count">{currentParticipants.filter(p=>p.connected).length}</span></>;
 const roster=currentParticipants.length===0 ? <p className="room-participants-empty">Atualizando participantes…</p> :
  <ul className="room-participant-list">{currentParticipants.map(p=>{
    const own=p.participantId===m.participantId;
    const position=!own&&p.connected&&session.doc?participantCursor(session.doc,session.provider?.awareness.getStates().values()??[],p.participantId):null;
    const line=position!==null&&session.doc?session.doc.getText('source').toString().slice(0,position).split('\n').length:null;
    return <li key={p.participantId}>
     <div className="room-participant-name">{own?<span>{p.name}</span>:<button disabled={position===null||!onLocate} aria-label={`Ir para o cursor de ${p.name}`} title={position===null?'Cursor indisponível':`Ir para o cursor de ${p.name}`} onClick={()=>{
      // Re-resolve at click time: the remote cursor may have moved since the list rendered.
      const latest=session.doc?participantCursor(session.doc,session.provider?.awareness.getStates().values()??[],p.participantId):null;
      if(latest!==null&&onLocate){closeMenu();onLocate(latest);}
     }}>{p.name}</button>}{(p.isCreator||own)&&<span className="room-participant-labels">
       {p.isCreator&&<small className="room-participant-creator">Criador</small>}
       {own&&<small>Você</small>}
     </span>}</div>
     {(!p.connected||line!==null)&&
       <small>{p.connected?`Localizar no editor · linha ${line}`:'Desconectado'}</small>}
    </li>;
   })}</ul>;
 const connection=s.connection==='Conectado'?'connected':s.closed||s.blocked||s.connection==='Desconectado'?'disconnected':'connecting';
 return <div className="live-room-header" ref={root} onKeyDown={event=>{if(event.key==='Escape'&&options.current?.open){event.preventDefault();event.stopPropagation();closeMenu(true);}}}>
  <div className="room-access">
   <div className="room-code-value">
    <span className="room-code-label">Código da sala</span>
    <span className="room-code">{m.accessCode}</span>
    <span className={`room-connection-dot room-connection-${connection}`} role="status" aria-label={s.connection} title={s.connection}/>
   </div>
   <button className="room-copy-button" aria-label="Copiar código" title="Copiar código" onClick={()=>void copyCode()}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 8h12v12H8zM16 8V4H4v12h4"/></svg><span>Copiar</span></button>
   <span className="room-copy-feedback" role="status" aria-live="polite">{copyMessage}</span>
  </div>
  <div className="room-toolbar-actions">
  <div className="room-participants-heading">{participantsLabel}</div>
  <span className={`room-role room-role-${role} sr-only`}>{roleLabel(role)}</span>
  <details ref={options} className="room-options">
   <summary aria-label="Menu da sala" title="Menu da sala"><span aria-hidden="true">⋯</span></summary>
   <div className="room-popover"><span className="room-menu-connection"><i className={`room-connection-dot room-connection-${connection}`}/>{s.connection}</span>
    <button onClick={()=>{closeMenu();session.reconnect();}} disabled={s.blocked||s.closed}>Reconectar</button>
    <button onClick={()=>{closeMenu();void session.refresh();}} disabled={s.closed}>Atualizar estado</button>
    {onHistory && <button onClick={()=>{closeMenu();onHistory();}}>Histórico da sala</button>}
    {onEnd && <button onClick={()=>{closeMenu();onEnd();}} disabled={s.busy||s.closed}>Encerrar sala</button>}
    <button className="room-leave-button" onClick={()=>{closeMenu();void session.leave();}} disabled={s.busy}>Sair da sala</button>
   </div>
  </details></div>
  <div className="room-sidebar-participants">{roster}</div>
 </div>;
}
export function RoomNotice({session}:{session:RoomSession}){
 const s=session.getSnapshot();
 return <>{s.closed&&<div className="room-connection" role="alert">Sala encerrada ou participação expirada. Copie seu texto antes de sair.<button onClick={session.abandon}>Voltar ao editor</button></div>}
 {s.connection!=='Conectado'&&!s.closed&&<div className="room-connection" role="status">{s.connection}{!s.blocked&&<button onClick={session.reconnect}>Reconectar</button>}</div>}
 {s.message&&<p className="room-error" role="alert">{s.message}</p>}
 {s.rejected!==null&&<details className="room-recovery" open={s.blocked}><summary>Seu texto preservado</summary><textarea readOnly value={s.rejected} aria-label="Texto recusado para copiar"/><button onClick={()=>void navigator.clipboard.writeText(s.rejected!).catch(()=>undefined)}>Copiar texto</button><button disabled={s.closed} onClick={session.recover}>Recarregar estado aceito pelo servidor</button></details>}</>;
}
