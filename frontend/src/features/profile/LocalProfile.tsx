import { useEffect, useId, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import {Icon} from '../../components/ui/Icon';
import { useAccount } from '../access/AccountProvider';
import type { Account } from '../access/api';
import { resourceMessage } from '../../lib/api/accountResources';
import type {Role} from '../rooms/session';
import { emptyProfile, photoIssue, type ProfileDetails } from './model';
import { ProfileDialog } from './ProfileDialog';
import { loadAccountProfile, updateAccountProfile, uploadProfilePhoto } from './api';
import './profile.css';
export type LocalProfileValue={name:string;role:Role};
export function LocalProfile({expanded=false,onPhotoChange}:{expanded?:boolean;onPhotoChange?:(photo:string|null)=>void}){
 const account = useAccount()?.session?.user;
 const [dialogHost, setDialogHost] = useState<HTMLElement | null>(null);
 return <ProfileControl key={account?.id ?? 'guest'} expanded={expanded} account={account} onPhotoChange={onPhotoChange}
  dialogHost={dialogHost} setDialogHost={setDialogHost}/>;
}

function ProfileControl({expanded,account,dialogHost,setDialogHost,onPhotoChange}:{
 expanded:boolean;account?:Account;dialogHost:HTMLElement|null;setDialogHost:(host:HTMLElement|null)=>void;onPhotoChange?:(photo:string|null)=>void;
}){
 const [profile,setProfile]=useState<ProfileDetails>(()=>account ? {...emptyProfile,name:account.name,role:account.role} : {...emptyProfile});
 const [loading, setLoading] = useState(!!account);
 const [loadError, setLoadError] = useState('');
 const [retry, setRetry] = useState(0);
 const [uploading, setUploading] = useState(false);
 const [photoError,setPhotoError]=useState('');
 const request = useRef<AbortController | null>(null);
 const button=useRef<HTMLButtonElement>(null),reader=useRef<FileReader|null>(null),version=useRef(0),id=useId();
 useEffect(() => {
  const controller = new AbortController();
  const { signal } = controller;
  request.current = controller;
  onPhotoChange?.(null);
  if (account) {
   setLoading(true);
   setLoadError('');
   void loadAccountProfile(account.id, signal).then(value => {
    if (!signal.aborted) {setProfile(current => ({ ...current, ...value }));onPhotoChange?.(value.photo);}
   }).catch(error => {
    if (!signal.aborted) setLoadError(resourceMessage(error));
   }).finally(() => {
    if (!signal.aborted) setLoading(false);
   });
  }
  return () => { controller.abort(); version.current++; reader.current?.abort(); };
 }, [account?.id, retry, onPhotoChange]);

 async function save(draft: ProfileDetails) {
  if (!account) { setProfile(draft); return; }
  const signal = request.current!.signal;
  const saved = await updateAccountProfile(account.id, draft, signal);
  if (!signal.aborted) setProfile(current => ({ ...current, name: saved.name, description: saved.description }));
 }
 async function choosePhoto(file:File){
  const issue=photoIssue(file);setPhotoError(issue??'');if(issue)return;
  if (account) {
   if (loading || loadError || uploading) return;
   const signal = request.current!.signal;
   setUploading(true);
   try {
    const photo = await uploadProfilePhoto(account.id, file, signal);
    if (!signal.aborted) {setProfile(current => ({ ...current, photo }));onPhotoChange?.(photo);}
   } catch (error) {
    if (!signal.aborted) setPhotoError(resourceMessage(error));
   } finally {
    if (!signal.aborted) setUploading(false);
   }
   return;
  }
  const readVersion=++version.current;reader.current?.abort();
  const next=new FileReader();reader.current=next;
  next.onload=()=>{if(version.current===readVersion&&typeof next.result==='string'){setProfile(current=>({...current,photo:next.result as string}));onPhotoChange?.(next.result as string);}};
  next.onerror=()=>{if(version.current===readVersion)setPhotoError('Não foi possível abrir essa imagem. Tente outra.');};
  next.readAsDataURL(file);
 }
 return <>
  <button type="button" ref={button} className={`profile-trigger ${expanded?'is-expanded':''}`} aria-label="Perfil" title="Perfil" aria-haspopup="dialog" aria-expanded={!!dialogHost} aria-controls={dialogHost?id:undefined} onClick={event=>setDialogHost(event.currentTarget.closest<HTMLElement>('.workspace-app'))}>
   <span className="profile-trigger-avatar" aria-hidden="true">{profile.photo?<img src={profile.photo} alt=""/>:<Icon name="user"/>}</span>
   <span className="profile-trigger-label" aria-hidden="true">Perfil</span>
  </button>
  {dialogHost&&createPortal(
   <ProfileDialog id={id} profile={profile} save={save} choosePhoto={choosePhoto} photoError={photoError}
     loading={loading} loadError={loadError} retry={() => setRetry(value => value + 1)} uploading={uploading}
     close={()=>setDialogHost(null)} restoreFocus={()=>button.current?.focus({preventScroll:true})}/>,
   dialogHost,
  )}
 </>;
}
