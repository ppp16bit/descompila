import './board-attachments.css';
import {useEffect,useRef,useState} from 'react';
import {Icon} from '../../components/ui/Icon';
import { AttachmentCard } from '../attachments/AttachmentCard';
import { attachmentTypes } from '../attachments/model';
import { useAttachments } from '../attachments/useAttachments';

export function BoardAttachments({open,close,onCount,top,clearSignal}:{open:boolean;close:()=>void;onCount?:(count:number)=>void;top?:number;clearSignal:number}){
 const {items,error,setError,addFiles,addLink,remove,clear} = useAttachments();
 const [url,setURL]=useState('');
 const files=useRef<HTMLInputElement>(null),panel=useRef<HTMLDivElement>(null),wasOpen=useRef(false);
 useEffect(()=>{onCount?.(items.length);},[items.length,onCount]);
 useEffect(()=>{clear();setURL('');},[clearSignal]);
 useEffect(()=>{if(open&&!wasOpen.current)panel.current?.querySelector<HTMLButtonElement>('button')?.focus();wasOpen.current=open;},[open]);
 return <>
  <input className="board-file-input" type="file" ref={files} tabIndex={-1} aria-label="Escolher imagem ou PDF" multiple accept={attachmentTypes} onChange={event=>{if(addFiles(event.currentTarget.files))close();event.currentTarget.value='';}}/>
  {open&&<div className="board-upload" style={{top}} ref={panel} role="group" aria-label="Adicionar à lousa" onKeyDown={event=>{if(event.key==='Escape'){event.preventDefault();event.stopPropagation();close();}}}>
   <div className="board-popover-heading"><strong>Adicionar à lousa</strong><button type="button" aria-label="Fechar anexos" onClick={close}><Icon name="close"/></button></div>
   <button className="board-file-choice" type="button" onClick={()=>files.current?.click()}><span className="board-file-symbol"><Icon name="file"/></span><span>Imagem ou PDF<small>Escolher arquivo</small></span><span aria-hidden="true">↗</span></button>
   <form className="board-link-form" onSubmit={event=>{event.preventDefault();if(addLink(url)){setURL('');close();}}}>
    <label>Link<input type="url" value={url} onChange={event=>setURL(event.target.value)} placeholder="https://" required/></label><button type="submit" title="Adicionar link" aria-label="Adicionar link"><Icon name="link"/></button>
   </form>
   {error&&<p className="board-attachment-error" role="alert">{error}</p>}
  </div>}
  {!open&&error&&<p className="board-attachment-error board-attachment-notice" role="alert">{error}<button type="button" aria-label="Fechar aviso de anexo" onClick={()=>setError('')}>×</button></p>}
  {items.length>0&&<div className="board-attachments" role="list" aria-label="Anexos da lousa">
    {items.map(item=><AttachmentCard key={item.id} item={item} remove={()=>remove(item)}/>)}
  </div>}
 </>;
}
