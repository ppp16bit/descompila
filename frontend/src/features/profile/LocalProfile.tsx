import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {Icon} from '../../components/ui/Icon';
import { useAccount } from '../access/AccountProvider';
import type { Account } from '../access/api';
import type {Role} from '../rooms/session';
import { emptyProfile, photoIssue, type ProfileDetails } from './model';
import { ProfileDialog } from './ProfileDialog';
import './profile.css';
export type LocalProfileValue={name:string;role:Role};
export function LocalProfile({expanded=false}:{expanded?:boolean}){
 const account = useAccount()?.session?.user;
 const [dialogHost, setDialogHost] = useState<HTMLElement | null>(null);
 return <ProfileControl key={account?.id ?? 'guest'} expanded={expanded} account={account}
  dialogHost={dialogHost} setDialogHost={setDialogHost}/>;
}

function ProfileControl({expanded,account,dialogHost,setDialogHost}:{
 expanded:boolean;account?:Account;dialogHost:HTMLElement|null;setDialogHost:(host:HTMLElement|null)=>void;
}){
 const [profile,setProfile]=useState<ProfileDetails>(()=>({...emptyProfile}));
 const [photoError,setPhotoError]=useState('');
 const button=useRef<HTMLButtonElement>(null),reader=useRef<FileReader|null>(null),version=useRef(0),id=useId();
 const visibleProfile = account ? { ...profile, name: account.name, role: account.role } : profile;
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
  <button type="button" ref={button} className={`profile-trigger ${expanded?'is-expanded':''}`} aria-label="Perfil" title="Perfil" aria-haspopup="dialog" aria-expanded={!!dialogHost} aria-controls={dialogHost?id:undefined} onClick={event=>setDialogHost(event.currentTarget.closest<HTMLElement>('.workspace-app'))}>
   <span className="profile-trigger-avatar" aria-hidden="true">{profile.photo?<img src={profile.photo} alt=""/>:<Icon name="user"/>}</span>
   <span className="profile-trigger-label" aria-hidden="true">Perfil</span>
  </button>
  {dialogHost&&createPortal(
   <ProfileDialog id={id} profile={visibleProfile} save={setProfile} choosePhoto={choosePhoto} photoError={photoError}
     close={()=>setDialogHost(null)} restoreFocus={()=>button.current?.focus({preventScroll:true})}/>,
   dialogHost,
  )}
 </>;
}
