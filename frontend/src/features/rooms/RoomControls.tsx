import { useEffect, useRef, useState } from 'react';
import { ChallengeDialog } from '../challenges/ChallengeDialog';
import { useAccount } from '../access/AccountProvider';
import type {LocalProfileValue} from '../profile/LocalProfile';
import { roleLabel, type Role, type RoomSession } from './session';
import { Icon } from '../../components/ui/Icon';
import { participantCursor } from './cursor';
import './room-entry.css';
export function RoomEntry({session,close,profile,initialCreate=false}:{
  session:RoomSession;close:()=>void;profile?:LocalProfileValue;initialCreate?:boolean;
}){
  const [create,setCreate]=useState(initialCreate),[name,setName]=useState(profile?.name??''),[role,setRole]=useState<Role>(profile?.role??'aluno'),[code,setCode]=useState('');
  const access = useAccount();
  const user = access?.session?.user;
  const state=session.getSnapshot();
  const busy = state.busy || access?.checking;
  return <ChallengeDialog title={create?'Criar uma sala':'Entrar em uma sala'} close={close}><form className="room-form" onSubmit={e=>{
    e.preventDefault();
    if (!busy) void session.enter(user?.name ?? name, user?.role ?? role, create ? undefined : code);
  }}>
    {state.message&&<p className="room-error" role="alert">{state.message}</p>}
    <label>Seu nome<input autoComplete="nickname" required readOnly={!!user} value={user?.name ?? name} onChange={e=>setName(e.target.value)} /></label>
    <label>Identificação visual<select disabled={!!user} value={user?.role ?? role} onChange={e=>setRole(e.target.value as Role)}><option value="aluno">Aluno</option><option value="professor">Professor</option></select></label>
    {!create&&<label>Código da sala<input required value={code} onChange={e=>setCode(e.target.value)} placeholder="Código de acesso" /></label>}
    <button className="room-primary" disabled={busy}>{state.busy?'Conectando…':create?'Criar sala':'Entrar'}</button>
    <button type="button" disabled={state.busy} onClick={()=>setCreate(!create)}>{create?'Entrar com um código':'Criar uma sala'}</button>
  </form></ChallengeDialog>;
}
export function RoomHeader({session,profile,onLocate,onHistory,onEnd,inlineParticipants=false}:{
 session:RoomSession;profile?:LocalProfileValue;onLocate?:(position:number)=>void;onHistory?:()=>void;onEnd?:()=>void;inlineParticipants?:boolean;
}) {
 const s=session.getSnapshot(),m=s.membership!,role=profile?.role??s.role;
 const root=useRef<HTMLDivElement>(null),participants=useRef<HTMLDetailsElement>(null),options=useRef<HTMLDetailsElement>(null);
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
  function close(event:PointerEvent){if(!root.current?.contains(event.target as Node)){if(participants.current)participants.current.open=false;if(options.current)options.current.open=false;}}
  document.addEventListener('pointerdown',close);
  return ()=>document.removeEventListener('pointerdown',close);
 },[]);
 useEffect(()=>{
  // Docked contexts can be short; keep menus outside their scroll clipping area.
  if(!root.current?.closest('.room-live-context'))return;
  function positionMenus(){
   for(const details of [participants.current,options.current]){
    const panel=details?.querySelector<HTMLElement>('.room-popover'),trigger=details?.querySelector('summary');
    if(!details?.open||!panel||!trigger)continue;
    const bounds=trigger.getBoundingClientRect();
    const leftEdge=Math.max(12,(root.current?.closest('main')?.getBoundingClientRect().left??0)+12);
    const width=Math.min(300,window.innerWidth-leftEdge-12);
    const below=Math.max(0,window.innerHeight-bounds.bottom-18),above=Math.max(0,bounds.top-18);
    const maxHeight=Math.min(window.innerHeight*.6,Math.max(above,below));
    Object.assign(panel.style,{position:'fixed',width:`${width}px`,maxWidth:'none',maxHeight:`${maxHeight}px`,right:'auto',margin:'0',left:`${Math.max(leftEdge,Math.min(bounds.left,window.innerWidth-width-12))}px`});
    const height=panel.getBoundingClientRect().height;
    const top=below>=height?bounds.bottom+6:bounds.top-height-6;
    panel.style.top=`${Math.max(12,Math.min(top,window.innerHeight-height-12))}px`;
   }
  }
  const details=[participants.current,options.current].filter(element=>element!==null);
  details.forEach(element=>element.addEventListener('toggle',positionMenus));
  window.addEventListener('resize',positionMenus);window.addEventListener('scroll',positionMenus,true);
  const observer=new ResizeObserver(positionMenus);observer.observe(root.current);
  details.forEach(element=>{const panel=element.querySelector('.room-popover');if(panel)observer.observe(panel);});
  return ()=>{details.forEach(element=>element.removeEventListener('toggle',positionMenus));window.removeEventListener('resize',positionMenus);window.removeEventListener('scroll',positionMenus,true);observer.disconnect();};
 },[inlineParticipants]);
 function closeMenus(restoreFocus=false){
  for(const details of [participants.current,options.current])if(details?.open){details.open=false;if(restoreFocus)details.querySelector('summary')?.focus();}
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
      // Re-resolve at click time: the remote cursor may have moved since opening the list.
      const latest=session.doc?participantCursor(session.doc,session.provider?.awareness.getStates().values()??[],p.participantId):null;
      if(latest!==null&&onLocate){closeMenus();onLocate(latest);}
     }}>{p.name}</button>}{(p.isCreator||own)&&<span className="room-participant-labels">
       {p.isCreator&&<small className="room-participant-creator">Criador</small>}
       {own&&<small>Você</small>}
     </span>}</div>
     {(!inlineParticipants||!p.connected||line!==null)&&
       <small>{p.connected?(own?'Conectado':position===null?'Cursor indisponível':`Localizar no editor · linha ${line}`):'Desconectado'}</small>}
    </li>;
   })}</ul>;
 const connection=s.connection==='Conectado'?'connected':s.closed||s.blocked||s.connection==='Desconectado'?'disconnected':'connecting';
 return <div className="live-room-header" ref={root} onKeyDown={event=>{if(event.key==='Escape'&&(participants.current?.open||options.current?.open)){event.preventDefault();event.stopPropagation();closeMenus(true);}}}>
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
  {inlineParticipants ? <div className="room-participants-heading">{participantsLabel}</div> :
    <details ref={participants} className="room-participants" onToggle={event=>{if(event.currentTarget.open&&options.current)options.current.open=false;}}>
      <summary aria-label="Participantes">{participantsLabel}</summary>
      <div className="room-popover"><strong>Participantes</strong>{roster}</div>
    </details>}
  <span className={`room-role room-role-${role} sr-only`}>{roleLabel(role)}</span>
  <details ref={options} className="room-options" onToggle={event=>{if(event.currentTarget.open&&participants.current)participants.current.open=false;}}>
   <summary aria-label="Menu da sala" title="Menu da sala"><span aria-hidden="true">⋯</span></summary>
   <div className="room-popover"><span className="room-menu-connection"><i className={`room-connection-dot room-connection-${connection}`}/>{s.connection}</span>
    <button onClick={()=>{closeMenus();session.reconnect();}} disabled={s.blocked||s.closed}>Reconectar</button>
    <button onClick={()=>{closeMenus();void session.refresh();}} disabled={s.closed}>Atualizar estado</button>
    {onHistory && <button onClick={()=>{closeMenus();onHistory();}}>Histórico da sala</button>}
    {onEnd && <button onClick={()=>{closeMenus();onEnd();}} disabled={s.busy||s.closed}>Encerrar sala</button>}
    <button className="room-leave-button" onClick={()=>{closeMenus();void session.leave();}} disabled={s.busy}>Sair da sala</button>
   </div>
  </details></div>
  {inlineParticipants&&<div className="room-sidebar-participants">{roster}</div>}
 </div>;
}
export function RoomNotice({session}:{session:RoomSession}){
 const s=session.getSnapshot();
 return <>{s.closed&&<div className="room-connection" role="alert">Sala encerrada ou participação expirada. Copie seu texto antes de sair.<button onClick={session.abandon}>Voltar ao editor</button></div>}
 {s.connection!=='Conectado'&&!s.closed&&<div className="room-connection" role="status">{s.connection}{!s.blocked&&<button onClick={session.reconnect}>Reconectar</button>}</div>}
 {s.message&&<p className="room-error" role="alert">{s.message}</p>}
 {s.rejected!==null&&<details className="room-recovery" open={s.blocked}><summary>Seu texto preservado</summary><textarea readOnly value={s.rejected} aria-label="Texto recusado para copiar"/><button onClick={()=>void navigator.clipboard.writeText(s.rejected!).catch(()=>undefined)}>Copiar texto</button><button disabled={s.closed} onClick={session.recover}>Recarregar estado aceito pelo servidor</button></details>}</>;
}
