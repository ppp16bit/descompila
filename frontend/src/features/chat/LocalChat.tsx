import {useLayoutEffect,useRef,useState,type ReactNode} from 'react';
import {Icon} from '../../components/ui/Icon';
import './chat.css';
export function LocalChat({offline,close,name='Você',hidden=false,online,tools}:{offline:boolean;close:()=>void;name?:string;hidden?:boolean;online?:number;tools?:ReactNode}){
  const [text,setText]=useState(''),[messages,setMessages]=useState<{text:string;sentAt:Date}[]>([]);
  const field=useRef<HTMLTextAreaElement>(null);
  useLayoutEffect(()=>{
    const el=field.current;if(!el||hidden)return;
    function resize(){el!.style.height='0px';el!.style.height=`${Math.min(128,Math.max(44,el!.scrollHeight))}px`;}
    resize();
    // Docking changes the available width without changing the draft.
    const observer=new ResizeObserver(resize);observer.observe(el.parentElement!);
    return()=>observer.disconnect();
  },[text,hidden]);
  function send(){if(!offline&&text.trim()){setMessages(m=>[...m,{text,sentAt:new Date()}]);setText('');}}
  // Local preview only: no API, awareness, persistence or remote-message simulation.
  return <aside className="room-chat ws-secondary" hidden={hidden} aria-label="Chat da sala">
    <header className="chat-header">{tools}<strong>Chat da sala</strong>{online!==undefined&&<span className="chat-presence">{online} online</span>}<button className="chat-close" onClick={close} aria-label="Fechar chat" title="Fechar chat">×</button></header>
    <div className="room-chat-body">{offline&&<p className="room-error" role="status">Sem conexão. Seu rascunho foi preservado.</p>}
      {messages.length===0&&<p className="ws-empty">Nenhuma mensagem.</p>}<ol className="chat-messages" aria-live="polite">{messages.map((message,index)=><li className="is-own" key={index}><div className="chat-message-meta"><strong>{name}</strong><time dateTime={message.sentAt.toISOString()}>{message.sentAt.toLocaleTimeString('pt-BR',{hour:'2-digit',minute:'2-digit'})}</time></div><p>{message.text}</p></li>)}</ol>
    </div>
    <form onSubmit={e=>{e.preventDefault();send();}}><textarea ref={field} rows={1} value={text} onChange={e=>setText(e.target.value)} onKeyDown={e=>{if(e.key==='Enter'&&!e.shiftKey&&!e.nativeEvent.isComposing){e.preventDefault();send();}}} placeholder="Escreva uma mensagem" aria-label="Mensagem"/><button disabled={offline||!text.trim()} aria-label="Enviar mensagem"><Icon name="send"/></button></form>
  </aside>;
}
