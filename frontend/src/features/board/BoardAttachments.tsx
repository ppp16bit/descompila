import {useEffect,useRef,useState} from 'react';
import {Icon} from '../../components/ui/Icon';
import {attachmentIssue,attachmentURL,maxAttachments,type BoardAttachment} from './attachments';

export function BoardAttachments({open,close,onCount,top,clearSignal}:{open:boolean;close:()=>void;onCount:(count:number)=>void;top:number;clearSignal:number}){
 const [items,setItems]=useState<BoardAttachment[]>([]),[url,setURL]=useState(''),[error,setError]=useState('');
 const files=useRef<HTMLInputElement>(null),next=useRef(1),owned=useRef(new Set<string>()),panel=useRef<HTMLDivElement>(null),wasOpen=useRef(false);
 useEffect(()=>{onCount(items.length);},[items.length,onCount]);
 useEffect(()=>{for(const value of owned.current)URL.revokeObjectURL(value);owned.current.clear();setItems([]);setURL('');setError('');},[clearSignal]);
 useEffect(()=>()=>{for(const value of owned.current)URL.revokeObjectURL(value);},[]);
 useEffect(()=>{if(open&&!wasOpen.current)panel.current?.querySelector<HTMLButtonElement>('button')?.focus();wasOpen.current=open;},[open]);
 function remove(item:BoardAttachment){if(item.objectURL){URL.revokeObjectURL(item.url);owned.current.delete(item.url);}setItems(previous=>previous.filter(value=>value.id!==item.id));}
 function addFiles(list:FileList|null){
  if(!list)return;
  const chosen=Array.from(list);
  if(items.length+chosen.length>maxAttachments){setError('Remova um anexo antes de adicionar outros.');return;}
  const issue=chosen.map(attachmentIssue).find(Boolean);if(issue){setError(issue);return;}
  const additions=chosen.map(file=>{const value=URL.createObjectURL(file);owned.current.add(value);return {id:next.current++,name:file.name,url:value,kind:file.type==='application/pdf'?'pdf':'image',objectURL:true} as BoardAttachment;});
  setItems(previous=>[...previous,...additions]);setError('');close();
 }
 return <>
  <input className="board-file-input" type="file" ref={files} tabIndex={-1} aria-label="Escolher imagem ou PDF" multiple accept="image/png,image/jpeg,image/webp,image/gif,application/pdf" onChange={event=>{addFiles(event.currentTarget.files);event.currentTarget.value='';}}/>
  {open&&<div className="board-upload" style={{top}} ref={panel} role="group" aria-label="Adicionar à lousa" onKeyDown={event=>{if(event.key==='Escape'){event.preventDefault();event.stopPropagation();close();}}}>
   <div className="board-popover-heading"><strong>Adicionar à lousa</strong><button type="button" aria-label="Fechar anexos" onClick={close}><Icon name="close"/></button></div>
   <button className="board-file-choice" type="button" onClick={()=>files.current?.click()}><span className="board-file-symbol"><Icon name="file"/></span><span>Imagem ou PDF<small>Escolher arquivo</small></span><span aria-hidden="true">↗</span></button>
   <form className="board-link-form" onSubmit={event=>{event.preventDefault();const value=attachmentURL(url);if(!value){setError('Informe um link começando com https:// ou http://.');return;}if(items.length>=maxAttachments){setError('Remova um anexo antes de adicionar outros.');return;}setItems(previous=>[...previous,{id:next.current++,name:new URL(value).hostname,url:value,kind:'link',objectURL:false}]);setURL('');setError('');close();}}>
    <label>Link<input type="url" value={url} onChange={event=>setURL(event.target.value)} placeholder="https://" required/></label><button type="submit" title="Adicionar link" aria-label="Adicionar link"><Icon name="link"/></button>
   </form>
   {error&&<p className="board-attachment-error" role="alert">{error}</p>}
  </div>}
  {!open&&error&&<p className="board-attachment-error board-attachment-notice" role="alert">{error}<button type="button" aria-label="Fechar aviso de anexo" onClick={()=>setError('')}>×</button></p>}
  {items.length>0&&<div className="board-attachments" role="list" aria-label="Anexos da lousa">{items.map(item=><div className={`board-attachment-card is-${item.kind}`} role="listitem" key={item.id}>
   <a href={item.url} target="_blank" rel="noopener noreferrer" aria-label={`Abrir ${item.name}`}>
    {item.kind==='image'?<img src={item.url} alt=""/>:<span className="board-file-symbol"><Icon name={item.kind==='pdf'?'file':'link'}/><small>{item.kind==='pdf'?'PDF':'LINK'}</small></span>}
    <span className="board-attachment-name">{item.name}<small>{item.kind==='pdf'?'Abrir PDF':item.kind==='image'?'Abrir imagem':new URL(item.url).pathname}</small></span><span className="board-attachment-open" aria-hidden="true">↗</span>
   </a><button type="button" aria-label={`Remover ${item.name}`} onClick={()=>remove(item)}><Icon name="close"/></button>
  </div>)}</div>}
 </>;
}
