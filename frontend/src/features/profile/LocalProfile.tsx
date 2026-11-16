import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {Icon} from '../../components/ui/Icon';
import type {Role} from '../rooms/session';
import { emptyProfile, photoIssue, type ProfileDetails } from './model';
import { ProfileDialog } from './ProfileDialog';
import './profile.css';
export type LocalProfileValue={name:string;role:Role};
// Local preview only: no account, requests or changes to a room's canonical identity.
export function LocalProfile({expanded=false}:{expanded?:boolean}){
 const [open,setOpen]=useState(false),[profile,setProfile]=useState<ProfileDetails>(()=>({...emptyProfile}));
 const [photoError,setPhotoError]=useState('');
 const button=useRef<HTMLButtonElement>(null),reader=useRef<FileReader|null>(null),version=useRef(0),id=useId();
 useEffect(()=>()=>{version.current++;reader.current?.abort();},[]);
 function choosePhoto(file:File){
  const request=++version.current;reader.current?.abort();
  const issue=photoIssue(file);setPhotoError(issue??'');if(issue)return;
  const next=new FileReader();reader.current=next;
  next.onload=()=>{if(version.current===request&&typeof next.result==='string')setProfile(current=>({...current,photo:next.result as string}));};
  next.onerror=()=>{if(version.current===request)setPhotoError('Não foi possível abrir essa imagem. Tente outra.');};
  next.readAsDataURL(file);
 }
 return <>
  <button type="button" ref={button} className={`profile-trigger ${expanded?'is-expanded':''}`} aria-label="Perfil" title="Perfil" aria-haspopup="dialog" aria-expanded={open} aria-controls={open?id:undefined} onClick={()=>setOpen(true)}>
   <span className="profile-trigger-avatar" aria-hidden="true">{profile.photo?<img src={profile.photo} alt=""/>:<Icon name="user"/>}</span>
   <span className="profile-trigger-label" aria-hidden="true">Perfil</span>
  </button>
  {open&&button.current?.closest('.workspace-app')&&createPortal(
   <ProfileDialog id={id} profile={profile} save={setProfile} choosePhoto={choosePhoto} photoError={photoError} close={()=>setOpen(false)} restoreFocus={()=>button.current?.focus({preventScroll:true})}/>,
   button.current.closest('.workspace-app')!,
  )}
 </>;
}
